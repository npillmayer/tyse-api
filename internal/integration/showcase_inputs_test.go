package integration_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	"github.com/npillmayer/pagelayout/template"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

// Glyph counts alone cannot distinguish the two formatters from ordinary
// flow. Check the first allocation and the second child's origin in CSS px.
type showcasePlacement struct {
	name             string
	firstWidth, x, y float32
}

// Exercise the walkthrough inputs against the recorded showcase baseline.
func TestShowcaseInputs(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile("testdata/showcases/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	pages, err := template.Load(strings.NewReader(read("pages.html")), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if guide, ok := pages.Lookup("guide"); !ok || len(guide.FramesForFlow("main")) != 1 {
		t.Fatal("expected a guide page with one main frame")
	}
	css := content.Stylesheet{SourceName: "content.css", CSS: read("content.css")}
	columns := []showcasePlacement{{"columns", 300, 324, 0}}
	// The article consumes 12 px on each side in padding and border.
	wrapped := []showcasePlacement{{"columns", 288, 312, 0}}
	labels := []showcasePlacement{{"labelled", 76.640625, 88.640625, 0}, {"labelled", 360, 0, 41.296875}}
	for _, tc := range []struct {
		file                               string
		markers                            []string
		interiors, prefixes, pages, glyphs int
		placements                         []showcasePlacement
	}{
		{"ordinary.html", nil, 0, 0, 1, 225, nil},
		{"admonition.html", []string{"admonition"}, 1, 1, 1, 210, nil},
		{"columns.html", []string{"columns"}, 1, 0, 1, 246, columns},
		{"combined.html", []string{"columns", "admonition"}, 1, 1, 1, 288, columns},
		{"article.html", []string{"admonition", "columns", "admonition"}, 2, 2, 2, 387, wrapped},
		{"labelled.html", []string{"labelled", "labelled"}, 2, 0, 1, 204, labels},
	} {
		t.Run(tc.file, func(t *testing.T) {
			doc, seen, err := observeAuthored(tc.file, read(tc.file), css)
			if err != nil {
				t.Fatal(err)
			}
			var markers []string
			for _, host := range seen.hosts {
				name, _ := authoredAttribute(host, "data-tyse")
				markers = append(markers, name)
			}
			if !slices.Equal(markers, tc.markers) {
				t.Fatalf("markers %v, want %v", markers, tc.markers)
			}
			job := newShowcaseClient(t, doc).open(t, seen)
			if got := len(job.declarations.Prefixes()); got != tc.prefixes {
				t.Fatalf("got %d prefixes, want %d", got, tc.prefixes)
			}
			if got := len(job.bindings.Interiors); got != tc.interiors {
				t.Fatalf("got %d document interiors, want %d", got, tc.interiors)
			}
			if (job.bindings.Containers() != nil) != (len(tc.placements) != 0) {
				t.Fatal("expected a container executor exactly when a formatter is present")
			}
			result := job.paginate(t, pages, nil)
			job.close(t)
			count, glyphs, placements := inspectShowcase(t, doc, result)
			if count != tc.pages || glyphs != tc.glyphs || !slices.Equal(placements, tc.placements) {
				t.Fatalf("got %d pages, %d glyphs, %v, want %d pages, %d glyphs, %v",
					count, glyphs, placements, tc.pages, tc.glyphs, tc.placements)
			}
			t.Logf("pages=%d glyphs=%d placements=%v", count, glyphs, placements)
		})
	}
}

func inspectShowcase(t *testing.T, doc *content.Document, result pagelayout.DocumentResult) (pages, glyphs int, placements []showcasePlacement) {
	t.Helper()
	var visit func(content.SelectedBox)
	visit = func(s content.SelectedBox) {
		if box := s.Interior(); box.Valid() {
			info, _ := s.Box().Info()
			src, _ := doc.NodeSource(info.Source.NodeID)
			name, _ := authoredAttribute(src, "data-tyse")
			parts := box.Children()
			if len(parts) != 3 {
				t.Fatalf("%s: expected two children and a gap", src.Source.Path)
			}
			first, _ := parts[0].Box.Info()
			placements = append(placements, showcasePlacement{name, first.Width, parts[2].X, parts[2].Y})
		}
		for _, child := range s.Children() {
			visit(child)
		}
	}

	decorations := quiet()
	decorations.Page = func(template.PageInfo) error { return nil }
	decorations.Frame = func(template.FrameInfo) error { return nil }
	for _, span := range result.Spans() {
		report, err := span.Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
			pages++
			for _, frame := range page.Frames() {
				for _, frag := range frame.Fragments() {
					visit(frag.SelectedRoot())
				}
			}
			var draws []submission
			if err := paintty.WalkPage(t.Context(), page, renderot.New(), decorations, record(&draws)); err != nil {
				return err
			}
			for _, draw := range draws {
				glyphs += draw.span.End - draw.span.Start
			}
			return nil
		})
		if err != nil || !report.Complete() {
			t.Fatalf("incomplete delivery: %+v, %v", report, err)
		}
	}
	return pages, glyphs, placements
}
