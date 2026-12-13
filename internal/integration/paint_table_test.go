package integration_test

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func TestRepeatedTableHeaderProof(t *testing.T) {
	backend, calls := boxPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	source := `<style>table{border-collapse:separate;border-spacing:3px 4px;table-layout:auto;empty-cells:show;padding:4px;border:1px solid #8b623b;background:#fff8e9}th,td{vertical-align:top;padding:3px;border:1px solid #9aa8b6}th{background:#e8f0f8;color:#183852;font-weight:bold;text-align:center}td{background:#fff;color:#245f38}td:first-child{text-align:right}</style><body style="font-size:20px;hyphens:none"><table><thead><tr><th>Item</th><th>Description</th></tr></thead><tbody><tr><td>1</td><td>First row of material.</td></tr><tr><td>2</td><td>Another completed row.</td></tr><tr><td>3</td><td>Three rows fit here.</td></tr><tr><td>4</td><td>The header appears again.</td></tr><tr><td>5</td><td>Last row; fixed columns.</td></tr></tbody></table></body>`
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(prepared, session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	whole, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := whole.Items()
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	native, err := items[0].Content()
	if err != nil {
		t.Fatal(err)
	}
	completed, err := service.Layout(t.Context(), native, compose.LayoutRequest{Width: 220})
	if err != nil {
		t.Fatal(err)
	}
	table, err := content.BoxTable(completed.Box())
	if err != nil {
		t.Fatal(err)
	}
	cap, _ := layout.NewCapability("table row extension")
	input, err := compose.NewTableContent(completed.Box(), compose.TableBreakSpec{Capability: cap})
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
	entry, _ := input.FlowBlock()
	state, err := flow.NewBlockFlow(registers.Register[content.Block]{}.Append(entry))
	if err != nil {
		t.Fatal(err)
	}
	// All fragmentation, resumption and painting happens after source services close.
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed = true
	fitter.sealed = true
	base := *calls
	fitCalls := fitter.calls
	var outputs []layout.Box
	var heights []float32
	originalHeader := table.Header()
	for index, units := range []uint64{3, 1, 1} {
		block, _ := input.FlowBlock()
		fixed := block.Custom().Fixed()
		var chosen layout.SplitAlternative
		for _, cut := range layout.SplitCuts(fixed) {
			a, e := layout.SplitAt(fixed, cut)
			if e != nil {
				t.Fatal(e)
			}
			if a.Progress() == units {
				chosen = a
				break
			}
		}
		if !chosen.Box().Valid() {
			t.Fatal("missing cut")
		}
		bi, _ := chosen.Box().Info()
		height := bi.Height
		if index == 0 {
			height += 5
		}
		if index == 2 {
			height += 5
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
		di, _ := direct.Box().Info()
		fi, _ := selected.Box().Info()
		if di != fi {
			t.Fatal(di, fi)
		}
		sequence := direct.Box().Children()[0].Box.Children()[0].Box.Sequence()
		if sequence.Prefix().Children()[0].Box != originalHeader || !reflect.DeepEqual(sequence.Tracks(), table.Geometry().Columns()) {
			t.Fatal("header copied or columns changed")
		}
		next, err := selected.Accept(state)
		if err != nil {
			t.Fatal(err)
		}
		state = next
		input = direct.Rest()
		outputs = append(outputs, direct.Box())
		heights = append(heights, height)
	}
	if !input.Empty() || state.Register().Len() != 0 || fitter.calls != fitCalls || !reflect.DeepEqual(*calls, base) {
		t.Fatal("resumption performed source work")
	}
	if _, err := compose.VBox(outputs...); err != nil {
		t.Fatal("coverage across fragments", err)
	}
	ex.Close()
	before := invocations
	draw := func() string {
		var svg strings.Builder
		svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="700" viewBox="0 0 600 350"><rect width="600" height="350" fill="white"/><g font-family="sans-serif" font-size="8" fill="#333"><text x="12" y="12">Header + three rows</text><text x="195" y="12">Header + one row</text><text x="405" y="12">Header + final row</text></g>`)
		outliner := renderot.New()
		glyphs, headers := 0, 0
		var edges [][2]bool
		for index, box := range outputs {
			x := []float32{16, 260, 540}[index]
			width := []float32{220, 250, 250}[index]
			fmt.Fprintf(&svg, `<rect x="%g" y="18" width="%g" height="%g" fill="none" stroke="#d5dbe2" stroke-width="0.5" stroke-dasharray="2 2"/>`, .75*float64(x), .75*float64(width), .75*float64(heights[index]))
			d := quiet()
			d.Box = func(c content.FitContainer, r layout.Rect) error {
				info, _ := c.Box.Info()
				if info.Kind == layout.BoxTableHeaderGroup {
					headers++
				}
				if info.Kind == layout.BoxTable {
					edges = append(edges, [2]bool{c.First, c.Last})
				}
				p := c.Paint
				if p.Background != (color.NRGBA{}) {
					fmt.Fprintf(&svg, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g"/>`, .75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), svgColor(p.Background), float64(p.Background.A)/255)
				}
				borders := []struct{ x1, y1, x2, y2, w float32 }{{r.X, r.Y, r.X + r.W, r.Y, c.Edges.Border.Top}, {r.X + r.W, r.Y, r.X + r.W, r.Y + r.H, c.Edges.Border.Right}, {r.X, r.Y + r.H, r.X + r.W, r.Y + r.H, c.Edges.Border.Bottom}, {r.X, r.Y, r.X, r.Y + r.H, c.Edges.Border.Left}}
				for i, b := range borders {
					if b.w > 0 {
						fmt.Fprintf(&svg, `<path d="M %g %g L %g %g" fill="none" stroke="%s" stroke-width="%g"/>`, .75*float64(b.x1), .75*float64(b.y1), .75*float64(b.x2), .75*float64(b.y2), svgColor(p.Borders[i].Color), .75*float64(b.w))
					}
				}
				return nil
			}
			err := paintty.WalkBox(t.Context(), box, x, 24, outliner, d, func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
				for j := span.Start; j < span.End; j++ {
					g, _ := r.Glyph(j)
					f, _ := r.Font(g.Font)
					o, e := outliner.Outline(f.Instance.Face(), g.GlyphID)
					if e != nil {
						return e
					}
					fmt.Fprintf(&svg, `<path d="%s" transform="translate(%g %g) scale(%g)" fill="%s"/>`, o.Path, x+g.X, y+g.Y, f.UnitsToBP, svgColor(g.Color))
					glyphs++
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if headers != 3 || glyphs < 100 || !reflect.DeepEqual(edges, [][2]bool{{true, false}, {false, false}, {false, true}}) {
			t.Fatal(headers, glyphs, edges)
		}
		svg.WriteString("</svg>\n")
		return svg.String()
	}
	proof := draw()
	if proof != draw() || invocations != before || fitter.calls != fitCalls || !reflect.DeepEqual(*calls, base) {
		t.Fatal("painting invoked execution")
	}
	if path := os.Getenv("TYSE_API_TABLE_FRAGMENTS_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		saved, err := os.ReadFile("../../compose/testdata/proof/table-fragments.svg")
		if err != nil || string(saved) != proof {
			t.Fatal("table proof changed", err)
		}
	}
}
