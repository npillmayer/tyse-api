package integration_test

import (
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
)

// TestColumnsDocumentExample binds both panels through the showcase client.
// Both markers contain identical text. Their original groups and their
// gaps distinguish the two occurrences even after the job closes.
func TestColumnsDocumentExample(t *testing.T) {
	doc, seen, err := observeAuthored("columns.html", siblingColumns(12, 20))
	if err != nil {
		t.Fatal(err)
	}
	client := newShowcaseClient(t, doc)
	var traces columnTraces
	client.columns.build = traces.newFormatter
	job := client.open(t, seen)
	traces.checkIdle(t, 2)
	groups := job.prepared.Groups()
	if len(seen.hosts) != 2 || len(groups) != 4 {
		t.Fatal("expected two hosts with two groups each")
	}

	catalog := loadColumnSheets(t, columnReceiver("wide", 412, 87), columnReceiver("narrow", 272, 118))
	span := job.singleSpan(t, catalog, columnsPageOrder("wide", "narrow"))
	job.close(t)
	selected := span.Selected()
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
