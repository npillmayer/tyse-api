package integration_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func keptWarning(r compose.ProduceRequest) (compose.Content, error) {
	s, ok := r.Services.(interface {
		authoredSequenceBuilder
		Keep(...compose.Content) (compose.Content, error)
	})
	if !ok || len(r.Inputs) != 3 {
		return compose.Content{}, errors.New("expected three warning paragraphs and keep support")
	}
	opening, err := s.Keep(r.Inputs[0], r.Inputs[1])
	if err != nil {
		return compose.Content{}, err
	}
	return s.Sequence(opening, r.Inputs[2])
}

// A and the complete opening occupy separate pages at both widths. The
// narrow frame can also take one line of P3 when only page count matters.
func keptOpeningLayout(t *testing.T, size authoredFrame, pageOnly bool) authoredLayout {
	t.Helper()
	switch size {
	case authoredFrame{412, 200}:
		return authoredLayout{size, [][]authoredBreak{
			{completePart("A", 1, 0, 51)},
			{completePart("P1", 2, 0, 48), completePart("P2", 4, 0, 166)},
			{completePart("P3", 1, 0, 38), completePart("B", 1, 0, 35)},
		}}
	case authoredFrame{272, 290}:
		pages := [][]authoredBreak{
			{completePart("A", 2, 0, 51)},
			{completePart("P1", 2, 0, 48), completePart("P2", 6, 0, 166)},
			{completePart("P3", 2, 0, 38), completePart("B", 2, 0, 35)},
		}
		if pageOnly {
			pages[1] = append(pages[1], authoredBreak{"P3", 1, 0, 22, " ", "separate device."})
			pages[2][0] = completePart("P3", 1, 22, 38)
		}
		return authoredLayout{size, pages}
	default:
		t.Fatalf("no kept layout for %+v", size)
		return authoredLayout{}
	}
}

func bindOpening(t *testing.T, story authoredStory, callback compose.ProducerFunc) (authoredProduction, []content.PreparedInterior) {
	t.Helper()
	a := warningProduction(t, story)
	interiors, err := a.bind(t, t.Context(), 0, func(r compose.ProduceRequest) (compose.Content, error) {
		checkAuthoredArgumentParagraphs(t, a.run, r.Inputs, story.element, story.text[1:4])
		return callback(r)
	})
	if err != nil || len(interiors) != 1 {
		t.Fatalf("expected one warning binding: %v", err)
	}
	a.occurrences[0].checkCounts(t, 1, 1)
	return a, interiors
}

// Each search has a fresh paginator. Retain both selections until all
// sessions have closed, then deliver each twice.
type repeatedAuthoredSearch [2]authoredSelection

func (r repeatedAuthoredSearch) replay(t *testing.T, want authoredLayout) []authoredPage {
	t.Helper()
	first := r[0].replay(t, want)
	compareAuthoredPages(t, "repeated search", first, r[1].replay(t, want))
	if r[0].sequences[want.size].Loss() != r[1].sequences[want.size].Loss() {
		t.Fatal("repeated search changed the selected loss")
	}
	return first
}

func TestAuthoredKeepPages(t *testing.T) {
	story := authoredWarningStory()
	html := ordinaryAuthoredRun(t, story)
	flat, plain := bindOpening(t, story, flatWarning)
	kept, opening := bindOpening(t, story, keptWarning)
	sources := originalAuthoredSources(t, kept.run, story)
	// The original 150px frames admit the flat warning only. Retain the
	// successful controls alongside the taller pages for delivery below.
	short := story.layouts
	shortFlat := collectAuthoredPages(t, flat.run, story, plain, nil)
	for _, trial := range short {
		cfg := authoredPageConfig(t, kept.run, trial.size, opening)
		sources.checkOversizedOpening(t, cfg, trial.size, trial.pages[0][0])
	}
	story.layouts = flatOpeningLayouts()
	for _, trial := range story.layouts {
		sources.checkOpening(t, kept.run, opening[0], trial.size, true)
	}
	sources.checkLongOpeningTrial(t, kept.run, opening)

	trials := []struct {
		name             string
		policy           *pagelayout.LossPolicy
		html, flat, kept repeatedAuthoredSearch
	}{
		{name: "default"},
		{name: "page only", policy: &pagelayout.LossPolicy{Page: 1}},
	}
	for i := range trials {
		tc := &trials[i]
		for j := range tc.kept {
			tc.html[j] = collectAuthoredPages(t, html, story, nil, tc.policy)
			tc.flat[j] = collectAuthoredPages(t, flat.run, story, plain, tc.policy)
			tc.kept[j] = collectAuthoredPages(t, kept.run, story, opening, tc.policy)
		}
	}
	html.seal(t)
	flat.run.seal(t)
	kept.run.seal(t)
	checkProducers := func(t *testing.T) {
		t.Helper()
		flat.occurrences[0].checkCounts(t, 1, 1)
		kept.occurrences[0].checkCounts(t, 1, 1)
	}
	checkProducers(t)
	for _, trial := range short {
		shortFlat.replay(t, trial)
	}
	checkProducers(t)
	for _, tc := range trials {
		for _, trial := range story.layouts {
			size := trial.size
			t.Run(fmt.Sprintf("%s/%dx%d", tc.name, size.width, size.height), func(t *testing.T) {
				ordinary := tc.html.replay(t, trial)
				control := tc.flat.replay(t, trial)
				compareAuthoredPages(t, "flat vs ordinary HTML", ordinary, control)
				want := keptOpeningLayout(t, size, tc.policy != nil)
				got := tc.kept.replay(t, want)
				compareWarningContent(t, control, got)
				checkOpeningScores(t, tc.kept[0].sequences[size], size, tc.policy != nil)
				checkProducers(t)
			})
		}
	}
}

// Check the source position after page two and pass the exact successor
// back to the same paginator for the rest of P3.
func (s authoredSources) checkLongOpeningTrial(t *testing.T, run authoredRun, interiors []content.PreparedInterior) {
	t.Helper()
	size := authoredFrame{272, 290}
	cfg := authoredPageConfig(t, run, size, interiors)
	cfg.Policy = &pagelayout.LossPolicy{Page: 1}
	r, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	state := r.InitialState()
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	for i, want := range keptOpeningLayout(t, size, true).pages {
		trial, err := r.PageAttempt(t.Context(), state, "sheet")
		c := trial.Candidate()
		if err != nil || trial.Outcome() != pagelayout.Constructed || c == nil || c.Origin() != state ||
			c.Page().Number() != uint64(i+1) || c.Score().Total != pagelayout.FiniteLoss(1) {
			t.Fatalf("page %d: unexpected page-only trial %v: %v", i+1, trial.Outcome(), err)
		}
		s.readPage(t, c.Page(), size, want, ends)
		state = c.Successor()
		if i == 1 {
			heads := state.Info().Heads
			if len(heads) != 1 || !heads[0].HasContinuation || !heads[0].Position.IsText() ||
				heads[0].Position.Info().Group != run.prepared.Groups()[3].Group || heads[0].Position.Info().Offset != 22 {
				t.Fatal("expected the original P3 at byte 22", heads)
			}
		}
	}
	if !state.DocumentComplete() {
		t.Fatal("the P3 suffix and B must finish the document")
	}
}

func (s authoredSources) checkOversizedOpening(t *testing.T, cfg pagelayout.PaginationConfig, size authoredFrame, before authoredBreak) {
	t.Helper()
	r, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	initial := r.InitialState()
	first, err := r.PageAttempt(t.Context(), initial, "sheet")
	if err != nil || first.Outcome() != pagelayout.Constructed || first.Candidate() == nil {
		t.Fatalf("%+v: expected A alone: %v", size, err)
	}
	s.readPage(t, first.Candidate().Page(), size, []authoredBreak{before}, make(map[layout.BoxSourceRef]layout.ParagraphPosition))
	next, err := r.PageAttempt(t.Context(), first.Candidate().Successor(), "sheet")
	if err != nil || next.Outcome() != pagelayout.NoFit || next.Candidate() != nil {
		t.Fatalf("%+v: expected no fit after A: %v", size, err)
	}
	result, err := r.Paginate(t.Context(), initial)
	report := result.LastSearch()
	if err != nil || result.Complete() || len(result.Spans()) != 0 || result.State() != initial ||
		report.Outcome() != pagelayout.SearchInfeasible || report.Selected() != nil || report.HeuristicTruncated() {
		t.Fatalf("%+v: expected exhaustive failure without consuming A: %v, %v", size, report, err)
	}
}

// Use the measured facts from the page-only search to explain why the
// default policy prefers the shorter of the two legal narrow prefixes.
func checkOpeningScores(t *testing.T, seq *pagelayout.Sequence, size authoredFrame, pageOnly bool) {
	t.Helper()
	want := [3]uint64{1_728_489, 1_001_303, 1_000_000}
	if size.width == 272 {
		want = [3]uint64{1_636_728, 1_017_739, 1_000_000}
		if pageOnly {
			want = [3]uint64{1_636_728, 11_001_035, 11_000_000}
		}
	}
	pages := seq.Pages()
	if len(pages) != len(want) {
		t.Fatalf("got %d pages, want %d", len(pages), len(want))
	}
	var sum uint64
	for i, page := range pages {
		score := page.Score()
		if pageOnly {
			if score.Total != pagelayout.FiniteLoss(1) {
				t.Fatalf("page %d: unexpected page-only cost %+v", i+1, score.Total.Info())
			}
			var err error
			score, err = pagelayout.AssessPage(pagelayout.DefaultLossPolicy(), score.Facts)
			if err != nil {
				t.Fatal(err)
			}
		}
		var split uint64
		if size.width == 272 && pageOnly && i > 0 {
			split = 10_000_000 // one line of P3 on each of pages two and three
		}
		if score.Total != pagelayout.FiniteLoss(want[i]) || score.Split != pagelayout.FiniteLoss(split) {
			t.Fatalf("page %d: default cost %+v (split %+v), want %d (split %d)", i+1, score.Total.Info(), score.Split.Info(), want[i], split)
		}
		sum += want[i]
	}
	selected := sum
	if pageOnly {
		selected = uint64(len(pages))
	}
	if seq.Loss() != pagelayout.FiniteLoss(selected) {
		t.Fatalf("selected cost %+v, want %d", seq.Loss().Info(), selected)
	}
	t.Logf("selected loss %d, default costs %v (total %d)", seq.Loss().Info().Units, want, sum)
}

// Compare the same width across different page breaks. Keep all consumed
// bytes (including unpainted spaces), and number the painted clusters'
// lines continuously within each original paragraph.
type warningParagraph struct {
	role, path, text string
	styles           []content.TextStyleSpan
	lines            int
	coverage         []authoredCoverage
	glyphs           []authoredGlyph
}

func warningParagraphs(t *testing.T, pages []authoredPage) []warningParagraph {
	t.Helper()
	var paragraphs []warningParagraph
	for _, page := range pages {
		for _, part := range page.parts {
			if part.from == 0 {
				paragraphs = append(paragraphs, warningParagraph{role: part.role, path: part.path, styles: part.styles})
			}
			if len(paragraphs) == 0 {
				t.Fatal("document starts inside a paragraph")
			}
			p := &paragraphs[len(paragraphs)-1]
			if p.role != part.role || p.path != part.path || uint64(len(p.text)) != part.from {
				t.Fatalf("%s: out-of-order fragment at %s byte %d", part.role, part.path, part.from)
			}
			p.text += part.text
			for _, c := range part.coverage {
				c.processed.Line += p.lines
				p.coverage = append(p.coverage, c)
			}
			p.lines += part.lines
			// Glyphs are in page-local big points. Remove the CSS-pixel
			// paragraph translation and compare origins within each line.
			for _, line := range part.linesDrawn {
				for _, g := range part.glyphs[line.Glyphs.Start:line.Glyphs.End] {
					g.x -= .75*float64(part.x) + line.X
					g.y -= .75*float64(part.y) + line.Top
					p.glyphs = append(p.glyphs, g)
				}
			}
		}
	}
	return paragraphs
}

func compareWarningContent(t *testing.T, flat, kept []authoredPage) {
	t.Helper()
	a, b := warningParagraphs(t, flat), warningParagraphs(t, kept)
	if len(a) != 5 || len(b) != len(a) {
		t.Fatalf("expected five authored paragraphs, got %d flat and %d kept", len(a), len(b))
	}
	for i, p := range a {
		q := b[i]
		if p.role != q.role || p.path != q.path || p.text != q.text || p.lines != q.lines {
			t.Fatalf("%s: keep changed paragraph order, path, text or line count", p.role)
		}
		compareAuthoredItems(t, p.role, "style", p.styles, q.styles)
		compareAuthoredItems(t, p.role, "coverage", p.coverage, q.coverage)
		compareAuthoredItems(t, p.role, "glyph", p.glyphs, q.glyphs)
	}
}
