package integration_test

import (
	"errors"
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func TestLabelledPolicy(t *testing.T) {
	widths := func(minimum, maximum float32) layout.IntrinsicWidths {
		return layout.IntrinsicWidths{MinContent: minimum, MaxContent: maximum}
	}
	row := func(label, description float32, bounds layout.IntrinsicWidths) labelledPlan {
		return labelledPlan{row: true, labelWidth: label, descriptionWidth: description, bounds: bounds}
	}
	stack := func(width float32, bounds layout.IntrinsicWidths) labelledPlan {
		return labelledPlan{labelWidth: width, descriptionWidth: width, bounds: bounds}
	}
	below := func(w float32) float32 { return math.Nextafter32(w, 0) }
	above := func(w float32) float32 { return math.Nextafter32(w, math.MaxFloat32) }

	// The pinned inputs come from TestLabelledControls. Keep the expected
	// track widths and intrinsic endpoints independent of the policy.
	bold := widths(76.640625, 76.640625)
	regular := widths(71.357421875, 71.357421875)
	long := widths(87.34375, 152.6171875)
	body := widths(112.12890625, 681.982421875)
	word := widths(241.162109375, 241.162109375)
	boldRow := widths(200.76953125, 770.623046875)
	wordRow := widths(329.802734375, 329.802734375)
	const third, minimum = 229.921875, 329.802734375
	const tiny = math.SmallestNonzeroFloat32

	for _, tc := range []struct {
		name               string
		width, gap         float32
		label, description layout.IntrinsicWidths
		want               labelledPlan
	}{
		{"short", 360, 12, bold, body, row(76.640625, 271.359375, boldRow)},
		{"long", 360, 12, long, body, stack(360, body)},
		{"long-wide", 540, 12, long, body, row(152.6171875, 375.3828125, widths(276.74609375, 846.599609375))},
		{"long-wrapped", 144, 12, long, body, stack(144, body)},
		{"regular", 220, 12, regular, body, row(71.357421875, 136.642578125, widths(195.486328125, 765.33984375))},
		{"bold", 220, 12, bold, body, stack(220, body)},
		{"one-word", 320, 12, bold, word, stack(320, word)},

		// At each cutoff the other constraint has room to spare. The step
		// above the description cutoff spans two steps at the track width.
		{"third-below", below(third), 12, bold, body, stack(below(third), body)},
		{"third-equal", third, 12, bold, body, row(76.640625, 141.28125, boldRow)},
		{"third-above", above(third), 12, bold, body, row(76.640625, above(141.28125), boldRow)},
		{"minimum-below", below(minimum), 12, bold, word, stack(below(minimum), word)},
		{"minimum-equal", minimum, 12, bold, word, row(76.640625, 241.162109375, wordRow)},
		{"minimum-above", above(minimum), 12, bold, word, row(76.640625, above(above(241.162109375)), wordRow)},

		// Change only the description minimum. The label's smaller minimum
		// is irrelevant in the row, where the full 20 px are reserved.
		{"minimum-fits", 100, 10, widths(5, 20), widths(70, 120), row(20, 70, widths(100, 150))},
		{"minimum-misses", 100, 10, widths(5, 20), widths(above(70), 120), stack(100, widths(above(70), 120))},
		{"stack-label-min", 100, 12, widths(60, 80), widths(35, 160), stack(100, widths(60, 160))},
		{"stack-label-max", 100, 12, widths(35, 160), widths(60, 80), stack(100, widths(60, 160))},
		{"zero-gap", 90, 0, widths(5, 30), widths(0, 40), row(30, 60, widths(30, 70))},
		{"zero-label", 90, 0, widths(0, 0), widths(0, 40), stack(90, widths(0, 40))},
		{"zero-remaining", 90, 60, widths(5, 30), widths(0, 40), stack(90, widths(5, 40))},
		{"oversized-gap", 90, math.MaxFloat32, widths(5, 30), widths(0, 40), stack(90, widths(5, 40))},
		{"zero-containing-width", 0, 12, bold, body, stack(0, body)},

		// The exact product is halfway between float32 values. Rounding
		// 3*label to nearest before comparing would admit this row.
		{"rounded-third", 3 + 4*0x1p-22, 0, widths(1, 1+3*0x1p-23), widths(1, 2), stack(3+4*0x1p-22, widths(1, 2))},
		// Positive advances can disappear even in float64. The remaining
		// track rounds inward, whereas each intrinsic endpoint rounds outward.
		{"tiny-gap", 128, tiny, widths(16, 32), widths(64, 128), row(32, below(96), widths(above(96), above(160)))},
		{"tiny-gap-at-limit", 96, tiny, widths(16, 32), widths(64, 128), stack(96, widths(64, 128))},
		{"exact-sum", 8, 0x1p-24, widths(1, 1), widths(0x1p-24, 1), row(1, below(7), widths(above(1), above(2)))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := LabelledBlock{Gap: tc.gap}
			for _, forLayout := range []bool{false, true} {
				offer, err := b.offer(tc.width, forLayout)
				if forLayout && tc.width == 0 {
					if !errors.Is(err, compose.ErrInvalidRequest) {
						t.Fatalf("zero layout width: %v", err)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				got, err := offer.decide(tc.label, tc.description)
				if err != nil || got != tc.want {
					t.Fatalf("at %g px (layout=%t): got %+v, %v, want %+v", tc.width, forLayout, got, err, tc.want)
				}
			}
		})
	}

	t.Run("invalid-requests", checkInvalidLabelledRequests)
	t.Run("invalid-widths", func(t *testing.T) {
		checkInvalidLabelledWidths(t, bold, body)
	})
}

func checkInvalidLabelledRequests(t *testing.T) {
	t.Helper()
	for _, bad := range []float32{-1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		for _, forLayout := range []bool{false, true} {
			if _, err := (LabelledBlock{Gap: bad}).offer(360, forLayout); !errors.Is(err, compose.ErrInvalidRequest) {
				t.Fatalf("gap %g (layout=%t): %v", bad, forLayout, err)
			}
			if _, err := (LabelledBlock{Gap: 12}).offer(bad, forLayout); !errors.Is(err, compose.ErrInvalidRequest) {
				t.Fatalf("width %g (layout=%t): %v", bad, forLayout, err)
			}
		}
	}
}

func checkInvalidLabelledWidths(t *testing.T, bold, body layout.IntrinsicWidths) {
	t.Helper()
	offer, err := (LabelledBlock{Gap: 12}).offer(360, false)
	if err != nil {
		t.Fatal(err)
	}
	reject := func(label, description layout.IntrinsicWidths) {
		t.Helper()
		got, err := offer.decide(label, description)
		if got != (labelledPlan{}) || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
			t.Fatalf("label %+v, description %+v: got %+v, %v", label, description, got, err)
		}
	}
	for _, bad := range []layout.IntrinsicWidths{
		{MinContent: -1, MaxContent: 2}, {MinContent: 2, MaxContent: 1},
		{MinContent: float32(math.NaN()), MaxContent: 1}, {MaxContent: float32(math.Inf(1))},
	} {
		reject(bad, body)
		reject(bold, bad)
	}
	// Both children are valid. The selected row's maximum overflows.
	reject(bold, layout.IntrinsicWidths{MinContent: 1, MaxContent: math.MaxFloat32})
}
