package compose

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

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

// A measurement callback gets this concrete type so even a type assertion
// cannot expose layout, composition or preparation methods.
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
			return layout.IntrinsicWidths{}, i.childResult(ordinal, ErrInvalidRequest)
		}
		w, err := children.Measure(i.run.ctx, ordinal, q.Width)
		return w, i.childResult(ordinal, err)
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
		return Box{}, i.childResult(ordinal, err)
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
