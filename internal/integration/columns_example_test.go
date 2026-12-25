package integration_test

import (
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// TestColumnsExample runs the compose guide's example with the original
// HTML and Gentium Plus. Run with -v to see each trial in CSS pixels.
func TestColumnsExample(t *testing.T) {
	d := prepareColumnsDocument(t, authoredColumnsHTML)
	want := d.counts()
	pairs, equal, err := d.bindColumns(equalColumns)
	if err != nil {
		t.Fatal(err)
	}
	defer equal.Close()
	if len(pairs) != 1 {
		t.Fatalf("got %d columns markers, want one", len(pairs))
	}

	// Change only the callback in a copy. Both executions can still use
	// the same declaration and borrowed document service, one at a time.
	pair := pairs[0]
	container, panel := pair.binding.Container, pair.panel
	gap := pair.binding.Callback.(TwoColumns).Gap
	pair.binding.Callback = AdaptiveColumns{Gap: gap}
	adaptive := d.open(t, pair)

	ctx := t.Context()
	for _, trial := range []struct {
		name         string
		execution    *compose.Execution
		narrowHeight float32
	}{
		{"equal", equal, 4 * authoredLineHeight},
		{"adaptive", adaptive, 3*authoredLineHeight + gap},
	} {
		e := trial.execution
		for _, width := range []float32{412, 272, 412} {
			q := layout.ContainerRequest{Width: width}
			bounds, err := e.Intrinsic(ctx, container, q)
			if err != nil {
				t.Fatal(err)
			}
			box, err := e.Compose(ctx, container, q)
			if err != nil {
				t.Fatal(err)
			}
			info, ok := box.Info()
			children := box.Children()
			height := float32(2 * authoredLineHeight)
			if width == 272 {
				height = trial.narrowHeight
			}
			if !ok || info.Width != width || info.Height != height || len(children) != 3 {
				t.Fatalf("%s at %g px: expected height %g and L, gap, R, got %+v", trial.name, width, height, info)
			}
			right := children[2]
			t.Logf("%s  %g × %g px  R=(%g,%g)  intrinsic %g–%g px",
				trial.name, width, info.Height, right.X, right.Y, bounds.MinContent, bounds.MaxContent)
		}

		// Finite fit works on the deferred panel. Retry its exact remainder.
		miss := fillColumnPanel(t, e, panel, 412, 58, false)
		retry := fillColumnPanel(t, e, miss.Rest(), 272, 118, true)
		info, _ := retry.Box().Info()
		if info.Width != 272 || info.Height != trial.narrowHeight {
			t.Fatalf("%s retry: unexpected panel %+v", trial.name, info)
		}
		t.Logf("%s  412 × 58 px deferred, retry placed %g × %g px", trial.name, info.Width, info.Height)
	}
	// Each policy makes three intrinsic requests and five layout trials
	// (three direct, two finite). Each request visits both children.
	want.measures += 2 * 3 * 2
	want.fits += 2 * 5 * 2
	d.checkCalls(t, "both column policies", want)
	calls := d.counts()
	if calls.preflights != 1 || calls.preparations != 2 {
		t.Fatal("expected one preparation of the two original groups")
	}
	t.Logf("%d preflight, %d group preparations, %d child measurements, %d child fits",
		calls.preflights, calls.preparations, calls.measures, calls.fits)
}
