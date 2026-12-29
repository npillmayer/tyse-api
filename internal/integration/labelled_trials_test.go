package integration_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

// Compare the declaration with the independently extracted controls, then
// use the exact declared handles for direct layouts and both callback traces.
func (m labelledMaterial) declare(t *testing.T) (columnsFixture, arrangement) {
	t.Helper()
	f := m.prepare(t)
	before := f.counts()
	pair, args, err := declareLabelled(f.host)
	if err != nil {
		t.Fatal(err)
	}
	for i, arg := range args {
		got, ok := arg.Info()
		want, _ := f.args[i].Info()
		if !ok || got != want || arg.Empty() {
			t.Fatalf("child %d differs from its original block", i)
		}
	}
	if _, err := pair.binding.Container.BindInterior(f.host.block); err != nil {
		t.Fatalf("declaration lost the original host scope: %v", err)
	}
	f.args = args
	f.checkCalls(t, "labelled declaration", before)
	return f, pair
}

// The decision is independent of any previous Intrinsic call. Each Compose
// must measure both inputs at the offer and lay them out at the final widths.
func (f columnsFixture) composeLabelled(t *testing.T, e *compose.Execution, pair arrangement, width float32, tracks [2]float32) compose.Box {
	t.Helper()
	trace := pair.binding.Callback.(*tracedColumns)
	before := *trace
	calls := f.counts()
	box, err := e.Compose(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: width})
	if err != nil {
		t.Fatalf("compose at %g px: %v", width, err)
	}
	f.checkLabelledRequests(t, trace, before, width, tracks)
	calls.measures += 2
	calls.fits += 2
	f.checkCalls(t, "labelled composition", calls)
	return box
}

func (f columnsFixture) checkLabelledRequests(t *testing.T, trace *tracedColumns, before tracedColumns, width float32, tracks [2]float32) {
	t.Helper()
	measured := trace.measured[len(before.measured):]
	laidOut := trace.laidOut[len(before.laidOut):]
	if trace.measures != before.measures || trace.layouts != before.layouts+1 ||
		!slices.Equal(measured, []columnRequest{{f.args[0], width}, {f.args[1], width}}) ||
		!slices.Equal(laidOut, []columnRequest{{f.args[0], tracks[0]}, {f.args[1], tracks[1]}}) {
		t.Fatalf("compose at %g px: measured %v, laid out %v, want tracks %v", width, measured, laidOut, tracks)
	}
}

// Expected track widths and heights are pinned independently of decide.
// The direct controls supply the original sources, styles and line breaks.
type labelledTrial struct {
	width, height float32
	row           bool
	tracks        [2]float32
}

func (trial labelledTrial) controls(t *testing.T, f columnsFixture, gap float32) ([2]columnControl, layout.IntrinsicWidths) {
	t.Helper()
	controls := f.direct(t, trial.width)
	label, body := controls[0].bounds, controls[1].bounds
	if !trial.row {
		return controls, layout.IntrinsicWidths{
			MinContent: max(label.MinContent, body.MinContent),
			MaxContent: max(label.MaxContent, body.MaxContent),
		}
	}
	for i, track := range trial.tracks {
		controls[i].block = f.layout(t, f.args[i], track, 1)
	}
	return controls, layout.IntrinsicWidths{
		MinContent: label.MaxContent + gap + body.MinContent,
		MaxContent: label.MaxContent + gap + body.MaxContent,
	}
}

func (trial labelledTrial) check(t *testing.T, s authoredSources, box compose.Box, gap float32, controls [2]columnControl) {
	t.Helper()
	info, ok := box.Info()
	children := box.Children()
	if !ok || info.Width != trial.width || info.Height != trial.height || len(children) != 3 || box.Fragmentation().Valid() {
		t.Fatalf("want one indivisible %g × %g block with three placements, got %+v and %d placements", trial.width, trial.height, info, len(children))
	}
	occupied := layout.Rect{W: trial.width, H: trial.height}
	if !trial.row {
		occupied.W = max(controls[0].block.width, controls[1].block.width)
	}
	if info.AllocationBounds != occupied || info.ContentBounds != occupied {
		t.Fatalf("at %g px: want both bounds %+v, got %+v", trial.width, occupied, info)
	}
	if !trial.row {
		s.checkColumnStack(t, box, trial.width, gap, controls)
		return
	}
	for i, x := range []float32{0, trial.tracks[0], trial.tracks[0] + gap} {
		p := children[i]
		if p.X != x || p.Y != 0 {
			t.Fatalf("placement %d at (%g,%g), want (%g,0)", i, p.X, p.Y, x)
		}
	}
	checkColumnSpacer(t, children[1].Box, gap, 0)
	s.checkBlockPair(t, children, trial.tracks, controls)
}

type labelledCase struct {
	name     string
	material labelledMaterial
	trials   []labelledTrial
}

func labelledCases() []labelledCase {
	return []labelledCase{
		{"bold", labelledMaterial{"Requires", 700, labelledDescription}, []labelledTrial{
			{360, 87.890625, true, [2]float32{76.640625, 271.359375}},
			{220, 158.484375, false, [2]float32{220, 220}},
		}},
		{"long", labelledMaterial{"Operating system", 700, labelledDescription}, []labelledTrial{
			{360, 99.890625, false, [2]float32{360, 360}},
			{540, 58.59375, true, [2]float32{152.6171875, 375.3828125}},
			{144, 246.375, false, [2]float32{144, 144}},
		}},
		{"regular", labelledMaterial{"Requires", 400, labelledDescription}, []labelledTrial{
			{220, 175.78125, true, [2]float32{71.357421875, 136.642578125}},
		}},
		{"one-word", labelledMaterial{"Requires", 700, labelledWord}, []labelledTrial{
			{320, 70.59375, false, [2]float32{320, 320}},
			{220, 70.59375, false, [2]float32{220, 220}},
		}},
	}
}

func TestLabelledFormatter(t *testing.T) {
	for _, tc := range labelledCases() {
		t.Run(tc.name, func(t *testing.T) {
			f, declaration := tc.material.declare(t)
			formatter := declaration.binding.Callback.(LabelledBlock)
			for _, trial := range tc.trials {
				controls, bounds := trial.controls(t, f, formatter.Gap)
				for _, measureFirst := range []bool{false, true} {
					t.Run(fmt.Sprintf("%g/measure-first=%t", trial.width, measureFirst), func(t *testing.T) {
						before := f.counts()
						pair := declaration
						pair.binding.Callback = &tracedColumns{policy: formatter}
						e := f.open(t, pair)
						f.checkCalls(t, "labelled binding", before)
						if measureFirst {
							f.measureColumns(t, e, pair, trial.width, bounds)
						}
						box := f.composeLabelled(t, e, pair, trial.width, trial.tracks)
						calls := f.counts()
						trial.check(t, f.sources, box, formatter.Gap, controls)
						f.checkCalls(t, "labelled box inspection", calls)
					})
				}
			}
			f.checkPreparation(t, []string{tc.material.label, tc.material.description})
		})
	}
}
