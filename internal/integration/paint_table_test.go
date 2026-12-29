package integration_test

import (
	"context"
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func TestRepeatedTableHeaderProof(t *testing.T) {
	backend, calls := boxPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	doc, err := content.Load(strings.NewReader(proofTableHTML), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	src := prepareSource(t, doc, backend, fitter)
	completed := layoutProofTable(t, src)
	table, err := content.BoxTable(completed)
	if err != nil {
		t.Fatal(err)
	}
	cap, _ := layout.NewCapability("table row extension")
	input, err := compose.NewTableContent(completed, compose.TableBreakSpec{Capability: cap})
	if err != nil {
		t.Fatal(err)
	}
	invocations := 0
	callback := compose.FragmenterFunc(func(ctx context.Context, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
		invocations++
		return layout.EnumerateSplits(ctx, q, y)
	})
	ex, err := compose.NewExecution(compose.ExecutionConfig{Fragmenters: []compose.FragmenterBinding{{Capability: cap, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ex.Close()
	state := proofFlow(t, proofBlock(t, input))

	// Fragmentation, resumption and painting use only the completed table.
	if err := src.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := src.session.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed, fitter.sealed = true, true
	base, fitCalls := *calls, fitter.calls

	var outputs []layout.Box
	var heights []float32
	originalHeader := table.Header()
	remaining := table.Rows()
	for index, units := range []uint64{3, 1, 1} {
		height := tableCutHeight(t, input, units)
		if index == 0 || index == 2 {
			height += 5 // opening or closing padding and border
		}
		width := []float32{220, 250, 250}[index]
		direct, err := ex.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: height, Policy: compose.MostProgress})
		if err != nil || !direct.Progress() {
			t.Fatal("direct", index, err)
		}
		selected, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: width, Height: height, Fragments: ex}, nil)
		if err != nil || !selected.Progress() {
			t.Fatal("flow", index, err)
		}
		checkProofGeometry(t, "direct/flow table fragment", direct.Box(), selected.Box())
		sequence := direct.Box().Children()[0].Box.Children()[0].Box.Sequence()
		if sequence.Prefix().Children()[0].Box != originalHeader || !reflect.DeepEqual(sequence.Tracks(), table.Geometry().Columns()) {
			t.Fatal("header copied or columns changed")
		}
		if uint64(len(remaining)) < units || !slices.Equal(sequence.Units(), remaining[:units]) {
			t.Fatal("wrong retained rows in fragment", index)
		}
		remaining = remaining[units:]
		next, err := selected.Accept(state)
		if err != nil {
			t.Fatal(err)
		}
		state = next
		input = direct.Rest()
		outputs = append(outputs, direct.Box())
		heights = append(heights, height)
	}
	if len(remaining) != 0 || !input.Empty() || state.Register().Len() != 0 || invocations == 0 {
		t.Fatal("fragmenter did not consume the table")
	}
	if fitter.calls != fitCalls || *calls != base {
		t.Fatal("resumption performed source work")
	}
	combined, err := compose.VBox(outputs...)
	if err != nil {
		t.Fatal("coverage across fragments", err)
	}
	if err := ex.Close(); err != nil {
		t.Fatal(err)
	}
	before := invocations
	checkHeaderOccurrences(t, combined, originalHeader, len(outputs))
	proof := drawTableFragments(t, outputs, heights)
	if proof != drawTableFragments(t, outputs, heights) || invocations != before || fitter.calls != fitCalls || *calls != base {
		t.Fatal("replay changed output or invoked execution")
	}
	checkSVG(t, "table-fragments.svg", "TYSE_API_TABLE_FRAGMENTS_PROOF", []byte(proof))
}

const proofTableHTML = `<style>table{border-collapse:separate;border-spacing:3px 4px;table-layout:auto;empty-cells:show;padding:4px;border:1px solid #8b623b;background:#fff8e9}` +
	`th,td{vertical-align:top;padding:3px;border:1px solid #9aa8b6}` +
	`th{background:#e8f0f8;color:#183852;font-weight:bold;text-align:center}` +
	`td{background:#fff;color:#245f38}td:first-child{text-align:right}</style>` +
	`<body style="font-size:20px;hyphens:none"><table>` +
	`<thead><tr><th>Item</th><th>Description</th></tr></thead><tbody>` +
	`<tr><td>1</td><td>First row of material.</td></tr>` +
	`<tr><td>2</td><td>Another completed row.</td></tr>` +
	`<tr><td>3</td><td>Three rows fit here.</td></tr>` +
	`<tr><td>4</td><td>The header appears again.</td></tr>` +
	`<tr><td>5</td><td>Last row; fixed columns.</td></tr></tbody></table></body>`

func layoutProofTable(t *testing.T, src sourceFixture) layout.Box {
	t.Helper()
	items, err := src.whole.Items()
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	native, err := items[0].Content()
	if err != nil {
		t.Fatal(err)
	}
	completed, err := src.service.Layout(t.Context(), native, compose.LayoutRequest{Width: 220})
	if err != nil {
		t.Fatal(err)
	}
	return completed.Box()
}

func tableCutHeight(t *testing.T, input compose.Content, units uint64) float32 {
	t.Helper()
	fixed := proofBlock(t, input).Custom().Fixed()
	for _, cut := range layout.SplitCuts(fixed) {
		a, err := layout.SplitAt(fixed, cut)
		if err != nil {
			t.Fatal(err)
		}
		if a.Progress() == units {
			info, _ := a.Box().Info()
			return info.Height
		}
	}
	t.Fatalf("no table cut after %d rows", units)
	return 0
}

// One original header is presented at a distinct occurrence in each region.
func checkHeaderOccurrences(t *testing.T, combined, header layout.Box, want int) {
	t.Helper()
	var seen []layout.BoxOccurrence
	err := layout.WalkBox(combined, func(v layout.BoxVisit) error {
		if v.Box == header {
			for _, earlier := range seen {
				if earlier.Equal(v.Occurrence) {
					t.Fatal("reused header occurrence")
				}
			}
			seen = append(seen, v.Occurrence)
		}
		return nil
	})
	if err != nil || len(seen) != want {
		t.Fatalf("got %d header occurrences, want %d, error %v", len(seen), want, err)
	}
}

func drawTableFragments(t *testing.T, outputs []layout.Box, heights []float32) string {
	t.Helper()
	svg := newSVGPaths()
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="700" viewBox="0 0 600 350"><rect width="600" height="350" fill="white"/><g font-family="sans-serif" font-size="8" fill="#333"><text x="12" y="12">Header + three rows</text><text x="195" y="12">Header + one row</text><text x="405" y="12">Header + final row</text></g>`)

	headers := 0
	var edges [][2]bool
	for index, box := range outputs {
		x := []float32{16, 260, 540}[index]
		width := []float32{220, 250, 250}[index]
		fmt.Fprintf(svg, `<rect x="%g" y="18" width="%g" height="%g" fill="none" stroke="#d5dbe2" stroke-width="0.5" stroke-dasharray="2 2"/>`, .75*float64(x), .75*float64(width), .75*float64(heights[index]))
		d := quiet()
		d.Box = func(c content.FitContainer, r layout.Rect) error {
			info, _ := c.Box.Info()
			if info.Kind == layout.BoxTableHeaderGroup {
				headers++
			}
			if info.Kind == layout.BoxTable {
				edges = append(edges, [2]bool{c.First, c.Last})
			}
			if c.Paint.Background != (color.NRGBA{}) {
				svg.background(r, c.Paint.Background)
			}
			svg.borders(r, c)
			return nil
		}
		svg.box(t, box, x, 24, d)
	}
	if headers != 3 || svg.glyphs < 100 || !reflect.DeepEqual(edges, [][2]bool{{true, false}, {false, false}, {false, true}}) {
		t.Fatal(headers, svg.glyphs, edges)
	}
	svg.WriteString("</svg>\n")
	return svg.String()
}
