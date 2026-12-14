package compose_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestContainerFormattedBlock(t *testing.T) {
	if b, err := (compose.Container{}).FormattedBlock(); b.Valid() || !errors.Is(err, layout.ErrInvalidCapability) {
		t.Fatal(b, err)
	}
	f := newFixture(t, "Warning")
	spacer, err := compose.EmptyBox(10, 4)
	if err != nil {
		t.Fatal(err)
	}
	item, err := compose.NewBoxContent(spacer, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	block, err := item.FlowBlock()
	if err != nil {
		t.Fatal(err)
	}
	items := []compose.Content{item, f.whole}
	c, err := compose.NewContainer("warning", items...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DocumentBlock(); !errors.Is(err, layout.ErrUnsupportedCapability) {
		t.Fatalf("document accepted fixed input: %v", err)
	}
	clear(items)
	want := []layout.BoxSourceRef{block.SourceIdentity(), f.doc.Residual().Root.SourceIdentity()}
	b, err := c.FormattedBlock()
	if err != nil {
		t.Fatal(err)
	}
	clear(b.Children())
	entry, err := compose.NewContainerContent(c, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	flow, err := entry.FlowBlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range []layout.CustomBlock{b, flow.Custom()} {
		if decl.Capability() != c.Capability() || decl.Fixed().Valid() || !slices.Equal(decl.Children(), want) {
			t.Fatalf("unexpected declaration %+v", decl)
		}
	}
}

func TestContainerDocumentBlockFit(t *testing.T) {
	backend := &cellBackend{}
	service, err := compose.NewTextService(backend, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	var items []compose.Content
	for _, text := range []string{"Keep a backup", "Save a copy before replacing the catalogue."} {
		item, err := service.PrepareText(t.Context(), labelRequest(text))
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	warning, err := compose.NewContainer("backup", items...)
	if err != nil {
		t.Fatal(err)
	}
	const story = `<body><p>A</p><div data-tyse-box="backup"></div><p>B</p></body>`
	doc, err := content.Load(strings.NewReader(story), content.LoadOptions{
		ResolveContainer: func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
			for _, attr := range src.Attributes {
				if attr.Key == "data-tyse-box" && attr.Val == "backup" {
					block, err := warning.DocumentBlock()
					return block, true, err
				}
			}
			return content.ContainerDeclaration{}, false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Branches("main")) != 1 || len(doc.Groups(doc.Residual().Tree)) != 2 {
		t.Fatal("expected one main branch and only the two surrounding HTML paragraphs")
	}
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	fitter, err := content.NewFitter(p, session, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	var measured, formatted int
	callback := hookFormatter{
		measure: func(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
			measured++
			if r.Width != 214 {
				t.Fatal(r.Width)
			}
			var widths layout.IntrinsicWidths
			for _, item := range r.Items {
				child, err := r.Services.Intrinsic(item, compose.IntrinsicRequest{Width: r.Width})
				if err != nil {
					return layout.IntrinsicWidths{}, err
				}
				widths.MinContent = max(widths.MinContent, child.MinContent)
				widths.MaxContent = max(widths.MaxContent, child.MaxContent)
			}
			return widths, nil
		},
		compose: func(r compose.ComposeRequest) (compose.Box, error) {
			formatted++
			gap, err := compose.VSpace(4)
			if err != nil {
				return compose.Box{}, err
			}
			heading, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
			if err != nil {
				return compose.Box{}, err
			}
			body, err := r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: r.ContentWidth})
			if err != nil {
				return compose.Box{}, err
			}
			return compose.VBox(heading, gap, body)
		},
	}
	execution, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{service}, Formatters: []compose.FormatterBinding{{Container: warning, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	widths, err := fitter.MeasureIntrinsic(t.Context(), p, session, content.IntrinsicRequest{Width: 214, Containers: execution}, backend)
	if err != nil || measured != 1 || formatted != 0 || backend.calls != 0 || widths != (layout.IntrinsicWidths{MinContent: 10, MaxContent: 100}) {
		t.Fatal(widths, measured, formatted, backend.calls, err)
	}
	for _, width := range []float32{200, 120} {
		formatted = 0
		choices, err := content.Fit(t.Context(), p, session, fitter, content.FitRequest{Width: width, Complete: true, Containers: execution}, backend)
		if err != nil || formatted == 0 || len(choices) != 1 || !choices[0].Complete() {
			t.Fatal(width, formatted, choices, err)
		}
	}
}

func TestFixedContentUsesServiceLifecycleAndPreservesGeometry(t *testing.T) {
	backend := &cellBackend{}
	doc, err := content.Load(strings.NewReader("<body>AB</body>"), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(p, session, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	box, _ := compose.EmptyBox(20, 10)
	input, err := compose.NewBoxContent(box, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{20, 40} {
		s, err := service.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: 10, Policy: compose.MostProgress})
		if err != nil || !s.Progress() {
			t.Fatal(err)
		}
		children := s.Box().Children()
		if len(children) != 1 || len(children[0].Box.Children()) != 1 || children[0].Box.Children()[0].Box != box {
			t.Fatal("fixed interior replaced or resized")
		}
		next, err := service.Fill(t.Context(), s.Rest(), compose.FillRequest{Width: width, Height: 10, Policy: compose.MostProgress})
		if err != nil || next.Progress() || !next.Rest().Empty() {
			t.Fatal("exhaustion", err)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := service.Fill(t.Context(), input, compose.FillRequest{Width: 20, Height: 10, Policy: compose.MostProgress}); !errors.Is(err, content.ErrClosedSession) || s.Valid() {
		t.Fatal("bypassed service lifecycle", err)
	}
	if _, err := service.Intrinsic(t.Context(), input, compose.IntrinsicRequest{Width: 20}); !errors.Is(err, content.ErrClosedSession) {
		t.Fatal(err)
	}
}
