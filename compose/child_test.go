package compose_test

import (
	"context"
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func childContent(t *testing.T, parent compose.Content, index int) compose.Content {
	t.Helper()
	items, err := parent.Items()
	if err != nil || index >= len(items) {
		t.Fatal("items", items, err)
	}
	c, err := items[index].Content()
	if err != nil || !c.Valid() || c.Empty() {
		t.Fatal("child content", c, err)
	}
	return c
}

func TestBlockContentExactRemaindersAndNestedExtraction(t *testing.T) {
	f := newFixture(t, `<p id="a">A</p><section id="b"><p id="b1">BCDEFG</p><p id="b2">HI</p></section><p id="c">J</p>`)
	f.backend.ties = true
	parentPrefix := fill(t, f.service, f.whole, 10, 20)
	proofs := selectedFragment(parentPrefix).Paragraphs()
	proof := proofs[len(proofs)-1].Output.(*cellPayload)
	calls := f.backend.calls
	child := childContent(t, parentPrefix.Rest(), 0)
	later := childContent(t, parentPrefix.Rest(), 1)
	if f.backend.calls != calls {
		t.Fatal("extraction executed backend")
	}
	inspectItems(t, f.doc, child, itemWant{"b1", 0, compose.BlockItem, true}, itemWant{"b2", 1, compose.BlockItem, false})
	part := fill(t, f.service, child, 20, 10)
	if fragmentText(part) != "CD" || part.Rest().Empty() {
		t.Fatal("wrong child prefix", fragmentText(part))
	}
	seen := f.backend.seen[len(f.backend.seen)-1]
	if seen.serial != proof.serial || seen.variant != 1 || seen.end != proof.end {
		t.Fatal("exact equal-position choice lost", seen, proof)
	}
	nested := childContent(t, part.Rest(), 0)
	nestedSelection := fill(t, f.service, nested, 100, 100)
	if !nestedSelection.Rest().Empty() || fragmentText(nestedSelection) != "EFG" {
		t.Fatal("nested extraction crossed boundary", fragmentText(nestedSelection))
	}
	// Different scopes can have the same source root, including fresh whole
	// material and independent extractions from two cuts in the same child.
	info, _ := child.Info()
	wholeChild, err := compose.NewContent(f.prepared, info.Root)
	if err != nil {
		t.Fatal(err)
	}
	if got := fill(t, f.service, wholeChild, 100, 100); fragmentText(got) != "BCDEFGHI" {
		t.Fatal("whole child", fragmentText(got))
	}
	anotherCut := fill(t, f.service, f.whole, 10, 30)
	anotherChild := childContent(t, anotherCut.Rest(), 0)
	if got := fill(t, f.service, anotherChild, 100, 100); fragmentText(got) != "DEFGHI" {
		t.Fatal("different scope reused wrong fitter", fragmentText(got))
	}
	for _, trial := range []compose.Content{child, childContent(t, parentPrefix.Rest(), 0)} {
		full := fill(t, f.service, trial, 100, 100)
		if !full.Rest().Empty() || fragmentText(full) != "CDEFGHI" {
			t.Fatal("child spilled or exact input changed", fragmentText(full))
		}
	}
	if got := fill(t, f.service, part.Rest(), 100, 100); fragmentText(got) != "EFGHI" || !got.Rest().Empty() {
		t.Fatal("older child remainder changed", fragmentText(got))
	}
	if got := fill(t, f.service, later, 100, 100); fragmentText(got) != "J" || !got.Rest().Empty() {
		t.Fatal("untouched sibling inherited carry", fragmentText(got))
	}
	if got := fill(t, f.service, parentPrefix.Rest(), 100, 100); fragmentText(got) != "CDEFGHIJ" || !got.Rest().Empty() {
		t.Fatal("individual filling advanced parent", fragmentText(got))
	}
	if fragmentText(parentPrefix) != "AB" {
		t.Fatal("parent output changed")
	}
}

func TestBlockContentPreservesOwnEdgesAndExcludesAncestors(t *testing.T) {
	f := newFixture(t, `<section id="outer" style="padding:5px;border:2px solid black"><section id="child" style="margin-top:2px;margin-bottom:3px;padding:3px;border:1px solid black">ABCDE</section><p>ZZ</p></section>`)
	first := fill(t, f.service, f.whole, 40, 23)
	if fragmentText(first) != "A" {
		t.Fatal("decorated prefix", fragmentText(first))
	}
	outer := childContent(t, first.Rest(), 0)
	child := childContent(t, outer, 0)
	info, _ := child.Info()
	outerInfo, _ := outer.Info()
	part := fill(t, f.service, child, 28, 10)
	if fragmentText(part) != "BC" || part.Rest().Empty() || selectedFragment(part).Extent().H != 10 {
		t.Fatal("continued child duplicated opening", fragmentText(part), selectedFragment(part).Extent())
	}
	for _, absent := range []content.Box{f.doc.Residual().Root, outerInfo.Root} {
		if _, ok := sourceGeometry(selectedFragment(part))[absent.SourceIdentity()]; ok {
			t.Fatal("ancestor decoration in child output")
		}
	}
	box := selectedFragment(part).Containers()[0]
	if box.Box.SourceIdentity() != info.Root.SourceIdentity() || box.First || box.Last || box.Edges.Margin.Top != 0 || box.Edges.Padding.Top != 0 || box.Edges.Border.Top != 0 || box.Edges.Padding.Left != 3 || box.Edges.Border.Left != 1 {
		t.Fatal("child fragment edges", box)
	}
	para := selectedFragment(part).Paragraphs()[0]
	if para.X != 4 || para.Y != 0 || sourceGeometry(selectedFragment(part))[info.Root.SourceIdentity()].RelativeTo != 0 {
		t.Fatal("child coordinates include parent offsets", para)
	}
	noFit := fill(t, f.service, part.Rest(), 28, 16)
	if noFit.Progress() || noFit.Rest() != part.Rest() {
		t.Fatal("closing edge was deferred")
	}
	last := fill(t, f.service, part.Rest(), 28, 17)
	box = selectedFragment(last).Containers()[0]
	if !last.Rest().Empty() || fragmentText(last) != "DE" || !box.Last || box.First || box.Edges.Margin.Bottom != 3 || box.Edges.Padding.Bottom != 3 || box.Edges.Border.Bottom != 1 {
		t.Fatal("child closing edges", box)
	}
	// Whole extraction retains the child's opening edges and can run before its
	// parent has ever been fitted.
	wholeChild := childContent(t, childContent(t, f.whole, 0), 0)
	wholePart := fill(t, f.service, wholeChild, 28, 16)
	if fragmentText(wholePart) != "AB" || !selectedFragment(wholePart).Containers()[0].First {
		t.Fatal("whole child lost opening edges")
	}
}

func TestBlockContentQualificationFailureAndLifetime(t *testing.T) {
	f := newFixture(t, `<p>ABCD</p><p>E</p>`)
	parent := fill(t, f.service, f.whole, 10, 10)
	child := childContent(t, parent.Rest(), 0)
	untouched := childContent(t, parent.Rest(), 1)
	other, err := compose.NewLayoutService(f.prepared, f.session, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	req := compose.FillRequest{Width: 30, Height: 20, Policy: compose.MostProgress}
	for _, c := range []compose.Content{child, untouched} {
		assertFillError(t, other, t.Context(), c, req, compose.ErrInvalidContent)
	}
	wholeChild := childContent(t, f.whole, 0)
	if !fill(t, other, wholeChild, 100, 100).Rest().Empty() {
		t.Fatal("unbound whole extraction rejected")
	}
	boom := errors.New("scoped late failure")
	for _, tc := range []struct {
		status layout.FitEnumeration
		err    error
		want   error
	}{{layout.FitFailed, boom, boom}, {layout.FitStopped, nil, content.ErrFitInterrupted}} {
		f.backend.after = func() (layout.FitEnumeration, error) { return tc.status, tc.err }
		assertFillError(t, f.service, t.Context(), child, req, tc.want)
		f.backend.after = nil
	}
	limited := req
	limited.MaxSteps = 1
	assertFillError(t, f.service, t.Context(), child, limited, layout.ErrFitLimit)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assertFillError(t, f.service, ctx, child, req, context.Canceled)
	noFit := fill(t, f.service, child, 30, 0)
	if noFit.Progress() || noFit.Rest() != child {
		t.Fatal("no fit changed scoped input")
	}
	full := fill(t, f.service, child, 100, 100)
	if fragmentText(full) != "BCD" || !full.Rest().Empty() {
		t.Fatal("retry changed exact input")
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}
	// Construction is independent of execution availability, even for an exact
	// nested projection. Only subsequent filling requires the live service.
	late := childContent(t, parent.Rest(), 0)
	assertFillError(t, f.service, t.Context(), late, req, compose.ErrClosedService)
	assertFillError(t, f.service, t.Context(), full.Rest(), req, compose.ErrClosedService)
	if fragmentText(full) != "BCD" {
		t.Fatal("closure changed frozen child output")
	}
	if got, err := (compose.Item{}).Content(); got.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("invalid item accepted", err)
	}
	paragraphs, err := child.Items()
	if err != nil || len(paragraphs) != 1 {
		t.Fatal(err)
	}
	if got, err := paragraphs[0].Content(); !got.Valid() || err != nil {
		t.Fatal("paragraph extraction after closure", err)
	}
}

func TestBlockContentPreservesWithinOffsetCarry(t *testing.T) {
	f := newFixture(t, `<section><p>X</p></section><p>Z</p>`)
	service, err := compose.NewLayoutService(f.prepared, f.session, stepFitter{f.backend})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	parent := fill(t, service, f.whole, 10, 0)
	child := childContent(t, childContent(t, parent.Rest(), 0), 0)
	last := fill(t, service, child, 10, 10)
	if !last.Rest().Empty() || fragmentText(last) != "X" {
		t.Fatal("within-offset state or child boundary lost")
	}
}
