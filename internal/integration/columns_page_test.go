package integration_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

func (p columnsProgram) pageConfig(catalog *template.Catalog, e layout.ContainerExecutor) pagelayout.PaginationConfig {
	cfg := p.run.paginationConfig(catalog, p.interiors)
	cfg.Fitter, cfg.Containers = p.fitter, e
	return cfg
}

func TestColumnsPageAttempt(t *testing.T) {
	f := prepareColumns(t)
	catalog := columnsCatalog(t)
	var traces columnTraces
	p := f.documentColumns(t, traces.newFormatter, f.host)
	e := openDocumentColumns(t, p.pairs...)
	r, err := pagelayout.NewPagination(p.pageConfig(catalog, e))
	if err != nil {
		t.Fatal(err)
	}
	traces.checkIdle(t, 1)
	trace := traces[0]
	input := r.InitialState()
	before := input.Info()
	control := f.referenceColumns(t, 130)

	// A too-short frame and a long word in a 64px track both exhaust
	// the choices. Give the latter ample vertical space.
	for _, tc := range []struct {
		id    string
		track float32
	}{{"wide", 200}, {"overflow", 64}} {
		start := len(trace.laidOut)
		out, err := r.PageAttempt(t.Context(), input, tc.id)
		if err != nil || out.Outcome() != pagelayout.NoFit || out.Candidate() != nil {
			t.Fatalf("%s: expected NoFit, got %v, %v", tc.id, out.Outcome(), err)
		}
		calls := trace.laidOut[start:]
		if len(calls) != 2 || calls[0].width != tc.track || calls[1].width != tc.track {
			t.Fatalf("%s: expected both children at %g px, got %v", tc.id, tc.track, calls)
		}
	}
	for i, id := range []string{"narrow", "chain"} {
		start := len(trace.laidOut)
		out, err := r.PageAttempt(t.Context(), input, id)
		if err != nil || out.Outcome() != pagelayout.Constructed || !out.Candidate().Successor().DocumentComplete() {
			t.Fatalf("%s: expected a complete page, got %v, %v", id, out.Outcome(), err)
		}
		frames := out.Candidate().Page().Frames()
		if len(frames) != i+1 || len(frames[i].Fragments()) != 1 || frames[i].Extent().H != 117.1875 {
			t.Fatalf("%s: expected one narrow row, got %+v", id, frames)
		}
		calls := trace.laidOut[start:]
		if i == 1 {
			if len(frames[0].Fragments()) != 0 || frames[0].Extent() != (layout.InlineExtent{}) ||
				len(calls) != 4 || calls[0].width != 200 || calls[1].width != 200 {
				t.Fatal("expected an attempted, unused wide receiver", calls)
			}
			calls = calls[2:]
		}
		if len(calls) != 2 || calls[0].width != 130 || calls[1].width != 130 {
			t.Fatal("expected a fresh narrow trial", calls)
		}
		row := f.selectedColumns(t, frames[i].Fragments()[0])
		f.sources.checkEqualRow(t, row, 272, 12, control)
	}
	// The same source and preparation still flow through both frames
	// in ordinary order when the application omits the binding.
	f.checkOrdinaryPages(t, catalog, ordinaryColumnsPage{"chain", []string{"L", "R"}})
	if calls := f.counts(); calls.preflights != 1 || calls.preparations != 2 || !reflect.DeepEqual(before, input.Info()) {
		t.Fatal("page trials changed input or repeated preparation", calls)
	}
}

func TestColumnsPageAttemptExecution(t *testing.T) {
	f := prepareColumns(t)
	p := f.documentColumns(t, equalColumns, f.host)
	catalog := columnsCatalog(t)
	pair := p.pairs[0]
	for _, tc := range []struct {
		name           string
		maxWork, outer uint64
		kind           pagelayout.ErrorKind
		cause          error
	}{
		{"execution limit", 3, 0, pagelayout.LimitReached, layout.ErrWorkLimit},
		{"enclosing limit", 100, 8, pagelayout.LimitReached, layout.ErrWorkLimit},
		{"closed", 0, 0, pagelayout.ExecutionFailure, compose.ErrClosedService},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := compose.NewExecution(compose.ExecutionConfig{Formatters: []compose.FormatterBinding{pair.binding}, MaxWork: tc.maxWork})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			r, err := pagelayout.NewPagination(p.pageConfig(catalog, e))
			if err != nil {
				t.Fatal(err)
			}
			input := r.InitialState()
			before := input.Info()
			if tc.cause == compose.ErrClosedService {
				if err := e.Close(); err != nil {
					t.Fatal(err)
				}
			}
			out, err := r.PageAttempt(layout.WithWorkLimit(t.Context(), tc.outer), input, "narrow")
			checkColumnFailure(t, pair, err, tc.cause)
			var page *pagelayout.PaginationError
			var prep *content.PreparationError
			if out.Candidate() != nil || out.Outcome() != 0 || !errors.As(err, &page) || page.Kind != tc.kind ||
				page.Location.Template != "narrow" || page.Location.Frame != 1 || page.Location.Channel != "main" ||
				!errors.As(err, &prep) || prep.Source != pair.host || !reflect.DeepEqual(before, input.Info()) {
				t.Fatal("failure lost the host or published a page", out.Outcome(), err)
			}
			if tc.outer == 0 {
				// Replace an exhausted execution configuration or a closed
				// executor, retaining the declaration, plan and preparation.
				r, err = pagelayout.NewPagination(p.pageConfig(catalog, openDocumentColumns(t, pair)))
				if err != nil {
					t.Fatal(err)
				}
				input = r.InitialState()
			}
			out, err = r.PageAttempt(t.Context(), input, "narrow")
			if err != nil || out.Outcome() != pagelayout.Constructed || !out.Candidate().Successor().DocumentComplete() {
				t.Fatal("retry failed", err)
			}
		})
	}
}

func TestColumnsPageAnchor(t *testing.T) {
	// Keep the real paragraph text and wrap a word on R's last line.
	// The catalog has only main frames, so the note must remain pending.
	markup := strings.Replace(authoredColumnsDiv, "update.", `<a href="#n" data-flow-anchor>update.</a>`, 1)
	source, seen, err := observeAuthored("columns-note.html", authoredPrefix+markup+`<aside id="n" style="flow-into:notes">Note</aside></body>`)
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthored(t, source)
	d := openColumnsDocument(t, run, seen)
	p := d.documentColumns(t, equalColumns, singleAuthoredHost(t, run, seen))
	r, err := pagelayout.NewPagination(p.pageConfig(columnsCatalog(t), openDocumentColumns(t, p.pairs...)))
	if err != nil {
		t.Fatal(err)
	}
	anchor := run.plan.Anchors()[0]
	right := run.prepared.Groups()[1]
	g, ok := run.prepared.Input(right.Group)
	if !ok || g.Text != authoredRight || len(g.Events) != 1 || g.Events[0].Source != anchor.Source || anchor.Position.Info().Group != right.Group {
		t.Fatal("expected the original event in R")
	}
	input := r.InitialState()
	rejected, err := r.PageAttempt(t.Context(), input, "wide")
	if err != nil || rejected.Outcome() != pagelayout.NoFit || len(input.Info().Activated) != 0 {
		t.Fatal("short receiver consumed the link", err)
	}
	result, err := r.PageAttempt(t.Context(), input, "narrow")
	if err != nil || result.Outcome() != pagelayout.Constructed {
		t.Fatal("missing narrow row", err)
	}
	c := result.Candidate()
	info := c.Successor().Info()
	target := []pagelayout.BranchID{anchor.Target}
	if !slices.Equal(info.Activated, target) || !slices.Equal(info.Pending, target) || c.Successor().SpanComplete() {
		t.Fatal("expected one deferred note", info)
	}
	part := c.Page().Frames()[0].Fragments()[0]
	got, err := run.prepared.PlacedEvents(part)
	if err != nil || !slices.Equal(got, g.Events) || len(part.Paragraphs()) != 0 || len(c.Score().Facts.Fragments) != 0 {
		t.Fatal("lost the original event or counted a split inside the row", got, err)
	}
	if calls := d.counts(); calls.preflights != 1 || calls.preparations != 3 {
		t.Fatal("expected L, R and the note prepared once", calls)
	}
}
