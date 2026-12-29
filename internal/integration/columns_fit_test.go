package integration_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

type columnPolicy struct {
	name      string
	formatter columnsFormatter
	trials    [2]columnOffer
}

type columnOffer struct{ width, track float32 }

func columnPolicies() []columnPolicy {
	return []columnPolicy{
		{"equal", TwoColumns{Gap: 12}, [2]columnOffer{{412, 200}, {272, 130}}},
		{"adaptive", AdaptiveColumns{Gap: 12}, [2]columnOffer{{412, 200}, {272, 272}}},
	}
}

// A one-block selection has a plain aggregate, then the panel's own CSS
// wrapper. The formatter's complete result is the wrapper's only child.
func columnInterior(t *testing.T, box compose.Box, panel layout.BoxSourceRef) compose.Box {
	t.Helper()
	info, _ := box.Info()
	return panelInterior(t, box, panel, layout.Rect{W: info.Width, H: info.Height})
}

// The CSS frame stays at the requested width. A wider descendant must
// remain visible in the bounds of all three boxes.
func panelInterior(t *testing.T, box compose.Box, panel layout.BoxSourceRef, occupied layout.Rect) compose.Box {
	t.Helper()
	info, ok := box.Info()
	if !ok {
		t.Fatal("missing panel selection")
	}
	rect := layout.Rect{W: info.Width, H: info.Height}
	onlyChild := func(parent compose.Box) compose.Box {
		t.Helper()
		children := parent.Children()
		if len(children) != 1 || children[0].X != 0 || children[0].Y != 0 {
			t.Fatal("expected one whole child at the origin")
		}
		return children[0].Box
	}
	wrapper := onlyChild(box)
	inside := onlyChild(wrapper)
	for _, b := range []compose.Box{box, wrapper, inside} {
		size, ok := b.Info()
		if !ok || size.Width != rect.W || size.Height != rect.H || size.AllocationBounds != occupied || size.ContentBounds != occupied {
			t.Fatalf("expected panel frame %+v and bounds %+v, got %+v", rect, occupied, size)
		}
	}
	fragment, err := content.BoxFragment(wrapper)
	if err != nil || fragment == nil || fragment.Root().SourceIdentity() != panel || len(fragment.Paragraphs()) != 0 {
		t.Fatalf("expected the panel's own wrapper without child text: %v", err)
	}
	c, ok := fragment.SelectedRoot().Container()
	if !ok || !c.First || !c.Last || c.Edges != (layout.BoxEdges{}) || c.Geometry.Frame != rect || c.Geometry.Content != rect {
		t.Fatalf("expected an intact zero-edge panel at the origin, got %+v", c)
	}
	return inside
}

func completeColumnPanel(t *testing.T, sel compose.Selection, err error) compose.Box {
	t.Helper()
	if err != nil || !sel.Valid() || !sel.Progress() || !sel.Box().Valid() || !sel.Rest().Empty() {
		t.Fatalf("expected a complete panel and exhausted input, got %+v, %v", sel, err)
	}
	return sel.Box()
}

func fillColumnPanel(t *testing.T, e *compose.Execution, input compose.Content, width, height float32, wantFit bool) compose.Selection {
	t.Helper()
	sel, err := e.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: height, Policy: compose.MostProgress})
	if wantFit {
		box := completeColumnPanel(t, sel, err)
		if fits, err := layout.BoxFits(box, width, height); err != nil || !fits {
			t.Fatalf("selected panel exceeds %g x %g: %v", width, height, err)
		}
	} else if err != nil || !sel.Valid() || sel.Progress() || sel.Box().Valid() || sel.Rest() != input {
		t.Fatalf("at %g x %g: expected no box and the exact input back, got %+v, %v", width, height, sel, err)
	}
	return sel
}

func TestColumnsFit(t *testing.T) {
	for _, policy := range columnPolicies() {
		t.Run(policy.name, func(t *testing.T) {
			f := prepareColumns(t)
			pair := f.declare(t, &tracedColumns{policy: policy.formatter})
			e := f.open(t, pair)
			panel, _ := pair.panel.Info()
			id := panel.Block.SourceIdentity()
			originals := f.columnOrigins()

			// Start with a failed wide trial. Only its returned handle goes
			// into the next call. Compare with a fresh execution of the panel.
			miss := fillColumnPanel(t, e, pair.panel, 412, 58, false)
			retry := fillColumnPanel(t, e, miss.Rest(), 272, 118, true)
			fresh := fillColumnPanel(t, f.open(t, pair), pair.panel, 272, 118, true)
			narrow := originals.proof(t, retry.Box(), id)
			if !reflect.DeepEqual(narrow, originals.proof(t, fresh.Box(), id)) {
				t.Fatal("narrow retry differs from a fresh trial")
			}

			for _, trial := range policy.trials {
				width, track := trial.width, trial.track
				controls := f.direct(t, track)
				check := f.sources.checkEqualRow
				if track == width {
					check = f.sources.checkColumnStack
				}
				direct := f.composeColumns(t, e, pair, width, track)
				check(t, direct, width, 12, controls)
				want := originals.proof(t, direct, layout.BoxSourceRef{})
				if width == 272 && !reflect.DeepEqual(narrow, want) {
					t.Fatal("narrow retry differs from direct composition")
				}
				checkPanel := func(box compose.Box) {
					t.Helper()
					if !reflect.DeepEqual(originals.proof(t, box, id), want) {
						t.Fatalf("panel at %g px moved or changed the directly composed text", width)
					}
				}
				sel, err := e.Layout(t.Context(), pair.panel, compose.LayoutRequest{Width: width})
				box := completeColumnPanel(t, sel, err)
				checkPanel(box)
				info, _ := box.Info()
				for _, height := range []float32{math.Nextafter32(info.Height, 0), info.Height} {
					fits, err := layout.BoxFits(box, width, height)
					if err != nil || fits != (height == info.Height) {
						t.Fatalf("BoxFits at %g x %g: %t, %v", width, height, fits, err)
					}
					filled := fillColumnPanel(t, e, pair.panel, width, height, fits)
					if fits {
						checkPanel(filled.Box())
					}
				}
			}
		})
	}
}
