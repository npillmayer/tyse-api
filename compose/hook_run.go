package compose

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

type hookRun struct {
	ctx      context.Context
	state    *executionState
	children content.ChildMeasurements // borrowed only for one authored host request
	active   map[layout.Capability]bool
	receipts map[*contentData][]Box
	issued   []Box
	created  []*textPreparation
	err      error
}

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
	err = errors.Join(call(r), r.err, ctx.Err())
	success = err == nil
	return err
}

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

func (r *hookRun) fail(err error) error {
	if err != nil && r.err == nil {
		r.err = err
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

func (r *hookRun) enter(key layout.Capability, inputs []Content) (*invocation, error) {
	if r.active[key] {
		return nil, r.fail(layout.ErrExtensionCycle)
	}
	if err := layout.ChargeWork(r.ctx); err != nil {
		return nil, r.fail(err)
	}
	if err := r.admitInputs(key, inputs); err != nil {
		return nil, r.fail(err)
	}
	r.active[key] = true
	return &invocation{run: r, key: key, inputs: slices.Clone(inputs)}, nil
}

// An authored request has one source of child access. Check the original
// extraction and match its ordered native scopes, including each checked
// child sequence, before entering user code.
// No public service can substitute for the parent's borrowed view.
func (r *hookRun) admitInputs(key layout.Capability, inputs []Content) error {
	if r.children != nil {
		if len(r.active) != 0 {
			return layout.ErrUnsupportedCapability
		}
		if len(inputs) == 0 || inputs[0].data.scope == nil {
			return ErrUnadmittedContent
		}
		host := Content{inputs[0].data.scope.parent}
		args, err := arrangementInputs(host, inputs)
		if err != nil {
			return err
		}
		return r.children.Check(key, args...)
	}
	for _, c := range inputs {
		if c.Valid() && !c.Empty() && c.data.block.Valid() {
			k := c.data.block.Custom().Capability()
			if k.Valid() && !r.state.formatters[k].Container.Valid() {
				return layout.ErrInvalidCapability
			}
			continue
		}
		if _, err := r.service(c); err != nil {
			return err
		}
	}
	return nil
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
	if err = errors.Join(err, i.run.err, i.run.ctx.Err()); err != nil {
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
		if _, ok := i.inputOrdinal(c); !ok || c.Empty() {
			info, _ := c.Info()
			return failure("producer output", info.Root, ErrUnadmittedContent)
		}
		if _, err := r.service(c); err != nil {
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
	if err = errors.Join(err, r.err, r.ctx.Err()); err != nil {
		return Box{}, err
	}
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
	if err = errors.Join(err, r.err, r.ctx.Err()); err != nil {
		return layout.IntrinsicWidths{}, err
	}
	if !finiteNonnegative(out.MinContent) || !finiteNonnegative(out.MaxContent) || out.MinContent > out.MaxContent {
		return layout.IntrinsicWidths{}, ErrInvalidExtensionOutput
	}
	return out, nil
}

// Services discard all execution/input references at expiry. Saved request data
// remains ordinary immutable input; saved services grant no later execution.
type invocation struct {
	run    *hookRun
	key    layout.Capability
	inputs []Content
	busy   bool
}

func (i *invocation) expire() { delete(i.run.active, i.key); i.run = nil; i.inputs = nil }

// Ordinary invocations can use extracted descendants. An authored host
// lends whole blocks only. Match the exact handle in the original slice,
// independently of changes the callback makes to its copy.
func (i *invocation) inputOrdinal(c Content) (int, bool) {
	if i.run.children != nil {
		return i.authoredOrdinal(c)
	}
	for d := c.data; d != nil; {
		for ordinal, input := range i.inputs {
			if d == input.data {
				return ordinal, true
			}
			// A checked sequence exposes its exact issued leaves. Their
			// original extraction paths do not pass through the new child.
			if input.data.checked != nil && slices.Contains(input.data.logical, Content{d}) {
				return ordinal, true
			}
		}
		if d.scope == nil {
			break
		}
		d = d.scope.parent
	}
	return 0, false
}

func (i *invocation) begin() (func(), error) {
	if i == nil || i.run == nil {
		return nil, ErrExpiredInvocation
	}
	if i.busy {
		return nil, i.run.fail(ErrServiceBusy)
	}
	if i.run.err != nil {
		return nil, i.run.err
	}
	if err := layout.ChargeWork(i.run.ctx); err != nil {
		return nil, i.run.fail(err)
	}
	i.busy = true
	return func() { i.busy = false }, nil
}
func (i *invocation) check() error {
	done, err := i.begin()
	if err != nil {
		return err
	}
	done()
	return nil
}

type preparationScope struct{ i *invocation }

func (s *preparationScope) Check() error { return s.i.check() }
func (s *preparationScope) PrepareText(q TextRequest) (Content, error) {
	return s.prepare(paragraphRequest{text: q})
}
func (s *preparationScope) PrepareGroup(input content.GroupInput) (Content, error) {
	return s.prepare(paragraphRequest{group: &input})
}
func (s *preparationScope) prepare(q paragraphRequest) (Content, error) {
	i := s.i
	done, err := i.begin()
	if err != nil {
		return Content{}, err
	}
	defer done()
	r := i.run
	if r.state.text == nil {
		return Content{}, r.fail(layout.ErrUnsupportedCapability)
	}
	c, err := r.state.text.prepareParagraph(r.ctx, q, r.state.id)
	if err != nil {
		return Content{}, r.fail(err)
	}
	pair := r.state.text.state.texts[c.data.prepared.ID()]
	r.created = append(r.created, pair)
	i.inputs = append(i.inputs, c)
	return c, nil
}
func (s *preparationScope) Produce(p Producer) (Content, error) {
	i := s.i
	done, err := i.begin()
	if err != nil {
		return Content{}, err
	}
	defer done()
	c, err := i.run.produce(p.Capability())
	if err != nil {
		return Content{}, i.run.fail(err)
	}
	i.inputs = append(i.inputs, c)
	return c, nil
}

type measurementScope struct{ i *invocation }

func (s *measurementScope) Check() error { return s.i.check() }
func (s *measurementScope) Intrinsic(c Content, q IntrinsicRequest) (layout.IntrinsicWidths, error) {
	i := s.i
	done, err := i.begin()
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	defer done()
	ordinal, ok := i.inputOrdinal(c)
	if !ok {
		info, _ := c.Info()
		return layout.IntrinsicWidths{}, i.run.fail(failure("scoped intrinsic", info.Root, ErrUnadmittedContent))
	}
	if children := i.run.children; children != nil {
		if !finiteNonnegative(q.Width) {
			return layout.IntrinsicWidths{}, i.run.fail(ErrInvalidRequest)
		}
		w, err := children.Measure(i.run.ctx, ordinal, q.Width)
		return w, i.run.fail(err)
	}
	if c.data.block.Valid() {
		w, err := content.MeasureBlock(i.run.ctx, c.data.block, q.Width, hookContainers{i.run})
		return w, i.run.fail(err)
	}
	service, err := i.run.service(c)
	if err != nil {
		return layout.IntrinsicWidths{}, i.run.fail(err)
	}
	w, err := service.intrinsicBound(i.run.ctx, c, q, i.run.state.id)
	return w, i.run.fail(err)
}
func (s *measurementScope) MeasureContainer(c Container, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	i := s.i
	done, err := i.begin()
	if err != nil {
		return layout.IntrinsicWidths{}, err
	}
	defer done()
	w, err := i.run.measure(c.Capability(), q)
	return w, i.run.fail(err)
}

// A measurement invocation's dynamic service type deliberately has no Layout,
// Compose or preparation method, even through a type assertion.
type layoutScope struct{ i *invocation }

func (s *layoutScope) Check() error { return s.i.check() }
func (s *layoutScope) Intrinsic(c Content, q IntrinsicRequest) (layout.IntrinsicWidths, error) {
	return (&measurementScope{s.i}).Intrinsic(c, q)
}
func (s *layoutScope) MeasureContainer(c Container, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return (&measurementScope{s.i}).MeasureContainer(c, q)
}
func (s *layoutScope) Layout(c Content, q LayoutRequest) (Box, error) {
	i := s.i
	done, err := i.begin()
	if err != nil {
		return Box{}, err
	}
	defer done()
	ordinal, ok := i.inputOrdinal(c)
	if !ok {
		info, _ := c.Info()
		return Box{}, i.run.fail(failure("scoped layout", info.Root, ErrUnadmittedContent))
	}
	box, err := i.layoutItem(c, ordinal, q)
	if err != nil {
		return Box{}, i.run.fail(err)
	}
	i.run.receipts[c.data] = append(i.run.receipts[c.data], box)
	i.run.issued = append(i.run.issued, box)
	return box, nil
}

func (i *invocation) layoutItem(c Content, ordinal int, q LayoutRequest) (Box, error) {
	if i.run.children != nil {
		children, ok := i.run.children.(content.ChildLayouts)
		if !ok {
			return Box{}, layout.ErrUnsupportedCapability
		}
		if !finiteNonnegative(q.Width) {
			return Box{}, ErrInvalidRequest
		}
		return children.Layout(i.run.ctx, ordinal, q.Width, q.MaxSteps)
	}
	selected, err := i.run.selectContent(c, FillRequest{Width: q.Width, Policy: MostProgress, MaxSteps: q.MaxSteps}, true)
	if err != nil {
		return Box{}, err
	}
	if !selected.Progress() || !selected.Rest().Empty() {
		return Box{}, ErrInvalidExtensionOutput
	}
	return selected.Box(), nil
}

func (s *layoutScope) Compose(c Container, q layout.ContainerRequest) (Box, error) {
	i := s.i
	done, err := i.begin()
	if err != nil {
		return Box{}, err
	}
	defer done()
	box, err := i.run.compose(c.Capability(), q)
	return box, i.run.fail(err)
}
