package integration_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

func TestColumnsWarningSearchInfeasible(t *testing.T) {
	f := preparePrefixedWarningColumns(t, columnsWarningStory(false, false))
	w := f.produceWarning(t)
	p := f.program(t, w)
	e := &columnOffers{Execution: openDocumentColumns(t, p.pairs...)}
	catalog := loadColumnSheetsAtSize(t, 900, 720, columnReceiver("wide", 836, 268),
		columnReceiver("narrow", 556, 356), columnReceiver("retry", 556, 357))
	cfg := p.pageConfig(catalog, e)
	// Reserve the taller template for a manual retry from the same state.
	cfg.Eligible = func(_ pagelayout.State, tpl *template.Template) (bool, error) {
		return tpl.ID() != "retry", nil
	}
	r := startColumnRun(t, cfg)
	s := r.InitialState()
	before := s.Info()
	r.noFit(t, s, "wide")
	r.noFit(t, s, "narrow")
	e.trials = nil
	checkColumnInfeasible(t, r, s, 2)
	if !reflect.DeepEqual(before, s.Info()) {
		t.Fatal("infeasible search consumed the panel")
	}
	rejected := e.trials
	e.trials = nil
	c := r.attempt(t, s, "retry")
	if !c.Successor().DocumentComplete() || c.Successor().Bank().Len() != 0 {
		t.Fatal("retry did not exhaust the panel")
	}
	row := f.storyPage(t, c, "C")
	narrow := f.directWarning(t, w, warningTracks(true)[1])
	trial := columnTrial{p.pairs[0].binding.Container.Capability(), narrow.ref.width, row}
	if !slices.Contains(e.trials, trial) || slices.Contains(rejected, trial) {
		t.Fatal("retry must select a fresh narrow row")
	}
	f.checkWarningRow(t, row, narrow)
	f.checkWarningPreparation(t, 5)
}

// Interrupt only the generated heading. Ordinary paragraphs use the
// existing typography adapter, including on the successful retry.
type warningHeadingFitter struct {
	content.GroupFitter
	group content.Box
	fail  func() error
	calls int
}

func (b *warningHeadingFitter) FitGroup(ctx context.Context, h content.GroupHandle, q content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	if q.Group == b.group {
		b.calls++
		if b.fail != nil {
			return layout.FitFailed, b.fail()
		}
	}
	return b.GroupFitter.FitGroup(ctx, h, q, yield)
}

func TestColumnsWarningSearchInterrupted(t *testing.T) {
	fault := errors.New("heading backend failed")
	for _, tc := range []struct {
		name    string
		cause   error
		kind    pagelayout.ErrorKind
		outcome pagelayout.SearchOutcome
	}{
		{"heading", fault, pagelayout.ExecutionFailure, pagelayout.SearchFailed},
		{"cancellation", context.Canceled, pagelayout.Cancelled, pagelayout.SearchCancelled},
		{"execution work", layout.ErrWorkLimit, pagelayout.LimitReached, pagelayout.SearchLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := preparePrefixedWarningColumns(t, columnsWarningStory(false, true))
			w := f.produceWarning(t)
			p := f.program(t, w)
			pair := p.pairs[0]
			refs := warningTracks(true)
			narrow := f.directWarning(t, w, refs[1])
			h := checkAdmonitionHeading(t, f.run.prepared, f.section)
			backend := &warningHeadingFitter{GroupFitter: p.fitter, group: h.Group}
			normal := openDocumentColumns(t, pair)
			e := &columnOffers{Execution: normal}
			cfg := p.pageConfig(warningColumnCatalog(t), e)
			cfg.Eligible = columnsPageOrder("wide", "narrow")
			cfg.Fitter = backend
			r := startColumnRun(t, cfg)
			first := r.attempt(t, r.InitialState(), "wide")
			f.storyPage(t, first, "A")
			s := first.Successor()
			f.checkBeforeColumns(t, s)
			before := s.Info()
			// Switch only the test recorder's delegate. The same paginator
			// owns the checkpoint before C throughout failure and retry.
			if tc.cause == layout.ErrWorkLimit {
				// A formatter entry and two service calls would easily fit.
				// The actual child traversal must consume this budget too.
				limited, err := compose.NewExecution(compose.ExecutionConfig{
					Formatters: []compose.FormatterBinding{pair.binding}, MaxWork: 10,
				})
				if err != nil {
					t.Fatal(err)
				}
				defer limited.Close()
				e.Execution = limited
			}
			for _, search := range []bool{false, true} {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.cause != layout.ErrWorkLimit {
					backend.fail = func() error {
						if tc.cause == context.Canceled {
							cancel()
						}
						return tc.cause
					}
				}
				e.trials = nil
				calls := backend.calls
				err := r.interruptWarning(t, ctx, s, search, tc.outcome)
				var page *pagelayout.PaginationError
				if !errors.As(err, &page) || page.Kind != tc.kind || page.Location.Template != "narrow" ||
					page.Location.Frame != 1 || page.Location.Channel != "main" || !reflect.DeepEqual(before, s.Info()) {
					t.Fatal("lost the failing frame or changed the checkpoint", err)
				}
				checkWarningFailure(t, pair, err, tc.cause, content.StageFitting)
				if tc.cause == fault {
					var ext *layout.ExtensionError
					var at *content.PreparationError
					if !errors.As(err, &ext) || !errors.As(ext.Err, &at) || at.Group != h.Group || at.Owner != h.Owner ||
						at.Generated != h.Generated || at.Source != f.section.src.Source {
						t.Fatal("backend failure lost the generated heading or its section", err)
					}
				}
				if backend.calls == calls || len(e.trials) != 1 || e.trials[0].row.Valid() {
					t.Fatal("expected a failure inside the warning with no row", backend.calls-calls, e.trials)
				}
			}
			backend.fail, e.Execution = nil, normal
			e.trials = nil
			report := r.search(t, s, "narrow")
			row := f.storyPage(t, report.Selected().Pages()[0], "CB")
			if !slices.Contains(e.trials, columnTrial{pair.binding.Container.Capability(), narrow.ref.width, row}) {
				t.Fatal("selected a row outside the successful retry")
			}
			f.checkWarningRow(t, row, narrow)
			f.checkWarningPreparation(t, 7)
		})
	}
}

func (r columnRun) interruptWarning(t *testing.T, ctx context.Context, s pagelayout.State, search bool, outcome pagelayout.SearchOutcome) error {
	t.Helper()
	if !search {
		out, err := r.PageAttempt(ctx, s, "narrow")
		if out.Candidate() != nil || out.Outcome() != 0 {
			t.Fatal("interruption published a page or NoFit", out.Outcome(), err)
		}
		return err
	}
	result, err := r.Paginate(ctx, s)
	report := result.LastSearch()
	if result.State() != s || result.Complete() || len(result.Spans()) != 0 || report.Outcome() != outcome ||
		report.Selected() != nil || report.Incumbent() != nil || report.Stats().NoFit != 0 {
		t.Fatal("interruption published a sequence or lost the retry state", report.Outcome(), err)
	}
	return err
}
