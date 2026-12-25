package integration_test

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
)

// Use ordinary HTML for all six groups. Only this reference adds a fourth
// authored child to the warning. The extension supplies H separately.
func authoredAdmonition(t *testing.T) (authoredRun, authoredSources, content.PreparedInterior) {
	t.Helper()
	story := authoredStory{
		name:  "admonition-reference.html",
		html:  strings.Replace(authoredWarningHTML, "<p>Save", `<p style="font-weight:700">Warning</p><p>Save`, 1),
		roles: []string{"A", "H", "P1", "P2", "P3", "B"},
		text:  []string{backupBefore, "Warning", authoredSave, authoredVerify, authoredStore, backupAfter},
	}
	run := ordinaryAuthoredRun(t, story)
	sources := originalAuthoredSources(t, run, story)
	p := run.prepared
	children, err := p.Children(run.doc.Residual().Root, content.FitContinuation{})
	if err != nil || len(children) != 3 || children[1].Box.SourceIdentity() != sources.host {
		t.Fatalf("expected A, the marked warning and B: %v", err)
	}
	input := func(b content.Box) content.PreparedInput {
		t.Helper()
		in, err := content.NewPreparedInput(p, b, content.FitContinuation{})
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	host := input(children[1].Box)
	groups := run.doc.Groups(run.doc.Residual().Tree)
	heading := sources.groups[groups[1].Group.SourceIdentity()].input
	if heading.TextStyle.Weight != 700 {
		t.Fatal("expected a bold authored heading")
	}
	checkAuthoredFilename(t, run, sources.groups[groups[2].Group.SourceIdentity()].input)
	var body []content.PreparedInput
	for _, g := range groups[1:5] {
		body = append(body, input(g.Owner))
	}
	keep := []layout.ParagraphKeep{{Start: 0, End: 2}}
	in, err := content.BindSequenceWithKeeps(host, keep, body...)
	if err != nil {
		t.Fatal(err)
	}
	return run, sources, in
}

// The same remainder needs three lines at 238 px and two at 378 px
// inside the host. P3 and B each need one extra line at the narrow width.
func admonitionSuffix(width int) []authoredBreak {
	p2, p3, after := 3, 2, 2
	if width == 412 {
		p2, p3, after = 2, 1, 1
	}
	return []authoredBreak{
		completePart("P2", p2, 88, 166),
		completePart("P3", p3, 0, 38),
		completePart("B", after, 0, 35),
	}
}

// The last space in P2[0,88) is consumed without a glyph.
func admonitionPages(lastWidth int) []authoredPageSpec {
	return []authoredPageSpec{
		{"page1", authoredFrame{412, 90}, []authoredBreak{completePart("A", 1, 0, 51)}},
		{"page2", authoredFrame{412, 170}, []authoredBreak{
			completePart("H", 1, 0, 7),
			completePart("P1", 2, 0, 48),
			{"P2", 2, 0, 88, " ", "and last entries against the original catalogue before you install the update."},
		}},
		{"page3", authoredFrame{lastWidth, 260}, admonitionSuffix(lastWidth)},
	}
}

func selectAdmonition(t *testing.T, cfg pagelayout.PaginationConfig, want []authoredPageSpec) (*pagelayout.Pagination, *pagelayout.Sequence) {
	t.Helper()
	frames := make([]warningFrame, len(want))
	for i, page := range want {
		frames[i] = warningFrame{width: page.size.width, height: page.size.height}
	}
	r, seq := selectWarningPages(t, cfg, frames)
	loss := pagelayout.FiniteLoss(3_456_391)
	if len(want) == 1 {
		loss = pagelayout.FiniteLoss(1_000_000)
	}
	if seq.Loss() != loss {
		t.Fatalf("unexpected default loss %+v", seq.Loss().Info())
	}
	return r, seq
}

// Check the actual visible text per line. A fragment's coverage still
// uses offsets in the original paragraph, even on the narrower page.
func checkAdmonitionCut(t *testing.T, prefix, suffix authoredPart, width int) {
	t.Helper()
	if prefix.role != "P2" || suffix.role != "P2" || prefix.end.Offset != 88 || prefix.end != suffix.start ||
		prefix.tail != " " || prefix.text+suffix.text != authoredVerify {
		t.Fatalf("discontinuous P2 at %d px: %+v to %+v", width, prefix.end, suffix.start)
	}
	checkLines := func(part authoredPart, measure float64, want ...string) {
		t.Helper()
		got := make([]string, part.lines)
		for i, line := range part.linesDrawn {
			if line.TargetWidth != measure {
				t.Fatalf("P2 at byte %d, line %d: target %g bp, want %g bp", part.from, i, line.TargetWidth, measure)
			}
		}
		for _, span := range part.coverage {
			c := span.processed
			got[c.Line] += part.text[c.Source.Start-part.from : c.Source.End-part.from]
		}
		if !slices.Equal(got, want) {
			t.Fatalf("P2 at byte %d: lines %q, want %q", part.from, got, want)
		}
	}
	checkLines(prefix, 283.5, "Verify that the backup can be opened and", "contains all expected entries. Check the first")
	if width == 272 {
		checkLines(suffix, 178.5, "and last entries against the", "original catalogue before you", "install the update.")
	} else {
		checkLines(suffix, 283.5, "and last entries against the original catalogue", "before you install the update.")
	}
}

func (s authoredSources) checkAdmonitionSuccessor(t *testing.T, state pagelayout.State) {
	t.Helper()
	before := state.Info()
	if before.NextPage != 3 || len(before.Heads) != 1 || before.Heads[0].Channel != "main" || !before.Heads[0].HasContinuation || !before.Heads[0].Position.IsText() {
		t.Fatal("expected one continued main paragraph")
	}
	pos := before.Heads[0].Position.Info()
	group := s.groups[pos.Group.SourceIdentity()]
	if group.role != "P2" || group.input.Group != pos.Group || pos.Offset != 88 {
		t.Fatalf("expected the original P2 at byte 88, got %+v", pos)
	}
}

// PageAttempt takes an explicit template. Both existing receivers can
// finish the document, including the closing edge and B. Start every
// trial at the selected successor, never at a reconstructed byte offset.
func (s authoredSources) branchAdmonition(t *testing.T, r *pagelayout.Pagination, seq *pagelayout.Sequence, want []authoredPageSpec) map[int]authoredPage {
	t.Helper()
	second := seq.Pages()[1]
	state := second.Successor()
	s.checkAdmonitionSuccessor(t, state)
	before := state.Info()
	middle := want[1]
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	page := s.readPage(t, second.Page(), middle.size, middle.parts, ends)
	wide, narrow := middle, want[2]
	wide.parts = admonitionSuffix(wide.size.width)
	branches := make(map[int]authoredPage)
	for _, trial := range []authoredPageSpec{wide, narrow, narrow, wide} {
		id, width := trial.template, trial.size.width
		out, err := r.PageAttempt(t.Context(), state, id)
		c := out.Candidate()
		if err != nil || out.Outcome() != pagelayout.Constructed || c == nil || c.Origin() != state ||
			!c.Successor().DocumentComplete() || c.Page().Number() != 3 || c.Page().Template() != id {
			t.Fatalf("incomplete trial on %s: %v, %v", id, out.Outcome(), err)
		}
		got := s.readPage(t, c.Page(), trial.size, trial.parts, maps.Clone(ends))
		checkAdmonitionCut(t, page.parts[2], got.parts[0], width)
		if first, ok := branches[width]; ok {
			if first.parts[0].end != got.parts[0].end {
				t.Fatalf("repeated %s trial changed the end of P2", id)
			}
			compareAuthoredPages(t, "repeat "+id, []authoredPage{first}, []authoredPage{got})
		}
		branches[width] = got
	}
	if !reflect.DeepEqual(state.Info(), before) {
		t.Fatal("width trials advanced the selected state")
	}
	return branches
}

func TestAdmonitionReference(t *testing.T) {
	// Compare both branches of the narrow-ending run with full searches.
	// The wide-ending search uses a fresh load with independent source IDs.
	var branches map[int]authoredPage
	selected := make(map[int][]authoredPage)
	for _, width := range []int{272, 412} {
		run, sources, in := authoredAdmonition(t)
		want := admonitionPages(width)
		r, seq := selectAdmonition(t, run.paginationConfig(nil, []content.PreparedInterior{in}), want)
		if width == 272 {
			branches = sources.branchAdmonition(t, r, seq, want)
		}
		run.seal(t)
		pages := sources.deliverPages(t, seq, want)
		checkAdmonitionCut(t, pages[1].parts[2], pages[2].parts[0], width)
		selected[width] = pages
		t.Logf("final width %d px: P2 resumes at byte %d for %d lines, loss %d",
			width, pages[2].parts[0].from, pages[2].parts[0].lines, seq.Loss().Info().Units)
	}
	compareAuthoredPages(t, "opening across loads", selected[272][:2], selected[412][:2])
	compareAuthoredPages(t, "narrow trial vs search", []authoredPage{branches[272]}, selected[272][2:])
	compareAuthoredPages(t, "wide trial vs search", []authoredPage{branches[412]}, selected[412][2:])
}
