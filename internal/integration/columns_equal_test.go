package integration_test

import (
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func (s authoredSources) checkEqualRow(t *testing.T, row compose.Box, width, gap float32, controls [2]columnControl) {
	t.Helper()
	left, right := controls[0].block, controls[1].block
	children := checkEqualTracks(t, row, width, max(left.height, right.height), gap)
	s.checkColumnChildren(t, children, (width-gap)/2, controls)
}

func checkEqualTracks(t *testing.T, row compose.Box, width, height, gap float32) []compose.Placement {
	t.Helper()
	info, ok := row.Info()
	children := row.Children()
	if !ok || info.Width != width || info.Height != height || len(children) != 3 {
		t.Fatalf("at %g px: got row %+v with %d children", width, info, len(children))
	}
	track := (width - gap) / 2
	for i, x := range []float32{0, track, track + gap} {
		p := children[i]
		if p.X != x || p.Y != 0 {
			t.Fatalf("at %g px: child %d at (%g,%g), want (%g,0)", width, i, p.X, p.Y, x)
		}
	}
	checkColumnSpacer(t, children[1].Box, gap, 0)
	return children
}

func TestColumnsEqual(t *testing.T) {
	f := prepareColumns(t)
	gap, err := columnsGap(f.host.src)
	if err != nil {
		t.Fatal(err)
	}
	traced := &tracedColumns{policy: TwoColumns{Gap: gap}}
	pair := f.declare(t, traced)
	e := f.open(t, pair)
	wide, narrow := f.direct(t, 200), f.direct(t, 130)
	l, r := wide[0].bounds, wide[1].bounds
	if l.MinContent <= r.MinContent || l.MaxContent >= r.MaxContent {
		t.Fatalf("expected asymmetric intrinsic requirements, got L %+v, R %+v", l, r)
	}
	want := layout.IntrinsicWidths{MinContent: 2*l.MinContent + gap, MaxContent: 2*r.MaxContent + gap}
	var first compose.Box
	for _, width := range []float32{412, 272, 412} {
		controls := wide
		if width == 272 {
			controls = narrow
		}
		f.measureColumns(t, e, pair, width, want)
		row := f.composeColumns(t, e, pair, width, controls[0].block.width)
		f.sources.checkEqualRow(t, row, width, gap, controls)
		f.measureColumns(t, e, pair, width, want)
		if !first.Valid() {
			first = row
		}
		if width == 272 {
			f.sources.checkEqualRow(t, first, 412, gap, wide)
		}
	}

	// Compose first on a fresh execution of the same declaration.
	fresh := f.open(t, pair)
	row := f.composeColumns(t, fresh, pair, 272, 130)
	f.sources.checkEqualRow(t, row, 272, gap, narrow)
	f.measureColumns(t, fresh, pair, 272, want)
}

func TestColumnsEqualWidths(t *testing.T) {
	f := prepareColumns(t)
	for _, tc := range []struct {
		width, gap, track float32
		fits              bool
	}{
		{400, 0, 200, true},
		{413, 12, 200.5, true},
		{140, 12, 64, false},
	} {
		pair := f.declare(t, &tracedColumns{policy: TwoColumns{Gap: tc.gap}})
		e := f.open(t, pair)
		controls := f.direct(t, tc.track)
		row := f.composeColumns(t, e, pair, tc.width, tc.track)
		f.sources.checkEqualRow(t, row, tc.width, tc.gap, controls)
		info, _ := row.Info()
		fits, err := layout.BoxFits(row, tc.width, info.Height)
		if err != nil || fits != tc.fits {
			t.Fatalf("at %g px: BoxFits = %t, %v, want %t", tc.width, fits, err, tc.fits)
		}
		occupied := layout.Rect{W: tc.track + tc.gap + controls[1].block.width, H: info.Height}
		if info.AllocationBounds != occupied || info.ContentBounds != occupied {
			t.Fatalf("at %g px: expected occupied bounds %+v, got %+v", tc.width, occupied, info)
		}
	}
}

func TestColumnsEqualBudget(t *testing.T) {
	d := prepareColumnsDocument(t, authoredColumnsHTML)
	pairs, e, err := d.bindColumns(equalColumns)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	container := pairs[0].binding.Container
	before := d.counts()
	// Measurement is meaningful even when the offer leaves no track space.
	bounds, err := e.Intrinsic(t.Context(), container, layout.ContainerRequest{Width: 12})
	if err != nil || bounds.MinContent <= 12 {
		t.Fatalf("intrinsic at 12 px: %+v, %v", bounds, err)
	}
	before.measures += 2
	d.checkCalls(t, "intrinsic below the minimum", before)
	for _, width := range []float32{0, 11, 12} {
		row, err := e.Compose(t.Context(), container, layout.ContainerRequest{Width: width})
		if row.Valid() || !errors.Is(err, compose.ErrInvalidRequest) {
			t.Fatalf("at %g px: expected rejection before child work, got %v", width, err)
		}
		d.checkCalls(t, "nonpositive track", before)
	}

	// Just above 250 px, adding 12 to the first track crosses 128.
	// HBox rounds this advance upward, leaving the row one float32 step
	// wider than the offer. Never publish a silently resized row.
	width := math.Nextafter32(250, 251)
	row, err := e.Compose(t.Context(), container, layout.ContainerRequest{Width: width})
	var ext *layout.ExtensionError
	if row.Valid() || !errors.Is(err, errColumnWidth) || !errors.Is(err, compose.ErrInvalidExtensionOutput) ||
		!errors.As(err, &ext) || ext.Capability != container.Capability() {
		t.Fatalf("expected a packing error for this capability, got %v", err)
	}
	row, err = e.Compose(t.Context(), container, layout.ContainerRequest{Width: 250})
	if info, ok := row.Info(); err != nil || !ok || info.Width != 250 {
		t.Fatalf("retry at 250 px: %+v, %v", info, err)
	}
}

func TestColumnsEqualInputs(t *testing.T) {
	f := prepareColumns(t)
	// Call the policy directly so execution's own width checks cannot mask
	// a bad request. No child service should be needed to reject it.
	policy := TwoColumns{Gap: 12}
	for _, w := range []float32{-1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		bounds, err := policy.Intrinsic(compose.MeasureRequest{Items: f.args, Width: w})
		if bounds != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidRequest) {
			t.Fatalf("measure at %g: %+v, %v", w, bounds, err)
		}
		row, err := policy.Compose(compose.ComposeRequest{Items: f.args, ContentWidth: w})
		if row.Valid() || !errors.Is(err, compose.ErrInvalidRequest) {
			t.Fatalf("compose at %g: %v", w, err)
		}
	}
	for _, tc := range []struct {
		items []compose.Content
		gap   float32
		cause error
	}{
		{f.args[:1], 12, compose.ErrInvalidContent},
		{[]compose.Content{f.args[0], f.args[1], f.args[0]}, 12, compose.ErrInvalidContent},
		{f.args, -1, compose.ErrInvalidRequest},
		{f.args, float32(math.NaN()), compose.ErrInvalidRequest},
		{f.args, float32(math.Inf(1)), compose.ErrInvalidRequest},
	} {
		pair, err := arrange(f.host.src.Source, "columns", TwoColumns{Gap: tc.gap}, tc.items...)
		if err != nil {
			t.Fatal(err)
		}
		e := f.open(t, pair)
		before := f.counts()
		q := layout.ContainerRequest{Width: 412}
		bounds, err := e.Intrinsic(t.Context(), pair.binding.Container, q)
		if bounds != (layout.IntrinsicWidths{}) || !errors.Is(err, tc.cause) {
			t.Fatalf("measure %d items with gap %g: %+v, %v", len(tc.items), tc.gap, bounds, err)
		}
		row, err := e.Compose(t.Context(), pair.binding.Container, q)
		if row.Valid() || !errors.Is(err, tc.cause) {
			t.Fatalf("compose %d items with gap %g: %v", len(tc.items), tc.gap, err)
		}
		f.checkCalls(t, "invalid columns", before)
	}
}

func TestColumnsEqualIntrinsicRounding(t *testing.T) {
	f := prepareColumns(t)
	controls := f.direct(t, 200)
	minimum := 2 * controls[0].bounds.MinContent
	maximum := 2 * controls[1].bounds.MaxContent
	pair := f.declare(t, &tracedColumns{policy: TwoColumns{}})
	f.measureColumns(t, f.open(t, pair), pair, 412, layout.IntrinsicWidths{MinContent: minimum, MaxContent: maximum})
	// A positive addition smaller than one step must still enlarge each
	// endpoint, even if ordinary addition in float64 loses the gap.
	pair = f.declare(t, &tracedColumns{policy: TwoColumns{Gap: math.SmallestNonzeroFloat32}})
	f.measureColumns(t, f.open(t, pair), pair, 412, layout.IntrinsicWidths{
		MinContent: math.Nextafter32(minimum, math.MaxFloat32),
		MaxContent: math.Nextafter32(maximum, math.MaxFloat32),
	})
	// With the largest finite gap, neither positive advance fits.
	pair = f.declare(t, TwoColumns{Gap: math.MaxFloat32})
	bounds, err := f.open(t, pair).Intrinsic(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: 412})
	if bounds != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
		t.Fatalf("expected unrepresentable intrinsic bounds, got %+v, %v", bounds, err)
	}
}
