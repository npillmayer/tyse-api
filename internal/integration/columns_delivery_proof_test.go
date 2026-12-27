package integration_test

import (
	"image/color"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

// The proof uses paragraph-local glyph positions, before any frame or
// column offset. The CSS rectangle is the expected page placement.
type columnText struct {
	role   string
	origin columnOrigin
	rect   layout.Rect
	lines  []string
	proof  *render.ParagraphProof
}

// Lay out each original block independently at its final measure.
func (f columnsFixture) textControl(t *testing.T, role string, rect layout.Rect, lines []string) columnText {
	t.Helper()
	var input compose.Content
	var origin columnOrigin
	switch role {
	case "L", "R":
		i := 0
		if role == "R" {
			i = 1
		}
		input, origin = f.args[i], f.columnOrigins()[i]
	default:
		for id, g := range f.sources.groups {
			if g.role != role {
				continue
			}
			var err error
			input, err = compose.NewContent(f.run.prepared, g.input.Owner)
			if err != nil {
				t.Fatal(err)
			}
			owner := g.input.Owner.SourceIdentity()
			origin = columnOrigin{owner, id, owner, g.input.Text}
		}
	}
	sel, err := f.service.Layout(t.Context(), input, compose.LayoutRequest{Width: rect.W})
	if err != nil || !sel.Progress() || !sel.Rest().Empty() {
		t.Fatalf("%s control: %v", role, err)
	}
	frag, err := content.BoxFragment(sel.Box())
	if err != nil {
		t.Fatal(err)
	}
	proof := origin.paragraph(t, frag)
	if len(proof.Lines) != len(lines) {
		t.Fatalf("%s: wrong reference breaks", role)
	}
	return columnText{role, origin, rect, lines, proof}
}

// A decoration's position in the walk matters. In particular, B's box
// is decorated with C, but B's text follows the entire selected interior.
type columnDecoration struct {
	source     layout.BoxSourceRef
	rect       layout.Rect
	after      int // number of paragraphs already delivered
	background color.NRGBA
	edges      layout.BoxEdges
}

type columnPage struct {
	id          string
	frame       layout.Rect
	first, last bool // the body's fragment edges
	boxes       []columnDecoration
	parts       []columnText
}

// Calculate placements from the fixture's CSS and the B1.5 line breaks,
// independently of the selected boxes and the painter's translations.
func (f columnsFixture) deliveryPage(t *testing.T, sheet columnSheet, order string, track float32, decorated bool) columnPage {
	t.Helper()
	frame := sheet.frames[0]
	page := columnPage{id: sheet.id, frame: frame, first: order != "LRB", last: order != "A"}
	body := columnDecoration{source: f.run.doc.Residual().Root.SourceIdentity(), rect: layout.Rect{X: frame.X, Y: frame.Y, W: frame.W}}
	if order == "A" {
		body.rect.H = authoredLineHeight
		a := f.textControl(t, "A", body.rect, []string{"A"})
		page.boxes = []columnDecoration{body, {source: a.origin.owner, rect: a.rect}}
		page.parts = []columnText{a}
		return page
	}

	host := columnDecoration{source: f.sources.host, rect: body.rect}
	var inset float32
	var divPaint color.NRGBA
	if decorated {
		inset = 6
		host.background = color.NRGBA{0xff, 0xf1, 0xcf, 0xff}
		host.edges.Padding = layout.Edges{Left: 5, Top: 5, Right: 5, Bottom: 5}
		host.edges.Border = layout.Edges{Left: 1, Top: 1, Right: 1, Bottom: 1}
		divPaint = color.NRGBA{0xdc, 0xeb, 0xf8, 0xff}
	}
	lines := columnLines(t, track)
	left := layout.Rect{X: frame.X + inset, Y: frame.Y + inset, W: track, H: float32(len(lines[0])) * authoredLineHeight}
	right := left
	right.H = float32(len(lines[1])) * authoredLineHeight
	if track == frame.W-2*inset {
		right.Y += left.H + 12
	} else {
		right.X += track + 12
	}
	host.rect.H = max(left.Y+left.H, right.Y+right.H) + inset - frame.Y
	body.rect.H = host.rect.H
	page.parts = []columnText{f.textControl(t, "L", left, lines[0]), f.textControl(t, "R", right, lines[1])}
	if order == "LRB" {
		rect := layout.Rect{X: frame.X, Y: frame.Y + host.rect.H, W: frame.W, H: authoredLineHeight}
		b := f.textControl(t, "B", rect, []string{"B"})
		body.rect.H += rect.H
		page.boxes = []columnDecoration{body, host, {source: b.origin.owner, rect: rect}}
		page.parts = append(page.parts, b)
	} else {
		page.boxes = []columnDecoration{body, host}
	}
	for i, part := range page.parts[:2] {
		page.boxes = append(page.boxes,
			columnDecoration{source: part.origin.root, rect: part.rect, after: i, background: divPaint},
			columnDecoration{source: part.origin.owner, rect: part.rect, after: i})
	}
	return page
}

func (want columnDecoration) check(t *testing.T, c content.FitContainer, r layout.Rect, after int, first, last bool) {
	t.Helper()
	if c.Box.SourceIdentity() != want.source || r != want.rect || after != want.after || c.First != first || c.Last != last || c.Paint.Background != want.background {
		t.Fatalf("box %d at %+v after %d paragraphs, first=%t last=%t background=%v, want %+v first=%t last=%t", c.Box.SourceIdentity().ID(), r, after, c.First, c.Last, c.Paint.Background, want, first, last)
	}
	if c.Edges != want.edges {
		t.Fatalf("box %d edges %+v, want %+v", want.source.ID(), c.Edges, want.edges)
	}
	if want.edges.Border != (layout.Edges{}) {
		for _, side := range c.Paint.Borders {
			if side.Style != "solid" || side.Color != (color.NRGBA{0xbc, 0x81, 0x2c, 0xff}) {
				t.Fatal("host border", side)
			}
		}
	}
}

// The neutral walk establishes source, order and CSS geometry. The
// typography walk independently submits the selected glyphs in big points.
func (s authoredSources) readColumnPage(t *testing.T, page *pagelayout.Page, want columnPage, ends map[layout.BoxSourceRef]layout.ParagraphPosition) authoredPage {
	t.Helper()
	var out authoredPage
	var groups []prep.FragmentGroup
	var pageSeen, frameSeen bool
	d := paint.Decorations{
		Page: func(info template.PageInfo) error {
			if pageSeen || info != page.Info() {
				t.Fatal("unexpected page decoration")
			}
			pageSeen, out.pagePaint = true, info.Paint
			return nil
		},
		Frame: func(info template.FrameInfo) error {
			if !pageSeen || frameSeen || info.ID != 1 || info.Flow != "main" || info.ContentBox != want.frame {
				t.Fatal("unexpected main frame", info)
			}
			frameSeen, out.framePaint = true, info.Paint
			return nil
		},
		Box: func(c content.FitContainer, r layout.Rect) error {
			i := len(out.boxes)
			info, ok := c.Box.Info()
			if !frameSeen || !ok || i >= len(want.boxes) {
				t.Fatal("unexpected decoration", i)
			}
			want.boxes[i].check(t, c, r, len(out.parts), i != 0 || want.first, i != 0 || want.last)
			out.boxes = append(out.boxes, authoredBox{info.Source.Path, r, c.First, c.Last, c.Edges, c.Paint})
			return nil
		},
	}
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		i := len(out.parts)
		if i >= len(want.parts) {
			t.Fatal("duplicate paragraph")
		}
		w := want.parts[i]
		part, g := s.readParagraph(t, p, ends)
		inner := w.role == "L" || w.role == "R"
		if p.Occurrence.Valid() != inner || p.Info.Group.SourceIdentity() != w.origin.group ||
			inner && p.Fragment.Root().SourceIdentity() != w.origin.root {
			t.Fatalf("%s: wrong original group or interior occurrence", w.role)
		}
		if part.role != w.role || !part.complete || part.from != 0 ||
			part.x != w.rect.X || part.y != w.rect.Y || p.Info.Extent.H != w.rect.H || !slices.Equal(part.lineText(), w.lines) {
			t.Fatalf("got %s at (%g,%g) %q, want %s at %+v %q", part.role, part.x, part.y, part.lineText(), w.role, w.rect, w.lines)
		}
		groups = append(groups, g)
		out.parts = append(out.parts, part)
		return nil
	})
	if err != nil || len(out.boxes) != len(want.boxes) || len(out.parts) != len(want.parts) {
		t.Fatalf("%s: %d decorations and %d paragraphs: %v", want.id, len(out.boxes), len(out.parts), err)
	}
	var draws []submission
	d = quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(template.FrameInfo) error { return nil }
	err = paintty.WalkPage(t.Context(), page, renderot.New(), d, record(&draws))
	if err != nil || len(draws) != len(groups) {
		t.Fatalf("%s: %d glyph submissions for %d paragraphs: %v", want.id, len(draws), len(groups), err)
	}
	for i, draw := range draws {
		w := want.parts[i]
		part := &out.parts[i]
		part.checkGlyphs(t, w.rect.W, groups[i], draw)
		if len(w.proof.Glyphs) != len(part.glyphs) {
			t.Fatalf("%s glyph count differs from the direct layout", part.role)
		}
		for j, g := range w.proof.Glyphs {
			got := part.glyphs[j]
			if got.id != g.GlyphID || got.face != g.FaceSHA256 || got.scale != g.Scale ||
				got.x != g.X+.75*float64(w.rect.X) || got.y != g.Y+.75*float64(w.rect.Y) {
				t.Fatalf("%s glyph %d differs from the translated direct layout: %+v", part.role, j, got)
			}
		}
	}
	return out
}

func (s authoredSources) deliverColumns(t *testing.T, seq *pagelayout.Sequence, want []columnPage) []authoredPage {
	t.Helper()
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	var pages []authoredPage
	report, err := seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
		i := len(pages)
		if i >= len(want) || page.Number() != uint64(i+1) || page.Template() != want[i].id {
			t.Fatal("unexpected page", page.Number(), page.Template())
		}
		pages = append(pages, s.readColumnPage(t, page, want[i], ends))
		return nil
	})
	if err != nil || !report.Complete() || len(pages) != len(want) || len(ends) != len(s.groups) {
		t.Fatalf("delivered %d pages and %d groups: %v", len(pages), len(ends), err)
	}
	return pages
}
