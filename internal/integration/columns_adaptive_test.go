package integration_test

import (
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func (s authoredSources) checkColumnStack(t *testing.T, stack compose.Box, width, gap float32, controls [2]columnControl) {
	t.Helper()
	left, right := controls[0].block, controls[1].block
	info, ok := stack.Info()
	children := stack.Children()
	if !ok || info.Width != width || info.Height != left.height+gap+right.height || len(children) != 3 {
		t.Fatalf("at %g px: got stack %+v with %d children", width, info, len(children))
	}
	for i, y := range []float32{0, left.height, left.height + gap} {
		p := children[i]
		if p.X != 0 || p.Y != y {
			t.Fatalf("at %g px: child %d at (%g,%g), want (0,%g)", width, i, p.X, p.Y, y)
		}
	}
	checkColumnSpacer(t, children[1].Box, 0, gap)
	s.checkColumnChildren(t, children, width, controls)
}

func TestColumnsAdaptive(t *testing.T) {
	f := prepareColumns(t)
	gap, err := columnsGap(f.host.src)
	if err != nil {
		t.Fatal(err)
	}
	before := f.counts()
	equal := f.declare(t, &tracedColumns{policy: TwoColumns{Gap: gap}})
	first := f.open(t, equal)

	// Copy the application pair. Both executions use the same panel,
	// container capability, child handles and borrowed document service.
	adaptive := equal
	adaptive.binding.Callback = &tracedColumns{policy: AdaptiveColumns{Gap: gap}}
	second := f.open(t, adaptive)
	f.checkCalls(t, "formatter substitution", before)

	wide := f.direct(t, 200)
	narrow := f.direct(t, 272)
	left, right := narrow[0].bounds, narrow[1].bounds
	stackBounds := layout.IntrinsicWidths{
		MinContent: max(left.MinContent, right.MinContent),
		MaxContent: max(left.MaxContent, right.MaxContent),
	}
	rowBounds := layout.IntrinsicWidths{
		MinContent: 2*stackBounds.MinContent + gap,
		MaxContent: 2*stackBounds.MaxContent + gap,
	}

	// Expected results come from independent child layouts. Only the
	// offered width goes to the execution on each trial.
	type trial struct {
		width, track float32
		controls     [2]columnControl
		bounds       layout.IntrinsicWidths
		check        func(*testing.T, compose.Box, float32, float32, [2]columnControl)
	}
	wideRow := trial{412, 200, wide, rowBounds, f.sources.checkEqualRow}
	narrowStack := trial{272, 272, narrow, stackBounds, f.sources.checkColumnStack}
	below := trial{319, 319, f.direct(t, 319), stackBounds, f.sources.checkColumnStack}
	at := trial{320, 154, f.direct(t, 154), rowBounds, f.sources.checkEqualRow}
	// Offers are CSS pixels and may fall between whole numbers.
	w := math.Nextafter32(320, 0)
	justBelow := trial{w, w, f.direct(t, w), stackBounds, f.sources.checkColumnStack}
	checkLayout := func(e *compose.Execution, tc trial) {
		t.Helper()
		box := f.composeColumns(t, e, adaptive, tc.width, tc.track)
		tc.check(t, box, tc.width, gap, tc.controls)
	}

	original := f.composeColumns(t, first, equal, 412, 200)
	f.sources.checkEqualRow(t, original, 412, gap, wide)
	for _, tc := range []trial{wideRow, narrowStack, wideRow, below, at, below} {
		f.measureColumns(t, second, adaptive, tc.width, tc.bounds)
		checkLayout(second, tc)
	}
	// The first execution still lays out a row at the adaptive stack width.
	f.measureColumns(t, first, equal, 272, rowBounds)
	row := f.composeColumns(t, first, equal, 272, 130)
	f.sources.checkEqualRow(t, row, 272, gap, f.direct(t, 130))
	f.sources.checkEqualRow(t, original, 412, gap, wide)

	// Start each kind of request on its own execution. Neither operation
	// can depend on the other running first or on a previous mode choice.
	measurementOnly := f.open(t, adaptive)
	for _, tc := range []trial{justBelow, at, justBelow} {
		f.measureColumns(t, measurementOnly, adaptive, tc.width, tc.bounds)
	}
	layoutOnly := f.open(t, adaptive)
	for _, tc := range []trial{at, justBelow, at} {
		checkLayout(layoutOnly, tc)
	}
}
