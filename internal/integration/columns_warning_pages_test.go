package integration_test

import (
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

func warningColumnCatalog(t *testing.T) *template.Catalog {
	t.Helper()
	short := columnReceiver("short", 836, 268)
	retry := columnReceiver("retry", 556, 357)
	next := retry.frames[0]
	next.Y = 310
	return loadColumnSheetsAtSize(t, 900, 720, short, retry,
		columnSheet{"chain", []layout.Rect{short.frames[0], next}},
		columnReceiver("wide", 836, 297), columnReceiver("narrow", 556, 386))
}

// An issued row can be too tall. Check the actual rejected box as well
// as the selected one, without relying on the order of speculative calls.
func (f warningColumnFixture) checkWarningRetry(t *testing.T, e *columnOffers, pair arrangement, wide, narrow warningRowControl, selected layout.Box) {
	t.Helper()
	e.checkRetry(t, pair, wide.ref.width, narrow.ref.width, selected)
	for _, trial := range e.trials {
		if trial.key == pair.binding.Container.Capability() && trial.width == wide.ref.width {
			f.checkWarningRow(t, trial.row, wide)
		}
	}
	f.checkWarningRow(t, selected, narrow)
}

func (f warningColumnFixture) checkWarningReceivers(t *testing.T, p columnsProgram, wide, narrow warningRowControl, heading bool) {
	t.Helper()
	pair := p.pairs[0]
	e := &columnOffers{Execution: openDocumentColumns(t, pair)}
	r := startColumnRun(t, p.pageConfig(warningColumnCatalog(t), e))
	input := r.InitialState()
	if heading {
		r.noFit(t, input, "short")
	} else {
		c := r.attempt(t, input, "short")
		if !c.Successor().DocumentComplete() {
			t.Fatal("the unheaded row should fit in the short receiver")
		}
		f.checkWarningRow(t, f.storyPage(t, c, "C"), wide)
	}
	retry := r.attempt(t, input, "retry")
	if !retry.Successor().DocumentComplete() {
		t.Fatal("the narrow receiver should finish C")
	}
	row := f.storyPage(t, retry, "C")
	if heading {
		f.checkWarningRetry(t, e, pair, wide, narrow, row)
	} else {
		f.checkWarningRow(t, row, narrow)
	}

	e.trials = nil
	chain := r.attempt(t, input, "chain")
	frames := chain.Page().Frames()
	if heading {
		f.checkWarningRetry(t, e, pair, wide, narrow, f.chainedRow(t, chain))
		if got := frames[1].Extent().H; got != narrow.ref.height {
			t.Fatalf("second receiver used %g px, want %g", got, narrow.ref.height)
		}
	} else {
		if !chain.Successor().DocumentComplete() || len(frames[0].Fragments()) != 1 || frames[0].Extent().H != wide.ref.height ||
			len(frames[1].Fragments()) != 0 || frames[1].Extent() != (layout.InlineExtent{}) {
			t.Fatal("only the first receiver should be needed without H")
		}
		f.checkWarningRow(t, f.selectedColumns(t, frames[0].Fragments()[0]), wide)
	}
}

// A, C and B would need 297.671875 px even without H. With H, A and
// C alone need that much. Both stories therefore exercise a second page.
func checkWarningStory(t *testing.T, heading bool) {
	t.Helper()
	story := columnsWarningStory(heading, true)
	f := prepareWarningColumns(t, story)
	f.searchWarningStory(t, f.section.block, heading)
	f.checkPreparation(t, story.text)
}

// Use the very same page and trial checks for the two HTML controls
// and the produced warning. The second page only accepts the narrow offer.
func (f warningColumnFixture) searchWarningStory(t *testing.T, left compose.Content, heading bool) {
	t.Helper()
	p := f.program(t, left)
	pair := p.pairs[0]
	e := &columnOffers{Execution: openDocumentColumns(t, pair)}
	cfg := p.pageConfig(warningColumnCatalog(t), e)
	cfg.Eligible = columnsPageOrder("wide", "narrow")
	r := startColumnRun(t, cfg)
	report := r.search(t, r.InitialState(), "wide", "narrow")
	pages := report.Selected().Pages()
	refs := warningTracks(heading)
	wide := f.directWarning(t, left, refs[0])
	if heading {
		f.storyPage(t, pages[0], "A")
		f.checkBeforeColumns(t, pages[0].Successor())
		if pages[0].Successor().SpanComplete() || pages[1].Page().Frames()[0].Extent().H != 385.5625 {
			t.Fatal("expected C and B to continue in the same span and occupy 385.5625 px")
		}
		row := f.storyPage(t, pages[1], "CB")
		narrow := f.directWarning(t, left, refs[1])
		f.checkWarningRetry(t, e, pair, wide, narrow, row)
	} else {
		row := f.storyPage(t, pages[0], "AC")
		if !slices.Contains(e.trials, columnTrial{pair.binding.Container.Capability(), wide.ref.width, row}) {
			t.Fatal("wide row was not issued in this search")
		}
		f.checkWarningRow(t, row, wide)
		f.storyPage(t, pages[1], "B")
	}
	t.Logf("page heights %.6f and %.6f px, page attempts=%d, formatter calls=%d",
		pages[0].Page().Frames()[0].Extent().H, pages[1].Page().Frames()[0].Extent().H, report.Stats().Attempts, len(e.trials))
}

func TestColumnsWarningSearch(t *testing.T) {
	t.Run("panel", func(t *testing.T) {
		f := preparePrefixedWarningColumns(t, columnsWarningStory(false, false))
		w := f.produceWarning(t)
		f.checkWarningSplit(t, w) // At 412 × 170 W alone ends inside P2.
		p := f.program(t, w)
		pair := p.pairs[0]
		e := &columnOffers{Execution: openDocumentColumns(t, pair)}
		var controls [2]warningRowControl
		for i, ref := range warningTracks(true) {
			controls[i] = f.directWarning(t, w, ref)
			for _, height := range []float32{170, math.Nextafter32(ref.height, 0), ref.height} {
				q := content.FitRequest{Width: ref.width, Height: height}
				all, err := p.fit(t.Context(), e.Execution, q)
				if err != nil {
					t.Fatal(err)
				}
				if height < ref.height {
					if len(all) != 0 {
						t.Fatalf("partial row at %g × %g px", ref.width, height)
					}
					continue
				}
				if len(all) != 1 || !all[0].Complete() || all[0].Fragment().Extent().H != ref.height {
					t.Fatalf("expected one complete fit at %g × %g px", ref.width, height)
				}
				f.checkWarningRow(t, f.selectedColumns(t, all[0].Fragment()), controls[i])
			}
		}
		f.checkWarningReceivers(t, p, controls[0], controls[1], true)
		cfg := p.pageConfig(warningColumnCatalog(t), e)
		cfg.Eligible = func(s pagelayout.State, tpl *template.Template) (bool, error) {
			return s.Info().NextPage == 1 && (tpl.ID() == "short" || tpl.ID() == "retry"), nil
		}
		for _, id := range []string{"retry", "chain"} {
			if id == "chain" {
				cfg.Eligible = columnsPageOrder(id)
			}
			e.trials = nil
			r := startColumnRun(t, cfg)
			report := r.search(t, r.InitialState(), id)
			c := report.Selected().Pages()[0]
			var row compose.Box
			if id == "chain" {
				row = f.chainedRow(t, c)
			} else {
				if stats := report.Stats(); stats.NoFit != 1 || stats.Attempts != 2 {
					t.Fatal("expected one rejection and one fit", stats)
				}
				row = f.storyPage(t, c, "C")
			}
			f.checkWarningRetry(t, e, pair, controls[0], controls[1], row)
			t.Logf("%s selected the narrow row, page attempts=%d, formatter calls=%d", id, report.Stats().Attempts, len(e.trials))
		}
		f.checkWarningPreparation(t, 5)
	})
	t.Run("surrounding", func(t *testing.T) {
		f := preparePrefixedWarningColumns(t, columnsWarningStory(false, true))
		f.searchWarningStory(t, f.produceWarning(t), true)
		f.checkWarningPreparation(t, 7)
	})
}

func (f warningColumnFixture) checkWarningPreparation(t *testing.T, groups int) {
	t.Helper()
	if calls := f.counts(); calls.preflights != 1 || calls.preparations != groups {
		t.Fatal("pagination repeated preparation", calls)
	}
	t.Logf("one preflight, %d prepared groups, one child producer call", groups)
}
