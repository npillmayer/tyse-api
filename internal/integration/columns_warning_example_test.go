package integration_test

import (
	"errors"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// TestColumnsWarningExample places a generated warning in the first
// column. The application recognizes the two markers and stages the
// inner call before registering the outer formatter.
func TestColumnsWarningExample(t *testing.T) {
	// Plan A, panel, B. Prepare the title with the panel as Parent and
	// the section as Host. Extract both columns from that same panel.
	f := preparePrefixedWarningColumns(t, columnsWarningStory(false, true))
	occurrence, err := newAuthoredProducer(f.section, f.paragraphs)
	if err != nil {
		t.Fatal(err)
	}
	production, err := compose.NewExecution(compose.ExecutionConfig{
		Services: []*compose.LayoutService{f.service},
		Producers: []compose.ProducerBinding{
			{Producer: occurrence.producer, Callback: compose.ProducerFunc(composeAdmonition)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	warning, err := production.ProduceSequenceChild(t.Context(), f.section.block, occurrence.producer)
	if err := errors.Join(err, production.Close(), f.service.Close()); err != nil {
		t.Fatal(err)
	}

	selected := paginateWarningExample(t, f, warning)
	f.run.seal(t) // The frozen pages no longer need the preparation session.
	pages := selected.Pages()
	if len(pages) != 2 {
		t.Fatalf("expected two pages, got %d", len(pages))
	}
	f.storyPage(t, pages[0], "A")
	row := f.storyPage(t, pages[1], "CB") // C is the whole panel.
	size, ok := row.Info()
	if !ok || size.Width != 556 || size.Height != 356.265625 {
		t.Fatalf("unexpected selected row: %+v", size)
	}
	t.Logf("Page 1 holds A alone. Page 2 holds the %g × %.6f px row followed by B.", size.Width, size.Height)
}

func paginateWarningExample(t *testing.T, f warningColumnFixture, warning compose.Content) *pagelayout.Sequence {
	t.Helper()
	gap, err := columnsGap(f.host.src)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := compose.NewContainer("columns", warning, f.right)
	if err != nil {
		t.Fatal(err)
	}
	panel, err := columns.BindInterior(f.host.block)
	if err != nil {
		t.Fatal(err)
	}

	// The document fitter supplies child services during each trial.
	formatting, err := compose.NewExecution(compose.ExecutionConfig{
		Formatters: []compose.FormatterBinding{
			{Container: columns, Callback: TwoColumns{Gap: gap}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := formatting.Close(); err != nil {
			t.Error(err)
		}
	}()
	cfg := f.run.paginationConfig(warningColumnCatalog(t), []content.PreparedInterior{panel})
	cfg.Containers = formatting
	cfg.Eligible = columnsPageOrder("wide", "narrow")
	return selectAuthoredPages(t, cfg)
}
