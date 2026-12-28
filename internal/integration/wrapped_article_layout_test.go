package integration_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	"github.com/npillmayer/pagelayout/template"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

// Declare each occurrence once, before the document fitter offers any widths.
func (a wrappedArticle) bind(t *testing.T) (columnsProgram, [2]compose.Content) {
	t.Helper()
	interiors, err := a.single.bind(t, t.Context(), 4, composeAdmonition)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("expected the standalone warning binding: %v", err)
	}
	p := columnsProgram{columnsDocument: a.columnsDocument, interiors: interiors}
	var children [2]compose.Content
	for i, f := range a.panels {
		children[i] = f.produceWarning(t)
		pair, err := f.arrange(children[i])
		if err != nil {
			t.Fatal(err)
		}
		in, err := pair.binding.Container.BindInterior(f.host.block)
		if err != nil {
			t.Fatal(err)
		}
		probe := &substituteWarning{TwoColumns: pair.binding.Callback.(TwoColumns)}
		pair.binding.Callback = &tracedColumns{policy: probe}
		p.pairs = append(p.pairs, pair)
		p.interiors = append(p.interiors, in)
	}
	if a.counts().fits != 0 || a.counts().measures != 0 {
		t.Fatal("declaring the three bindings ran layout")
	}
	return p.withFreshFitter(t), children
}

func TestWrappedArticleLayout(t *testing.T) {
	a := prepareWrappedArticle(t)
	p, children := a.bind(t)
	refs := warningTracks(true)
	var controls [2][2]warningRowControl

	// Split and resume an independent view. The whole issued child must
	// still fill the left track, starting at its heading on every trial.
	a.panels[0].checkWarningSplit(t, children[0])
	for i, f := range a.panels {
		for j, ref := range refs {
			controls[i][j] = f.directWarning(t, children[i], ref)
		}
	}
	if err := a.service.Close(); err != nil {
		t.Fatal(err)
	}
	e := openDocumentColumns(t, p.pairs...)

	// Main contributes 2 px on each side and article contributes 4 px.
	// Keep the frame tall enough to compare the entire article in one walk.
	catalog := loadColumnSheetsAtSize(t, 900, 1200, columnReceiver("wide", 848, 1150), columnReceiver("narrow", 568, 1150))
	run := startColumnRun(t, p.pageConfig(catalog, e))
	start := run.InitialState()
	var pages []*pagelayout.Page
	for _, j := range []int{0, 1, 0} {
		ref := refs[j]
		for _, pair := range p.pairs {
			trace := pair.binding.Callback.(*tracedColumns)
			trace.measured, trace.laidOut = nil, nil
		}
		// Intrinsic measurement sees the containing width. Layout sees
		// the space left for the panel after the two wrapper insets.
		width := ref.width + 12
		wantBounds := warningColumnBounds()
		wantBounds.MinContent += 12
		wantBounds.MaxContent += 12
		if bounds, err := p.measure(t.Context(), e, width); err != nil || bounds != wantBounds {
			t.Fatalf("article at %g px: bounds %+v, want %+v: %v", width, bounds, wantBounds, err)
		}
		c := run.attempt(t, start, []string{"wide", "narrow"}[j])
		frame := c.Page().Frames()[0]
		if !c.Successor().DocumentComplete() || len(frame.Fragments()) != 1 {
			t.Fatalf("incomplete article at %g px", ref.width)
		}
		frag := frame.Fragments()[0]
		// The standalone warning takes five lines at full width and six
		// at the narrower offer. A and B take one line each.
		lines := 5 + j
		height := 12 + 34 + float32(lines+2)*authoredLineHeight + 2*ref.height
		if frame.Extent().H != height {
			t.Fatalf("at %g px: height %g, want %g", width, frame.Extent().H, height)
		}
		for i, f := range a.panels {
			trace := p.pairs[i].binding.Callback.(*tracedColumns)
			probe := trace.policy.(*substituteWarning)
			measures := []columnRequest{{children[i], width}, {f.right, width}}
			want := []columnRequest{{children[i], ref.track}, {f.right, ref.track}}
			if !slices.Equal(trace.measured, measures) || !slices.Equal(trace.laidOut, want) {
				t.Fatalf("panel %d at %g px: measured %v, laid out %v", i, ref.width, trace.measured, trace.laidOut)
			}
			if !errors.Is(probe.measure.Check(), compose.ErrExpiredInvocation) ||
				!errors.Is(probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("formatter service survived the trial")
			}
			f.checkWarningRow(t, f.selectedColumnInterior(t, frag), controls[i][j])
		}
		t.Logf("%g px article, %g px tracks, %g px total height", ref.width, ref.track, frame.Extent().H)
		pages = append(pages, c.Page())
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	a.run.seal(t)
	a.single.occurrences[0].checkCounts(t, 1, 1)
	if calls := a.counts(); calls.preflights != 1 || calls.preparations != 16 {
		t.Fatal("expected one preflight, 13 authored paragraphs and three headings", calls)
	}
	first := a.readPage(t, pages[0], refs[0])
	a.readPage(t, pages[1], refs[1])
	last := a.readPage(t, pages[2], refs[0])
	compareAuthoredPages(t, "wide after narrow", []authoredPage{first}, []authoredPage{last})
}

// Heading groups follow the authored groups in preparation. At delivery
// each one precedes the three paragraphs of its own warning. The middle
// ten paragraphs belong to the two finished rows, five per panel.
func (a wrappedArticle) readPage(t *testing.T, page *pagelayout.Page, ref warningTrack) authoredPage {
	t.Helper()
	g := a.run.prepared.Groups()
	order := []int{
		0,           // A
		13, 1, 2, 3, // standalone heading and P1–P3
		14, 4, 5, 6, 7, // first panel, including R
		15, 8, 9, 10, 11, // second panel
		12, // B
	}
	var out authoredPage
	d := quiet()
	d.Page = func(info template.PageInfo) error { out.pagePaint = info.Paint; return nil }
	d.Frame = func(info template.FrameInfo) error { out.framePaint = info.Paint; return nil }
	var draws []submission
	if err := paintty.WalkPage(t.Context(), page, renderot.New(), d, record(&draws)); err != nil || len(draws) != len(order) {
		t.Fatalf("expected %d glyph submissions, got %d: %v", len(order), len(draws), err)
	}
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		info, _ := c.Box.Info()
		out.boxes = append(out.boxes, authoredBox{info.Source.Path, r, c.First, c.Last, c.Edges, c.Paint})
		return nil
	}
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		i := len(out.parts)
		inPanel := i >= 5 && i < 15
		if i >= len(order) || p.Info.Group.SourceIdentity() != g[order[i]].Group.SourceIdentity() || p.Occurrence.Valid() != inPanel {
			t.Fatalf("unexpected paragraph or panel occurrence at %d", i)
		}
		part, group := a.sources.readParagraph(t, p, ends)
		if !part.complete || part.from != 0 {
			t.Fatalf("partial %s at %s", part.role, part.path)
		}
		width := ref.width
		if inPanel {
			width = ref.track
		}
		switch part.role {
		case "A", "B":
			y := float32(23 + 6)
			if part.role == "B" {
				y = 23 + page.Frames()[0].Extent().H - 6 - authoredLineHeight
			}
			if part.text != part.role || part.x != 13+6 || part.y != y {
				t.Fatalf("changed ordinary sibling %s at (%g, %g)", part.text, part.x, part.y)
			}
		case "R":
			if part.text != authoredRight || part.x != 13+6+ref.track+12 {
				t.Fatal("wrong right column")
			}
		default:
			width -= 34 // the warning's own border and padding
		}
		part.checkGlyphs(t, width, group, draws[i])
		out.parts = append(out.parts, part)
		return nil
	})
	if err != nil || len(out.parts) != len(order) {
		t.Fatalf("got %d of %d paragraphs: %v", len(out.parts), len(order), err)
	}
	return out
}
