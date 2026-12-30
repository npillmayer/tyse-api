package integration_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
)

// Keep the walkthrough inputs in sync with the declarations taught here.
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
	for _, tc := range []struct {
		file    string
		markers []string
	}{
		{"ordinary.html", nil},
		{"admonition.html", []string{"admonition"}},
		{"columns.html", []string{"columns"}},
		{"combined.html", []string{"columns", "admonition"}},
		{"article.html", []string{"admonition", "columns", "admonition"}},
		{"labelled.html", []string{"labelled", "labelled"}},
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
			if _, err := seen.showcasePrefixes(doc); err != nil {
				t.Fatal(err)
			}
			if _, err := pagelayout.Plan(doc); err != nil {
				t.Fatal(err)
			}
		})
	}
}
