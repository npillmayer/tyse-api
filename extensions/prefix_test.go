package extensions

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/signature"
)

func prefix(src content.SourceInfo) *content.TextRequest {
	return &content.TextRequest{
		Text: "Heading", Style: src.TextStyle, Origin: content.GeneratedOrigin{Name: "heading"},
	}
}

// Exercise the real prefix preflight and group order without a font backend.
type preparer struct {
	prefixes []content.SourceRef
	fail     error
}

type handle struct{ group content.Box }

func (*handle) Release() error                         { return nil }
func (*preparer) Preflight([]content.GroupInput) error { return nil }
func (b *preparer) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	if g.Generated.Valid() {
		b.prefixes = append(b.prefixes, g.Source)
		if len(b.prefixes) == 2 && b.fail != nil {
			return content.GroupPreparation{}, b.fail
		}
	}
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &handle{g.Group}}, nil
}

func TestPrefixes(t *testing.T) {
	const group = `<section data-call><p>A</p></section>`
	doc, seen := observe(t, "<main><article>"+group+`<div data-call>`+group+`<p></p></div></article>
		<article>`+group+"</article></main>")
	f := factory(t, signature.One("lead"), signature.One("body"))
	var request *content.TextRequest
	d, err := seen.Declare(t.Context(), doc, func(src content.SourceInfo) (Definition, error) {
		if src.Name == "div" {
			return Definition{Name: "panel", DirectChild: "group", Formatter: f}, nil
		}
		if request == nil {
			request = prefix(src)
		}
		return Definition{Name: "group", Producer: producer, Prefix: request, PrefixAttribute: "title"}, nil
	})
	if err != nil || len(d.calls) != 4 {
		t.Fatalf("expected four calls: %v", err)
	}
	first, panel, child, last := d.calls[0], d.calls[1], d.calls[2], d.calls[3]
	if panel.wrapper != first.wrapper || last.wrapper == first.wrapper || last.wrapper.outer != first.wrapper.outer ||
		child.wrapper != nil || child.parent != panel.host || child.host != panel.children[0] ||
		panel.slots.Count() != 2 || len(child.children) != 1 {
		t.Fatal("lost ancestry or counted a generated prefix as an input")
	}
	request.Text = "changed by application"
	d.Prefixes()[0].Text.Text = "changed by caller"
	prefixes := d.Prefixes()
	if len(prefixes) != 3 {
		t.Fatalf("got %d prefixes", len(prefixes))
	}
	for i, c := range []call{first, child, last} {
		q := prefixes[i]
		if q.Document != doc.SourceID() || q.Host != c.host || q.Parent != c.parent || q.Text.Text != "Heading" {
			t.Fatalf("prefix %d: %+v", i, q)
		}
	}

	fault := errors.New("unavailable glyph")
	backend := &preparer{fail: fault}
	_, _, err = content.PrepareWithPrefixes(doc, backend, prefixes...)
	var at *CallError
	var detail *content.PreparationError
	located := d.PreparationError(fmt.Errorf("prepare book: %w", err))
	if !errors.Is(located, fault) || !errors.As(located, &detail) || !errors.As(located, &at) ||
		at.Op != "prepare" || at.Name != "group" || at.Source != child.host || at.Attribute != "title" ||
		at.Slot != -1 || !strings.Contains(located.Error(), "book.html: "+child.host.Path+"@title") {
		t.Fatalf("expected failure at the second identical prefix: %v", located)
	}
	backend = &preparer{}
	_, session, err := content.PrepareWithPrefixes(doc, backend, d.Prefixes()...)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if len(backend.prefixes) != 3 || backend.prefixes[2] != last.host {
		t.Fatalf("prepared %v", backend.prefixes)
	}
	if d.PreparationError(nil) != nil || d.PreparationError(fault) != fault {
		t.Fatal("changed an unrelated failure")
	}
	unrelated := &content.PreparationError{Source: child.host, Generated: content.GeneratedOrigin{Name: "other"}, Err: fault}
	if d.PreparationError(unrelated) != unrelated {
		t.Fatal("attributed unrelated generated text to the prefix")
	}
}

func TestPrefixPreflight(t *testing.T) {
	doc, seen := observe(t, `<section data-call>Direct text</section>`)
	d, err := seen.Declare(t.Context(), doc, func(src content.SourceInfo) (Definition, error) {
		return Definition{Name: "group", Producer: producer, Prefix: prefix(src), PrefixAttribute: "title"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = content.PrepareWithPrefixes(doc, &preparer{}, d.Prefixes()...)
	var at *CallError
	if !errors.As(d.PreparationError(err), &at) || at.Source != seen.Hosts[0] || at.Attribute != "" {
		t.Fatalf("expected structural failure at host: %v", err)
	}
}
