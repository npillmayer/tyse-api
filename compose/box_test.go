package compose_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestSharedBoxCompositionAndCoverage(t *testing.T) {
	f := newFixture(t, `<p style="width:20px;margin:5px 7px 11px 3px">AB</p><p style="width:30px;padding:2px 0 3px;margin:4px 6px 8px 2px">CDE</p>`)
	a := completeLayout(t, f.service, childContent(t, f.whole, 0), 30)
	b := completeLayout(t, f.service, childContent(t, f.whole, 1), 38)
	space, err := compose.HSpace(12)
	if err != nil {
		t.Fatal(err)
	}
	panel, err := compose.HBox(a.Box(), space, b.Box())
	if err != nil {
		t.Fatal(err)
	}
	info, _ := panel.Info()
	if info.Width != 80 || info.Height != 27 || panel.Children()[2].X != 42 || f.whole.Empty() {
		t.Fatal("native allocation/margins changed", info, panel.Children())
	}
	var frames []layout.Rect
	var text []string
	err = layout.WalkBox(panel, func(v layout.BoxVisit) error {
		fragment, err := content.BoxFragment(v.Box)
		if err != nil || fragment == nil {
			return err
		}
		c, ok := fragment.SelectedRoot().Container()
		if !ok {
			t.Fatal("native container missing")
		}
		r := c.Geometry.Frame
		r.X += float32(v.X)
		r.Y += float32(v.Y)
		frames = append(frames, r)
		for _, p := range fragment.Paragraphs() {
			text = append(text, string(p.Output.(*cellPayload).text))
		}
		return nil
	})
	if err != nil || !slices.Equal(frames, []layout.Rect{{X: 3, Y: 5, W: 20, H: 10}, {X: 44, Y: 4, W: 30, H: 15}}) || !slices.Equal(text, []string{"AB", "CDE"}) {
		t.Fatal("retained frame order or margins", frames, text, err)
	}
	vertical, err := compose.VBox(a.Box(), b.Box())
	vi, _ := vertical.Info()
	if err != nil || vi.Width != 38 || vi.Height != 53 || vertical.Children()[1].Y != 26 {
		t.Fatal("native vertical spacing", vi, err)
	}
	// B's border is y=26+4=30, leaving 15px after A's border bottom.
	if vertical.Children()[1].Y+frames[1].Y != 30 {
		t.Fatal("margins collapsed or applied twice")
	}
	for _, construct := range []func() (layout.Box, error){
		func() (layout.Box, error) { return compose.HBox(a.Box(), a.Box()) },
		func() (layout.Box, error) { return compose.VBox(panel, a.Box()) },
		func() (layout.Box, error) {
			return compose.Compose(compose.CompositionSpec{Children: []compose.Placement{{Box: panel}, {Box: b.Box()}}})
		},
	} {
		bad, err := construct()
		if bad.Valid() || !errors.Is(err, content.ErrOverlappingContent) {
			t.Fatal("duplicate native consumption accepted", err)
		}
	}
	// Lower-level assembly cannot bypass adapter acceptance.
	bypass, err := layout.HBox(a.Box(), a.Box())
	if err != nil || !errors.Is(content.ValidateBox(bypass), content.ErrOverlappingContent) {
		t.Fatal("core bypass", err)
	}
	if _, err := compose.HBox(space, space); err != nil {
		t.Fatal("ordinary spacers acquired source obligations", err)
	}
	if _, err := compose.HBox(a.Box(), b.Box()); err != nil || fragmentText(a) != "AB" || fragmentText(b) != "CDE" {
		t.Fatal("alternative assembly consumed input", err)
	}
}

func TestSharedBoxDisjointRemaindersAndIndependentSources(t *testing.T) {
	f := newFixture(t, `<p>ABCDE</p>`)
	first := fill(t, f.service, f.whole, 20, 10)
	last := completeLayout(t, f.service, first.Rest(), 30)
	if _, err := compose.VBox(first.Box(), last.Box()); err != nil {
		t.Fatal("disjoint exact prefix/suffix rejected", err)
	}
	trial := completeLayout(t, f.service, f.whole, 50)
	if _, err := compose.HBox(first.Box(), trial.Box()); !errors.Is(err, content.ErrOverlappingContent) {
		t.Fatal("overlapping trials accepted", err)
	}
	other := newFixture(t, `<p>ABCDE</p>`)
	independent := completeLayout(t, other.service, other.whole, 50)
	left, right := selectedFragment(trial).Root(), selectedFragment(independent).Root()
	li, _ := left.Info()
	ri, _ := right.Info()
	if li.ID != ri.ID || left.SourceIdentity() == right.SourceIdentity() {
		t.Fatal("fixture did not exercise independent colliding IDs")
	}
	if _, err := compose.HBox(trial.Box(), independent.Box()); err != nil {
		t.Fatal("independent sources collided", err)
	}
	if _, err := compose.NewContent(f.prepared, left); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("detached output granted source execution authority", err)
	}
	empty := newFixture(t, `<p></p>`)
	unit := completeLayout(t, empty.service, childContent(t, empty.whole, 0), 0)
	if !unit.Progress() || !unit.Box().Valid() {
		t.Fatal("zero-size source unit disappeared")
	}
	if _, err := compose.VBox(unit.Box(), unit.Box()); !errors.Is(err, content.ErrOverlappingContent) {
		t.Fatal("zero-size source coverage was dropped", err)
	}
}
