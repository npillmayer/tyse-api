package integration_test

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

// A frame size identifies one selection. The same width at a different
// height can give the same line breaks but different page breaks.
type authoredFrame struct{ width, height int }

const authoredLineHeight = 29.296875 // CSS pixels for the pinned Gentium faces

// Controls pass nil. The binding is the only change for a producer run.
func authoredPageConfig(t *testing.T, run authoredRun, size authoredFrame, interiors []content.PreparedInterior) pagelayout.PaginationConfig {
	t.Helper()
	return run.paginationConfig(authoredPageCatalog(t, size), interiors)
}

func authoredPageCatalog(t *testing.T, size authoredFrame) *template.Catalog {
	t.Helper()
	markup := fmt.Sprintf(`<body><template id="sheet" data-type="page">
<div style="width:520px;height:520px">
  <div style="position:fixed;flow-from:main;left:0;top:0;width:%dpx;height:%dpx"></div>
</div></template></body>`, size.width, size.height)
	catalog, err := template.Load(strings.NewReader(markup), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func (run authoredRun) paginationConfig(catalog *template.Catalog, interiors []content.PreparedInterior) pagelayout.PaginationConfig {
	return pagelayout.PaginationConfig{
		Plan: run.plan, Prepared: run.prepared, Session: run.session,
		Catalog: catalog, Fitter: prep.FittingAdapter(), Interiors: interiors,
	}
}

// Each size gets a fresh paginator and a single reusable page template.
func selectAuthoredPages(t *testing.T, cfg pagelayout.PaginationConfig) *pagelayout.Sequence {
	t.Helper()
	paginator, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := paginator.Paginate(t.Context(), paginator.InitialState())
	if err != nil {
		t.Fatalf("paginate: %v", err)
	}
	if !result.Complete() || len(result.Spans()) != 1 {
		t.Fatalf("expected one complete span, got %+v", result)
	}
	return result.Spans()[0].Selected()
}

// Ranges are half-open offsets in the processed paragraph. They describe
// the selection, never a checkpoint for resuming it.
type authoredBreak struct {
	role     string
	lines    int
	from, to uint64
	tail     string // consumed but unpainted at the end of this fragment
	suffix   string // still to be placed after this fragment
}

func completePart(role string, lines int, from, to uint64) authoredBreak {
	return authoredBreak{role: role, lines: lines, from: from, to: to}
}

type authoredLayout struct {
	size  authoredFrame
	pages [][]authoredBreak
}

type authoredStory struct {
	name, html, element string
	roles, text         []string // in original group order
	layouts             []authoredLayout
}

// Give each run its own copy of the ordinary warning's expected breaks.
func authoredWarningStory() authoredStory {
	return authoredStory{
		name: "warning.html", html: authoredWarningHTML, element: "p",
		roles: []string{"A", "P1", "P2", "P3", "B"},
		text:  []string{backupBefore, authoredSave, authoredVerify, authoredStore, backupAfter},
		layouts: []authoredLayout{
			{authoredFrame{412, 150}, [][]authoredBreak{
				{completePart("A", 1, 0, 51), completePart("P1", 2, 0, 48)},
				{completePart("P2", 4, 0, 166)},
				{completePart("P3", 1, 0, 38), completePart("B", 1, 0, 35)},
			}},
			{authoredFrame{272, 150}, [][]authoredBreak{
				{completePart("A", 2, 0, 51), completePart("P1", 2, 0, 48)},
				{{"P2", 5, 0, 143, " ", "you install the update."}},
				{completePart("P2", 1, 143, 166), completePart("P3", 2, 0, 38)},
				{completePart("B", 2, 0, 35)},
			}},
		},
	}
}

func authoredColumnsStory() authoredStory {
	return authoredStory{
		name: "columns.html", html: authoredColumnsHTML, element: "div",
		roles: []string{"L", "R"},
		text:  []string{authoredLeft, authoredRight},
		layouts: []authoredLayout{
			{authoredFrame{412, 150}, [][]authoredBreak{{completePart("L", 1, 0, 28), completePart("R", 1, 0, 45)}}},
			{authoredFrame{272, 150}, [][]authoredBreak{{completePart("L", 1, 0, 28), completePart("R", 2, 0, 45)}}},
		},
	}
}

func TestAuthoredPages(t *testing.T) {
	for _, story := range []authoredStory{authoredWarningStory(), authoredColumnsStory()} {
		t.Run(story.name, func(t *testing.T) {
			for _, ref := range authoredReferences(t, story) {
				t.Run(fmt.Sprintf("%dpx", ref.size.width), func(t *testing.T) {
					compareAuthoredPages(t, "argument inspection", ref.ordinary, ref.inspected)
				})
			}
		})
	}
}

type authoredReference struct {
	authoredLayout
	ordinary, inspected []authoredPage
}

func ordinaryAuthoredRun(t *testing.T, story authoredStory) authoredRun {
	t.Helper()
	doc, err := content.Load(strings.NewReader(story.html), content.LoadOptions{SourceName: story.name})
	if err != nil {
		t.Fatal(err)
	}
	control := prepareAuthored(t, doc)
	checkAuthoredParagraphs(t, control, story.text)
	return control
}

// Keep both ordinary loads independent of the producer and its return value.
func authoredReferences(t *testing.T, story authoredStory) []authoredReference {
	t.Helper()
	control := ordinaryAuthoredRun(t, story)
	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	observed := prepareAuthored(t, doc)
	args := story.text
	if story.element == "p" {
		args = args[1:4] // exclude A and B
	}
	inspectAuthoredArguments(t, observed, seen, story.element, args)

	ordinary := retainAuthoredPages(t, control, story, nil)
	inspected := retainAuthoredPages(t, observed, story, nil)
	refs := make([]authoredReference, len(story.layouts))
	for i, want := range story.layouts {
		refs[i] = authoredReference{want, ordinary.replay(t, want), inspected.replay(t, want)}
	}
	return refs
}

// SourceIdentity joins the original and detached boxes within one load.
// Only fixture roles, paths and selected values cross the load boundary.
type authoredPageGroup struct {
	role  string
	input content.GroupInput
}

type authoredSources struct {
	host   layout.BoxSourceRef
	groups map[layout.BoxSourceRef]authoredPageGroup
}

type authoredSelection struct {
	authoredSources
	sequences map[authoredFrame]*pagelayout.Sequence
}

func retainAuthoredPages(t *testing.T, run authoredRun, story authoredStory, interiors []content.PreparedInterior) authoredSelection {
	t.Helper()
	selected := collectAuthoredPages(t, run, story, interiors, nil)
	run.seal(t)
	return selected
}

// Keep the session open until every search using this preparation has run.
func collectAuthoredPages(t *testing.T, run authoredRun, story authoredStory, interiors []content.PreparedInterior, policy *pagelayout.LossPolicy) authoredSelection {
	t.Helper()
	sequences := make(map[authoredFrame]*pagelayout.Sequence)
	for _, trial := range story.layouts {
		if _, exists := sequences[trial.size]; exists {
			t.Fatalf("duplicate frame size %+v", trial.size)
		}
		cfg := authoredPageConfig(t, run, trial.size, interiors)
		cfg.Policy = policy
		sequences[trial.size] = selectAuthoredPages(t, cfg)
	}
	return authoredSelection{originalAuthoredSources(t, run, story), sequences}
}

func (run authoredRun) seal(t *testing.T) {
	t.Helper()
	if err := run.session.Close(); err != nil {
		t.Fatal(err)
	}
	run.calls.sealed = true
	before := run.calls.counts()
	t.Cleanup(func() {
		if after := run.calls.counts(); after != before {
			t.Errorf("delivery called typography services: %v to %v", before, after)
		}
	})
}

// Identify the host and paragraph owners independently of the observer.
// Direct fits and selected pages must refer back to the same original text.
func originalAuthoredSources(t *testing.T, run authoredRun, story authoredStory) authoredSources {
	t.Helper()
	var host layout.BoxSourceRef
	children, err := run.prepared.Children(run.doc.Residual().Root, content.FitContinuation{})
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range children {
		box, ok := child.Box.Info()
		if !ok {
			t.Fatal("invalid body child")
		}
		src, ok := run.doc.NodeSource(box.Source.NodeID)
		if !ok {
			t.Fatal("missing body child source")
		}
		if _, marked := authoredAttribute(src, "data-tyse"); marked {
			if host.Valid() {
				t.Fatal("multiple marked body children")
			}
			host = child.Box.SourceIdentity()
		}
	}
	return authoredHostSources(t, run, host, run.doc.Groups(run.doc.Residual().Tree), story.roles)
}

// Limit the source comparison to this occurrence when several hosts
// in one document contain identical paragraphs.
func authoredHostSources(t *testing.T, run authoredRun, host layout.BoxSourceRef, groups []content.GroupInfo, roles []string) authoredSources {
	t.Helper()
	if !host.Valid() || len(groups) != len(roles) {
		t.Fatal("missing host or unexpected group count")
	}
	out := authoredSources{host: host, groups: make(map[layout.BoxSourceRef]authoredPageGroup)}
	for i, g := range groups {
		input, ok := run.prepared.Input(g.Group)
		if !ok || input.Generated.Valid() {
			t.Fatalf("expected a prepared authored group for %s", roles[i])
		}
		out.groups[g.Group.SourceIdentity()] = authoredPageGroup{roles[i], input}
	}
	return out
}

type authoredPage struct {
	pagePaint, framePaint template.Paint
	boxes                 []authoredBox
	parts                 []authoredPart
}

type authoredBox struct {
	path        string
	rect        layout.Rect
	first, last bool
	edges       layout.BoxEdges
	paint       content.Paint
}

type authoredPart struct {
	authoredBreak
	// Compare exact positions only within one preparation, never across loads.
	start, end paragraph.LogicalPosition
	path, text string
	styles     []content.TextStyleSpan // full paragraph, in processed bytes
	complete   bool
	x, y       float32 // page-local CSS pixels
	coverage   []authoredCoverage
	linesDrawn []render.FragmentLine // paragraph-local big points
	glyphs     []authoredGlyph
}

type authoredCoverage struct {
	path      string
	decoded   boxtext.TextRange
	processed paragraph.SourceCoverage
}

type authoredGlyph struct {
	id    uint32
	face  string
	scale float64
	ink   color.NRGBA
	x, y  float64 // page-local big points
}

func (s authoredSelection) replay(t *testing.T, want authoredLayout) []authoredPage {
	t.Helper()
	first := s.deliver(t, want)
	compareAuthoredPages(t, "replay", first, s.deliver(t, want))
	return first
}

func compareAuthoredPages(t *testing.T, operation string, a, b []authoredPage) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%s changed page count from %d to %d", operation, len(a), len(b))
	}
	for i, page := range a {
		other := b[i]
		where := fmt.Sprintf("%s, page %d", operation, i+1)
		if page.pagePaint != other.pagePaint || page.framePaint != other.framePaint {
			t.Fatalf("%s: page or frame paint changed", where)
		}
		compareAuthoredItems(t, where, "box", page.boxes, other.boxes)
		if len(page.parts) != len(other.parts) {
			t.Fatalf("%s: paragraph count changed", where)
		}
		for j, p := range page.parts {
			q := other.parts[j]
			at := where + ", " + p.role
			if p.authoredBreak != q.authoredBreak || p.path != q.path || p.text != q.text || p.complete != q.complete || p.x != q.x || p.y != q.y {
				t.Fatalf("%s: source, break or position changed", at)
			}
			compareAuthoredItems(t, at, "style", p.styles, q.styles)
			compareAuthoredItems(t, at, "coverage", p.coverage, q.coverage)
			compareAuthoredItems(t, at, "line", p.linesDrawn, q.linesDrawn)
			compareAuthoredItems(t, at, "glyph", p.glyphs, q.glyphs)
		}
	}
}

func compareAuthoredItems[T comparable](t *testing.T, where, kind string, a, b []T) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("%s: %s count changed from %d to %d", where, kind, len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("%s: %s %d changed from %+v to %+v", where, kind, i, a[i], b[i])
		}
	}
}

func (s authoredSelection) deliver(t *testing.T, want authoredLayout) []authoredPage {
	t.Helper()
	seq := s.sequences[want.size]
	if seq == nil {
		t.Fatalf("no selection for frame %+v", want.size)
	}
	pages := make([]authoredPageSpec, len(want.pages))
	for i, parts := range want.pages {
		pages[i] = authoredPageSpec{"sheet", want.size, parts}
	}
	return s.deliverPages(t, seq, pages)
}

// Each selected page can have a different template and line measure.
type authoredPageSpec struct {
	template string
	size     authoredFrame
	parts    []authoredBreak
}

func (s authoredSources) deliverPages(t *testing.T, seq *pagelayout.Sequence, want []authoredPageSpec) []authoredPage {
	t.Helper()
	var pages []authoredPage
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	report, err := seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
		i := len(pages)
		if i >= len(want) || page.Number() != uint64(i+1) || page.Template() != want[i].template {
			t.Fatalf("unexpected page %d, template %q", page.Number(), page.Template())
		}
		pages = append(pages, s.readPage(t, page, want[i].size, want[i].parts, ends))
		return nil
	})
	if err != nil || !report.Complete() || len(pages) != len(want) {
		t.Fatalf("delivered %d of %d pages: %v, %v", len(pages), len(want), report, err)
	}
	for id, group := range s.groups {
		if ends[id].Offset != uint64(len(group.input.Text)) {
			t.Fatalf("%s stopped at byte %d of %d", group.role, ends[id].Offset, len(group.input.Text))
		}
	}
	return pages
}

func (s authoredSources) readPage(t *testing.T, page *pagelayout.Page, size authoredFrame, want []authoredBreak,
	ends map[layout.BoxSourceRef]layout.ParagraphPosition) authoredPage {
	t.Helper()
	var out authoredPage
	var host content.FitContainer
	var rect layout.Rect
	var selected []prep.FragmentGroup
	var pageSeen, frameSeen bool
	frames := page.Frames()
	d := paint.Decorations{
		Page: func(p template.PageInfo) error {
			if pageSeen || p != page.Info() || p.Width != 520 || p.Height != 520 {
				t.Fatalf("page %d: unexpected page decoration %+v", page.Number(), p)
			}
			pageSeen, out.pagePaint = true, p.Paint
			return nil
		},
		Frame: func(f template.FrameInfo) error {
			frame := layout.Rect{W: float32(size.width), H: float32(size.height)}
			if !pageSeen || frameSeen || len(frames) != 1 || f != frames[0].Frame ||
				f.ID != 1 || f.Flow != "main" || f.BorderBox != frame || f.ContentBox != frame {
				t.Fatalf("page %d: unexpected main frame %+v", page.Number(), f)
			}
			frameSeen, out.framePaint = true, f.Paint
			return nil
		},
		Box: func(c content.FitContainer, r layout.Rect) error {
			info, ok := c.Box.Info()
			if !frameSeen || len(selected) != 0 || !ok {
				t.Fatalf("page %d: invalid or out-of-order box", page.Number())
			}
			if c.Box.SourceIdentity() == s.host {
				if host.Box.Valid() {
					t.Fatalf("page %d: repeated host decoration", page.Number())
				}
				host, rect = c, r
			}
			out.boxes = append(out.boxes, authoredBox{info.Source.Path, r, c.First, c.Last, c.Edges, c.Paint})
			return nil
		},
	}
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		part, group := s.readParagraph(t, p, ends)
		selected = append(selected, group)
		out.parts = append(out.parts, part)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !frameSeen {
		t.Fatalf("page %d: missing main frame", page.Number())
	}
	height := checkAuthoredLayout(t, size.width, want, out.parts, host, rect)
	fragments := frames[0].Fragments()
	if len(fragments) != 1 || fragments[0].Extent().H != height {
		t.Fatalf("page %d: expected one main fragment of height %g", page.Number(), height)
	}

	// These fixtures have no atomics, hence one glyph submission per
	// paragraph, in the same order as the neutral walk.
	var draws []submission
	d = quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(template.FrameInfo) error { return nil }
	if err := paintty.WalkPage(t.Context(), page, renderot.New(), d, record(&draws)); err != nil {
		t.Fatal(err)
	}
	if len(draws) != len(out.parts) {
		t.Fatalf("page %d: got %d glyph submissions for %d paragraphs", page.Number(), len(draws), len(out.parts))
	}
	for i, draw := range draws {
		part := &out.parts[i]
		// The warning has symmetric horizontal insets in a frame at x=0.
		part.checkGlyphs(t, float32(size.width)-2*part.x, selected[i], draw)
	}
	return out
}

// The fixtures have no margins. Only the warning contributes padding
// and borders, with a 17 px inset on each active edge.
func checkAuthoredLayout(t *testing.T, width int, want []authoredBreak, parts []authoredPart,
	host content.FitContainer, rect layout.Rect) float32 {
	t.Helper()
	if len(parts) != len(want) || len(parts) == 0 {
		t.Fatalf("got %d paragraphs, want %d", len(parts), len(want))
	}
	var y float32
	var wrapper warningWrapper
	for i, expected := range want {
		p := parts[i]
		if p.authoredBreak != expected {
			t.Fatalf("%s: selected %+v, want %+v", p.path, p.authoredBreak, expected)
		}
		var x float32
		if (p.role == "H" || p.role == "P1") && p.from == 0 && !wrapper.first {
			wrapper.first, wrapper.y = true, y
			y += 17
		}
		if p.role == "H" || p.role == "P1" || p.role == "P2" || p.role == "P3" {
			x = 17
		}
		if p.x != x || p.y != y {
			t.Fatalf("%s at (%g,%g), want (%g,%g) CSS px", p.role, p.x, p.y, x, y)
		}
		y += float32(p.lines) * authoredLineHeight
		if p.role == "P3" && p.complete {
			wrapper.last = true
			y += 17
		}
		if x != 0 {
			wrapper.height = y - wrapper.y
		}
	}
	switch {
	case parts[0].role == "L":
		if !host.Box.Valid() || !host.First || !host.Last || rect != (layout.Rect{W: float32(width), H: y}) ||
			host.Edges != (layout.BoxEdges{}) || host.Paint.Background.A != 0 {
			t.Fatalf("unexpected columns host at %+v", rect)
		}
	case wrapper.height > 0:
		checkWarningWrapper(t, warningFrame{width: width, wrapper: wrapper}, host, rect)
	case host.Box.Valid():
		t.Fatal("warning decoration without warning content")
	}
	return y
}

func (s authoredSources) readParagraph(t *testing.T, p paint.Paragraph,
	ends map[layout.BoxSourceRef]layout.ParagraphPosition) (authoredPart, prep.FragmentGroup) {
	t.Helper()
	fragment, err := prep.InspectFragment(p.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := fragment.Group(p.Info.ID)
	if !ok || !p.Info.ID.Valid() || g.ID != p.Info.ID || g.Input.Group != p.Info.Group || g.Input.Owner != p.Info.Owner {
		t.Fatal("missing or mismatched paragraph occurrence")
	}
	id := p.Info.Group.SourceIdentity()
	source, ok := s.groups[id]
	original := source.input
	if !ok || p.Info.Owner.SourceIdentity() != original.Owner.SourceIdentity() ||
		g.Input.Source != original.Source || g.Input.Text != original.Text || g.Input.Generated != original.Generated {
		t.Fatalf("selected paragraph at %s lost its original group or owner", g.Input.Source.Path)
	}
	compareAuthoredItems(t, source.role, "source style", original.Styles, g.Input.Styles)
	compareAuthoredItems(t, source.role, "source paint", original.Paint, g.Input.Paint)

	from, to := p.Info.From, p.Info.To
	length := uint64(len(original.Text))
	if from != ends[id] || from.Offset >= to.Offset || to.Offset > length || p.Info.Complete != (to.Offset == length) ||
		g.Info.From.Offset != from.Offset || g.Info.To.Offset != to.Offset || (g.Info.Status == paragraph.FitComplete) != p.Info.Complete {
		t.Fatalf("%s: discontinuous selection after %+v: %+v to %+v, complete=%t", source.role, ends[id], from, to, p.Info.Complete)
	}
	ends[id] = to
	part := authoredPart{
		authoredBreak: authoredBreak{role: source.role, lines: g.Info.Lines, from: from.Offset, to: to.Offset},
		start:         g.Info.From, end: g.Info.To,
		path: original.Source.Path, text: g.Input.Text[from.Offset:to.Offset], styles: g.Input.Styles,
		complete: p.Info.Complete, x: p.PageX, y: p.PageY,
	}
	part.checkCoverage(t, original, g.Coverage)
	return part, g
}

// Coverage uses paragraph bytes, while each decoded range starts in its
// own text node. The filename's first byte is 15 in P1 and 0 in strong.
func (p *authoredPart) checkCoverage(t *testing.T, original content.GroupInput, spans []prep.FragmentSource) {
	t.Helper()
	end := p.from
	for _, c := range spans {
		if c.Start < end || c.Start >= c.End || c.End > p.to ||
			strings.Trim(original.Text[end:c.Start], " ") != "" ||
			c.Coverage.Source.Start != c.Start || c.Coverage.Source.End != c.End ||
			c.Coverage.Line < 0 || c.Coverage.Line >= p.lines || c.Generated != original.Generated {
			t.Fatalf("%s: invalid coverage after byte %d: %+v", p.role, end, c)
		}
		// In these fixtures each retained cluster belongs to one source
		// span, with a one-to-one mapping between processed and raw bytes.
		i := slices.IndexFunc(original.TextSources, func(src content.TextSourceSpan) bool {
			return src.Start <= c.Start && c.End <= src.End
		})
		if i < 0 {
			t.Fatalf("%s: no source for [%d,%d)", p.role, c.Start, c.End)
		}
		src := original.TextSources[i]
		if c.Source != src.Source || c.Box.SourceIdentity() != src.Box.SourceIdentity() ||
			c.Range.Start != src.Range.Start+(c.Start-src.Start) || c.Range.End != src.Range.End-(src.End-c.End) {
			t.Fatalf("%s: incorrect decoded range or text box at %s: %+v", p.role, c.Source.Path, c.Range)
		}
		p.coverage = append(p.coverage, authoredCoverage{c.Source.Path, c.Range, c.Coverage})
		end = c.End
	}
	// Compare both facts with the fixture's literal break. A consumed
	// space may be absent from paint but must never reappear in the suffix.
	p.tail = original.Text[end:p.to]
	p.suffix = original.Text[p.to:]
}

// Coverage offsets refer to the full processed paragraph, even for a suffix.
func (p authoredPart) lineText() []string {
	lines := make([]string, p.lines)
	for _, span := range p.coverage {
		c := span.processed
		lines[c.Line] += p.text[c.Source.Start-p.from : c.Source.End-p.from]
	}
	return lines
}

// All fixture text is left-to-right. Match each submitted glyph to its
// retained shaping cluster, allowing ligatures and skipping unpainted glue.
func (p *authoredPart) checkGlyphs(t *testing.T, lineWidth float32, group prep.FragmentGroup, draw submission) {
	t.Helper()
	r := draw.result
	if draw.x != .75*float64(p.x) || draw.y != .75*float64(p.y) || r.LineCount() != p.lines ||
		draw.span.Start != 0 || draw.span.End != r.GlyphCount() || draw.span.End == 0 {
		t.Fatalf("%s: unexpected glyph submission at (%g,%g) bp, span %+v", p.role, draw.x, draw.y, draw.span)
	}
	p.glyphs = readAuthoredGlyphs(t, draw)
	frozen := group.Paragraph.Frozen()
	measure := .75 * float64(lineWidth)
	const lineHeightBP = .75 * authoredLineHeight
	next, filenameBytes := 0, 0
	for _, selected := range group.Paragraph.Lines() {
		line, ok := r.Line(selected.Index)
		if !ok || line.Glyphs.Start != next || line.TargetWidth != measure || line.X != selected.X ||
			line.Top != selected.Top || line.Baseline != selected.Baseline || line.Height != selected.Height {
			t.Fatalf("%s: unexpected line %d: %+v", p.role, selected.Index, line)
		}
		if line.X != 0 || line.Top != float64(len(p.linesDrawn))*lineHeightBP || line.Height != lineHeightBP {
			t.Fatalf("%s: unexpected paragraph-local line geometry in bp: %+v", p.role, line)
		}
		p.linesDrawn = append(p.linesDrawn, line)
		h := selected.Horizontal
		for k := h.FirstKnot; k < h.FirstKnot+h.KnotCount; k++ {
			text, ok := frozen.CopyText(k)
			if !ok {
				continue
			}
			for _, cluster := range text.Clusters {
				start, end := cluster.Input.Bytes.Start, cluster.Input.Bytes.End
				face, ink := p.expectedInk(start)
				if face == gentiumBold && cluster.GlyphCount > 0 {
					filenameBytes += int(end - start)
				}
				for i := cluster.FirstGlyph; i < cluster.FirstGlyph+cluster.GlyphCount; i++ {
					if next >= len(p.glyphs) {
						t.Fatalf("%s: missing glyph at byte %d", p.role, start)
					}
					g := p.glyphs[next]
					if g.id != text.Glyphs[i].GlyphID || g.face != face || g.ink != ink {
						t.Fatalf("%s [%d,%d): unexpected glyph %d: %+v", p.role, start, end, next, g)
					}
					next++
				}
			}
		}
		if line.Glyphs.End != next {
			t.Fatalf("%s: glyphs do not match selected line %d", p.role, selected.Index)
		}
	}
	if len(p.linesDrawn) != p.lines || next != len(p.glyphs) {
		t.Fatalf("%s: incomplete glyph submission", p.role)
	}
	if p.role == "P1" && filenameBytes != len("catalogue.db") {
		t.Fatalf("P1: bold glyphs cover %d bytes of the filename", filenameBytes)
	}
}

// Replace result-local font indexes with stable font resources. Keep the
// selected scale and add the paragraph translation exactly once, in bp.
func readAuthoredGlyphs(t *testing.T, draw submission) []authoredGlyph {
	t.Helper()
	faces := make(map[*glyphot.Face]string)
	glyphs := make([]authoredGlyph, 0, draw.span.End-draw.span.Start)
	for i := draw.span.Start; i < draw.span.End; i++ {
		g, ok := draw.result.Glyph(i)
		if !ok {
			t.Fatalf("missing submitted glyph %d", i)
		}
		font, ok := draw.result.Font(g.Font)
		face, _ := font.Instance.Face().(*glyphot.Face)
		if !ok || face == nil {
			t.Fatalf("missing font for glyph %d", i)
		}
		if _, known := faces[face]; !known {
			faces[face] = face.Resource().SHA256()
		}
		glyphs = append(glyphs, authoredGlyph{
			g.GlyphID, faces[face], font.UnitsToBP, g.Color, draw.x + g.X, draw.y + g.Y,
		})
	}
	return glyphs
}

func (p *authoredPart) expectedInk(offset uint64) (string, color.NRGBA) {
	switch p.role {
	case "A", "B":
		return gentiumRegular, color.NRGBA{0x31, 0x59, 0x58, 0xff}
	case "L", "R", "description":
		return gentiumRegular, color.NRGBA{0x25, 0x36, 0x4b, 0xff}
	case "label":
		return gentiumBold, color.NRGBA{0x25, 0x36, 0x4b, 0xff}
	case "H":
		return gentiumBold, color.NRGBA{0x62, 0x35, 0x08, 0xff}
	case "P1":
		if offset >= 15 && offset < 27 {
			return gentiumBold, color.NRGBA{0x50, 0x30, 0x60, 0xff}
		}
	}
	return gentiumRegular, color.NRGBA{0x62, 0x35, 0x08, 0xff}
}
