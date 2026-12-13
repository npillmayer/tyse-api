package compose_test

import (
	"context"
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestParagraphContentExactRemaindersAndGeometry(t *testing.T) {
	f := newFixture(t, `<section style="width:20px;margin:2px;padding:3px;border:1px solid black">ABCDEFGH</section><p>TAIL</p>`)
	f.backend.ties = true
	wholeBlock := childContent(t, f.whole, 0)
	wholeParagraph := childContent(t, wholeBlock, 0)
	info, _ := wholeParagraph.Info()
	owner, _ := wholeBlock.Info()
	if info.Root == owner.Root || !wholeParagraph.Valid() || wholeParagraph.Empty() {
		t.Fatal("paragraph root or availability")
	}
	if items, err := wholeParagraph.Items(); err != nil || len(items) != 0 {
		t.Fatal("paragraph is not a leaf", items, err)
	}
	first := fill(t, f.service, f.whole, 40, 16)
	if fragmentText(first) != "AB" {
		t.Fatal("decorated parent fixture", fragmentText(first))
	}
	proof := selectedFragment(first).Paragraphs()[0].Output.(*cellPayload)
	block := childContent(t, first.Rest(), 0)
	items, err := block.Items()
	if err != nil || len(items) != 1 {
		t.Fatal("paragraph items", err)
	}
	item, _ := items[0].Info()
	if !item.Continued || item.Kind != compose.ParagraphItem || item.Box != info.Root {
		t.Fatal("continued paragraph info", item)
	}
	calls := f.backend.calls
	paragraph, err := items[0].Content()
	if err != nil || f.backend.calls != calls {
		t.Fatal("extraction executed backend", err)
	}
	part := fill(t, f.service, paragraph, 30, 10)
	if fragmentText(part) != "CDE" || part.Rest().Empty() {
		t.Fatal("paragraph ignored receiving measure or lost cut", fragmentText(part))
	}
	seen := f.backend.seen[len(f.backend.seen)-1]
	if seen.serial != proof.serial || seen.variant != proof.variant || seen.end != proof.end {
		t.Fatal("equal-position checkpoint was substituted", seen, proof)
	}
	if leaves, err := part.Rest().Items(); err != nil || len(leaves) != 0 {
		t.Fatal("continued paragraph is not a leaf", leaves, err)
	}
	last := fill(t, f.service, part.Rest(), 100, 10)
	if fragmentText(last) != "FGH" || !last.Rest().Empty() {
		t.Fatal("paragraph remainder crossed boundary", fragmentText(last))
	}
	for _, selected := range []compose.Selection{part, last} {
		fragment := selectedFragment(selected)
		if fragment.Root().SourceIdentity() != info.Root.SourceIdentity() || len(fragment.Geometry()) != 0 || len(fragment.Containers()) != 0 {
			t.Fatal("parent geometry published")
		}
		if _, ok := sourceUsed(fragment)[owner.Root.SourceIdentity()]; ok {
			t.Fatal("owner used values published")
		}
		p, ok := fragment.SelectedRoot().Paragraph()
		if !ok || p.Group.SourceIdentity() != info.Root.SourceIdentity() || p.Owner.SourceIdentity() != owner.Root.SourceIdentity() || p.X != 0 || p.Y != 0 || p.ParentAtomic.Valid() {
			t.Fatal("paragraph source or selected inspection", p)
		}
	}
	// Other scopes and repeated trials cannot retarget an earlier remainder.
	if got := fill(t, f.service, wholeParagraph, 100, 10); fragmentText(got) != "ABCDEFGH" || !got.Rest().Empty() {
		t.Fatal("whole paragraph extraction", fragmentText(got))
	}
	if got := fill(t, f.service, childContent(t, block, 0), 100, 10); fragmentText(got) != "CDEFGH" {
		t.Fatal("repeated extraction changed exact state", fragmentText(got))
	}
	if got := fill(t, f.service, part.Rest(), 100, 10); fragmentText(got) != "FGH" {
		t.Fatal("earlier remainder changed", fragmentText(got))
	}
	if got := fill(t, f.service, first.Rest(), 40, 100); fragmentText(got) != "CDEFGHTAIL" {
		t.Fatal("paragraph filling advanced parent", fragmentText(got))
	}
}

func TestParagraphContentFailuresAndLifetime(t *testing.T) {
	f := newFixture(t, `<p>ABCDE</p><p>F</p>`)
	parent := fill(t, f.service, f.whole, 10, 10)
	paragraph := childContent(t, childContent(t, parent.Rest(), 0), 0)
	other, err := compose.NewLayoutService(f.prepared, f.session, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	req := compose.FillRequest{Width: 20, Height: 10, Policy: compose.MostProgress}
	assertFillError(t, other, t.Context(), paragraph, req, compose.ErrInvalidContent)
	whole := childContent(t, childContent(t, f.whole, 0), 0)
	if got := fill(t, other, whole, 100, 10); !got.Rest().Empty() || fragmentText(got) != "ABCDE" {
		t.Fatal("whole paragraph cannot use matching service")
	}
	noFit := fill(t, f.service, paragraph, 30, 0)
	if noFit.Progress() || noFit.Rest() != paragraph {
		t.Fatal("no-fit consumed paragraph")
	}
	boom := errors.New("paragraph backend failed late")
	for _, tc := range []struct {
		status    layout.FitEnumeration
		err, want error
	}{{layout.FitFailed, boom, boom}, {layout.FitStopped, nil, content.ErrFitInterrupted}} {
		f.backend.after = func() (layout.FitEnumeration, error) { return tc.status, tc.err }
		assertFillError(t, f.service, t.Context(), paragraph, req, tc.want)
		f.backend.after = nil
	}
	limited := req
	limited.MaxSteps = 1
	assertFillError(t, f.service, t.Context(), paragraph, limited, layout.ErrFitLimit)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assertFillError(t, f.service, ctx, paragraph, req, context.Canceled)
	full := fill(t, f.service, paragraph, 100, 10)
	if fragmentText(full) != "BCDE" || !full.Rest().Empty() {
		t.Fatal("retry changed exact input")
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}
	late := childContent(t, childContent(t, parent.Rest(), 0), 0)
	assertFillError(t, f.service, t.Context(), late, req, compose.ErrClosedService)
	if items, err := late.Items(); err != nil || len(items) != 0 || fragmentText(full) != "BCDE" {
		t.Fatal("closed paragraph inspection/output", err)
	}
}

func TestParagraphContentEmptyAndWithinOffset(t *testing.T) {
	t.Run("empty group", func(t *testing.T) {
		f := newFixture(t, `<p style="padding:8px;border:2px solid black"></p>`)
		paragraph := childContent(t, childContent(t, f.whole, 0), 0)
		selected := fill(t, f.service, paragraph, 0, 0)
		if !selected.Progress() || !selected.Rest().Empty() || selectedFragment(selected) == nil || !selectedFragment(selected).SelectedRoot().Valid() {
			t.Fatal("empty paragraph did not consume its obligation")
		}
	})
	t.Run("within-offset step", func(t *testing.T) {
		f := newFixture(t, `<p>X</p><p>Z</p>`)
		service, err := compose.NewLayoutService(f.prepared, f.session, stepFitter{f.backend})
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		parent := fill(t, service, f.whole, 10, 0)
		paragraph := childContent(t, childContent(t, parent.Rest(), 0), 0)
		last := fill(t, service, paragraph, 10, 10)
		if !last.Rest().Empty() || fragmentText(last) != "X" {
			t.Fatal("paragraph lost within-offset checkpoint or boundary")
		}
	})
}
