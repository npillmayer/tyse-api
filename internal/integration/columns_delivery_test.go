package integration_test

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"weak"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

// Keep the counters and expired service handles separate from the callback
// itself. A client's retained binding would legitimately keep it live.
type columnPlayback struct {
	scopes    []compose.LayoutServices
	formatter weak.Pointer[deliveryFormatter]
	paginator weak.Pointer[pagelayout.Pagination]
}

type deliveryFormatter struct {
	policy   compose.ContainerFormatter
	observer *columnPlayback
	fault    error
}

func (c *deliveryFormatter) Compose(r compose.ComposeRequest) (compose.Box, error) {
	c.observer.scopes = append(c.observer.scopes, r.Services)
	if c.fault != nil {
		if _, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: (r.ContentWidth - 12) / 2}); err != nil {
			return compose.Box{}, err
		}
		return compose.Box{}, c.fault
	}
	return c.policy.Compose(r)
}

func (o *columnPlayback) checkExpired(t *testing.T, item compose.Content) {
	t.Helper()
	if len(o.scopes) == 0 {
		t.Fatal("the formatter was never called")
	}
	for _, s := range o.scopes {
		if !errors.Is(s.Check(), compose.ErrExpiredInvocation) {
			t.Fatal("formatter scope still active")
		}
		if box, err := s.Layout(item, compose.LayoutRequest{Width: 130}); box.Valid() || !errors.Is(err, compose.ErrExpiredInvocation) {
			t.Fatal("expired scope laid out a child", err)
		}
	}
}

func (o *columnPlayback) selectPages(t *testing.T, f columnsFixture, policy columnsFormatter, sheets []columnSheet, fault error) (pagelayout.DocumentResult, *compose.Execution) {
	t.Helper()
	p := f.documentColumns(t, equalColumns, f.host)
	p.pairs[0].binding.Callback = policy
	result, offers := o.paginate(t, p, loadColumnSheets(t, sheets...), fault)
	return result, offers.Execution
}

// Return from the binding scope before checking ownership. Only the local
// binding copy holds the observed callback. The closed execution itself
// remains reachable through the fixture's cleanup.
func (o *columnPlayback) paginate(t *testing.T, p columnsProgram, catalog *template.Catalog, fault error) (pagelayout.DocumentResult, *columnOffers) {
	t.Helper()
	pair := p.pairs[0]
	formatter := &deliveryFormatter{pair.binding.Callback, o, fault}
	o.formatter = weak.Make(formatter)
	pair.binding.Callback = formatter
	e := &columnOffers{Execution: openDocumentColumns(t, pair)}
	cfg := p.pageConfig(catalog, e)
	cfg.Eligible = columnsPageOrder(catalog.IDs()...)
	r := startColumnRun(t, cfg)
	o.paginator = weak.Make(r.Pagination)
	input := r.InitialState()
	result, err := r.Paginate(t.Context(), input)
	if fault == nil {
		if err != nil || !result.Complete() || len(result.Spans()) != 1 {
			t.Fatal("expected a complete span", err)
		}
	} else {
		checkColumnFailure(t, p.pairs[0], err, fault)
		if result.Complete() || result.State() != input || len(result.Spans()) != 0 || result.LastSearch().Outcome() != pagelayout.SearchFailed ||
			result.LastSearch().Selected() != nil || result.LastSearch().Incumbent() != nil {
			t.Fatal("failed search published a partial row")
		}
	}
	return result, e
}

func (o *columnPlayback) release(t *testing.T, f columnsDocument, item compose.Content, e *compose.Execution) {
	t.Helper()
	o.checkExpired(t, item)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.run.session.Check(f.run.prepared); err != nil {
		t.Fatal("a borrower closed the document session", err)
	}
	f.fitter.sealed = true
	f.run.seal(t)
	if !errors.Is(f.run.session.Check(f.run.prepared), content.ErrClosedSession) {
		t.Fatal("session still live")
	}
	o.checkExpired(t, item)
	for range 5 {
		runtime.GC()
		if o.formatter.Value() == nil && o.paginator.Value() == nil {
			return
		}
	}
	t.Fatalf("retained formatter=%t, paginator=%t", o.formatter.Value() != nil, o.paginator.Value() != nil)
}

func decoratePanel(story authoredStory) authoredStory {
	story.html = strings.Replace(story.html, "</style>", `
body > div { background-color:#fff1cf; border:1px solid #bc812c; padding:5px }
body > div > div { background-color:#dcebf8 }
</style>`, 1)
	return story
}

// A failed consumer must stop at the right column, leaving B untouched.
// A later explicit delivery starts again with A on the first page.
func (s authoredSources) interruptColumns(t *testing.T, seq *pagelayout.Sequence, want string) {
	t.Helper()
	stop := errors.New("stop at R")
	var seen string
	d := quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(template.FrameInfo) error { return nil }
	report, err := seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
		return paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
			role := s.groups[p.Info.Group.SourceIdentity()].role
			seen += role
			if role == "R" {
				return stop
			}
			return nil
		})
	})
	var where *paint.Error
	if !errors.Is(err, stop) || !errors.Is(err, pagelayout.ErrDelivery) || !errors.As(err, &where) ||
		where.Page != 2 || where.Frame != 1 || !where.Occurrence.Valid() || !where.Paragraph.Valid() ||
		report.Complete() || report.FailedPage() != 2 || len(report.CompletedPages()) != 1 || seen != want {
		t.Fatalf("interrupted delivery after %q: %+v, %v", seen, report, err)
	}
}

func TestColumnsDocumentDelivery(t *testing.T) {
	for _, policy := range columnPolicies() {
		wide := columnReceiver("wide", 412, 87)
		narrow := columnReceiver("narrow", 272, 148)
		for _, tc := range []struct {
			name      string
			sheets    []columnSheet
			order     []string
			track     float32
			decorated bool
		}{
			{"wide_to_narrow", []columnSheet{wide, narrow}, []string{"A", "LRB"}, policy.trials[1].track, false},
			{"narrow_to_wide", []columnSheet{columnReceiver("narrow", 272, 87), columnReceiver("wide", 412, 118)}, []string{"A", "LRB"}, 200, false},
			{"decorated_wide", []columnSheet{columnReceiver("wide", 424, 71)}, []string{"LR"}, 200, true},
			{"decorated_narrow", []columnSheet{columnReceiver("narrow", 284, 130)}, []string{"LR"}, policy.trials[1].track, true},
		} {
			t.Run(policy.name+"/"+tc.name, func(t *testing.T) {
				story := surroundingColumnsStory()
				if tc.decorated {
					story = decoratePanel(authoredColumnsStory())
				}
				f := prepareColumnsStory(t, story)
				want := make([]columnPage, len(tc.sheets))
				for i, s := range tc.sheets {
					want[i] = f.deliveryPage(t, s, tc.order[i], tc.track, tc.decorated)
				}
				var observer columnPlayback
				result, execution := observer.selectPages(t, f, policy.formatter, tc.sheets, nil)
				seq := result.Spans()[0].Selected()
				calls := len(observer.scopes)
				before := f.counts()
				reference := f.sources.deliverColumns(t, seq, want)
				f.checkCalls(t, "delivery before closure", before)
				observer.release(t, f.columnsDocument, f.args[0], execution)
				after := f.counts()
				if len(want) == 2 {
					f.sources.interruptColumns(t, seq, "ALR")
				}
				for range 2 {
					pages := f.sources.deliverColumns(t, seq, want)
					compareAuthoredPages(t, "delivery after closure", reference, pages)
					f.checkCalls(t, "delivery after closure", after)
					if len(observer.scopes) != calls {
						t.Fatal("delivery invoked the formatter")
					}
				}
				f.checkPreparation(t, story.text)
				t.Logf("pages=%d, paragraphs per delivery=%d, formatter calls during search=%d", len(want), len(story.text), calls)
			})
		}
	}
}

func TestColumnsDocumentDeliveryFailedJob(t *testing.T) {
	f := prepareColumns(t)
	var observer columnPlayback
	fault := errors.New("stop after L")
	result, execution := observer.selectPages(t, f, TwoColumns{Gap: 12}, []columnSheet{columnReceiver("narrow", 272, 118)}, fault)
	before := f.counts()
	if before.fits != 1 || len(observer.scopes) != 1 {
		t.Fatalf("expected a single attempted L, got %+v", before)
	}
	observer.release(t, f.columnsDocument, f.args[0], execution)
	// Keep the failed job's diagnostic and exact retry state alive throughout
	// the ownership check. No execution resources are needed for inspection.
	if result.State().Info().NextPage != 1 || result.State().DocumentComplete() || len(result.State().Info().Heads) != 1 {
		t.Fatal("lost the retry state")
	}
	runtime.KeepAlive(result)
}
