package integration_test

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func TestLabelledFit(t *testing.T) {
	t.Run("width-retry", checkLabelledWidthRetry)
	for _, tc := range labelledCases() {
		t.Run(tc.name, func(t *testing.T) {
			f, pair := tc.material.declare(t)
			if err := pair.makePanel(); err != nil {
				t.Fatal(err)
			}
			formatter := pair.binding.Callback.(LabelledBlock)
			pair.binding.Callback = &tracedColumns{policy: formatter}
			panel := columnOccurrence{f, pair, formatter.Gap}
			e := f.open(t, pair)
			for _, trial := range tc.trials {
				t.Run(fmt.Sprintf("%g", trial.width), func(t *testing.T) {
					occupied := trial.width
					if tc.material.description == labelledWord && trial.width == 220 {
						occupied = 241.162109375
					}
					trial.checkFit(t, e, panel, occupied)
				})
			}
			f.checkPreparation(t, []string{tc.material.label, tc.material.description})
		})
	}
}

// Compare the finished box's physical fit with selection from the original
// panel. Even a failed attempt must consult the formatter at this width.
func (trial labelledTrial) checkFit(t *testing.T, e *compose.Execution, o columnOccurrence, occupiedWidth float32) {
	t.Helper()
	controls, _ := trial.controls(t, o.columnsFixture, o.gap)
	panel, _ := o.pair.panel.Info()
	occupied := layout.Rect{W: occupiedWidth, H: trial.height}
	check := func(box compose.Box) {
		t.Helper()
		inside := panelInterior(t, box, panel.Block.SourceIdentity(), occupied)
		trial.check(t, o.sources, inside, o.gap, controls)
	}
	sel, err := e.Layout(t.Context(), o.pair.panel, compose.LayoutRequest{Width: trial.width})
	whole := completeColumnPanel(t, sel, err)
	check(whole)
	trace := o.pair.binding.Callback.(*tracedColumns)
	fit := func(height float32, want bool) {
		t.Helper()
		fits, err := layout.BoxFits(whole, trial.width, height)
		if err != nil || fits != want {
			t.Fatalf("BoxFits at %g × %g: %t, %v, want %t", trial.width, height, fits, err, want)
		}
		before := *trace
		filled := fillColumnPanel(t, e, o.pair.panel, trial.width, height, want)
		o.checkLabelledRequests(t, trace, before, trial.width, trial.tracks)
		if want {
			check(filled.Box())
		}
	}
	if !trial.row {
		fit(controls[0].block.height, false) // just the label, even when it wraps
	}
	fit(math.Nextafter32(trial.height, 0), false)
	fit(trial.height, occupiedWidth <= trial.width)
	if occupiedWidth > trial.width {
		fit(2*trial.height, false) // extra height cannot cure horizontal overflow
	}
}

func checkLabelledWidthRetry(t *testing.T) {
	f, pair := (labelledMaterial{"Operating system", 700, labelledDescription}).declare(t)
	if err := pair.makePanel(); err != nil {
		t.Fatal(err)
	}
	panel, _ := pair.panel.Info()
	origins := f.columnOrigins()
	proof := func(sel compose.Selection) columnProof {
		t.Helper()
		return origins.proof(t, sel.Box(), panel.Block.SourceIdentity())
	}

	// Save a successful row before reducing the frame height.
	// Keep the original declaration for a separate, fresh narrow trial.
	traced := pair
	trace := &tracedColumns{policy: pair.binding.Callback.(LabelledBlock)}
	traced.binding.Callback = trace
	e := f.open(t, traced)
	wide := [2]float32{152.6171875, 375.3828125}
	narrow := [2]float32{360, 360}
	fill := func(input compose.Content, width, height float32, tracks [2]float32, want bool) compose.Selection {
		t.Helper()
		before := *trace
		sel := fillColumnPanel(t, e, input, width, height, want)
		f.checkLabelledRequests(t, trace, before, width, tracks)
		return sel
	}
	first := fill(pair.panel, 540, 58.59375, wide, true)
	row := proof(first)
	miss := fill(pair.panel, 540, 58, wide, false)
	retry := fill(miss.Rest(), 360, 100, narrow, true)
	stack := proof(retry)
	if row.interior.Height != 58.59375 || row.children[2].x != 164.6171875 || row.children[2].y != 0 ||
		stack.interior.Height != 99.890625 || stack.children[2].x != 0 || stack.children[2].y != 41.296875 {
		t.Fatal("expected a wide row followed by a narrow stack")
	}
	fresh := fillColumnPanel(t, f.open(t, pair), pair.panel, 360, 100, true)
	if !reflect.DeepEqual(stack, proof(fresh)) {
		t.Fatal("narrow retry differs from a fresh stack")
	}
	again := fill(pair.panel, 540, 58.59375, wide, true)
	if !reflect.DeepEqual(row, proof(again)) || !reflect.DeepEqual(row, proof(first)) {
		t.Fatal("width changes altered the repeated or retained row")
	}
}
