package integration_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
)

// Plan the original flow and prepare the body and every generated heading
// together. Controls can stop here and exercise compose directly.
func (c showcaseClient) prepare(t *testing.T, seen authoredObservation) (authoredRun, extensions.Declarations) {
	t.Helper()
	plan, err := pagelayout.Plan(c.doc)
	if err != nil {
		t.Fatal(err)
	}
	calls, err := c.declare(t.Context(), seen)
	if err != nil {
		t.Fatal(err)
	}
	run, err := tryPrepareAuthoredContent(t, c.doc, calls.Prefixes()...)
	if err != nil {
		t.Fatal(calls.PreparationError(err))
	}
	run.plan = plan
	return run, calls
}

type showcaseDocument struct {
	authoredRun
	declarations extensions.Declarations
	bindings     extensions.Bindings
}

// Bind once per preparation. The same bindings serve every page attempt,
// including retries at other widths and fresh searches with other templates.
func (c showcaseClient) open(t *testing.T, seen authoredObservation) showcaseDocument {
	t.Helper()
	run, calls := c.prepare(t, seen)
	job, err := bindShowcases(t, run, calls)
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func bindShowcases(t *testing.T, run authoredRun, calls extensions.Declarations) (showcaseDocument, error) {
	t.Helper()
	b, err := calls.Bind(t.Context(), run.prepared, run.session, prep.FittingAdapter())
	// A failed assertion must also close bindings before the session.
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	return showcaseDocument{run, calls, b}, err
}

func (d showcaseDocument) paginate(t *testing.T, catalog *template.Catalog, eligible pagelayout.TemplateEligibility) pagelayout.DocumentResult {
	t.Helper()
	cfg := d.paginationConfig(catalog, d.bindings.Interiors)
	cfg.Eligible = eligible
	cfg.Containers = d.bindings.Containers()
	pages, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(d.declarations.SetupError(d.doc, err))
	}
	result, err := pages.Paginate(t.Context(), pages.InitialState())
	if err != nil {
		t.Fatal(d.bindings.TrialError(err))
	}
	if !result.Complete() {
		t.Fatalf("incomplete search: %v", result.LastSearch().Outcome())
	}
	return result
}

func (d showcaseDocument) singleSpan(t *testing.T, catalog *template.Catalog, eligible pagelayout.TemplateEligibility) pagelayout.SearchReport {
	t.Helper()
	spans := d.paginate(t, catalog, eligible).Spans()
	if len(spans) != 1 {
		t.Fatalf("expected a single span, got %d", len(spans))
	}
	return spans[0]
}

// Close explicitly before inspecting or painting the retained pages.
func (d showcaseDocument) close(t *testing.T) {
	t.Helper()
	if err := d.bindings.Close(); err != nil {
		t.Fatal(err)
	}
	d.seal(t)
}

// Both panel slots contain a producer. A later invalid labelled block must
// prevent even the first producer from running or publishing anything.
func TestShowcaseBatch(t *testing.T) {
	const panel = `<div data-tyse="columns" data-gap="12">
		<section data-tyse="admonition" data-title="Left"><p>A</p></section>
		<section data-tyse="admonition" data-title="Right"><p>B</p></section>
	</div>`
	entry := labelledMaterial{"Requires", 700, "Go"}.html()
	for _, tc := range []struct {
		name, entry string
		wantError   bool
	}{
		{"complete", entry, false},
		{"mixed text", strings.Replace(entry, "<div class=", "Visible<div class=", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, seen, err := observeAuthored("batch.html", authoredPrefix+panel+tc.entry+"</body>")
			if err != nil || len(seen.hosts) != 4 {
				t.Fatalf("expected a panel, two warnings and a labelled block: %v", err)
			}
			client := newShowcaseClient(t, doc)
			producer, produced := client.admonition, 0
			client.admonition = compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
				produced++
				return producer.Produce(r)
			})
			var traces columnTraces
			client.columns.build = traces.newFormatter
			run, calls := client.prepare(t, seen)
			prefixes := calls.Prefixes()
			if len(prefixes) != 2 || produced != 0 {
				t.Fatal("expected both prefixes before any production")
			}
			for i, prefix := range prefixes {
				if prefix.Parent != seen.hosts[0].Source || prefix.Host != seen.hosts[i+1].Source {
					t.Fatalf("heading %d lost its original slot", i)
				}
			}
			traces.checkIdle(t, 0)
			job, err := bindShowcases(t, run, calls)
			b := job.bindings
			if tc.wantError {
				var failure *extensions.CallError
				if !errors.As(err, &failure) || !errors.Is(err, layout.ErrUnsupportedCapability) ||
					failure.Op != "extract" || failure.Source != seen.hosts[3].Source || failure.Slot != 0 {
					t.Fatalf("expected an extraction error in the label slot, got %v", err)
				}
				if produced != 0 || len(b.Interiors) != 0 || b.Containers() != nil {
					t.Fatal("failed batch ran a producer or returned partial bindings")
				}
				traces.checkIdle(t, 0)
				return
			}
			if err != nil || produced != 2 || len(b.Interiors) != 2 || b.Containers() == nil {
				t.Fatalf("expected two produced children and two document bindings: %v", err)
			}
			traces.checkIdle(t, 1)
			span := job.singleSpan(t, authoredPageCatalog(t, authoredFrame{412, 480}), nil)
			job.close(t)
			if produced != 2 || len(span.Selected().Pages()) != 1 || traces[0].layouts == 0 {
				t.Fatal("expected one complete page with both warnings produced once")
			}
		})
	}
}
