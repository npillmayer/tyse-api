package extensions

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func checkArgument(t *testing.T, p *content.PreparedSnapshot, arg compose.Content, src content.SourceRef) content.Box {
	t.Helper()
	info, ok := arg.Info()
	box, valid := info.Root.Info()
	if !ok || !valid || arg.Empty() || info.Preparation != p.ID() || !p.Covers(info.Root) ||
		box.Tree != p.Document().Residual().Tree || box.Source != src {
		t.Fatalf("expected original prepared block at %s, got %+v", src.Path, box.Source)
	}
	return info.Root
}

func TestArgumentIdentity(t *testing.T) {
	html := panel("<p>C</p>" + section)
	j := prepareJob(t, html)
	d, p := j.Declarations, j.p
	other := prepareJob(t, html).p
	if got, err := d.extract(t.Context(), other); got != nil || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatalf("foreign load returned %d calls, %v", len(got), err)
	}
	// Another preparation of the same document even covers the same
	// boxes. An item issued by it still belongs to a different snapshot.
	second, _, _ := prepareDocument(t, p.Document(), d.Prefixes())
	main := p.Document().Residual()
	body, err := compose.NewContent(second, main.Root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := body.Items()
	if err != nil || len(items) != 1 {
		t.Fatalf("expected one panel: %v", err)
	}
	if got, err := wholeBlock(p, main.Tree, items[0], 0, d.calls[0].host); got.Valid() || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatalf("accepted item from another preparation: %v", err)
	}

	for _, tc := range []struct {
		name   string
		change func(*Declarations)
	}{
		{"duplicate", func(q *Declarations) { q.calls = append(q.calls, q.calls[1]) }},
		{"unconsumed", func(q *Declarations) { q.calls[1].host.Path += "/other" }},
		{"foreign parent", func(q *Declarations) { q.calls[1].parent.Path += "/other" }},
		{"missing parent definition", func(q *Declarations) { q.calls[0].def = Definition{} }},
		{"missing child definition", func(q *Declarations) { q.calls[1].def = Definition{} }},
		{"wrong child definition", func(q *Declarations) { q.calls[1].def.Name = "other" }},
		{"no child permission", func(q *Declarations) { q.calls[0].def.DirectChild = "" }},
		{"swapped slots", func(q *Declarations) { slices.Reverse(q.calls[0].children) }},
		{"missing input", func(q *Declarations) { q.calls[0].children = append(q.calls[0].children, q.calls[1].host) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := d
			bad.calls = slices.Clone(d.calls)
			bad.calls[0].children = slices.Clone(d.calls[0].children)
			tc.change(&bad)
			got, err := bad.extract(t.Context(), p)
			var located *CallError
			if got != nil || !errors.As(err, &located) || located.Op != "extract" {
				t.Fatalf("got %d calls, %v", len(got), err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := d.extract(ctx, p); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled extraction: %d calls, %v", len(got), err)
	}
	if got, err := d.extract(t.Context(), p); err != nil || len(got) != 2 {
		t.Fatalf("retry: %d calls, %v", len(got), err)
	}
}

func TestWrappedExtraction(t *testing.T) {
	host := panel("<p>A</p><p>B</p>")
	// Only the paths to the two calls are needed. The ordinary subtree
	// between them has its own descendants and occupies one slot.
	const unrelated = "<div><div>Mixed<p>Ordinary</p></div></div>"
	html := "<main><article>" + host + unrelated + host + "</article></main>"
	j := prepareJob(t, html)
	d, p := j.Declarations, j.p
	body, err := compose.NewContent(p, p.Document().Residual().Root)
	if err != nil || len(d.calls) != 2 {
		t.Fatal("expected two document hosts", err)
	}
	walk := blockWalk{prepared: p, tree: p.Document().Residual().Tree, body: body, indexes: make(map[*sourceScope]blockIndex)}
	for i, c := range d.calls {
		host, slot, err := walk.child(t.Context(), c.wrapper, c.host)
		if err != nil || slot != 2*i || len(walk.indexes) != 3 {
			t.Fatalf("call %d at slot %d, indexed %d parents: %v", i, slot, len(walk.indexes), err)
		}
		checkArgument(t, p, host, c.host)
	}
	// Simulate a repeated normalized entry using the actual panel item.
	// Only the call requesting that source should see the ambiguity.
	c := d.calls[1]
	article, _, err := walk.child(t.Context(), c.wrapper.outer, c.wrapper.source)
	if err != nil {
		t.Fatal(err)
	}
	items, err := article.Items()
	if err != nil || len(items) != 3 {
		t.Fatalf("expected two panels around an ordinary div: %v", err)
	}
	walk.indexes[c.wrapper], err = indexBlocks(t.Context(), append(items, items[2]))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := walk.child(t.Context(), c.wrapper, d.calls[0].host); err != nil {
		t.Fatal(err)
	}
	if block, _, err := walk.child(t.Context(), c.wrapper, c.host); block.Valid() ||
		!errors.Is(err, content.ErrInvalidPreparation) || !strings.Contains(err.Error(), "slot 2") {
		t.Fatalf("accepted an ambiguous slot: %v", err)
	}
	batch, err := d.extract(t.Context(), p)
	if err != nil || len(batch) != 2 || batch[1].ordinal != 2 {
		t.Fatal("a fresh extraction retained the earlier index", err)
	}
}

func TestExtractBeforeProduction(t *testing.T) {
	for _, tc := range []struct {
		name, last string
		slot       int
	}{
		{"split ancestor", "<span>" + panel("<p>A</p>") + "</span>", -1},
		{"visible mixed text", panel("<p>A</p>Direct text<p>B</p>"), 1},
		{"trailing text", panel("<p>A</p><p>B</p>Trailing"), 2},
		{"inline child", panel(`<div style="display:inline">Inline</div><p>B</p>`), 0},
		{"collapsed child", panel(`<p>A</p><div style="display:inline"> </div>`), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := prepareJob(t, "<main><article>"+section+"</article><article>"+tc.last+"</article></main>")
			// A nil fitter would fail the first producer if production started early.
			b, err := j.Bind(t.Context(), j.p, j.s, nil)
			j.failed(t, b, err)
			var at *CallError
			if len(j.log.events) != 0 || !errors.As(err, &at) || at.Op != "extract" || at.Name != "panel" ||
				at.Source != j.calls[1].host || !strings.Contains(at.Source.Path, "article[2]") || at.Slot != tc.slot {
				t.Fatalf("expected a located extraction error on the last panel at slot %d: %+v, %v", tc.slot, at, j.log.events)
			}
			if tc.slot < 0 && !strings.Contains(err.Error(), "span[1]") || tc.slot >= 0 && !strings.Contains(err.Error(), "slot") {
				t.Fatalf("missing location in message: %v", err)
			}
		})
	}
}

func TestBindPreparation(t *testing.T) {
	html := panel("<p>First</p>") + section
	j := prepareJob(t, html)
	other := prepareJob(t, html)
	b, err := j.Bind(t.Context(), other.p, other.s, other.backend)
	j.failed(t, b, err)
	if !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		requests []content.ParagraphPrefix
	}{
		{"missing", nil}, {"different", j.Prefixes()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.requests) > 0 {
				tc.requests[0].Text.Text += "!"
			}
			p, s, f := prepareDocument(t, j.p.Document(), tc.requests)
			b, err := j.Bind(t.Context(), p, s, f)
			j.failed(t, b, err)
			var at *CallError
			if len(j.log.events) != 0 || !errors.Is(err, content.ErrInvalidPreparation) || !errors.As(err, &at) || at.Op != "extract" || at.Source != j.calls[1].host {
				t.Fatalf("expected a located prefix mismatch, got %v", err)
			}
		})
	}

	// No producer service will check the session for a formatter-only batch.
	j = prepareJob(t, panel("<p>A</p>"))
	p, _, _ := prepareDocument(t, j.p.Document(), nil)
	b, err = j.Bind(t.Context(), p, j.s, nil)
	j.failed(t, b, err)
	if len(j.log.events) != 0 || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatalf("mismatched session: %v, %v", j.log.events, err)
	}
}
