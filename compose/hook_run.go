package compose

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// One top-level call and its nested callbacks share a run, work budget
// and rollback list. Each callback gets a separate, shorter-lived invocation.
type hookRun struct {
	ctx      context.Context
	state    *executionState
	children content.ChildMeasurements  // borrowed only for one authored host request
	active   map[layout.Capability]bool // capabilities on the current call stack
	receipts map[*contentData][]Box     // complete layouts by exact input handle
	issued   []Box                      // boxes from this run, including nested compositions
	created  []*textPreparation         // preparations to release on failure
	err      error
}

// Reserve all services before exposing any of them to a callback. Release
// even a partial set of reservations on failure. Only a successful return
// after the final cancellation check commits newly prepared paragraphs.
func (e *Execution) invoke(ctx context.Context, call func(*hookRun) error) (err error) {
	if e == nil || e.state == nil || e.state.closed {
		return ErrClosedService
	}
	st := e.state
	if st.busy {
		return ErrServiceBusy
	}
	if ctx == nil {
		return ErrInvalidRequest
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	st.busy = true
	var reserved []*layoutServiceState
	r := &hookRun{
		ctx: layout.WithWorkLimit(ctx, st.limit), state: st,
		active:   make(map[layout.Capability]bool),
		receipts: make(map[*contentData][]Box),
	}
	success := false
	defer func() {
		if !success {
			err = errors.Join(err, r.rollback())
		}
		for _, s := range reserved {
			s.reserved = nil
		}
		st.busy = false
	}()
	for _, s := range st.services {
		ss := s.state
		if ss.closed {
			return ErrClosedService
		}
		if ss.busy || ss.reserved != nil {
			return ErrServiceBusy
		}
		if err := ss.checkPreparations(); err != nil {
			return err
		}
		ss.reserved = st.id
		reserved = append(reserved, ss)
	}
	err = r.result(ctx, call(r))
	success = err == nil
	return err
}

// Unwind nested preparations in reverse creation order while the text
// service is still reserved. A cleanup error must not strand older entries.
func (r *hookRun) rollback() error {
	if len(r.created) == 0 {
		return nil
	}
	st := r.state.text.state
	var err error
	for i := len(r.created) - 1; i >= 0; i-- {
		pair := r.created[i]
		// Different preparations can cover the very same source paragraph.
		id := pair.prepared.ID()
		for key := range st.fitters {
			if key.preparation == id {
				delete(st.fitters, key)
			}
		}
		delete(st.texts, id)
		st.textOrder = slices.DeleteFunc(st.textOrder, func(p *textPreparation) bool { return p == pair })
		err = errors.Join(err, pair.session.Close())
	}
	return err
}

// Retain the first failure, including any capability context added as
// it propagates. An enclosing callback may discard the entire error.
func (r *hookRun) fail(err error) error {
	if err != nil && (r.err == nil || errors.Is(err, r.err)) {
		r.err = err
	}
	return err
}

// A callback may ignore a service failure, return it directly or wrap it.
// Keep the outer context and add only causes missing from the returned error.
func (r *hookRun) result(ctx context.Context, err error) error {
	if r.err != nil && !errors.Is(err, r.err) {
		err = errors.Join(err, r.err)
	}
	if canceled := ctx.Err(); canceled != nil && !errors.Is(err, canceled) {
		err = errors.Join(err, canceled)
	}
	return err
}

// Attach the slot after recovering any error the callback ignored. Keep the
// service's own error unchanged while the callback is running.
func (i *invocation) trialResult(err error) error {
	err = i.run.result(i.run.ctx, err)
	if err != nil && i.failedSlot >= 0 {
		return &trialChildFailure{key: i.key, slot: i.failedSlot, cause: err}
	}
	// A callback may return the unwrapped cause of an earlier trial on this
	// same capability. Keep that cause nested so its slot stays with it.
	if _, reused := err.(*trialChildFailure); reused {
		return errors.Join(err)
	}
	return err
}

func (r *hookRun) service(c Content) (*LayoutService, error) {
	if !c.Valid() {
		return nil, ErrInvalidContent
	}
	for _, s := range r.state.services {
		p, session := s.state.preparation(c)
		if p != nil {
			if err := session.Check(p); err != nil {
				return nil, err
			}
			return s, nil
		}
	}
	return nil, ErrInvalidContent
}

// Both producer paths keep admission and result validation inside the same
// invocation. The callback receives its own copies of the request data.
func (r *hookRun) withProducer(key layout.Capability, call func(*invocation, ProducerBinding) error) error {
	b, ok := r.state.producers[key]
	if !ok {
		return layout.ErrInvalidCapability
	}
	i, err := r.enter(key, b.Producer.data.inputs)
	if err != nil {
		return err
	}
	defer i.expire()
	return call(i, b)
}

func (i *invocation) callProducer(b ProducerBinding, services PreparationServices) (Content, error) {
	out, err := b.Callback.Produce(ProduceRequest{
		Context: i.run.ctx, Inputs: slices.Clone(i.inputs),
		Parameters: maps.Clone(b.Producer.data.parameters), Services: services,
	})
	if err = i.run.result(i.run.ctx, err); err != nil {
		return Content{}, err
	}
	return out, nil
}

func (r *hookRun) produce(key layout.Capability) (Content, error) {
	var out Content
	err := r.withProducer(key, func(i *invocation, b ProducerBinding) error {
		c, err := i.callProducer(b, &preparationScope{i})
		if err != nil {
			return err
		}
		ordinal, ok := i.inputOrdinal(c)
		if !ok || c.Empty() {
			info, _ := c.Info()
			return failure("producer output", info.Root, ErrUnadmittedContent)
		}
		if c.data.block.Valid() {
			// Only an exact fixed input (including a nested result) can
			// pass through without a preparation. Keep its original suffix.
			if i.inputs[ordinal] != c || !c.data.block.Custom().Fixed().Valid() {
				return ErrInvalidContent
			}
		} else if _, err := r.service(c); err != nil {
			return err
		}
		copy := *c.data
		copy.producer = key
		out = Content{&copy}
		return nil
	})
	if err != nil {
		return Content{}, r.fail(&layout.ExtensionError{Capability: key, Op: "produce", Err: err})
	}
	return out, nil
}

func (r *hookRun) compose(key layout.Capability, q layout.ContainerRequest) (out Box, err error) {
	defer func() {
		if err != nil {
			out = Box{}
			err = r.fail(&layout.ExtensionError{Capability: key, Op: "compose", Err: err})
		}
	}()
	b, ok := r.state.formatters[key]
	if !ok {
		return Box{}, layout.ErrInvalidCapability
	}
	if !finiteNonnegative(q.Width) {
		return Box{}, ErrInvalidRequest
	}
	i, err := r.enter(key, b.Container.data.items)
	if err != nil {
		return Box{}, err
	}
	defer i.expire()
	out, err = b.Callback.Compose(ComposeRequest{Context: r.ctx, Items: slices.Clone(i.inputs), ContentWidth: q.Width, Services: &layoutScope{i}})
	if err = i.trialResult(err); err != nil {
		return Box{}, err
	}
	// A formatter can try several widths. Each input must appear once
	// in the result through one of its complete layouts from this run.
	required := make([][]Box, len(i.inputs))
	for j, c := range i.inputs {
		required[j] = r.receipts[c.data]
	}
	if err = content.ValidateComposition(out, required, r.issued); err != nil {
		return Box{}, err
	}
	r.issued = append(r.issued, out)
	return out, nil
}

func (r *hookRun) measure(key layout.Capability, q layout.ContainerRequest) (out layout.IntrinsicWidths, err error) {
	defer func() {
		if err != nil {
			out = layout.IntrinsicWidths{}
			err = r.fail(&layout.ExtensionError{Capability: key, Op: "intrinsic", Err: err})
		}
	}()
	b, ok := r.state.formatters[key]
	if !ok {
		return out, layout.ErrInvalidCapability
	}
	provider, ok := b.Callback.(IntrinsicFormatter)
	if !ok || nilBackend(provider) {
		return out, layout.ErrUnsupportedCapability
	}
	if !finiteNonnegative(q.Width) {
		return out, ErrInvalidRequest
	}
	i, err := r.enter(key, b.Container.data.items)
	if err != nil {
		return out, err
	}
	defer i.expire()
	out, err = provider.Intrinsic(MeasureRequest{Context: r.ctx, Items: slices.Clone(i.inputs), Width: q.Width, Services: &measurementScope{i}})
	if err = i.trialResult(err); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	if !finiteNonnegative(out.MinContent) || !finiteNonnegative(out.MaxContent) || out.MinContent > out.MaxContent {
		return layout.IntrinsicWidths{}, ErrInvalidExtensionOutput
	}
	return out, nil
}
