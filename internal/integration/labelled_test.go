package integration_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

const (
	labelledDescription = "A working installation of Go and access to the application's configuration directory."
	labelledWord        = "DocumentationConfiguration"
)

type labelledMaterial struct {
	label       string
	weight      int
	description string
}

func (m labelledMaterial) html() string {
	return fmt.Sprintf(`<div data-tyse="labelled" data-gap="12">
  <div class="label" style="font-weight:%d"><p>%s</p></div>
  <div class="description"><p>%s</p></div>
</div>`, m.weight, m.label, m.description)
}

func (m labelledMaterial) prepare(t *testing.T) columnsFixture {
	t.Helper()
	story := authoredStory{
		name: "labelled.html", html: authoredPrefix + m.html() + "</body>", element: "div",
		roles: []string{"label", "description"}, text: []string{m.label, m.description},
	}
	f := prepareBlockPair(t, story, "labelled", "label", "description")
	m.checkWeights(t, f)
	return f
}

func (m labelledMaterial) checkWeights(t *testing.T, f columnsFixture) {
	t.Helper()
	for i, weight := range []int{m.weight, 400} {
		src := f.sources.groups[f.groups[i].Group.SourceIdentity()]
		input := src.input
		if input.TextStyle.Weight != weight {
			t.Fatalf("%s: resolved weight %d, want %d", src.role, input.TextStyle.Weight, weight)
		}
		var end uint64
		for _, span := range input.Styles {
			if span.Start != end || span.End <= span.Start || span.Style.Weight != weight {
				t.Fatalf("%s: expected weight %d from byte %d, got %+v", src.role, weight, end, span)
			}
			end = span.End
		}
		if end != uint64(len(input.Text)) {
			t.Fatalf("%s: style coverage ends at byte %d of %d", src.role, end, len(input.Text))
		}
	}
}

// Pin the breaks from the original paragraph. Even when two offers give
// the same line count, they need not put the same words on each line.
func (m labelledMaterial) descriptionLines(t *testing.T, width float32) []string {
	t.Helper()
	if m.description == labelledWord {
		return []string{labelledWord}
	}
	switch width {
	case 540:
		return []string{"A working installation of Go and access to the application's", "configuration directory."}
	case 375.3828125:
		return []string{"A working installation of Go and access to the", "application's configuration directory."}
	case 360:
		return []string{"A working installation of Go and access to", "the application's configuration directory."}
	case 271.359375:
		return []string{"A working installation of Go and", "access to the application's", "configuration directory."}
	case 220:
		return []string{"A working installation of", "Go and access to the", "application's", "configuration directory."}
	case 144:
		return []string{"A working", "installation of Go", "and access to the", "application's", "configuration", "directory."}
	case 136.642578125:
		return []string{"A working", "installation of", "Go and access to", "the application's", "configuration", "directory."}
	}
	t.Fatalf("no description control at %g px", width)
	return nil
}

func checkLabelledLines(t *testing.T, block columnLayout, width float32, lines []string) {
	t.Helper()
	if len(block.parts) != 1 {
		t.Fatalf("at %g px: got %d paragraphs, want one", width, len(block.parts))
	}
	height := float32(len(lines)) * authoredLineHeight
	if block.width != width || block.height != height || !slices.Equal(block.parts[0].lines, lines) {
		t.Fatalf("got %q at %g × %g, want %q at %g × %g", block.parts[0].lines, block.width, block.height, lines, width, height)
	}
}

// Lay out just one original div at a specified measure. Check the actual
// face retained by every glyph, independently of the resolved CSS weight.
func (f columnsFixture) checkLabelledTrack(t *testing.T, i int, offer, allocation float32, lines []string, face string) {
	t.Helper()
	box := f.wholeBox(t, f.args[i], offer)
	block := f.sources.readColumnLayout(t, box, offer)
	checkLabelledLines(t, block, allocation, lines)
	fragment, err := content.BoxFragment(box)
	if err != nil || fragment == nil {
		t.Fatalf("child %d at %g px: missing source fragment: %v", i, offer, err)
	}
	proof := f.columnOrigins()[i].paragraph(t, fragment)
	for j, glyph := range proof.Glyphs {
		if glyph.FaceSHA256 != face {
			t.Fatalf("child %d at %g px: glyph %d used face %s, want %s", i, offer, j, glyph.FaceSHA256, face)
		}
	}

	// A complete selection can still extend beyond the CSS rectangle.
	info, _ := box.Info()
	want := layout.Rect{W: allocation, H: block.height}
	if info.AllocationBounds != want || info.ContentBounds != want {
		t.Fatalf("child %d at %g px: expected both bounds %+v, got %+v", i, offer, want, info)
	}
	if fits, err := layout.BoxFits(box, offer, block.height); err != nil || fits != (allocation <= offer) {
		t.Fatalf("child %d allocated %g at %g px: BoxFits = %t, %v", i, allocation, offer, fits, err)
	}
}

func TestLabelledControls(t *testing.T) {
	bold := layout.IntrinsicWidths{MinContent: 76.640625, MaxContent: 76.640625}
	regular := layout.IntrinsicWidths{MinContent: 71.357421875, MaxContent: 71.357421875}
	long := layout.IntrinsicWidths{MinContent: 87.34375, MaxContent: 152.6171875}
	description := layout.IntrinsicWidths{MinContent: 112.12890625, MaxContent: 681.982421875}
	word := layout.IntrinsicWidths{MinContent: 241.162109375, MaxContent: 241.162109375}

	// These are independent offers to the layout service. No formatter
	// decides which widths to try or supplies any of the expected sizes.
	for _, tc := range []struct {
		name        string
		material    labelledMaterial
		label, body layout.IntrinsicWidths
		offers      []float32
		track       float32 // separate offer to the description beside the natural label
	}{
		{"bold", labelledMaterial{"Requires", 700, labelledDescription}, bold, description, []float32{360, 220}, 271.359375},
		{"long", labelledMaterial{"Operating system", 700, labelledDescription}, long, description, []float32{360, 540, 144}, 375.3828125},
		{"regular", labelledMaterial{"Requires", 400, labelledDescription}, regular, description, []float32{220}, 136.642578125},
		{"one-word", labelledMaterial{"Requires", 700, labelledWord}, bold, word, []float32{320}, 231.359375},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.material.prepare(t)
			var first [2]columnControl
			for i, width := range tc.offers {
				pair := f.direct(t, width)
				if i == 0 {
					first = pair
				}
				if pair[0].bounds != tc.label || pair[1].bounds != tc.body {
					t.Fatalf("at %g px: label %+v, description %+v, want %+v and %+v", width, pair[0].bounds, pair[1].bounds, tc.label, tc.body)
				}
				labelLines := []string{tc.material.label}
				if width == 144 {
					labelLines = []string{"Operating", "system"}
				}
				checkLabelledLines(t, pair[0].block, width, labelLines)
				checkLabelledLines(t, pair[1].block, width, tc.material.descriptionLines(t, width))

				// In all four sources the description determines both
				// intrinsic widths of the ordinary, unbound host.
				bounds, err := f.service.Intrinsic(t.Context(), f.host.block, compose.IntrinsicRequest{Width: width})
				if err != nil || bounds != tc.body {
					t.Fatalf("host at %g px: intrinsic %+v, %v, want %+v", width, bounds, err, tc.body)
				}
				f.checkUnboundPair(t, width, pair)
			}

			face := gentiumBold
			if tc.material.weight == 400 {
				face = gentiumRegular
			}
			natural := first[0].bounds.MaxContent
			f.checkLabelledTrack(t, 0, natural, natural, []string{tc.material.label}, face)
			if tc.material.description == labelledWord {
				f.checkLabelledTrack(t, 1, 320, 320, []string{labelledWord}, gentiumRegular)
			}
			allocation := max(tc.track, tc.body.MinContent)
			f.checkLabelledTrack(t, 1, tc.track, allocation, tc.material.descriptionLines(t, tc.track), gentiumRegular)

			// Reuse all three handles after the other offers, including overflow.
			width := tc.offers[0]
			again := f.direct(t, width)
			if !reflect.DeepEqual(again, first) {
				t.Fatalf("original inputs changed on repeating the %g px controls", width)
			}
			f.checkUnboundPair(t, width, again)
			if f.host.block.Empty() || f.args[0].Empty() || f.args[1].Empty() {
				t.Fatal("direct layout exhausted an original handle")
			}
			f.checkPreparation(t, []string{tc.material.label, tc.material.description})
		})
	}
}
