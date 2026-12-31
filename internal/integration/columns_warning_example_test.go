package integration_test

import "testing"

// The columns definition admits an admonition in either slot. Bind produces
// the warning before constructing the formatter. Only the panel enters flow.
func TestColumnsWarningExample(t *testing.T) {
	story := columnsWarningStory(false, true)
	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	job := newShowcaseClient(t, doc).open(t, seen)
	if len(job.bindings.Interiors) != 1 {
		t.Fatal("expected only the panel to have a document interior")
	}
	span := job.singleSpan(t, warningColumnCatalog(t), columnsPageOrder("wide", "narrow"))
	job.close(t)
	pages := span.Selected().Pages()
	if len(pages) != 2 {
		t.Fatalf("expected two pages, got %d", len(pages))
	}
	// Identify the original panel separately for the placement checks.
	host, err := seen.preparedHost(job.authoredRun, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := columnHost{host: host, sources: originalAuthoredSources(t, job.authoredRun, story)}
	f.storyPage(t, pages[0], "A")
	row := f.storyPage(t, pages[1], "CB") // C is the whole panel.
	size, ok := row.Info()
	if !ok || size.Width != 556 || size.Height != 356.265625 {
		t.Fatalf("unexpected selected row: %+v", size)
	}
	t.Logf("Page 1 holds A alone. Page 2 holds the %g × %.6f px row followed by B.", size.Width, size.Height)
}
