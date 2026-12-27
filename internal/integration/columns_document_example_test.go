package integration_test

import (
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

// TestColumnsDocumentExample runs the compose guide's document example.
// Both markers contain identical text. Their original groups and their
// gaps distinguish the two occurrences even after the job closes.
func TestColumnsDocumentExample(t *testing.T) {
	doc, seen, err := observeAuthored("columns.html", siblingColumns(12, 20))
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthored(t, doc)
	groups := run.prepared.Groups()
	if len(seen.hosts) != 2 || len(groups) != 4 {
		t.Fatal("expected two hosts with two groups each")
	}

	selected := paginateColumnsExample(t, run, seen)
	run.seal(t) // Close the preparation session, keeping borrowed fonts live.

	// Only inspect the selected pages. WalkPage supplies page-local CSS
	// positions including the frame origin (13,23) and the formatter's gap.
	decorations := quiet()
	decorations.Page = func(template.PageInfo) error { return nil }
	decorations.Frame = func(template.FrameInfo) error { return nil }
	next := 0
	report, err := selected.Shipout(t.Context(), func(page *pagelayout.Page) error {
		return paint.WalkPage(t.Context(), page, decorations, func(p paint.Paragraph, _ func(content.Box) error) error {
			if next >= len(groups) || page.Number() != uint64(next/2+1) || p.Info.Group.SourceIdentity() != groups[next].Group.SourceIdentity() ||
				!p.Info.Complete || !p.Occurrence.Valid() || p.PageX != [4]float32{13, 225, 13, 159}[next] || p.PageY != 23 {
				t.Fatalf("unexpected paragraph %d on page %d at (%g,%g)", next, page.Number(), p.PageX, p.PageY)
			}
			t.Logf("page %d (%s), %s at (%g,%g)", page.Number(), page.Template(), groups[next].Source.Path, p.PageX, p.PageY)
			next++
			return nil
		})
	})
	if err != nil || !report.Complete() || len(report.CompletedPages()) != 2 || next != len(groups) {
		t.Fatalf("incomplete delivery: %+v, %v", report, err)
	}
}

// Keep the bindings and live execution local to page selection.
func paginateColumnsExample(t *testing.T, run authoredRun, seen authoredObservation) *pagelayout.Sequence {
	t.Helper()
	var interiors []content.PreparedInterior
	var bindings []compose.FormatterBinding
	var traces columnTraces // Counts calls to the example's TwoColumns formatter.
	for i := range seen.hosts {
		host, err := seen.preparedHost(run, i)
		if err != nil {
			t.Fatal(err)
		}
		// Extract from this exact host, check the two divs and parse data-gap.
		pair, err := declareColumns(host, traces.newFormatter)
		if err != nil {
			t.Fatal(err)
		}
		interior, err := pair.binding.Container.BindInterior(host.block)
		if err != nil {
			t.Fatal(err)
		}
		interiors = append(interiors, interior)
		bindings = append(bindings, pair.binding)
	}

	// The parent fitter supplies child services during each callback.
	execution, err := compose.NewExecution(compose.ExecutionConfig{Formatters: bindings})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := execution.Close(); err != nil {
			t.Error(err)
		}
	}()
	catalog := loadColumnSheets(t, columnReceiver("wide", 412, 87), columnReceiver("narrow", 272, 118))
	cfg := run.paginationConfig(catalog, interiors)
	cfg.Containers = execution
	cfg.Eligible = columnsPageOrder("wide", "narrow")
	paginator, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := paginator.Paginate(t.Context(), paginator.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 1 {
		t.Fatalf("incomplete search: %v, %v", result.LastSearch().Outcome(), err)
	}
	span := result.Spans()[0]
	// Check both offers to the second formatter independently of the winner.
	var wide, narrow bool
	for _, call := range traces[1].laidOut {
		wide = wide || call.width == 196
		narrow = narrow || call.width == 126
	}
	if !wide || !narrow {
		t.Fatal("second occurrence did not retry at the narrower width")
	}
	t.Logf("page attempts=%d, formatter calls=%d and %d, loss=%d", span.Stats().Attempts, traces[0].layouts, traces[1].layouts, span.Selected().Loss().Info().Units)
	return span.Selected()
}
