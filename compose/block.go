package compose

import (
	"context"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// BlockOptions describes the CSS wrapper around a custom interior.
// The zero value selects automatic width and zero edges. Inner margins
// stay inside the wrapper and do not collapse across its edge.
type BlockOptions struct {
	Style *layout.ComputedStyle // copied on admission when supplied
	Paint content.Paint         // background and border colours of the wrapper
}

func blockContent(custom layout.CustomBlock, items []Content, options BlockOptions) (Content, error) {
	style := layout.DefaultComputedStyle()
	if options.Style != nil {
		style = *options.Style
	}
	b, err := content.NewBlock(content.BlockSpec{Content: custom, Style: style, Paint: options.Paint})
	if err != nil {
		return Content{}, err
	}
	return Content{&contentData{block: b, logical: slices.Clone(items)}}, nil
}

// NewBoxContent admits fixed, finished geometry as one logical entry, with optional declared cuts.
// Changing receiver width never reflows it. Admission performs no execution.
func NewBoxContent(box Box, options BlockOptions) (Content, error) {
	b, err := layout.FixedBlock(box)
	if err != nil {
		return Content{}, err
	}
	return blockContent(b, nil, options)
}

// NewContainerContent admits a complete responsive formatter with its original
// logical children. CSS resolves its interior width before invoking the bound
// capability. Its returned allocation must equal that width; overflow is retained
// for fit validation. Cuts require an explicit fragmentation declaration on the returned Box.
func NewContainerContent(container Container, options BlockOptions) (Content, error) {
	b, err := container.FormattedBlock()
	if err != nil {
		return Content{}, err
	}
	return blockContent(b, container.data.items, options)
}

// FormattedBlock declares the container's interior for a CSS wrapper.
// For generated paragraphs use [Container.DocumentBlock]. For the original
// children of an authored host use [Container.BindInterior]. FormattedBlock
// copies child identities without invoking or retaining the formatter or its services.
func (c Container) FormattedBlock() (layout.CustomBlock, error) {
	if !c.Valid() {
		return layout.CustomBlock{}, layout.ErrInvalidCapability
	}
	children := make([]layout.BoxSourceRef, len(c.data.items))
	for i, item := range c.data.items {
		if item.data.block.Valid() {
			children[i] = item.data.block.SourceIdentity()
		} else {
			children[i] = item.data.root.SourceIdentity()
		}
	}
	return layout.FormattedBlock(c.Capability(), children...)
}

// DocumentBlock declares an indivisible interior for content.LoadOptions.ResolveContainer.
// Supply one or more distinct generated paragraphs, each at its initial checkpoint.
// Bind this same container to the formatter in [NewExecution]. The declaration
// retains neither preparation sessions nor the formatter. Use [Container.FormattedBlock]
// for caller-managed regions with other kinds of input.
func (c Container) DocumentBlock() (content.ContainerDeclaration, error) {
	if !c.Valid() {
		return content.ContainerDeclaration{}, layout.ErrInvalidCapability
	}
	inputs, err := preparedInputs(c.data.items)
	if err != nil {
		return content.ContainerDeclaration{}, err
	}
	return content.NewContainerDeclaration(c.Capability(), inputs...)
}

// FlowBlock returns the current custom entry for a caller-managed queue.
// After a split this is the exact fixed remainder. Invalid, exhausted or
// prepared document and paragraph inputs return [ErrInvalidContent].
// To queue prepared material, supply it to a formatter or lay it out
// first and admit the finished box with [NewBoxContent].
func (c Content) FlowBlock() (content.Block, error) {
	if !c.Valid() || c.Empty() || !c.data.block.Valid() {
		return content.Block{}, ErrInvalidContent
	}
	return c.data.block, nil
}

// Fill selects a physically fitting prefix of prepared content or a custom
// entry. If nothing fits, [Selection.Rest] returns the original input.
// A split custom entry leaves a fixed remainder, even when the first
// fragment came from a responsive formatter.
//
// For a prepared scope containing a responsive document host, call
// [content.Fit] with the execution in [content.FitRequest.Containers].
func (e *Execution) Fill(ctx context.Context, c Content, q FillRequest) (Selection, error) {
	return e.selectContent(ctx, c, q, false)
}

// Layout completes native or custom content at the requested width. The
// result may overflow. Use [Execution.Fill] to select a fitting prefix.
// For responsive hosts inside a native scope, use content.Fit with Complete
// set and the execution in content.FitRequest.Containers.
func (e *Execution) Layout(ctx context.Context, c Content, q LayoutRequest) (Selection, error) {
	return e.selectContent(ctx, c, FillRequest{Width: q.Width, Policy: MostProgress, MaxSteps: q.MaxSteps}, true)
}

func (e *Execution) selectContent(ctx context.Context, c Content, q FillRequest, complete bool) (Selection, error) {
	var out Selection
	err := e.invoke(ctx, func(r *hookRun) error {
		var err error
		out, err = r.selectContent(c, q, complete)
		return err
	})
	if err != nil {
		return Selection{}, err
	}
	return out, nil
}

// Dispatch nested block callbacks within the reserved run. Calling the
// public Execution methods here would try to reserve the same services again.
type hookContainers struct{ run *hookRun }

func (h hookContainers) ComposeContainer(ctx context.Context, k layout.Capability, q layout.ContainerRequest) (Box, error) {
	return h.run.compose(k, q)
}

func (h hookContainers) MeasureContainer(ctx context.Context, k layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return h.run.measure(k, q)
}

func (h hookContainers) EnumerateFragments(ctx context.Context, key layout.Capability, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
	return h.run.fragment(ctx, key, q, y)
}

func (r *hookRun) selectContent(c Content, q FillRequest, complete bool) (Selection, error) {
	if !c.Valid() {
		return Selection{}, ErrInvalidContent
	}
	if c.data.block.Valid() {
		return selectBlock(r.ctx, c, q, complete, hookContainers{r})
	}
	s, err := r.service(c)
	if err != nil {
		return Selection{}, err
	}
	return s.executeBound(r.ctx, c, q, complete, r.state.id)
}

func selectBlock(ctx context.Context, c Content, q FillRequest, complete bool, executor layout.ContainerExecutor) (Selection, error) {
	if ctx == nil || !validFillRequest(q) {
		return Selection{}, ErrInvalidRequest
	}
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	out := Selection{&selectionData{input: c, rest: c}}
	if c.Empty() {
		return out, nil
	}
	fragments, _ := executor.(layout.FragmenterExecutor)
	s, err := content.FitBlocks(ctx, []content.Block{c.data.block}, content.BlockRequest{Fragments: fragments, Width: q.Width, Height: q.Height, Complete: complete, MaxSteps: q.MaxSteps}, executor)
	if err != nil {
		return Selection{}, err
	}
	if s.Progress() {
		rest := *c.data
		rest.empty = len(s.Rest()) == 0
		if !rest.empty {
			rest.block = s.Rest()[0]
			rest.logical = nil
		}
		out.data.rest = Content{&rest}
		out.data.progress = true
		out.data.box = s.Box()
	}
	return out, nil
}
