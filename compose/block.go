package compose

import (
	"context"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// BlockOptions describes the CSS outside a complete custom interior. Nil Style
// selects auto width and zero edges; a supplied style is copied. Inner source
// margins and styles are already retained and do not collapse across this edge.
type BlockOptions struct {
	Style *layout.ComputedStyle
	Paint content.Paint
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
// For document hosts use [Container.DocumentBlock]. FormattedBlock copies the ordered
// child identities without invoking or retaining the formatter or its services.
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
	inputs := make([]content.PreparedInput, len(c.data.items))
	for i, item := range c.data.items {
		d := item.data
		if d.block.Valid() {
			return content.ContainerDeclaration{}, layout.ErrUnsupportedCapability
		}
		input, err := content.NewPreparedInput(&d.prepared, d.root, d.continuation)
		if err != nil {
			return content.ContainerDeclaration{}, err
		}
		inputs[i] = input
	}
	return content.NewContainerDeclaration(c.Capability(), inputs...)
}

// FlowBlock bridges a complete custom Content scope to the engine-owned payload.
// Original CSS/paragraph Content must first be explicitly laid out and admitted
// with NewBoxContent, or supplied as a formatter input. No continuation is guessed.
func (c Content) FlowBlock() (content.Block, error) {
	if !c.Valid() || c.Empty() || !c.data.block.Valid() {
		return content.Block{}, ErrInvalidContent
	}
	return c.data.block, nil
}

// Fill supports native prepared Content and custom entries through one model.
// Custom entries honor declared shallow cuts and return exact fixed remainders.
// For a native scope containing a responsive document host, use content.Fit
// with the execution in content.FitRequest.Containers.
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

type hookContainers struct{ run *hookRun }

func (h hookContainers) ComposeContainer(ctx context.Context, k layout.Capability, q layout.ContainerRequest) (Box, error) {
	return h.run.compose(k, q)
}

func (h hookContainers) MeasureContainer(ctx context.Context, k layout.Capability, q layout.ContainerRequest) (layout.IntrinsicWidths, error) {
	return h.run.measure(k, q)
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
	if ctx == nil || q.Policy != MostProgress || !finiteNonnegative(q.Width) || !finiteNonnegative(q.Height) {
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
