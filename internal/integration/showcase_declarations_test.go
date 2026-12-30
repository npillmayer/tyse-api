package integration_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
)

// This HTML vocabulary belongs to the example application. Observe markers
// during loading, then validate the whole document before preparing any title.
// Normalized block identity and mixed text are checked later by arguments.
func (seen authoredObservation) showcasePrefixes(doc *content.Document) ([]content.ParagraphPrefix, error) {
	if !seen.document.Valid() || seen.document != doc.SourceID() {
		return nil, errAuthoredDocument
	}
	var prefixes []content.ParagraphPrefix
	for _, src := range seen.hosts {
		q, err := showcaseHost(doc, src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", src.Source.Name, err)
		}
		if q.Host.NodeID != 0 {
			prefixes = append(prefixes, q)
		}
	}
	return prefixes, nil
}

// Only unqualified attributes that survived HTML repair are visible here.
func showcaseAttribute(src content.SourceInfo, key string) (string, error) {
	var value string
	found := false
	for _, a := range src.Attributes {
		if a.Namespace == "" && a.Key == key {
			if found {
				return "", fmt.Errorf("%s: repeated %s", src.Source.Path, key)
			}
			value, found = a.Val, true
		}
	}
	return value, nil
}

func showcaseHost(doc *content.Document, src content.SourceInfo) (content.ParagraphPrefix, error) {
	var q content.ParagraphPrefix
	name, err := showcaseAttribute(src, "data-tyse")
	if err != nil {
		return q, err
	}
	if src.Source.NodeID == src.BranchRoot {
		return q, fmt.Errorf("%s: data-tyse on the main flow root", src.Source.Path)
	}

	// Ordinary wrappers around a document host are fine. Inside a marked
	// host the only permitted call is a direct warning in a columns panel.
	var parent content.SourceRef
	for id := src.Parent; id != src.BranchRoot; {
		outer, ok := doc.NodeSource(id)
		if !ok {
			return q, fmt.Errorf("%s: missing ancestor %d", src.Source.Path, id)
		}
		if marker, marked := authoredAttribute(outer, "data-tyse"); marked {
			if marker != "columns" || name != "admonition" || id != src.Parent {
				return q, fmt.Errorf("%s: unsupported data-tyse nesting of %q in %q", src.Source.Path, name, marker)
			}
			parent = outer.Source
			break
		}
		id = outer.Parent
	}

	switch name {
	case "admonition":
		q, err = admonitionPrefix(doc.SourceID(), src)
		q.Parent = parent
	case "columns":
		_, err = columnsGap(src)
	case "labelled":
		_, err = labelledGap(src)
	default:
		err = fmt.Errorf("%s: unknown data-tyse value %q", src.Source.Path, name)
	}
	if err != nil {
		return content.ParagraphPrefix{}, err
	}
	children, err := authoredChildren(doc, src)
	if err != nil {
		return content.ParagraphPrefix{}, err
	}
	tag := "div"
	if name == "admonition" {
		tag = "p"
		if len(children) == 0 {
			return content.ParagraphPrefix{}, fmt.Errorf("%s: expected at least one direct p", src.Source.Path)
		}
	} else if len(children) != 2 {
		return content.ParagraphPrefix{}, fmt.Errorf("%s: expected two direct blocks, got %d", src.Source.Path, len(children))
	}
	for _, child := range children {
		// Marked children get their own host and nesting checks in source order.
		if _, marked := authoredAttribute(child, "data-tyse"); !marked && child.Name != tag {
			return content.ParagraphPrefix{}, fmt.Errorf("%s: expected a direct %s at %s", src.Source.Path, tag, child.Source.Path)
		}
	}
	return q, nil
}

func TestShowcaseDeclarations(t *testing.T) {
	const (
		p        = "<p>Body</p>"
		block    = "<div>" + p + "</div>"
		start    = `<section data-tyse="admonition" data-title="Note">`
		warning  = start + p + "</section>"
		columns  = `<div data-tyse="columns" data-gap="12">`
		panel    = columns + block + block + "</div>"
		labelled = `<div data-tyse="labelled" data-gap="12">`
		label    = labelled + block + block + "</div>"
	)
	// A later bad host must discard even a valid preceding heading.
	for _, tc := range []struct{ name, markup, reason string }{
		{"empty marker", `<div data-tyse></div>`, "unknown data-tyse"},
		{"unknown marker", `<div data-tyse="other"></div>`, "unknown data-tyse"},
		{"case", `<div data-tyse="Columns"></div>`, "unknown data-tyse"},
		{"padded", `<div data-tyse=" columns"></div>`, "unknown data-tyse"},
		{"host", `<div data-tyse="admonition"></div>`, "section"},
		{"missing title", `<section data-tyse="admonition">` + p + "</section>", "data-title"},
		{"blank title", strings.Replace(warning, "Note", " &#32; ", 1), "data-title"},
		{"preformatted", strings.Replace(warning, "<section", `<section style="white-space:pre"`, 1), "normal white space"},
		{"empty", start + `<p style="display:none">Hidden</p></section>`, "at least one"},
		{"wrong paragraph", start + block + "</section>", "direct p"},
		{"panel host", `<section data-tyse="columns"></section>`, "div"},
		{"label host", `<section data-tyse="labelled"></section>`, "div"},
		{"gap", strings.Replace(panel, "12", "12px", 1), "data-gap"},
		{"label gap", strings.Replace(label, "12", "16777217", 1), "data-gap"},
		{"missing block", columns + block + "</div>", "two direct"},
		{"extra block", labelled + block + block + block + "</div>", "two direct"},
		{"plain section", columns + "<section>" + p + "</section>" + block + "</div>", "direct div"},
		{"wrong label", labelled + p + block + "</div>", "direct div"},
		{"indirect warning", columns + "<div><article>" + warning + "</article></div>" + block + "</div>", "nesting"},
		{"panel in panel", columns + panel + block + "</div>", "nesting"},
		{"warning in warning", start + warning + "</section>", "nesting"},
		{"panel in warning", start + panel + "</section>", "nesting"},
		{"warning in label", labelled + block + warning + "</div>", "nesting"},
		{"label in panel", columns + label + block + "</div>", "nesting"},
		{"panel in label", labelled + panel + block + "</div>", "nesting"},
		{"label in label", labelled + block + label + "</div>", "nesting"},
		{"label in warning", start + label + "</section>", "nesting"},
		{"indirect label", columns + "<div>" + label + "</div>" + block + "</div>", "nesting"},
		{"indirect warning in label", labelled + block + "<div>" + warning + "</div></div>", "nesting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, seen, err := observeAuthored("bad.html", wrappedArticleHTML(warning+tc.markup))
			if err != nil || len(seen.hosts) < 2 {
				t.Fatalf("load: %v, hosts %d", err, len(seen.hosts))
			}
			got, err := seen.showcasePrefixes(doc)
			last := seen.hosts[len(seen.hosts)-1].Source
			if got != nil || err == nil || !strings.Contains(err.Error(), last.Name) ||
				!strings.Contains(err.Error(), last.Path) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("expected %q at %s and no prefixes, got %v, %v", tc.reason, last.Path, got, err)
			}
		})
	}
	t.Run("unmarked", func(t *testing.T) {
		doc, seen, err := observeAuthored("plain.html", strings.Replace(authoredWarningHTML, `data-tyse="admonition"`, "", 1))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := seen.showcasePrefixes(doc); err != nil || got != nil {
			t.Fatalf("unmarked section produced %v, %v", got, err)
		}
	})
	t.Run("document identity", func(t *testing.T) {
		_, seen, err := observeAuthored("warning.html", warning)
		if err != nil {
			t.Fatal(err)
		}
		other, _, err := observeAuthored("warning.html", warning)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := seen.showcasePrefixes(other); got != nil || !errors.Is(err, errAuthoredDocument) {
			t.Fatalf("foreign observations produced %v, %v", got, err)
		}
	})
	t.Run("root", func(t *testing.T) {
		doc, seen, err := observeAuthored("root.html", `<body data-tyse="columns">`+block+block+"</body>")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := seen.showcasePrefixes(doc); got != nil || err == nil || !strings.Contains(err.Error(), "root") {
			t.Fatalf("expected root diagnostic, got %v, %v", got, err)
		}
	})
	t.Run("participating children", func(t *testing.T) {
		const excluded = `<div style="display:none" data-tyse="unknown"></div>
			<template><p data-tyse="other">Hidden</p></template>
			<aside style="flow-into:notes" data-tyse="unknown"><p>Note</p></aside>`
		doc, seen, err := observeAuthored("children.html", wrappedArticleHTML(label+start+excluded+p+"</section>"))
		if err != nil || len(seen.hosts) != 2 || len(doc.Branches("notes")) != 1 {
			t.Fatalf("expected two hosts and one routed note: %v", err)
		}
		got, err := seen.showcasePrefixes(doc)
		if err != nil || len(got) != 1 || got[0].Host != seen.hosts[1].Source || got[0].Parent != (content.SourceRef{}) {
			t.Fatalf("expected a standalone heading: %v, %v", got, err)
		}
	})
}

func TestShowcaseAttributes(t *testing.T) {
	// HTML repair may drop repeated attributes. Exercise the check on the
	// independent source records supplied to the example client.
	for _, key := range []string{"data-tyse", "data-title", "data-gap"} {
		doc, seen, err := observeAuthored("attributes.html", authoredPrefix+authoredWarningSection+authoredColumnsDiv+"</body>")
		if err != nil {
			t.Fatal(err)
		}
		host := &seen.hosts[0]
		if key == "data-gap" {
			host = &seen.hosts[1]
		}
		for _, a := range host.Attributes {
			if a.Key == key {
				host.Attributes = append(host.Attributes, a)
				break
			}
		}
		if got, err := seen.showcasePrefixes(doc); got != nil || err == nil || !strings.Contains(err.Error(), "repeated "+key) {
			t.Fatalf("duplicate %s: %v, %v", key, got, err)
		}
	}
}
