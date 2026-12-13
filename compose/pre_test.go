package compose_test

import (
	"context"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Offer one preserved line with overhanging text at each checkpoint.
type preBackend struct{ cellBackend }

func (*preBackend) FitGroup(_ context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	g := h.(*cellHandle).input
	if !g.AllowTextOverflow || !r.AllowTextOverflow {
		return layout.FitFailed, content.ErrPreparationProtocol
	}
	start, end := r.From.Offset, uint64(len(g.Text))
	if at := strings.IndexByte(g.Text[start:], '\n'); at >= 0 {
		end = start + uint64(at) + 1
	}
	a := layout.ParagraphAlternative{
		End:        layout.ParagraphPosition{Offset: end},
		Complete:   end == uint64(len(g.Text)),
		Extent:     layout.InlineExtent{W: r.Width, H: 10},
		TextBounds: &layout.Rect{X: -2, W: 122, H: 10},
		Output:     &cellPayload{end: end, text: []byte(g.Text[start:end])},
	}
	if !a.Complete {
		a.Checkpoint = &cellPayload{end: end}
	}
	if !yield(a) {
		return layout.FitStopped, nil
	}
	a.TextBounds.W = 999
	return layout.FitExhausted, nil
}

func TestPRE4ExtensionFillAndDetachedParagraph(t *testing.T) {
	d, e := content.Load(strings.NewReader("<body style='hyphens:none;white-space:pre'>alpha\nbeta</body>"), content.LoadOptions{})
	if e != nil {
		t.Fatal(e)
	}
	backend := &preBackend{}
	p, session, e := content.Prepare(d, backend)
	if e != nil {
		t.Fatal(e)
	}
	service, e := compose.NewLayoutService(p, session, backend)
	if e != nil {
		t.Fatal(e)
	}
	whole, e := compose.NewContent(p, d.Residual().Root)
	if e != nil {
		t.Fatal(e)
	}
	no, e := service.Fill(t.Context(), whole, compose.FillRequest{Width: 40, Height: 9, Policy: compose.MostProgress})
	if e != nil || no.Progress() {
		t.Fatal("no-room", e)
	}
	first, e := service.Fill(t.Context(), whole, compose.FillRequest{Width: 40, Height: 10, Policy: compose.MostProgress})
	if e != nil || !first.Progress() || first.Rest().Empty() {
		t.Fatal("first", e)
	}
	items, e := first.Rest().Items()
	if e != nil || len(items) != 1 {
		t.Fatal("continued children", e)
	}
	child, e := items[0].Content()
	if e != nil {
		t.Fatal(e)
	}
	last, e := service.Fill(t.Context(), child, compose.FillRequest{Width: 20, Height: 10, Policy: compose.MostProgress})
	if e != nil || !last.Progress() || !last.Rest().Empty() {
		t.Fatal("paragraph fill", e)
	}
	firstBox, _ := content.BoxFragment(first.Box())
	lastBox, _ := content.BoxFragment(last.Box())
	saved := firstBox.ContentBounds()
	for _, s := range []compose.Selection{first, last} {
		f, _ := content.BoxFragment(s.Box())
		info, _ := s.Box().Info()
		attachment, err := s.Box().Attachment()
		if err != nil || info.ContentBounds != f.ContentBounds() || info.AllocationBounds != f.AllocationBounds() || len(attachment.Paragraphs) != 1 || !attachment.Paragraphs[0].AllowTextOverflow {
			t.Fatal("shared Box lost owner bounds", info, attachment, err)
		}
		if f.ContentBounds().X != -2 || f.ContentBounds().W != 122 || len(f.Paragraphs()) != 1 || !f.Paragraphs()[0].AllowTextOverflow {
			t.Fatal("lost policy/bounds", f)
		}
	}
	if len(lastBox.Geometry()) != 0 || lastBox.AllocationBounds().W != 20 {
		t.Fatal("detached scope")
	}
	if e = service.Close(); e != nil {
		t.Fatal(e)
	}
	if e = session.Close(); e != nil {
		t.Fatal(e)
	}
	firstBox, _ = content.BoxFragment(first.Box())
	lastBox, _ = content.BoxFragment(last.Box())
	if firstBox.ContentBounds() != saved || lastBox.Paragraphs()[0].From.Offset != 6 {
		t.Fatal("release changed output")
	}
}
