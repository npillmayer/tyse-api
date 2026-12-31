package integration_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
)

// Each formatter takes two required roles in source order. The factory
// holds the parsed gap for one occurrence. Only Bind constructs the callback.
type pairFactory struct {
	spec  signature.Spec
	gap   float32
	build func(float32) compose.ContainerFormatter
}

func (f pairFactory) Signature() signature.Spec { return f.spec }

func (f pairFactory) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	if !slots.Matches(f.spec) {
		return nil
	}
	// Two One roles always occupy Items[0] and Items[1], respectively.
	// The callbacks read those positions afresh on every trial.
	return f.build(f.gap)
}

type showcaseClient struct {
	doc               *content.Document
	columns, labelled pairFactory
	admonition        compose.ContentProducer
}

func newShowcaseClient(t *testing.T, doc *content.Document) showcaseClient {
	t.Helper()
	pair := func(first, second string, build func(float32) compose.ContainerFormatter) pairFactory {
		t.Helper()
		spec, err := signature.New(signature.One(first), signature.One(second))
		if err != nil {
			t.Fatal(err)
		}
		return pairFactory{spec: spec, build: build}
	}
	return showcaseClient{
		doc:     doc,
		columns: pair("left", "right", equalColumns),
		labelled: pair("label", "description", func(gap float32) compose.ContainerFormatter {
			return LabelledBlock{Gap: gap}
		}),
		admonition: compose.ProducerFunc(composeAdmonition),
	}
}

// The observer keeps extra source facts for the independent controls.
// Declare needs only identities and supplies fresh facts to the resolver.
func (c showcaseClient) declare(ctx context.Context, seen authoredObservation) (extensions.Declarations, error) {
	observations := extensions.Observations{Document: seen.document}
	for _, src := range seen.hosts {
		observations.Hosts = append(observations.Hosts, src.Source)
	}
	return observations.Declare(ctx, c.doc, c.resolve)
}

// The client owns the HTML vocabulary. Declare checks nesting and formatter
// arity and assigns the host and parent of each generated paragraph.
func (c showcaseClient) resolve(src content.SourceInfo) (extensions.Definition, error) {
	name, err := showcaseAttribute(src, "data-tyse")
	def := extensions.Definition{Name: name, Attribute: "data-tyse"}
	if err != nil {
		return def, err
	}
	childTag := "div"
	switch name {
	case "admonition":
		if src.Name != "section" {
			return def, fmt.Errorf("expected a section")
		}
		title, err := admonitionTitle(src)
		if err != nil {
			return def, &extensions.AttributeError{Attribute: "data-title", Err: err}
		}
		def.Producer = c.admonition
		def.Prefix, def.PrefixAttribute = title, "data-title"
		childTag = "p"
	case "columns", "labelled":
		if src.Name != "div" {
			return def, fmt.Errorf("expected a div")
		}
		gap, err := blockGap(src)
		if err != nil {
			return def, &extensions.AttributeError{Attribute: "data-gap", Err: err}
		}
		factory := c.labelled
		if name == "columns" {
			factory = c.columns
			def.DirectChild = "admonition"
		}
		factory.gap = gap
		def.Formatter = factory
	default:
		return def, fmt.Errorf("unknown data-tyse value %q", name)
	}

	children, err := authoredChildren(c.doc, src)
	if err != nil {
		return def, err
	}
	if def.Producer != nil && len(children) == 0 {
		return def, fmt.Errorf("expected at least one direct p")
	}
	for _, child := range children {
		// Marked children get their own host and nesting checks in source order.
		if _, marked := authoredAttribute(child, "data-tyse"); !marked && child.Name != childTag {
			return def, fmt.Errorf("expected a direct %s at %s", childTag, child.Source.Path)
		}
	}
	return def, nil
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

// Both examples use decimal integers in CSS pixels. Check the upper
// bound before converting back because rounding can carry into 2^64.
func blockGap(src content.SourceInfo) (float32, error) {
	raw, err := showcaseAttribute(src, "data-gap")
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: data-gap: %w", src.Source.Path, err)
	}
	gap := float32(n)
	if gap >= 1<<64 || uint64(gap) != n {
		return 0, fmt.Errorf("%s: data-gap %q loses precision in float32: %w", src.Source.Path, raw, strconv.ErrRange)
	}
	return gap, nil
}

func TestShowcaseSignatures(t *testing.T) {
	client := newShowcaseClient(t, nil)
	for _, tc := range []struct {
		factory       extensions.FormatterFactory
		first, second string
	}{
		{client.columns, "left", "right"},
		{client.labelled, "label", "description"},
	} {
		slots, err := tc.factory.Signature().Bind(2)
		if err != nil {
			t.Fatal(err)
		}
		for i, name := range []string{tc.first, tc.second} {
			if start, end, ok := slots.Range(name); !ok || start != i || end != i+1 {
				t.Fatalf("expected %q at slot %d, got [%d,%d), found %t", name, i, start, end, ok)
			}
		}

		// The same two occupied positions can come from an incompatible
		// definition. Check cardinality as well as ordered role names.
		for _, roles := range [][]signature.Role{
			{signature.One(tc.first), signature.Optional(tc.second)},
			{signature.One(tc.second), signature.One(tc.first)},
		} {
			other, err := signature.New(roles...)
			if err != nil {
				t.Fatal(err)
			}
			wrong, err := other.Bind(2)
			if err != nil || tc.factory.NewFormatter(wrong) != nil {
				t.Fatalf("%s/%s accepted incompatible slots: %v", tc.first, tc.second, err)
			}
		}
	}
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
		{"missing block", columns + block + "</div>", "missing input"},
		{"extra block", labelled + block + block + block + "</div>", "surplus input"},
		{"plain section", columns + "<section>" + p + "</section>" + block + "</div>", "direct div"},
		{"wrong label", labelled + p + block + "</div>", "direct div"},
		{"indirect warning", columns + "<div><article>" + warning + "</article></div>" + block + "</div>", "nesting"},
		{"panel in panel", columns + panel + block + "</div>", "nesting"},
		{"warning in warning", start + warning + "</section>", "nesting"},
		{"panel in warning", start + panel + "</section>", "nesting"},
		{"warning in label", labelled + block + warning + "</div>", "nesting"},
		{"nesting before title", labelled + block + strings.Replace(warning, "Note", "", 1) + "</div>", "nesting"},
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
			got, err := newShowcaseClient(t, doc).declare(t.Context(), seen)
			last := seen.hosts[len(seen.hosts)-1].Source
			var failure *extensions.CallError
			if !got.Empty() || len(got.Prefixes()) != 0 || !errors.As(err, &failure) ||
				failure.Op != "declare" || failure.Source != last || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("expected %q at %s and no declarations, got %v, %v", tc.reason, last.Path, got, err)
			}
			attr := "data-tyse"
			switch tc.name {
			case "missing title", "blank title", "preformatted":
				attr = "data-title"
			case "gap", "label gap":
				attr = "data-gap"
			case "missing block", "extra block":
				want := signature.ArityError{Slot: 1, Role: "right"}
				if tc.name == "extra block" {
					want = signature.ArityError{Slot: 2}
				}
				var arity *signature.ArityError
				if !errors.As(err, &arity) || *arity != want || failure.Slot != want.Slot {
					t.Fatalf("expected %v, got %v", &want, err)
				}
			}
			if failure.Attribute != attr {
				t.Fatalf("expected error at %s, got %v", attr, err)
			}
		})
	}
	t.Run("unmarked", func(t *testing.T) {
		doc, seen, err := observeAuthored("plain.html", strings.Replace(authoredWarningHTML, `data-tyse="admonition"`, "", 1))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := newShowcaseClient(t, doc).declare(t.Context(), seen); err != nil || !got.Empty() || got.Prefixes() != nil {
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
		if got, err := newShowcaseClient(t, other).declare(t.Context(), seen); !got.Empty() || err == nil || !strings.Contains(err.Error(), "original document") {
			t.Fatalf("foreign observations produced %v, %v", got, err)
		}
	})
	t.Run("root", func(t *testing.T) {
		doc, seen, err := observeAuthored("root.html", `<body data-tyse="columns">`+block+block+"</body>")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := newShowcaseClient(t, doc).declare(t.Context(), seen); !got.Empty() || err == nil || !strings.Contains(err.Error(), "root") {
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
		calls, err := newShowcaseClient(t, doc).declare(t.Context(), seen)
		got := calls.Prefixes()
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
		if got, err := newShowcaseClient(t, doc).resolve(*host); err == nil || !strings.Contains(err.Error(), "repeated "+key) {
			t.Fatalf("duplicate %s: %v, %v", key, got, err)
		}
	}
}
