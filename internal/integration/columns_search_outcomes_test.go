package integration_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/tyse-api/compose"
)

func checkColumnInfeasible(t *testing.T, r columnRun, input pagelayout.State, attempts uint64) {
	t.Helper()
	result, err := r.Paginate(t.Context(), input)
	last := result.LastSearch()
	if err != nil || result.Complete() || len(result.Spans()) != 0 || result.State() != input ||
		last.Outcome() != pagelayout.SearchInfeasible || last.Selected() != nil || last.Incumbent() != nil ||
		last.Stats().Attempts != attempts || last.Stats().NoFit != attempts {
		t.Fatalf("expected %d exhausted offers from unchanged input, got %+v: %v", attempts, last.Stats(), err)
	}
}

func TestColumnsDocumentSearchCompetition(t *testing.T) {
	f := prepareColumnsStory(t, surroundingColumnsStory())
	p := f.documentColumns(t, equalColumns, f.host)
	pair := p.pairs[0]
	e := &columnOffers{Execution: openDocumentColumns(t, pair)}
	catalog := loadColumnSheets(t, columnReceiver("wide", 412, 87), columnReceiver("narrow", 272, 148))
	cfg := p.pageConfig(catalog, e)
	cfg.Policy = &pagelayout.LossPolicy{Page: 100, Underfill: 100}
	r := startColumnRun(t, cfg)
	input := r.InitialState()

	// Compare actual page losses. Neither opening finishes the document.
	// The narrower opening fits A+C, leaving only B. Both final frames
	// are exempt from underfill, so catalog order breaks their tie.
	wide := r.attempt(t, input, "wide")
	narrow := r.attempt(t, input, "narrow")
	f.storyPage(t, wide, "A")
	trial := f.storyPage(t, narrow, "AC")
	wideEnd := r.attempt(t, wide.Successor(), "narrow")
	f.storyPage(t, wideEnd, "CB")
	end := r.attempt(t, narrow.Successor(), "wide")
	tied := r.attempt(t, narrow.Successor(), "narrow")
	f.storyPage(t, end, "B")
	f.storyPage(t, tied, "B")
	if !wideEnd.Successor().DocumentComplete() || !end.Successor().DocumentComplete() || !tied.Successor().DocumentComplete() ||
		end.Score().Total != tied.Score().Total || end.Score().Total != pagelayout.FiniteLoss(cfg.Policy.Page) {
		t.Fatal("expected equal final page costs")
	}
	cost, err := narrow.Score().Total.Add(end.Score().Total)
	if err != nil {
		t.Fatal(err)
	}
	// Any continuation of the wide opening needs at least one more page.
	bound, err := cfg.Policy.MinimumFinalLoss(wide.Score().Total)
	if err != nil || cost.Compare(bound) >= 0 {
		t.Fatalf("expected narrow opening to win: %v vs %v, %v", cost, bound, err)
	}

	e.trials = nil
	report := r.search(t, input, "narrow", "wide")
	seq := report.Selected()
	pages := seq.Pages()
	selected := f.storyPage(t, pages[0], "AC")
	f.storyPage(t, pages[1], "B")
	if seq.Loss() != cost || !reflect.DeepEqual(pages[0].Score(), narrow.Score()) || !reflect.DeepEqual(pages[1].Score(), end.Score()) {
		t.Fatal("search disagrees with the individual trials", seq.Loss(), cost)
	}
	e.checkRetry(t, pair, 412, 272, selected)
	f.checkFinalColumns(t, pair, columnOffer{272, 130}, 12, trial, selected)
	t.Logf("narrow then wide costs %d units, any wide opening costs at least %d", cost.Info().Units, bound.Info().Units)
}

func TestColumnsDocumentSearchExhaustion(t *testing.T) {
	f := prepareColumns(t)
	p := f.documentColumns(t, equalColumns, f.host)
	e := openDocumentColumns(t, p.pairs...)
	t.Run("too short everywhere", func(t *testing.T) {
		catalog := loadColumnSheets(t, columnReceiver("wide", 412, 58), columnReceiver("narrow", 272, 117))
		r := startColumnRun(t, p.pageConfig(catalog, e))
		input := r.InitialState()
		r.noFit(t, input, "wide")
		r.noFit(t, input, "narrow")
		checkColumnInfeasible(t, r, input, 2)
	})
	t.Run("interrupted with incumbent", func(t *testing.T) {
		catalog := loadColumnSheets(t, columnReceiver("wide", 412, 59), columnReceiver("narrow", 272, 118))
		cfg := p.pageConfig(catalog, e)
		limits := pagelayout.DefaultWorkLimits()
		limits.SpanAttempts = 1
		cfg.Limits = &limits
		r := startColumnRun(t, cfg)
		input := r.InitialState()
		result, err := r.Paginate(t.Context(), input)
		last := result.LastSearch()
		pages := last.Incumbent().Pages()
		if !errors.Is(err, pagelayout.ErrLimit) || result.Complete() || result.State() != input || len(result.Spans()) != 0 ||
			last.Outcome() != pagelayout.SearchLimited || last.Selected() != nil || len(pages) != 1 || pages[0].Template() != "wide" {
			t.Fatal("interruption published a selection or lost the complete incumbent", last.Stats(), err)
		}
		c := r.attempt(t, result.State(), "narrow")
		if !c.Successor().DocumentComplete() {
			t.Fatal("interruption consumed the retry state")
		}
	})
	f.checkPreparation(t, authoredColumnsStory().text)
}

// A forced stop before C makes A an independently committed span. Fail
// after laying out L in the next span, then retry with the exact returned
// state and the original live execution.
func TestColumnsDocumentSearchLaterSpan(t *testing.T) {
	story := surroundingColumnsStory()
	story.html = strings.Replace(story.html, `<div data-tyse="columns"`, `<div style="break-before:page" data-tyse="columns"`, 1)
	f := prepareColumnsStory(t, story)
	p := f.documentColumns(t, equalColumns, f.host)
	catalog := columnsCatalog(t)
	fault := errors.New("stopped after L")
	for _, tc := range []struct {
		name    string
		cause   error
		outcome pagelayout.SearchOutcome
	}{{"callback failure", fault, pagelayout.SearchFailed}, {"cancelled", context.Canceled, pagelayout.SearchCancelled}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			failing := true
			pair := p.pairs[0]
			normal := pair.binding.Callback
			pair.binding.Callback = compose.FormatterFunc(func(q compose.ComposeRequest) (compose.Box, error) {
				if !failing {
					return normal.Compose(q)
				}
				if _, err := q.Services.Layout(q.Items[0], compose.LayoutRequest{Width: (q.ContentWidth - 12) / 2}); err != nil {
					return compose.Box{}, err
				}
				if tc.cause == context.Canceled {
					cancel()
					return compose.Box{}, q.Context.Err()
				}
				return compose.Box{}, fault
			})
			cfg := p.pageConfig(catalog, openDocumentColumns(t, pair))
			cfg.Eligible = columnsPageOrder("first", "second")
			r := startColumnRun(t, cfg)
			input := r.InitialState()
			before := f.counts()
			result, err := r.Paginate(ctx, input)
			checkColumnFailure(t, pair, err, tc.cause)
			last := result.LastSearch()
			if result.Complete() || len(result.Spans()) != 1 || last.Outcome() != tc.outcome || last.Selected() != nil || last.Incumbent() != nil {
				t.Fatal("lost the completed span or published part of the row", last.Outcome(), err)
			}
			first := result.Spans()[0].Selected()
			if len(first.Pages()) != 1 || !first.FinalState().SpanComplete() || first.FinalState().DocumentComplete() ||
				f.counts().fits-before.fits != 2 {
				t.Fatal("expected only A and the attempted L")
			}
			c := first.Pages()[0]
			r.checkPage(t, input, "first", c)
			f.storyPage(t, c, "A")
			entry := result.State()
			f.checkBeforeColumns(t, entry)
			if entry.Info().Span != 2 || entry.SpanComplete() || entry.Info().Heads[0].Position != first.FinalState().Info().Heads[0].Position {
				t.Fatal("lost the exact opening of the failed span", entry.Info())
			}
			failing = false
			retry := r.search(t, entry, "second").Selected().Pages()[0]
			row := f.storyPage(t, retry, "CB")
			f.checkFinalColumns(t, pair, columnOffer{272, 130}, 12, row)
			if result.State() != entry || result.Complete() || len(result.Spans()) != 1 {
				t.Fatal("retry changed the earlier result")
			}
		})
	}
	f.checkPreparation(t, story.text)
}
