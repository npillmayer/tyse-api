package integration_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// One document warning and two identical sibling panels share the article.
// Each panel's first child has exactly the same markup as the document warning.
type wrappedArticle struct {
	columnsDocument
	article compose.Content
	single  authoredProduction
	panels  [2]warningColumnFixture
	sources authoredSources
}

// The fixture knows the normalized slot of each block. Only the application
// follows these slots. Producers and formatters receive the resulting handles.
func wrappedBlock(t *testing.T, parent compose.Content, slot int) compose.Content {
	t.Helper()
	items, err := parent.Items()
	if err != nil || slot >= len(items) {
		t.Fatalf("missing block %d among %d items: %v", slot, len(items), err)
	}
	item := items[slot]
	info, ok := item.Info()
	if !ok || info.Kind != compose.BlockItem || info.Ordinal != slot || info.Continued {
		t.Fatalf("expected a whole block at slot %d", slot)
	}
	block, err := item.Content()
	got, ok := block.Info()
	if err != nil || !ok || got.Root != info.Box {
		t.Fatalf("extraction lost block %d: %v", slot, err)
	}
	return block
}

// The two ordinary ancestors leave a six-pixel inset on each side.
func wrappedArticleHTML(middle string) string {
	return authoredPrefix + `<main style="padding:2px"><article style="padding:3px;border:1px solid blue">
  <p style="color:#315958">A</p>
  ` + middle + `
  <p style="color:#315958">B</p>
</article></main></body>`
}

func openWrappedDocument(t *testing.T) columnsDocument {
	t.Helper()
	story := columnsWarningStory(false, false)
	panel := strings.TrimSuffix(strings.TrimPrefix(story.html, authoredPrefix), "</body>")
	markup := wrappedArticleHTML(authoredWarningSection + "\n" + panel + "\n" + panel)
	doc, seen, err := observeAuthored("wrapped.html", markup)
	if err != nil || len(seen.hosts) != 5 {
		t.Fatalf("expected a warning and two panel/child pairs: %v", err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	first, err := admonitionPrefix(seen.document, seen.hosts[0])
	if err != nil {
		t.Fatal(err)
	}
	// The article is an ordinary ancestor. Only a panel qualifies Parent.
	prefixes := []content.ParagraphPrefix{first}
	for i := 1; i < len(seen.hosts); i += 2 {
		pair := seen
		pair.hosts = seen.hosts[i : i+2]
		q, err := columnWarningPrefix(pair)
		if err != nil {
			t.Fatal(err)
		}
		prefixes = append(prefixes, q)
	}
	run := prepareAuthoredContent(t, doc, prefixes...)
	run.plan = plan
	return openColumnsDocument(t, run, seen)
}

func prepareWrappedArticle(t *testing.T) wrappedArticle {
	t.Helper()
	d := openWrappedDocument(t)
	run, seen := d.run, d.seen
	before := d.counts()
	root, err := compose.NewContent(run.prepared, run.doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	main := wrappedBlock(t, root, 0)
	article := wrappedBlock(t, main, 0)
	host := func(slot int, src content.SourceInfo) authoredHost {
		block := wrappedBlock(t, article, slot)
		info, _ := block.Info()
		box, ok := info.Root.Info()
		if !ok || box.Source != src.Source || info.Preparation != run.prepared.ID() {
			t.Fatalf("article slot %d lost the observed host", slot)
		}
		return authoredHost{src, block, run.prepared}
	}
	section := host(1, seen.hosts[0])
	args, err := section.arguments()
	if err != nil {
		t.Fatal(err)
	}
	occurrence, err := newAuthoredProducer(section, args)
	if err != nil {
		t.Fatal(err)
	}
	a := wrappedArticle{columnsDocument: d, article: article,
		single: authoredProduction{run, []authoredProducer{occurrence}}}
	for i := range a.panels {
		panel := host(2+i, seen.hosts[1+2*i])
		f, err := d.warningChildren(panel, seen.hosts[2+2*i])
		if err != nil {
			t.Fatal(err)
		}
		a.panels[i] = f
	}
	a.identifyParagraphs(t)
	d.checkCalls(t, "wrapped extraction", before)
	return a
}

// Check each heading against its section. Limit the independent column
// controls to that panel's own sources, even when both panels look alike.
func (a *wrappedArticle) identifyParagraphs(t *testing.T) {
	t.Helper()
	run := a.run
	groups := run.doc.Groups(run.doc.Residual().Tree)
	all := run.prepared.Groups()
	if len(groups) != 13 || len(all) != 16 {
		t.Fatal("expected 13 authored paragraphs followed by three headings")
	}
	roles := []string{"A", "P1", "P2", "P3", "P1", "P2", "P3", "R", "P1", "P2", "P3", "R", "B"}
	article, _ := a.article.Info()
	a.sources = authoredHostSources(t, run, article.Root.SourceIdentity(), groups, roles)
	sections := []authoredHost{a.single.occurrences[0].host, a.panels[0].section, a.panels[1].section}
	for i, section := range sections {
		info, _ := section.block.Info()
		h, ok := run.prepared.Input(all[len(groups)+i].Group)
		if !ok || !h.Generated.Valid() || h.Generated.Template != info.Root.SourceIdentity() ||
			h.Source != section.src.Source || h.Text != "Warning" {
			t.Fatalf("wrong heading for warning %d", i)
		}
		id := h.Group.SourceIdentity()
		a.sources.groups[id] = authoredPageGroup{"H", h}
		if i > 0 {
			panel := &a.panels[i-1]
			host, _ := panel.host.block.Info()
			start := 4 * i // after A and the standalone P1–P3, then four groups per panel
			panel.sources = authoredHostSources(t, run, host.Root.SourceIdentity(), groups[start:start+4], roles[start:start+4])
			panel.sources.groups[id] = a.sources.groups[id]
		}
	}
}

func TestWrappedArticleHandles(t *testing.T) {
	a := prepareWrappedArticle(t)
	f, sibling := a.panels[0], a.panels[1]
	w := f.produceWarning(t)
	other := sibling.produceWarning(t)
	before := a.counts()
	again := wrappedBlock(t, a.article, 2)
	original, _ := f.host.block.Info()
	fresh, _ := again.Info()
	if original != fresh || again == f.host.block {
		t.Fatal("expected independent handles to the same panel")
	}
	reextracted := wrappedBlock(t, again, 1)
	right, _ := f.right.Info()
	rebuilt, err := compose.NewContent(a.run.prepared, right.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		left, right compose.Content
	}{
		{"sibling warning", other, f.right},
		{"sibling right", w, sibling.right},
		{"second extraction", w, reextracted},
		{"reconstructed right", w, rebuilt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := compose.NewContainer("columns", tc.left, tc.right)
			if err != nil {
				t.Fatal(err)
			}
			if in, err := c.BindInterior(f.host.block); in.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
				t.Fatalf("accepted a child from outside this panel extraction: %v", err)
			}
		})
	}
	// The original handles remain usable after all rejected substitutions.
	p := f.program(t, w)
	a.checkCalls(t, "wrapped handle checks", before)

	// Even a complete child of the right size needs to come from this
	// formatter invocation. Reuse the left track from an earlier fit.
	pair := p.pairs[0]
	policy := &substituteWarning{TwoColumns: pair.binding.Callback.(TwoColumns)}
	var stale compose.Box
	pair.binding.Callback = compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		row, err := policy.Compose(r)
		if err != nil || !stale.Valid() {
			return row, err
		}
		parts := row.Children()
		return compose.HBox(stale, parts[1].Box, parts[2].Box)
	})
	e := openDocumentColumns(t, pair)
	reject := func(cause error) {
		t.Helper()
		all, err := p.fit(t.Context(), e, content.FitRequest{Width: 848, Complete: true})
		if all != nil {
			t.Fatal("invalid formatter published a selection")
		}
		checkWarningFailure(t, pair, err, cause, content.StageFitting)
		if !errors.Is(policy.layouts.Check(), compose.ErrExpiredInvocation) {
			t.Fatal("failed trial retained its layout service")
		}
	}
	policy.substitute = other
	reject(compose.ErrUnadmittedContent)
	policy.substitute = compose.Content{}
	row := f.selectedColumnInterior(t, p.complete(t, e, 848))
	stale = row.Children()[0].Box
	reject(content.ErrIncompleteComposition)
	stale = compose.Box{}
	f.selectedColumnInterior(t, p.complete(t, e, 848))
}
