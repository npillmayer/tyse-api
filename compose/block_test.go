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

func TestContainerFormattedBlockInDocument(t *testing.T) {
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
		ResolveContainer: func(src content.SourceInfo) (layout.CustomBlock, bool, error) {
			for _, attr := range src.Attributes {
				if attr.Key == "data-tyse-box" && attr.Val == "backup" {
					block, err := warning.FormattedBlock()
					return block, true, err
				}
			}
			return layout.CustomBlock{}, false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Branches("main")) != 1 || len(doc.Groups(doc.Residual().Tree)) != 2 {
		t.Fatal("expected one main branch and only the two surrounding HTML paragraphs")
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
