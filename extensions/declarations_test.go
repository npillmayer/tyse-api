package extensions

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/signature"
)

// Only the test application knows the marker spelling. Keep the ordinary
// children intact for preparation.
func observe(t *testing.T, body string) (*content.Document, Observations) {
	t.Helper()
	var seen Observations
	doc, err := content.Load(strings.NewReader("<body>"+body+"</body>"), content.LoadOptions{
		SourceName: "book.html",
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			for _, a := range src.Attributes {
				if a.Key == "data-call" {
					seen.Hosts = append(seen.Hosts, src.Source)
				}
			}
			return layout.Box{}, false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	seen.Document = doc.SourceID()
	return doc, seen
}

type testFactory struct{ spec signature.Spec }

func factory(t *testing.T, roles ...signature.Role) *testFactory {
	t.Helper()
	spec, err := signature.New(roles...)
	if err != nil {
		t.Fatal(err)
	}
	return &testFactory{spec}
}

func (f *testFactory) Signature() signature.Spec { return f.spec }
func (*testFactory) NewFormatter(signature.Slots) compose.ContainerFormatter {
	panic("formatter constructed during declaration")
}

var producer = compose.ProducerFunc(func(compose.ProduceRequest) (compose.Content, error) {
	panic("producer invoked during declaration")
})

func checkFailure(t *testing.T, d Declarations, err error) *CallError {
	t.Helper()
	var at *CallError
	if !errors.As(err, &at) || at.Op != "declare" || at.Err == nil {
		t.Fatalf("expected a located declaration error, got %v", err)
	}
	if !d.Empty() || d.document.Valid() || d.Prefixes() != nil {
		t.Fatalf("partial declarations on failure: %v", err)
	}
	return at
}

func TestDeclareSlots(t *testing.T) {
	doc, seen := observe(t, `<main><article>
		<section data-call><h2>Title</h2><p></p><p style="display:none">Hidden</p>
		<p><a href="#n" data-flow-anchor>Note</a></p>
		<aside id="n" style="flow-into:notes">Note</aside><p>Last</p></section>
		<section data-call><h2>Title</h2>Direct text<p>Only</p></section>
		</article></main>`)
	if len(doc.Branches("notes")) != 1 {
		t.Fatal("expected a routed child")
	}
	f := factory(t, signature.One("heading"), signature.OneOrMore("entries"))
	d, err := seen.Declare(t.Context(), doc, func(src content.SourceInfo) (Definition, error) {
		// Editing the resolver's copy must not affect source validation.
		clear(src.Children)
		return Definition{Name: "list", Formatter: f}, nil
	})
	if err != nil || len(d.calls) != 2 || d.document != doc.SourceID() || d.Prefixes() != nil {
		t.Fatalf("expected two lists: %v", err)
	}
	for i, count := range []int{4, 2} {
		c := d.calls[i]
		if c.def.Formatter != f || c.host != seen.Hosts[i] || len(c.children) != count || c.slots.Count() != count {
			t.Fatalf("list %d: got %d children and %d slots", i, len(c.children), c.slots.Count())
		}
		if start, end, ok := c.slots.Range("entries"); !ok || start != 1 || end != count {
			t.Errorf("list %d: entries [%d,%d), found %t", i, start, end, ok)
		}
	}
	first := d.calls[0]
	if first.wrapper == nil || first.wrapper.outer == nil || first.wrapper != d.calls[1].wrapper {
		t.Fatal("lost shared article and main wrappers")
	}
	for i, path := range []string{"/h2[1]", "/p[1]", "/p[3]", "/p[4]"} {
		if first.children[i].Path != first.host.Path+path {
			t.Errorf("slot %d: %s", i, first.children[i].Path)
		}
	}
}

func TestDeclarationOrder(t *testing.T) {
	f := factory(t, signature.One("term"), signature.One("definition"))
	for _, tc := range []struct {
		name, body, missing string
		slot                int
	}{
		{"missing", "<p>A</p><p style='display:none'>B</p>", "definition", 1},
		{"surplus", "<p>A</p><p>B</p><p>C</p>", "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, seen := observe(t, `<article data-call><p>A</p></article><div data-call>`+tc.body+`</div><aside data-call></aside>`)
			var visited []content.SourceRef
			d, err := seen.Declare(t.Context(), doc, func(src content.SourceInfo) (Definition, error) {
				visited = append(visited, src.Source)
				switch src.Name {
				case "article":
					return Definition{Name: "lead", Producer: producer, Prefix: prefix(src)}, nil
				case "div":
					return Definition{Name: "entry", Attribute: "data-call", Formatter: f}, nil
				}
				return Definition{}, errors.New("later unknown name")
			})
			at := checkFailure(t, d, err)
			var count *signature.ArityError
			if !slices.Equal(visited, seen.Hosts[:2]) || at.Source != seen.Hosts[1] || at.Name != "entry" ||
				at.Slot != tc.slot || !errors.As(err, &count) || count.Role != tc.missing {
				t.Fatalf("visited %v, got %v", visited, err)
			}
		})
	}
}

func TestEmptyArrangement(t *testing.T) {
	doc, seen := observe(t, `<div data-call><p style="display:none">Hidden</p></div>`)
	f := factory(t, signature.ZeroOrMore("blocks"))
	d, err := seen.Declare(t.Context(), doc, func(content.SourceInfo) (Definition, error) {
		return Definition{Name: "list", Formatter: f}, nil
	})
	if at := checkFailure(t, d, err); at.Slot != -1 || !strings.Contains(err.Error(), "at least one") {
		t.Fatal(err)
	}
}

func TestObservationScope(t *testing.T) {
	const html = `<main><article><section data-call><p>A</p></section></article>
		<article><section data-call><p>B</p></section></article></main>`
	doc, seen := observe(t, html)
	other, foreign := observe(t, html)
	resolve := func(content.SourceInfo) (Definition, error) {
		return Definition{Name: "plain", Producer: producer}, nil
	}
	if !slices.Equal(seen.Hosts, foreign.Hosts) || seen.Document == foreign.Document {
		t.Fatal("expected equal local references in distinct loads")
	}
	if d, err := seen.Declare(t.Context(), other, resolve); err == nil || !d.Empty() {
		t.Fatal("accepted a different load of the same HTML")
	}
	if _, err := seen.Declare(t.Context(), doc, nil); err == nil {
		t.Fatal("accepted a missing resolver")
	}
	empty := Observations{Document: doc.SourceID()}
	if d, err := empty.Declare(t.Context(), doc, nil); err != nil || !d.Empty() || d.Prefixes() != nil {
		t.Fatalf("empty batch: %v", err)
	}

	root, _ := doc.Residual().Root.Info()
	a, b := seen.Hosts[0], seen.Hosts[1]
	bad := a
	bad.Path += "/other"
	for _, tc := range []struct {
		name string
		refs []content.SourceRef
	}{
		{"duplicate", []content.SourceRef{a, a}},
		{"reversed", []content.SourceRef{b, a}},
		{"root", []content.SourceRef{root.Source}},
		{"forged", []content.SourceRef{bad}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := Observations{Document: seen.Document, Hosts: tc.refs}
			d, err := obs.Declare(t.Context(), doc, resolve)
			checkFailure(t, d, err)
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d, err := seen.Declare(ctx, doc, func(src content.SourceInfo) (Definition, error) {
		cancel()
		return resolve(src)
	})
	if !errors.Is(err, context.Canceled) || !d.Empty() {
		t.Fatalf("cancellation: %v", err)
	}
	if _, err := seen.Declare(ctx, doc, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before resolution, got %v", err)
	}
	if d, err := seen.Declare(t.Context(), doc, resolve); err != nil || d.Empty() || d.Prefixes() != nil {
		t.Fatalf("retry without prefix: %v", err)
	}
}

func TestExcludedHosts(t *testing.T) {
	doc, seen := observe(t, `<section data-call>Text<p style="display:none">Hidden</p><p><a href="#n" data-flow-anchor>Note</a></p><aside id="n" style="flow-into:notes">Note</aside></section>`)
	host, _ := doc.NodeSource(seen.Hosts[0].NodeID)
	for _, i := range []int{0, 1, 3} {
		child, _ := doc.NodeSource(host.Children[i])
		obs := Observations{Document: doc.SourceID(), Hosts: []content.SourceRef{child.Source}}
		d, err := obs.Declare(t.Context(), doc, func(content.SourceInfo) (Definition, error) {
			t.Fatal("resolver called for an excluded source")
			return Definition{}, nil
		})
		if at := checkFailure(t, d, err); at.Source != child.Source || !strings.Contains(err.Error(), "main-flow") {
			t.Fatalf("expected a main-flow error at %s: %v", child.Source.Path, err)
		}
	}
}

func TestResolverFailure(t *testing.T) {
	doc, seen := observe(t, `<div data-call><p>A</p></div>`)
	cause := errors.New("bad application attribute")
	d, err := seen.Declare(t.Context(), doc, func(content.SourceInfo) (Definition, error) {
		return Definition{Name: "entry", Attribute: "data-style"}, cause
	})
	if at := checkFailure(t, d, err); at.Source != seen.Hosts[0] || at.Attribute != "data-style" ||
		at.Name != "entry" || !errors.Is(err, cause) {
		t.Fatalf("lost resolver diagnostic: %v", err)
	}
}

// A name must resolve before we can check the child's position. Once it
// resolves, an invalid attribute must not hide an illegal nesting.
func TestDeclarationErrorOrder(t *testing.T) {
	f := factory(t, signature.One("body"))
	bad := errors.New("bad child attribute")
	disabled := errors.New("disabled child")
	for _, tc := range []struct {
		name, body, attribute string
		failure, want         error
	}{
		{"disabled", "<article><section data-call></section></article>", "data-call", disabled, disabled},
		{"indirect", "<article><section data-call></section></article>", "data-call", bad, nil},
		{"permitted", "<section data-call></section>", "data-title", bad, bad},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, seen := observe(t, "<div data-call>"+tc.body+"</div><aside data-call></aside>")
			d, err := seen.Declare(t.Context(), doc, func(src content.SourceInfo) (Definition, error) {
				switch src.Name {
				case "div":
					return Definition{Name: "panel", DirectChild: "group", Formatter: f}, nil
				case "section":
					def := Definition{Name: "group", Attribute: "data-call"}
					if tc.failure == disabled {
						return def, disabled
					}
					return def, &AttributeError{Attribute: "data-title", Err: bad}
				default:
					t.Fatal("resolved a later occurrence")
					return Definition{}, nil
				}
			})
			at := checkFailure(t, d, err)
			if at.Source != seen.Hosts[1] || at.Name != "group" || at.Attribute != tc.attribute ||
				tc.want == nil && !strings.Contains(err.Error(), "direct child") ||
				tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("wrong precedence: %v", err)
			}
		})
	}
}

func TestDefinitionChecks(t *testing.T) {
	doc, seen := observe(t, `<div data-call><p>A</p></div>`)
	f := factory(t, signature.One("body"))
	for _, tc := range []struct {
		name string
		def  Definition
	}{
		{"blank", Definition{Name: " ", Producer: producer}},
		{"neither", Definition{Name: "x"}},
		{"both", Definition{Name: "x", Formatter: f, Producer: producer}},
		{"nil producer", Definition{Name: "x", Producer: compose.ProducerFunc(nil)}},
		{"nil factory", Definition{Name: "x", Formatter: (*testFactory)(nil)}},
		{"invalid signature", Definition{Name: "x", Formatter: &testFactory{}}},
		{"producer with child", Definition{Name: "x", Producer: producer, DirectChild: "y"}},
		{"formatter with prefix", Definition{Name: "x", Formatter: f, Prefix: &content.TextRequest{}}},
		{"orphan attribute", Definition{Name: "x", Producer: producer, PrefixAttribute: "title"}},
		{"recursive", Definition{Name: "x", Formatter: f, DirectChild: "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := seen.Declare(t.Context(), doc, func(content.SourceInfo) (Definition, error) {
				return tc.def, nil
			})
			checkFailure(t, d, err)
		})
	}
}

func TestNesting(t *testing.T) {
	f := factory(t, signature.One("body"))
	for _, tc := range []struct {
		name    string
		parent  Definition
		child   Definition
		wrapped bool
	}{
		{"forbidden", Definition{Name: "panel", Formatter: f}, Definition{Name: "group", Producer: producer}, false},
		{"wrong name", Definition{Name: "panel", Formatter: f, DirectChild: "group"}, Definition{Name: "other", Producer: producer}, false},
		{"formatter child", Definition{Name: "panel", Formatter: f, DirectChild: "group"}, Definition{Name: "group", Formatter: f}, false},
		{"nested producer", Definition{Name: "outer", Producer: producer}, Definition{Name: "inner", Producer: producer}, false},
		{"indirect", Definition{Name: "panel", Formatter: f, DirectChild: "group"}, Definition{Name: "group", Producer: producer}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child := `<section data-call><p>A</p></section>`
			if tc.wrapped {
				child = "<article>" + child + "</article>"
			}
			doc, seen := observe(t, `<main><div data-call>`+child+`</div></main>`)
			d, err := seen.Declare(t.Context(), doc, func(src content.SourceInfo) (Definition, error) {
				if src.Name == "div" {
					return tc.parent, nil
				}
				return tc.child, nil
			})
			if at := checkFailure(t, d, err); at.Source != seen.Hosts[1] || !strings.Contains(err.Error(), "direct child") {
				t.Fatal(err)
			}
		})
	}
}
