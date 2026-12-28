package compose

import (
	"context"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// ExecutionConfig is per-run application wiring. Services are borrowed and
// serialized, including outside this executor. MaxWork zero is unlimited; one
// budget spans each top-level invocation and all its nested calls/fitting steps.
// TextService explicitly enables preparation inside producers; formatters receive
// already prepared Content. It is included among Services automatically.
type ExecutionConfig struct {
	Fragmenters []FragmenterBinding
	// Each invocation checks every registered service before calling the
	// formatter. When fitting a document, omit services borrowing its active
	// session or the check will fail with content.ErrSessionBusy.
	Services    []*LayoutService
	TextService *LayoutService
	Producers   []ProducerBinding
	Formatters  []FormatterBinding
	MaxWork     uint64
}

type executionIdentity struct{ marker byte }
type executionState struct {
	id           *executionIdentity
	services     []*LayoutService
	text         *LayoutService
	producers    map[layout.Capability]ProducerBinding
	formatters   map[layout.Capability]FormatterBinding
	fragmenters  map[layout.Capability]FragmenterBinding
	limit        uint64
	busy, closed bool
}

// Execution binds descriptors to callbacks without a global registry. Copies
// share closure. Close drops bindings and borrowed references, never closing
// host services. Completed values retain no executor. All use is serialized.
type Execution struct{ state *executionState }

// NewExecution copies bindings and service wrappers without backend work.
// Repeated identities, nil callbacks and closed services fail construction.
// Content/resource compatibility is revalidated for each invocation.
func NewExecution(c ExecutionConfig) (*Execution, error) {
	st := &executionState{
		id: &executionIdentity{}, limit: c.MaxWork,
		producers:   make(map[layout.Capability]ProducerBinding),
		formatters:  make(map[layout.Capability]FormatterBinding),
		fragmenters: make(map[layout.Capability]FragmenterBinding),
	}
	if err := st.borrowServices(c); err != nil {
		return nil, err
	}
	for _, b := range c.Producers {
		key := b.Producer.Capability()
		if !key.Valid() || nilBackend(b.Callback) || st.producers[key].Producer.Valid() {
			return nil, layout.ErrInvalidCapability
		}
		st.producers[key] = b
	}
	for _, b := range c.Fragmenters {
		if !b.Capability.Valid() || nilBackend(b.Callback) || st.fragmenters[b.Capability].Capability.Valid() {
			return nil, layout.ErrInvalidCapability
		}
		st.fragmenters[b.Capability] = b
	}
	for _, b := range c.Formatters {
		key := b.Container.Capability()
		if !key.Valid() || nilBackend(b.Callback) || st.formatters[key].Container.Valid() {
			return nil, layout.ErrInvalidCapability
		}
		st.formatters[key] = b
	}
	return &Execution{st}, nil
}

// Services may include the text service or another copy of a service.
// Reserve each shared lifecycle only once per top-level invocation.
func (st *executionState) borrowServices(c ExecutionConfig) error {
	seen := make(map[*layoutServiceState]bool)
	services := slices.Clone(c.Services)
	if c.TextService != nil {
		services = append(services, c.TextService)
	}
	for _, s := range services {
		if s == nil || s.state == nil || s.state.closed {
			return ErrClosedService
		}
		if !seen[s.state] {
			copy := *s
			st.services = append(st.services, &copy)
			seen[s.state] = true
		}
	}
	if c.TextService != nil {
		if nilBackend(c.TextService.state.textPreparer) {
			return ErrInvalidRequest
		}
		copy := *c.TextService
		st.text = &copy
	}
	return nil
}

// Close drops bindings and borrowed references without closing host services.
// It is idempotent, including on nil/zero receivers, and rejects active execution.
func (e *Execution) Close() error {
	if e == nil || e.state == nil || e.state.closed {
		return nil
	}
	st := e.state
	if st.busy {
		return ErrServiceBusy
	}
	st.closed = true
	st.services, st.text, st.producers, st.formatters, st.fragmenters = nil, nil, nil, nil, nil
	return nil
}

// Produce invokes a producer explicitly. Subsequent Content operations do not
// regenerate it. Failure rolls back preparations created by this invocation,
// preserving earlier values and borrowed sessions. Callback cancellation is
// cooperative; errors from scoped services cannot be swallowed into success.
func (e *Execution) Produce(ctx context.Context, p Producer) (Content, error) {
	var out Content
	err := e.invoke(ctx, func(r *hookRun) error {
		var err error
		out, err = r.produce(p.Capability())
		return err
	})
	if err != nil {
		return Content{}, err
	}
	return out, nil
}

// ProduceInterior calls p once to bind a whole authored block in document
// flow. Ordinary blocks may enclose the host below the residual main root.
// For a direct child of an arrangement host, use [Execution.ProduceSequenceChild].
//
// Supply the host and a producer with all its direct block inputs extracted
// through [Item.Content] in order. The execution borrows their layout service.
//
// During this call [ProduceRequest.Services] also implements this interface.
//
//	interface {
//	    Prefix() (Content, error)
//	    Sequence(...Content) (Content, error)
//	    Keep(...Content) (Content, error)
//	}
//
// Prefix returns the host's [content.ParagraphPrefix] as a whole block.
// Each lookup returns the same handle within this call. Without a prepared
// prefix the lookup fails with [layout.ErrUnsupportedCapability].
//
// Sequence and Keep group distinct inputs, the prefix or groups from this call.
// Sequence preserves existing keeps. Keep requires all its paragraphs to
// fit together, including every line of a single paragraph. Adjacent keeps
// allow a break between them. Each operation, including each lookup, charges
// one unit of work.
//
// Return one group covering all inputs in order. A prepared prefix must
// come first, kept with at least the first input. Preparing text or calling
// another producer is unsupported. [content.BindSequenceWithKeeps] checks the
// source and paragraph structure without fitting. Failure returns an invalid
// interior and preserves the cause and host in the error chain.
func (e *Execution) ProduceInterior(ctx context.Context, host Content, p Producer) (content.PreparedInterior, error) {
	var out content.PreparedInterior
	err := e.withSequenceProducer(ctx, host, p, func(i *invocation, b ProducerBinding) error {
		seq, err := i.produceSequence(host, b)
		if err != nil {
			return err
		}
		out, err = content.BindSequenceWithKeeps(seq.root, seq.keeps, seq.leaves...)
		return err
	})
	if err != nil {
		return content.PreparedInterior{}, err
	}
	return out, nil
}

// ProduceSequenceChild calls p once for a direct child extracted with
// [Item.Content] from a whole panel. Ordinary blocks may enclose the panel.
// Supply the exact child used to extract the producer's paragraph inputs.
// The callback uses the same services, costs and sequence requirements
// as [Execution.ProduceInterior].
// [content.BindSequenceChild] checks the child's original slot and subtree.
//
// The result retains the original root and producer capability. It can be
// inspected, measured, laid out or filled independently after this execution
// closes. Layout requires a live service for its preparation. To arrange
// the result, pass it in the child's original slot to [NewContainer] and
// call [Container.BindInterior] on the parent. An independent [LayoutService.Fill]
// can split the child outside its keeps. Pass the original whole result
// to the container even after a fill. Only the parent binds to the document.
//
// Failure returns invalid [Content]. The [Error] identifies the child
// when available and wraps the producer's [layout.ExtensionError].
// Inputs from a different extraction fail with [ErrUnadmittedContent].
func (e *Execution) ProduceSequenceChild(ctx context.Context, child Content, p Producer) (Content, error) {
	var out Content
	err := e.withSequenceProducer(ctx, child, p, func(i *invocation, b ProducerBinding) error {
		parent, err := child.sequenceParent()
		if err != nil {
			return err
		}
		seq, err := i.produceSequence(child, b)
		if err != nil {
			return err
		}
		bound, err := content.BindSequenceChild(parent, seq.root, seq.keeps, seq.leaves...)
		if err != nil {
			return err
		}
		// Preserve the extraction relationship but give this occurrence
		// its own fitter, distinct from the original and other productions.
		scope := *child.data.scope
		result := *child.data
		result.scope, result.checked = &scope, &bound
		result.logical, result.producer = seq.logical, i.key
		out = Content{&result}
		return nil
	})
	if err != nil {
		return Content{}, err
	}
	return out, nil
}

// Admission, callback and native binding share a single reservation.
func (e *Execution) withSequenceProducer(ctx context.Context, host Content, p Producer, bind func(*invocation, ProducerBinding) error) error {
	key := p.Capability()
	err := e.invoke(ctx, func(r *hookRun) error {
		return r.withProducer(key, func(i *invocation, b ProducerBinding) error {
			if err := checkInteriorInputs(host, i.inputs); err != nil {
				return err
			}
			if _, err := r.service(host); err != nil {
				return err
			}
			return bind(i, b)
		})
	})
	if err != nil {
		info, _ := host.Info()
		return failure("interior", info.Root,
			&layout.ExtensionError{Capability: key, Op: "produce", Err: err})
	}
	return nil
}

// Compose returns a complete Box, without consuming flow or choosing a page.
func (e *Execution) Compose(ctx context.Context, c Container, q layout.ContainerRequest) (Box, error) {
	return e.ComposeContainer(ctx, c.Capability(), q)
}

// Intrinsic invokes only the optional measurement capability. Width supplies a
// definite containing context for source constraints, not final container layout.
func (e *Execution) Intrinsic(ctx context.Context, c Container, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return e.MeasureContainer(ctx, c.Capability(), q)
}

// ComposeContainer invokes the formatter identified by key for a native
// layout.ContainerExecutor request. Use [Execution.Compose] with a declaration.
func (e *Execution) ComposeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (Box, error) {
	return e.composeContainer(ctx, key, q, nil)
}

// ComposeArrangement implements [content.ArrangementExecutor] for a host
// declared with [Container.BindInterior]. Only the document fitter supplies
// the live child view. The formatter receives the usual [ComposeRequest].
func (e *Execution) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildLayouts) (Box, error) {
	if nilBackend(children) {
		return Box{}, ErrInvalidRequest
	}
	return e.composeContainer(ctx, key, q, children)
}

func (e *Execution) composeContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildLayouts) (Box, error) {
	var out Box
	err := e.invoke(ctx, func(r *hookRun) error {
		r.children = children
		var err error
		out, err = r.compose(key, q)
		return err
	})
	if err != nil {
		return Box{}, err
	}
	return out, nil
}

// MeasureContainer returns the bound formatter's intrinsic widths in CSS pixels.
// A formatter without [IntrinsicFormatter] returns layout.ErrUnsupportedCapability.
func (e *Execution) MeasureContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return e.measureContainer(ctx, key, q, nil)
}

// MeasureArrangement implements [content.ArrangementExecutor] for a host
// declared with [Container.BindInterior]. The formatter receives only
// measurement services for the duration of its [MeasureRequest].
func (e *Execution) MeasureArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	if nilBackend(children) {
		return layout.IntrinsicWidths{}, ErrInvalidRequest
	}
	return e.measureContainer(ctx, key, q, children)
}

func (e *Execution) measureContainer(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildMeasurements) (layout.IntrinsicWidths, error) {
	var out layout.IntrinsicWidths
	err := e.invoke(ctx, func(r *hookRun) error {
		r.children = children
		var err error
		out, err = r.measure(key, q)
		return err
	})
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	return out, nil
}

// ProduceContent returns the prepared scope for a native [content.ProducerExecutor]
// request. The execution borrows the service that owns the preparation.
func (e *Execution) ProduceContent(ctx context.Context, key layout.Capability) (content.PreparedInput, error) {
	var out content.PreparedInput
	err := e.invoke(ctx, func(r *hookRun) error {
		c, err := r.produce(key)
		if err != nil {
			return err
		}
		out, err = c.preparedInput()
		return err
	})
	if err != nil {
		return content.PreparedInput{}, err
	}
	return out, nil
}

var _ layout.ContainerExecutor = (*Execution)(nil)
var _ content.ArrangementExecutor = (*Execution)(nil)
var _ content.ProducerExecutor = (*Execution)(nil)
