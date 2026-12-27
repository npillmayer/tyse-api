package integration_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
)

// Before normalization is inspected, declare just the title of W. C
// qualifies its location and supplies neither text nor heading style.
func columnWarningPrefix(seen authoredObservation) (content.ParagraphPrefix, error) {
	i, section, err := seen.warningPair()
	if err != nil {
		return content.ParagraphPrefix{}, err
	}
	q, err := admonitionPrefix(seen.document, section)
	if err != nil {
		return content.ParagraphPrefix{}, err
	}
	q.Parent = seen.hosts[i].Source
	return q, nil
}

func preparePrefixedWarningColumns(t *testing.T, story authoredStory) warningColumnFixture {
	t.Helper()
	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	spans, stops := plan.Spans(), plan.Boundaries()
	original := doc.Groups(doc.Residual().Tree)
	q, err := columnWarningPrefix(seen)
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthoredContent(t, doc, q)
	run.plan = plan
	p := run.prepared
	all := p.Groups()
	if !plan.Matches(p.Document()) || !reflect.DeepEqual(plan.Spans(), spans) || !reflect.DeepEqual(plan.Boundaries(), stops) ||
		!reflect.DeepEqual(original, doc.Groups(doc.Residual().Tree)) {
		t.Fatal("preparing the child heading changed the planned document")
	}
	if len(original) != len(story.text) || len(all) != len(original)+1 || !reflect.DeepEqual(all[:len(original)], original) ||
		run.preparer.preflights != 1 || len(run.preparer.groups) != len(all) {
		t.Fatalf("expected one preflight and %d authored groups followed by H", len(story.text))
	}
	for i, g := range all {
		if run.preparer.groups[i] != g.Group {
			t.Fatalf("group %d prepared out of order", i)
		}
	}

	f := openColumnsDocument(t, run, seen).checkWarningArguments(t, story)
	outer, _ := f.host.block.Info()
	section, _ := f.section.block.Info()
	if _, ok := p.Prefix(outer.Root); ok || q.Parent != f.host.src.Source || q.Host != f.section.src.Source {
		t.Fatal("expected a prefix on W alone")
	}
	h := checkAdmonitionHeading(t, p, f.section)
	f.sources.groups[h.Group.SourceIdentity()] = authoredPageGroup{"H", h}
	if len(h.Events) != 0 || h.Generated.Template == outer.Root.SourceIdentity() {
		t.Fatal("heading acquired a source event or the outer template")
	}
	children, err := p.Children(section.Root, content.FitContinuation{})
	if err != nil || len(children) != 3 {
		t.Fatalf("expected P1, P2, P3 in W: %v", err)
	}
	for i, c := range children {
		arg, _ := f.paragraphs[i].Info()
		if c.Box != arg.Root || c.Ordinal != i || c.Continued {
			t.Fatalf("heading displaced P%d", i+1)
		}
	}
	return f
}

func TestColumnsWarningPrefix(t *testing.T) {
	for _, tc := range []struct {
		name        string
		surrounding bool
	}{{"panel", false}, {"surrounding", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := preparePrefixedWarningColumns(t, columnsWarningStory(false, tc.surrounding))
			before := f.counts()
			// Even with the heading prepared, ordinary layout must reproduce
			// the raw HTML control at both line measures.
			for _, ref := range warningTracks(false) {
				direct := f.directWarning(t, f.section.block, ref)
				f.checkWarningStack(t, direct, tc.surrounding)
			}
			after := f.counts()
			if after.preflights != before.preflights || after.preparations != before.preparations || after.fits <= before.fits {
				t.Fatalf("unexpected preparation or fitting calls: %+v to %+v", before, after)
			}
			if err := f.service.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.run.session.Close(); err != nil {
				t.Fatal(err)
			}
			checkAdmonitionHeading(t, f.run.prepared, f.section)
			t.Logf("one preflight, %d preparations including H, three authored arguments, two unbound widths", after.preparations)
		})
	}
}

// Fail only the generated group. Track releases on the real prepared
// handles of every earlier paragraph, including R and the trailing B.
type failColumnHeading struct {
	content.Preparer
	failure  error
	released []content.Box
}

func (b *failColumnHeading) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	if g.Generated.Valid() {
		return content.GroupPreparation{}, b.failure
	}
	result, err := b.Preparer.PrepareGroup(g)
	if err == nil {
		result.Handle = &columnHeadingHandle{result.Handle, b, g.Group}
	}
	return result, err
}

type columnHeadingHandle struct {
	content.GroupHandle
	backend *failColumnHeading
	group   content.Box
}

func (h *columnHeadingHandle) Release() error {
	h.backend.released = append(h.backend.released, h.group)
	return h.GroupHandle.Release()
}

func TestColumnsWarningPrefixFailure(t *testing.T) {
	story := columnsWarningStory(false, true)
	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	q, err := columnWarningPrefix(seen)
	if err != nil {
		t.Fatal(err)
	}
	backend, calls := gentiumPreparation(t)
	failed := &failColumnHeading{Preparer: backend, failure: errors.New("cannot prepare warning title")}
	count := &warningPreparer{Preparer: failed}
	p, s, err := content.PrepareWithPrefixes(doc, count, q)
	var detail *content.PreparationError
	if p != nil || s != nil || !errors.Is(err, failed.failure) || !errors.As(err, &detail) ||
		detail.Stage != content.StagePreparation || detail.Source != q.Host || detail.Generated.Name != q.Text.Origin.Name ||
		count.preflights != 1 || len(count.groups) != 7 || count.groups[6] != detail.Group {
		t.Fatalf("expected a located failure at the final heading: %v", err)
	}
	want := slices.Clone(count.groups[:6])
	slices.Reverse(want)
	if !slices.Equal(failed.released, want) || calls.factories == 0 || calls.finishes != calls.factories {
		t.Fatal("heading failure did not release all six paragraphs in reverse order and finish their shapers")
	}
	// The original document and borrowed backend can still be used.
	p, s, err = content.PrepareWithPrefixes(doc, backend, q)
	if err != nil {
		t.Fatal(err)
	}
	trackAuthoredSession(t, s, calls)
	if groups := p.Groups(); len(groups) != 7 || groups[6].Source != q.Host || !groups[6].Generated.Valid() {
		t.Fatal("retry lost the child heading")
	}
}
