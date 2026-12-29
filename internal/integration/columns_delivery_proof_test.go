package integration_test

import (
	"image/color"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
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
	fonts  map[int]contracts.FontInstance // direct layout, indexed by proof knot
}

// Lay out the block independently at its final measure. Match the direct
// paragraphs to the original groups and the expected page rectangles.
func (f columnHost) setTextControls(t *testing.T, input compose.Content, block layout.Rect, want []columnText) {
	t.Helper()
	info, _ := input.Info()
	frag, err := content.BoxFragment(f.wholeBox(t, input, block.W))
	if err != nil || frag == nil || frag.Root().SourceIdentity() != info.Root.SourceIdentity() ||
		frag.Extent() != (layout.InlineExtent{W: block.W, H: block.H}) {
		t.Fatalf("expected the original block at %+v: %v", block, err)
	}
	frozen, err := prep.InspectFragment(frag)
	if err != nil {
		t.Fatal(err)
	}
	proofs := realFragmentProofs(t, frozen)
	parts := frag.Paragraphs()
	if len(parts) != len(want) || len(proofs) != len(want) {
		t.Fatalf("expected %d reference paragraphs, got %d parts and %d proofs", len(want), len(parts), len(proofs))
	}
	for i, id := range frozen.Groups() {
		w, p := &want[i], parts[i]
		g, ok := frozen.Group(id)
		source := f.sources.groups[p.Group.SourceIdentity()]
		if !ok || id != p.ID || g.Input.Group != p.Group || g.Input.Owner != p.Owner ||
			source.role != w.role || source.input.Owner.SourceIdentity() != p.Owner.SourceIdentity() ||
			source.input.Text != g.Input.Text || source.input.Generated != g.Input.Generated {
			t.Fatalf("%s: wrong source for direct paragraph %d", w.role, i)
		}
		if p.From != (layout.ParagraphPosition{}) || p.To.Offset != uint64(len(g.Input.Text)) || !p.Complete ||
			len(proofs[i].Lines) != len(w.lines) || len(proofs[i].Glyphs) == 0 {
			t.Fatalf("%s: expected one complete reference paragraph of %d lines", w.role, len(w.lines))
		}
		rect := layout.Rect{X: p.X + block.X, Y: p.Y + block.Y, W: p.Extent.W, H: p.Extent.H}
		if rect != w.rect {
			t.Fatalf("%s: direct layout at %+v, want %+v", w.role, rect, w.rect)
		}
		w.origin = columnOrigin{info.Root.SourceIdentity(), p.Group.SourceIdentity(), p.Owner.SourceIdentity(), g.Input.Text}
		w.proof, w.fonts = proofs[i], make(map[int]contracts.FontInstance)
		for _, glyph := range w.proof.Glyphs {
			if _, found := w.fonts[glyph.Knot]; !found {
				text, ok := g.Paragraph.Frozen().CopyText(glyph.Knot)
				if !ok {
					t.Fatal("missing font for reference glyph", glyph.Knot)
				}
				w.fonts[glyph.Knot] = text.Context.Params.Font
			}
		}
	}
}

func (f columnHost) outerText(t *testing.T, role string, rect layout.Rect) columnText {
	t.Helper()
	for _, g := range f.sources.groups {
		if g.role == role {
			input, err := compose.NewContent(f.run.prepared, g.input.Owner)
			if err != nil {
				t.Fatal(err)
			}
			parts := []columnText{{role: role, rect: rect, lines: []string{role}}}
			f.setTextControls(t, input, rect, parts)
			return parts[0]
		}
	}
	t.Fatalf("missing outer paragraph %s", role)
	return columnText{}
}

// A decoration's position in the walk matters. In particular, B's box
// is decorated with C, but B's text follows the entire selected interior.
type columnDecoration struct {
	source        layout.BoxSourceRef
	rect          layout.Rect
	after         int // number of paragraphs already delivered
	background    color.NRGBA
	borderColor   color.NRGBA
	edges         layout.BoxEdges
	splitWithBody bool // nested wrapper sharing the body's fragment edges
}

type columnPage struct {
	id          string
	frame       layout.Rect
	first, last bool // the body's fragment edges
	boxes       []columnDecoration
	parts       []columnText
}

// Both the warning and the optional panel decoration use a one-pixel
// solid border. Their padding and border rectangles differ.
func (d *columnDecoration) decorate(padding float32) {
	d.background = color.NRGBA{0xff, 0xf1, 0xcf, 0xff}
	d.borderColor = color.NRGBA{0xbc, 0x81, 0x2c, 0xff}
	d.edges.Padding = layout.Edges{Left: padding, Top: padding, Right: padding, Bottom: padding}
	d.edges.Border = layout.Edges{Left: 1, Top: 1, Right: 1, Bottom: 1}
}

func (f columnHost) openingPage(t *testing.T, sheet columnSheet) columnPage {
	t.Helper()
	frame := sheet.frames[0]
	rect := layout.Rect{X: frame.X, Y: frame.Y, W: frame.W, H: authoredLineHeight}
	a := f.outerText(t, "A", rect)
	return columnPage{
		id: sheet.id, frame: frame, first: true,
		boxes: []columnDecoration{{source: f.run.doc.Residual().Root.SourceIdentity(), rect: rect}, {source: a.origin.owner, rect: rect}},
		parts: []columnText{a},
	}
}

// Calculate placements from the fixture's CSS and the B1.5 line breaks,
// independently of the selected boxes and the painter's translations.
func (f columnsFixture) deliveryPage(t *testing.T, sheet columnSheet, order string, track float32, decorated bool) columnPage {
	t.Helper()
	if order == "A" {
		return f.openingPage(t, sheet)
	}
	frame := sheet.frames[0]
	page := columnPage{id: sheet.id, frame: frame, first: order != "LRB", last: true}
	body := columnDecoration{source: f.run.doc.Residual().Root.SourceIdentity(), rect: layout.Rect{X: frame.X, Y: frame.Y, W: frame.W}}

	host := columnDecoration{source: f.sources.host, rect: body.rect}
	var inset float32
	var divPaint color.NRGBA
	if decorated {
		inset = 6
		host.decorate(5)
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
	page.parts = []columnText{{role: "L", rect: left, lines: lines[0]}, {role: "R", rect: right, lines: lines[1]}}
	for i, part := range page.parts {
		f.setTextControls(t, f.args[i], part.rect, page.parts[i:i+1])
	}
	if order == "LRB" {
		rect := layout.Rect{X: frame.X, Y: frame.Y + host.rect.H, W: frame.W, H: authoredLineHeight}
		b := f.outerText(t, "B", rect)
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

func (page columnPage) checkDecoration(t *testing.T, i int, c content.FitContainer, r layout.Rect, after int) {
	t.Helper()
	want := page.boxes[i]
	whole := i != 0 && !want.splitWithBody
	first, last := whole || page.first, whole || page.last
	if c.Box.SourceIdentity() != want.source || r != want.rect || after != want.after || c.First != first || c.Last != last || c.Paint.Background != want.background {
		t.Fatalf("box %d at %+v after %d paragraphs, first=%t last=%t background=%v, want %+v first=%t last=%t", c.Box.SourceIdentity().ID(), r, after, c.First, c.Last, c.Paint.Background, want, first, last)
	}
	if c.Edges != want.edges {
		t.Fatalf("box %d edges %+v, want %+v", want.source.ID(), c.Edges, want.edges)
	}
	if want.edges.Border != (layout.Edges{}) {
		for _, side := range c.Paint.Borders {
			if side.Style != "solid" || side.Color != want.borderColor {
				t.Fatalf("box %d: border %+v, want solid %v", want.source.ID(), side, want.borderColor)
			}
		}
	}
}

// The neutral walk establishes source, order and CSS geometry. The
// typography walk independently submits the selected glyphs in big points.
// For a detached row pass a nil page and its content origin in want.frame.
func (s authoredSources) readColumnPaint(t *testing.T, page *pagelayout.Page, row compose.Box, want columnPage, ends map[layout.BoxSourceRef]layout.ParagraphPosition) authoredPage {
	t.Helper()
	var out authoredPage
	var groups []prep.FragmentGroup
	var pageSeen bool
	frameSeen := page == nil
	d := paint.Decorations{
		Page: func(info template.PageInfo) error {
			if page == nil || pageSeen || info != page.Info() {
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
			want.checkDecoration(t, i, c, r, len(out.parts))
			out.boxes = append(out.boxes, authoredBox{info.Source.Path, r, c.First, c.Last, c.Edges, c.Paint})
			return nil
		},
	}
	paragraph := func(p paint.Paragraph, _ func(content.Box) error) error {
		i := len(out.parts)
		if i >= len(want.parts) {
			t.Fatal("duplicate paragraph")
		}
		w := want.parts[i]
		part, g := s.readParagraph(t, p, ends)
		// In these fixtures the outer paragraphs are their own blocks.
		inner := w.origin.root != w.origin.owner
		if p.Occurrence.Valid() != inner || p.Info.Group.SourceIdentity() != w.origin.group ||
			inner && p.Fragment.Root().SourceIdentity() != w.origin.root {
			t.Fatalf("%s: wrong original group or interior occurrence", w.role)
		}
		if part.role != w.role || !part.complete || part.from != 0 || p.Info.Extent.W != w.rect.W ||
			part.x != w.rect.X || part.y != w.rect.Y || p.Info.Extent.H != w.rect.H || !slices.Equal(part.lineText(), w.lines) {
			t.Fatalf("got %s at (%g,%g) %q, want %s at %+v %q", part.role, part.x, part.y, part.lineText(), w.role, w.rect, w.lines)
		}
		groups = append(groups, g)
		out.parts = append(out.parts, part)
		return nil
	}
	var err error
	if page != nil {
		err = paint.WalkPage(t.Context(), page, d, paragraph)
	} else {
		err = paint.WalkBox(t.Context(), row, want.frame.X, want.frame.Y, d, paragraph)
	}
	if err != nil || len(out.boxes) != len(want.boxes) || len(out.parts) != len(want.parts) {
		t.Fatalf("%s: %d decorations and %d paragraphs: %v", want.id, len(out.boxes), len(out.parts), err)
	}
	var draws []submission
	boxes := 0
	pageSeen, frameSeen = false, page == nil
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		if !frameSeen || boxes >= len(want.boxes) {
			t.Fatal("unexpected typography decoration", boxes)
		}
		want.checkDecoration(t, boxes, c, r, len(draws))
		boxes++
		return nil
	}
	if page != nil {
		err = paintty.WalkPage(t.Context(), page, renderot.New(), d, record(&draws))
	} else {
		err = paintty.WalkBox(t.Context(), row, want.frame.X, want.frame.Y, renderot.New(), d, record(&draws))
	}
	if err != nil || len(draws) != len(groups) || boxes != len(want.boxes) {
		t.Fatalf("%s: %d decorations and %d glyph submissions for %d paragraphs: %v", want.id, boxes, len(draws), len(groups), err)
	}
	for i, draw := range draws {
		want.parts[i].checkSubmission(t, &out.parts[i], groups[i], draw)
	}
	return out
}

func (w columnText) checkSubmission(t *testing.T, part *authoredPart, group prep.FragmentGroup, draw submission) {
	t.Helper()
	part.checkGlyphs(t, w.rect.W, group, draw)
	if len(w.proof.Glyphs) != len(part.glyphs) {
		t.Fatalf("%s glyph count differs from the direct layout", part.role)
	}
	for j, g := range w.proof.Glyphs {
		got := part.glyphs[j]
		glyph, _ := draw.result.Glyph(j)
		font, ok := draw.result.Font(glyph.Font)
		// These fixtures use comparable OpenType face pointers and
		// scalar scales. Compare handles only within this preparation.
		if !ok || font.Instance != w.fonts[g.Knot] {
			t.Fatalf("%s glyph %d lost its original font instance", part.role, j)
		}
		if got.id != g.GlyphID || got.face != g.FaceSHA256 || got.scale != g.Scale ||
			got.x != g.X+.75*float64(w.rect.X) || got.y != g.Y+.75*float64(w.rect.Y) {
			t.Fatalf("%s glyph %d differs from the translated direct layout: %+v", part.role, j, got)
		}
	}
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
		pages = append(pages, s.readColumnPaint(t, page, compose.Box{}, want[i], ends))
		return nil
	})
	if err != nil || !report.Complete() || len(pages) != len(want) || len(ends) != len(s.groups) {
		t.Fatalf("delivered %d pages and %d groups: %v", len(pages), len(ends), err)
	}
	return pages
}
