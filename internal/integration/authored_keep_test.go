package integration_test

import (
	"fmt"
	"maps"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
)

// Both frames can hold the entire opening on a fresh page. With A already
// placed, ordinary pagination and the flat producer both split P2.
func flatOpeningLayouts() []authoredLayout {
	return []authoredLayout{
		{authoredFrame{412, 200}, [][]authoredBreak{
			{completePart("A", 1, 0, 51), completePart("P1", 2, 0, 48),
				{"P2", 3, 0, 136, " ", "before you install the update."}},
			{completePart("P2", 1, 136, 166), completePart("P3", 1, 0, 38), completePart("B", 1, 0, 35)},
		}},
		{authoredFrame{272, 290}, [][]authoredBreak{
			{completePart("A", 2, 0, 51), completePart("P1", 2, 0, 48),
				{"P2", 5, 0, 143, " ", "you install the update."}},
			{completePart("P2", 1, 143, 166), completePart("P3", 2, 0, 38), completePart("B", 2, 0, 35)},
		}},
	}
}

func TestAuthoredKeepFlatControl(t *testing.T) {
	story := authoredWarningStory()
	openings := flatOpeningLayouts()
	// Retain both heights at each width in the same selection.
	story.layouts = append(story.layouts, openings...)
	refs := authoredReferences(t, story)
	a := warningProduction(t, story)
	interiors, err := a.bind(t, t.Context(), 0, flatWarning)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("expected one flat interior: %v", err)
	}
	a.occurrences[0].checkCounts(t, 1, 1)

	sources := originalAuthoredSources(t, a.run, story)
	for _, trial := range openings {
		t.Run(fmt.Sprintf("fit/%dx%d", trial.size.width, trial.size.height), func(t *testing.T) {
			sources.checkOpening(t, a.run, interiors[0], trial.size, false)
		})
	}
	retained := retainAuthoredPages(t, a.run, story, interiors)
	for _, ref := range refs {
		t.Run(fmt.Sprintf("pages/%dx%d", ref.size.width, ref.size.height), func(t *testing.T) {
			got := retained.replay(t, ref.authoredLayout)
			compareAuthoredPages(t, "flat vs ordinary HTML", ref.ordinary, got)
			compareAuthoredPages(t, "flat vs inspected arguments", ref.inspected, got)
			a.occurrences[0].checkCounts(t, 1, 1)
		})
	}
}

// Take the offered cut after A, even when search selects a later break.
// Each branch resumes the exact alternative returned by this fitter.
func (s authoredSources) checkOpening(t *testing.T, run authoredRun, in content.PreparedInterior, size authoredFrame, kept bool) {
	t.Helper()
	f, err := content.NewFitterWithInteriors(run.prepared, run.session, run.doc.Residual().Root, in)
	if err != nil {
		t.Fatal(err)
	}
	fit := func(from content.FitContinuation) []content.FitAlternative {
		t.Helper()
		if from.Valid() && !f.Owns(from) {
			t.Fatal("foreign continuation")
		}
		req := content.FitRequest{Width: float32(size.width), Height: float32(size.height), Continuation: from}
		choices, err := content.Fit(t.Context(), run.prepared, run.session, f, req, prep.FittingAdapter())
		if err != nil {
			t.Fatal(err)
		}
		return choices
	}
	var aLines, p2Lines int
	var openingHeight float32
	switch size {
	case authoredFrame{412, 200}:
		aLines, p2Lines, openingHeight = 1, 4, 192.78125
	case authoredFrame{272, 290}:
		aLines, p2Lines, openingHeight = 2, 6, 251.375
	default:
		t.Fatalf("no opening expectation for %+v", size)
	}
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	first := fit(content.FitContinuation{})
	if kept {
		for _, choice := range first {
			parts := choice.Fragment().Paragraphs()
			if len(parts) != 1 || s.groups[parts[0].Group.SourceIdentity()].role != "A" {
				t.Fatal("a first-page choice entered the kept opening")
			}
		}
	}
	afterA := s.checkFit(t, size.width, first, ends,
		float32(aLines)*authoredLineHeight, completePart("A", aLines, 0, 51))
	choices := fit(afterA)
	// Each permitted endpoint below must occur. Count the choices as well
	// so an extra break within the kept paragraphs cannot go unnoticed.
	if kept {
		want := 1
		if size.width == 272 {
			want++
		}
		if len(choices) != want {
			t.Fatalf("%dpx: got %d kept prefixes after A, want %d", size.width, len(choices), want)
		}
	}
	p1, p2 := completePart("P1", 2, 0, 48), completePart("P2", p2Lines, 0, 166)
	s.checkFit(t, size.width, choices, maps.Clone(ends), openingHeight, p1, p2)
	if size.width == 272 {
		// The longer alternative leaves the closing edge for the P3 suffix.
		insideP3 := s.checkFit(t, size.width, choices, ends, 280.671875, p1, p2,
			authoredBreak{"P3", 1, 0, 22, " ", "separate device."})
		s.checkFit(t, size.width, fit(insideP3), ends, 104.890625,
			completePart("P3", 1, 22, 38), completePart("B", 2, 0, 35))
	}
}

// Find a prefix independently of offer order. The offsets only identify
// the candidate. Verify its actual source coverage and decoration in paint.
func (s authoredSources) checkFit(t *testing.T, width int, choices []content.FitAlternative,
	ends map[layout.BoxSourceRef]layout.ParagraphPosition, height float32, want ...authoredBreak) content.FitContinuation {
	t.Helper()
	last := want[len(want)-1]
	for _, choice := range choices {
		if !choice.Progress() {
			continue
		}
		ps := choice.Fragment().Paragraphs()
		if len(ps) != len(want) || ps[len(ps)-1].To.Offset != last.to {
			continue
		}
		if h := choice.Fragment().Extent().H; h != height || choice.Complete() != (last.role == "B") {
			t.Fatalf("through %s: height %g, want %g, complete=%t", last.role, h, height, choice.Complete())
		}
		if !choice.Complete() && !choice.Continuation().Valid() {
			t.Fatalf("missing checkpoint after %s byte %d", last.role, last.to)
		}
		if pos := choice.End().Logical(); last.suffix != "" &&
			(!pos.IsText() || pos.Info().Group != ps[len(ps)-1].Group || pos.Info().Offset != last.to) {
			t.Fatalf("wrong checkpoint in %s at byte %d: %+v", last.role, last.to, pos.Info())
		}
		box, err := choice.Box()
		if err != nil {
			t.Fatal(err)
		}
		var parts []authoredPart
		var host content.FitContainer
		var rect layout.Rect
		d := paint.Decorations{Box: func(c content.FitContainer, r layout.Rect) error {
			if c.Box.SourceIdentity() == s.host {
				if host.Box.Valid() {
					t.Fatal("repeated warning decoration")
				}
				host, rect = c, r
			}
			return nil
		}}
		err = paint.WalkBox(t.Context(), box, 0, 0, d, func(p paint.Paragraph, _ func(content.Box) error) error {
			part, _ := s.readParagraph(t, p, ends)
			parts = append(parts, part)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		checkAuthoredLayout(t, width, want, parts, host, rect)
		return choice.Continuation()
	}
	t.Fatalf("no fit through %s byte %d among %d alternatives", last.role, last.to, len(choices))
	return content.FitContinuation{}
}
