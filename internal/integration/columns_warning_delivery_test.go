package integration_test

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Derive the two walks from the fixture's CSS and the pinned line breaks.
// Only the page walk includes the body, the panel border and B.
func (f warningColumnFixture) warningPaint(t *testing.T, left compose.Content, sheet columnSheet, ref warningTrack, inset float32) (columnPage, columnPage) {
	t.Helper()
	frame := sheet.frames[0]
	host := columnDecoration{source: f.sources.host, rect: layout.Rect{X: frame.X, Y: frame.Y, W: frame.W, H: ref.height + 2*inset}}
	body := columnDecoration{source: f.run.doc.Residual().Root.SourceIdentity(), rect: host.rect}
	body.rect.H += authoredLineHeight
	b := f.outerText(t, "B", layout.Rect{X: frame.X, Y: frame.Y + host.rect.H, W: frame.W, H: authoredLineHeight})

	origin := layout.Rect{X: frame.X + inset, Y: frame.Y + inset, W: ref.width, H: ref.height}
	row := columnPage{id: sheet.id, frame: origin, first: true, last: true}
	section := columnDecoration{rect: layout.Rect{X: origin.X, Y: origin.Y, W: ref.track, H: ref.height}}
	section.decorate(16)
	y := origin.Y + 17
	for i, role := range []string{"H", "P1", "P2", "P3"} {
		lines := ref.lines[i]
		rect := layout.Rect{X: origin.X + 17, Y: y, W: ref.track - 34, H: float32(len(lines)) * authoredLineHeight}
		row.parts = append(row.parts, columnText{role: role, rect: rect, lines: lines})
		y += rect.H
	}
	f.setTextControls(t, left, section.rect, row.parts)
	section.source = row.parts[0].origin.root
	row.boxes = append(row.boxes, section)
	for _, part := range row.parts {
		row.boxes = append(row.boxes, columnDecoration{source: part.origin.owner, rect: part.rect})
	}

	lines := columnLines(t, ref.track)[1]
	right := columnDecoration{after: len(row.parts), rect: layout.Rect{
		X: origin.X + ref.track + 12, Y: origin.Y, W: ref.track, H: float32(len(lines)) * authoredLineHeight,
	}}
	if inset != 0 {
		host.decorate(5)
		right.background = color.NRGBA{0xdc, 0xeb, 0xf8, 0xff}
	}
	row.parts = append(row.parts, columnText{role: "R", rect: right.rect, lines: lines})
	f.setTextControls(t, f.right, right.rect, row.parts[right.after:])
	r := row.parts[right.after]
	right.source = r.origin.root
	row.boxes = append(row.boxes, right, columnDecoration{source: r.origin.owner, rect: r.rect, after: right.after})

	page := columnPage{id: sheet.id, frame: frame, last: true}
	page.boxes = append([]columnDecoration{body, host, {source: b.origin.owner, rect: b.rect}}, row.boxes...)
	page.parts = append(slices.Clone(row.parts), b)
	return page, row
}

// Check the detached inspection tree independently of either painter.
// The section owns four whole paragraphs. The right div owns just one.
func checkWarningTrack(t *testing.T, box compose.Box, want []columnText) {
	t.Helper()
	frag, err := content.BoxFragment(box)
	if err != nil || frag == nil || frag.Root().SourceIdentity() != want[0].origin.root {
		t.Fatal("expected a detached column with its original root", err)
	}
	root := frag.SelectedRoot()
	container, ok := root.Container()
	owners := root.Children()
	if !ok || !container.First || !container.Last || root.Interior().Valid() ||
		len(owners) != len(want) || len(frag.Paragraphs()) != len(want) {
		t.Fatal("incomplete column or extra owners", len(owners))
	}
	for i, owner := range owners {
		w := want[i]
		c, ok := owner.Container()
		children := owner.Children()
		if !ok || !c.First || !c.Last || owner.Box().SourceIdentity() != w.origin.owner || len(children) != 1 {
			t.Fatalf("%s: wrong owner or boundaries", w.role)
		}
		p, ok := children[0].Paragraph()
		if !ok || p.Owner != owner.Box() || p.Group.SourceIdentity() != w.origin.group ||
			!p.Complete || p.From != (layout.ParagraphPosition{}) || p.To.Offset != uint64(len(w.origin.text)) {
			t.Fatalf("%s: lost the complete processed paragraph", w.role)
		}
	}
}

func (f warningColumnFixture) selectedWarningRow(t *testing.T, seq *pagelayout.Sequence, want columnPage, interior layout.Rect) compose.Box {
	t.Helper()
	pages := seq.Pages()
	if len(pages) != 2 || pages[1].Origin() != pages[0].Successor() || !seq.FinalState().DocumentComplete() {
		t.Fatal("expected two pages with the exact checkpoint before C")
	}
	f.storyPage(t, pages[0], "A")
	f.checkBeforeColumns(t, pages[0].Successor())
	frame := pages[1].Page().Frames()[0]
	fragments := frame.Fragments()
	if len(fragments) != 1 || frame.Extent().H != want.boxes[0].rect.H {
		t.Fatal("expected just C and B at the selected height", frame.Extent())
	}
	frag := fragments[0]
	blocks := frag.SelectedRoot().Children()
	if len(blocks) != 2 || blocks[0].Box().SourceIdentity() != f.sources.host || len(frag.Paragraphs()) != 1 {
		t.Fatal("panel content duplicated in main flow")
	}
	wrapper, ok := blocks[0].Container()
	interior.X -= want.frame.X
	interior.Y -= want.frame.Y
	if !ok || wrapper.Geometry.Content != interior || wrapper.Geometry.Frame.H != want.boxes[1].rect.H {
		t.Fatal("wrong content rectangle or panel height", wrapper.Geometry)
	}
	return f.selectedColumnInterior(t, frag)
}

// Keep only the selected material and the independent expectations.
// The observers used to check call counts live in the test cleanups.
type warningReplay struct {
	sources   authoredSources
	seq       *pagelayout.Sequence
	row       compose.Box
	pages     []columnPage
	interior  columnPage
	reference []authoredPage
}

// Compare the translated row alone to the corresponding part of the page.
// The page decorates the body, C and B before entering the finished row.
// B's text comes after R. The spacer never contributes a decoration.
func (w warningReplay) deliver(t *testing.T) []authoredPage {
	t.Helper()
	got := w.sources.deliverColumns(t, w.seq, w.pages)
	parts := checkEqualTracks(t, w.row, w.interior.frame.W, w.interior.frame.H, 12)
	checkWarningTrack(t, parts[0].Box, w.interior.parts[:4])
	checkWarningTrack(t, parts[2].Box, w.interior.parts[4:])
	detached := w.sources.readColumnPaint(t, nil, w.row, w.interior, make(map[layout.BoxSourceRef]layout.ParagraphPosition))
	inside := authoredPage{boxes: got[1].boxes[3:], parts: got[1].parts[:5]}
	compareAuthoredPages(t, "detached row vs page", []authoredPage{inside}, []authoredPage{detached})
	return got
}

func (w warningReplay) replay(t *testing.T) []authoredPage {
	t.Helper()
	got := w.deliver(t)
	compareAuthoredPages(t, "warning replay after closure", w.reference, got)
	return got
}

// An empty generatedTitle selects the independent bold HTML control.
func retainWarningDelivery(t *testing.T, generatedTitle string, decorated bool, target int) warningReplay {
	t.Helper()
	story := columnsWarningStory(generatedTitle == "", true)
	var inset float32
	if decorated {
		story = decoratePanel(story)
		inset = 6
	}
	var f warningColumnFixture
	var left compose.Content
	if generatedTitle != "" {
		story.html = strings.Replace(story.html, `data-title="Warning"`, `data-title="`+generatedTitle+`"`, 1)
		f = preparePrefixedWarningColumns(t, story)
		left = f.produceWarning(t)
	} else {
		f = prepareWarningColumns(t, story)
		left = f.section.block
	}
	p := f.program(t, left)
	refs := warningTracks(true)
	rejected, selected := refs[1-target], refs[target]
	if generatedTitle != "" {
		selected.lines[0] = []string{generatedTitle}
	}
	// A plus the first row falls just outside the frame. The second
	// frame fits the recomposed row plus B, including any panel edges.
	short := [2]float32{297, 385}
	sheets := []columnSheet{
		columnReceiver("first", rejected.width+2*inset, short[1-target]+2*inset),
		columnReceiver("last", selected.width+2*inset, short[target]+1+2*inset),
	}
	last, interior := f.warningPaint(t, left, sheets[1], selected, inset)
	want := []columnPage{f.openingPage(t, sheets[0]), last}
	var observer columnPlayback
	result, e := observer.paginate(t, p, loadColumnSheetsAtSize(t, 900, 720, sheets...), nil)
	seq := result.Spans()[0].Selected()
	row := f.selectedWarningRow(t, seq, last, interior.frame)
	e.checkRetry(t, p.pairs[0], rejected.width, selected.width, row)
	calls := len(observer.scopes)
	before := f.counts()
	job := warningReplay{sources: f.sources, seq: seq, row: row, pages: want, interior: interior}
	job.reference = job.deliver(t)
	f.checkCalls(t, "delivery before closure", before)

	observer.release(t, f.columnsDocument, left, e.Execution)
	after := f.counts()
	t.Cleanup(func() {
		f.checkCalls(t, "delivery after closure", after)
		if len(observer.scopes) != calls {
			t.Error("delivery invoked the formatter")
		}
	})
	f.sources.interruptColumns(t, seq, "AHP1P2P3R")
	if generatedTitle == "" {
		f.checkPreparation(t, story.text)
		t.Log("HTML control, one preflight, seven prepared groups, no producer")
	} else {
		f.checkWarningPreparation(t, 7)
	}
	t.Logf("%q, track %g px, panel height %.6f px, text at (%g,%g), %d page attempts, %d formatter calls",
		interior.parts[0].origin.text, selected.track, last.boxes[1].rect.H, interior.parts[0].rect.X, interior.parts[0].rect.Y,
		result.LastSearch().Stats().Attempts, calls)
	return job
}

func TestColumnsWarningDelivery(t *testing.T) {
	for target, width := range []string{"wide", "narrow"} {
		for _, style := range []string{"plain", "decorated"} {
			t.Run(style+"/"+width, func(t *testing.T) {
				control := retainWarningDelivery(t, "", style == "decorated", target)
				generated := retainWarningDelivery(t, "Warning", style == "decorated", target)
				for range 2 {
					compareAuthoredPages(t, "HTML heading vs generated heading",
						admonitionAppearance(control.replay(t)), admonitionAppearance(generated.replay(t)))
				}
			})
		}
	}
}

func TestColumnsWarningDeliveryIsolation(t *testing.T) {
	first := retainWarningDelivery(t, "Warning", false, 1)
	second := retainWarningDelivery(t, "Caution", false, 1)
	if first.row == second.row || first.sources.host == second.sources.host ||
		first.interior.parts[0].origin.group == second.interior.parts[0].origin.group {
		t.Fatal("independent jobs shared a row, host or generated group")
	}
	// Both runs use exactly the same receiver, marker and authored body.
	// Alternate the closed jobs so the last selection cannot mask a leak.
	for range 2 {
		a, b := first.replay(t), second.replay(t)
		if a[1].parts[0].text != "Warning" || b[1].parts[0].text != "Caution" {
			t.Fatal("one job supplied the other job's heading")
		}
	}
}
