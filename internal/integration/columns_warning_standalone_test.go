package integration_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

// Publish the batch only after every warning has passed validation and
// the producer execution has released the document service.
func (d columnsDocument) produceWarnings(t *testing.T, ctx context.Context, occurrences []authoredProducer, callback compose.ProducerFunc) ([]compose.Content, error) {
	t.Helper()
	defer d.checkCalls(t, "child production", d.counts())
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{d.service}, MaxWork: 4}
	for i := range occurrences {
		cfg.Producers = append(cfg.Producers, occurrences[i].binding(t, callback))
	}
	e, err := compose.NewExecution(cfg)
	if err != nil {
		t.Fatal(err)
	}
	staged := make([]compose.Content, len(occurrences))
	for i := range occurrences {
		o := &occurrences[i]
		w, err := e.ProduceSequenceChild(ctx, o.host.block, o.producer)
		if err != nil {
			if w.Valid() {
				t.Error("failed producer published a child")
			}
			return nil, errors.Join(err, e.Close())
		}
		staged[i] = w
		o.accepted++
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	return staged, nil
}

func (f warningColumnFixture) produceWarning(t *testing.T) compose.Content {
	t.Helper()
	o, err := newAuthoredProducer(f.section, f.paragraphs)
	if err != nil {
		t.Fatal(err)
	}
	occurrences := []authoredProducer{o}
	out, err := f.produceWarnings(t, t.Context(), occurrences, composeAdmonition)
	if err != nil || len(out) != 1 {
		t.Fatalf("expected one warning: %v", err)
	}
	occurrences[0].checkCounts(t, 1, 1)
	t.Cleanup(func() { occurrences[0].checkCounts(t, 1, 1) })
	if len(f.paragraphs) != 3 {
		t.Fatal("expected three original paragraphs in the warning fixture")
	}
	checkWarningChild(t, o, out[0])
	return out[0]
}

func checkWarningChild(t *testing.T, o authoredProducer, w compose.Content) {
	t.Helper()
	info, ok := w.Info()
	raw, _ := o.host.block.Info()
	if !ok || info != raw || w == o.host.block || w.Producer() != o.producer.Capability() {
		t.Fatal("lost the child or producer identity")
	}
	items, err := w.Items()
	if err != nil || len(items) != 1+len(o.args) {
		t.Fatalf("expected H and %d paragraphs: %v", len(o.args), err)
	}
	h, ok := o.host.prepared.Prefix(info.Root)
	if !ok {
		t.Fatal("missing prepared warning heading")
	}
	for i, item := range items {
		c, err := item.Content()
		ci, _ := c.Info()
		if err != nil || i == 0 && ci.Root != h.Root() || i > 0 && c != o.args[i-1] {
			t.Fatalf("unexpected warning item %d: %v", i, err)
		}
	}
}

// Use the standalone admonition's page expectations on a single selected
// box. Follow both the source checkpoints and the actual glyph submissions.
func (f warningColumnFixture) readWarningPiece(t *testing.T, box compose.Box, width int, want []authoredBreak,
	ends map[layout.BoxSourceRef]layout.ParagraphPosition) []authoredPart {
	t.Helper()
	src, _ := f.section.block.Info()
	var host content.FitContainer
	var rect layout.Rect
	var selected []prep.FragmentGroup
	var parts []authoredPart
	d := paint.Decorations{Box: func(c content.FitContainer, r layout.Rect) error {
		if c.Box.SourceIdentity() == src.Root.SourceIdentity() {
			if host.Box.Valid() {
				t.Fatal("repeated warning decoration")
			}
			host, rect = c, r
		}
		return nil
	}}
	err := paint.WalkBox(t.Context(), box, 0, 0, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		part, g := f.sources.readParagraph(t, p, ends)
		parts = append(parts, part)
		selected = append(selected, g)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	height := checkAuthoredLayout(t, width, want, parts, host, rect)
	info, ok := box.Info()
	if !ok || info.Width != float32(width) || info.Height != height {
		t.Fatalf("got %g × %g, want %d × %g", info.Width, info.Height, width, height)
	}
	var draws []submission
	if err := paintty.WalkBox(t.Context(), box, 0, 0, renderot.New(), quiet(), record(&draws)); err != nil {
		t.Fatal(err)
	}
	if len(draws) != len(parts) {
		t.Fatalf("got %d glyph submissions for %d parts", len(draws), len(parts))
	}
	for i, draw := range draws {
		parts[i].checkGlyphs(t, float32(width)-34, selected[i], draw)
	}
	return parts
}

// Branch the same checkpoint at two widths. Keep the whole warning for
// the formatter and the exact P2 remainder for substitution checks.
func (f warningColumnFixture) checkWarningSplit(t *testing.T, w compose.Content) compose.Content {
	t.Helper()
	fill := func(input compose.Content, width int, height float32) compose.Selection {
		t.Helper()
		sel, err := f.service.Fill(t.Context(), input, compose.FillRequest{Width: float32(width), Height: height, Policy: compose.MostProgress})
		if err != nil || !sel.Valid() {
			t.Fatalf("fill at %d × %g: %v", width, height, err)
		}
		return sel
	}
	if short := fill(w, 412, 104); short.Progress() || short.Box().Valid() || short.Rest() != w {
		t.Fatal("the 104.890625 px opening should stay pending")
	}
	want := admonitionPages(272)[1].parts
	exact := fill(w, 412, 104.890625)
	f.readWarningPiece(t, exact.Box(), 412, want[:2], make(map[layout.BoxSourceRef]layout.ParagraphPosition))
	first := fill(w, 412, 170)
	if !first.Progress() || first.Rest().Empty() {
		t.Fatal("expected a partial warning")
	}
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	opening := f.readWarningPiece(t, first.Box(), 412, want, ends)
	for _, width := range []int{272, 412} {
		last := fill(first.Rest(), width, 260)
		if !last.Progress() || !last.Rest().Empty() {
			t.Fatalf("incomplete suffix at %d px", width)
		}
		// The reference page also contains B, outside this warning.
		suffix := f.readWarningPiece(t, last.Box(), width, admonitionSuffix(width)[:2], maps.Clone(ends))
		checkAdmonitionCut(t, opening[2], suffix[0], width)
	}
	return first.Rest()
}

func TestColumnsWarningStandalone(t *testing.T) {
	f := preparePrefixedWarningColumns(t, columnsWarningStory(false, false))
	w := f.produceWarning(t)
	f.checkWarningSplit(t, w)
	// Both branches leave the original child available for the full row.
	for _, ref := range warningTracks(true) {
		f.directWarning(t, w, ref)
	}
	calls := f.counts()
	if calls.preflights != 1 || calls.preparations != 5 {
		t.Fatalf("expected a single preparation: %+v", calls)
	}
	t.Logf("%d preflight, %d prepared groups, one producer call", calls.preflights, calls.preparations)
	t.Logf("five fill offers and four whole block layouts made %d paragraph fits", calls.fits)
}

func TestColumnsWarningSecondFailure(t *testing.T) {
	story := columnsWarningStory(false, false)
	panel := strings.TrimSuffix(strings.TrimPrefix(story.html, authoredPrefix), "</body>")
	doc, seen, err := observeAuthored(story.name, authoredPrefix+panel+panel+"</body>")
	if err != nil || len(seen.hosts) != 4 {
		t.Fatalf("expected two marked panels: %v", err)
	}
	pairs := []authoredObservation{seen, seen}
	declared, err := newShowcaseClient(t, doc).declare(t.Context(), seen)
	if err != nil {
		t.Fatal(err)
	}
	for i := range pairs {
		pairs[i].hosts = seen.hosts[2*i : 2*i+2]
	}
	run := prepareAuthoredContent(t, doc, declared.Prefixes()...)
	d := openColumnsDocument(t, run, seen)
	occurrences := make([]authoredProducer, len(pairs))
	for i, pair := range pairs {
		view := d
		view.seen = pair
		f, err := view.warningColumns()
		if err != nil {
			t.Fatal(err)
		}
		occurrences[i], err = newAuthoredProducer(f.section, f.paragraphs)
		if err != nil {
			t.Fatal(err)
		}
	}
	stop := errors.New("stop after building the second warning")
	out, err := d.produceWarnings(t, t.Context(), occurrences, func(r compose.ProduceRequest) (compose.Content, error) {
		group, err := composeAdmonition(r)
		if err == nil && slices.Equal(r.Inputs, occurrences[1].args) {
			return group, stop
		}
		return group, err
	})
	if out != nil || d.counts().fits != 0 {
		t.Fatal("failed batch reached layout")
	}
	occurrences[0].checkCounts(t, 1, 1)
	occurrences[1].checkCounts(t, 1, 0)
	occurrences[1].checkFailure(t, err, stop)
}
