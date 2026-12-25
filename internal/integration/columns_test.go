package integration_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
)

type columnsDocument struct {
	run     authoredRun
	seen    authoredObservation
	service *compose.LayoutService
	fitter  *boxFitter
}

func prepareColumnsDocument(t *testing.T, markup string) columnsDocument {
	t.Helper()
	doc, seen, err := observeAuthored("columns.html", markup)
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthoredContent(t, doc)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	d := columnsDocument{run: run, seen: seen, fitter: fitter}
	before := d.counts()
	service, err := compose.NewLayoutService(run.prepared, run.session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	d.service = service
	d.checkCalls(t, "layout service creation", before)
	return d
}

// Extract the two divs once. All widths, including the ordinary host
// controls, use these same handles and the same document preparation.
type columnsFixture struct {
	columnsDocument
	host    authoredHost
	args    []compose.Content
	groups  []content.GroupInfo // this host's two original paragraphs, in order
	sources authoredSources
}

func (d columnsDocument) checkPreparation(t *testing.T, texts []string) []content.GroupInfo {
	t.Helper()
	checkAuthoredParagraphs(t, d.run, texts)
	groups := d.run.prepared.Groups()
	m := d.run.preparer
	if m.preflights != 1 || len(m.groups) != len(groups) {
		t.Fatalf("got %d preflights and %d preparations, want one preflight and %d groups", m.preflights, len(m.groups), len(groups))
	}
	for i, g := range groups {
		if m.groups[i] != g.Group {
			t.Fatalf("preparation %d did not use the original group at %s", i, g.Source.Path)
		}
	}
	return groups
}

func prepareColumns(t *testing.T) columnsFixture {
	t.Helper()
	story := authoredColumnsStory()
	doc := prepareColumnsDocument(t, story.html)
	run := doc.run
	before := run.calls.counts()
	groups := doc.checkPreparation(t, story.text)
	host := singleAuthoredHost(t, run, doc.seen)
	marker, _ := authoredAttribute(host.src, "data-tyse")
	gap, _ := authoredAttribute(host.src, "data-gap")
	sources := originalAuthoredSources(t, run, story)
	info, ok := host.block.Info()
	if marker != "columns" || gap != "12" || len(host.src.Children) != 5 || !ok ||
		info.Preparation != run.prepared.ID() || info.Root.SourceIdentity() != sources.host {
		t.Fatal("expected the original indented columns host in this preparation")
	}
	args, err := host.arguments()
	if err != nil {
		t.Fatal(err)
	}
	checkAuthoredArgumentParagraphs(t, run, args, story.element, story.text)
	f := columnsFixture{doc, host, args, groups, sources}
	f.checkCalls(t, "inspection", columnCalls{preflights: 1, preparations: 2, typography: before})
	return f
}

// Snapshot each phase independently. The fitter's total includes measurements.
type columnCalls struct {
	preflights, preparations, measures, fits int
	typography                               [5]int
}

func (f columnsDocument) counts() columnCalls {
	m := f.run.preparer
	return columnCalls{m.preflights, len(m.groups), f.fitter.measures, f.fitter.calls - f.fitter.measures, f.run.calls.counts()}
}

func (f columnsDocument) checkCalls(t *testing.T, phase string, want columnCalls) {
	t.Helper()
	if got := f.counts(); got != want {
		t.Fatalf("%s: calls %+v, want %+v", phase, got, want)
	}
}

// Keep stable source identities and local geometry. Trial-specific box
// identities and the service that made the selection do not belong here.
type columnLayout struct {
	root          layout.BoxSourceRef
	width, height float32
	parts         []columnParagraph
}

type columnParagraph struct {
	group    layout.BoxSourceRef
	from, to uint64
	x, y     float32
	lines    []string
	coverage []authoredCoverage
}

func (s authoredSources) readColumnLayout(t *testing.T, box layout.Box, offer float32) columnLayout {
	t.Helper()
	info, ok := box.Info()
	fragment, err := content.BoxFragment(box)
	if !ok || err != nil || fragment == nil {
		t.Fatalf("expected a finished HTML block: %v", err)
	}
	out := columnLayout{root: fragment.Root().SourceIdentity(), width: info.Width, height: info.Height}
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	// The zero-edge CSS rectangles fill the offer even when a long word
	// makes the finished native allocation wider.
	d := paint.Decorations{Box: func(c content.FitContainer, r layout.Rect) error {
		if !c.First || !c.Last || c.Edges != (layout.BoxEdges{}) || r.X != 0 || r.W != offer {
			t.Fatalf("unexpected block geometry %+v", r)
		}
		return nil
	}}
	err = paint.WalkBox(t.Context(), box, 0, 0, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		part, group := s.readParagraph(t, p, ends)
		if !part.complete || part.from != 0 || part.lines != len(group.Paragraph.Lines()) {
			t.Fatalf("%s: expected one complete frozen paragraph, got %+v", part.path, part.authoredBreak)
		}
		out.parts = append(out.parts, columnParagraph{
			group: p.Info.Group.SourceIdentity(), from: part.from, to: part.to,
			x: part.x, y: part.y, lines: part.lineText(), coverage: part.coverage,
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f columnsFixture) layout(t *testing.T, input compose.Content, width float32, paragraphs int) columnLayout {
	t.Helper()
	want := f.counts()
	sel, err := f.service.Layout(t.Context(), input, compose.LayoutRequest{Width: width})
	if err != nil || !sel.Progress() || !sel.Rest().Empty() {
		t.Fatalf("incomplete layout at %g px: %v", width, err)
	}
	want.fits += paragraphs
	f.checkCalls(t, "complete layout", want)
	got := f.sources.readColumnLayout(t, sel.Box(), width)
	f.checkCalls(t, "frozen box inspection", want)
	info, ok := input.Info()
	if !ok || got.root != info.Root.SourceIdentity() {
		t.Fatalf("expected the original block at %g px, got box %d", width, got.root.ID())
	}
	if len(got.parts) != paragraphs {
		t.Fatalf("at %g px: got %d paragraphs, want %d", width, len(got.parts), paragraphs)
	}
	return got
}

type columnControl struct {
	bounds layout.IntrinsicWidths
	block  columnLayout
}

func (f columnsFixture) direct(t *testing.T, width float32) [2]columnControl {
	t.Helper()
	var out [2]columnControl
	for i, arg := range f.args {
		want := f.counts()
		bounds, err := f.service.Intrinsic(t.Context(), arg, compose.IntrinsicRequest{Width: width})
		if err != nil {
			t.Fatalf("child %d at %g px: %v", i, width, err)
		}
		want.measures++
		f.checkCalls(t, "direct intrinsic measurement", want)
		block := f.layout(t, arg, width, 1)
		// The native allocation also includes the widest unbroken word.
		if wantWidth := max(width, bounds.MinContent); block.width != wantWidth {
			t.Fatalf("child %d at %g px: allocated %g, want %g", i, width, block.width, wantWidth)
		}
		p := block.parts[0]
		if p.group != f.groups[i].Group.SourceIdentity() || p.x != 0 || p.y != 0 {
			t.Fatalf("child %d at %g px: expected its original paragraph at (0,0)", i, width)
		}
		out[i] = columnControl{bounds, block}
	}
	return out
}

func TestColumnsControls(t *testing.T) {
	f := prepareColumns(t)
	wantBounds := [2]layout.IntrinsicWidths{
		{MinContent: 83.63281, MaxContent: 225.23438},
		{MinContent: 77.29492, MaxContent: 361.77734},
	}
	leftTwo := []string{"Save the original", "catalogue."}
	leftThree := []string{"Save the", "original", "catalogue."}
	rightTwo := []string{"Verify the copy before", "installing the update."}
	rightFour := []string{"Verify the copy", "before", "installing the", "update."}
	controls := make(map[float32][2]columnControl)
	for _, tc := range []struct {
		width       float32
		left, right []string
	}{
		{200, leftTwo, rightTwo},
		{130, leftThree, rightFour},
		{272, []string{authoredLeft}, []string{"Verify the copy before installing", "the update."}},
		{196, leftTwo, rightTwo},
		{126, leftThree, rightFour},
		{154, leftTwo, []string{"Verify the copy", "before installing", "the update."}},
		{319, []string{authoredLeft}, []string{"Verify the copy before installing the", "update."}},
		{412, []string{authoredLeft}, []string{authoredRight}},
	} {
		pair := f.direct(t, tc.width)
		for i, lines := range [][]string{tc.left, tc.right} {
			got := pair[i]
			if got.bounds != wantBounds[i] {
				t.Fatalf("child %d at %g px: bounds %+v, want %+v", i, tc.width, got.bounds, wantBounds[i])
			}
			height := float32(len(lines)) * authoredLineHeight
			if p := got.block.parts[0]; !slices.Equal(p.lines, lines) || got.block.height != height {
				t.Fatalf("child %d at %g px: %q, height %g, want %q, height %g", i, tc.width, p.lines, got.block.height, lines, height)
			}
		}
		controls[tc.width] = pair
	}

	// The HTML host still stacks both full-width blocks without a gap.
	// Translate only the copy of R, leaving the direct controls local.
	for _, width := range []float32{412, 272} {
		pair := controls[width]
		left, right := pair[0].block, pair[1].block
		want := []columnParagraph{left.parts[0], right.parts[0]}
		want[1].y = left.height
		host := f.layout(t, f.host.block, width, 2)
		if host.width != width || host.height != left.height+right.height || !reflect.DeepEqual(host.parts, want) {
			t.Fatalf("host at %g px: height %g, L %q at y=%g, R %q at y=%g, want the two complete blocks in order", width,
				host.height, host.parts[0].lines, host.parts[0].y, host.parts[1].lines, host.parts[1].y)
		}
	}
	if again := f.direct(t, 200); !reflect.DeepEqual(again, controls[200]) {
		t.Fatal("the 200 px controls changed after laying out other widths and the host")
	}
}
