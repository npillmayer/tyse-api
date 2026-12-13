package integration_test

import (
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

func TestSplitFlowRetainedProof(t *testing.T) {
	backend, calls := boxPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	doc, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none;color:#15304a"><section style="padding:4px;border:1px solid #337799;background-color:#edf6fb">Native content stays intact across regions.</section></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	css, err := compose.NewLayoutService(prepared, session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer css.Close()
	native, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	text, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer text.Close()
	items := []compose.Content{native}
	style := prepared.Groups()[0].TextStyle
	style.Foreground = color.NRGBA{R: 0x24, G: 0x5f, B: 0x38, A: 255}
	style.Color = "#245f38"
	for i, label := range []string{"Supplied text uses the same prepared path.", "The fixed remainder resumes at a wider region."} {
		c, e := text.PrepareText(t.Context(), compose.TextRequest{Text: label, Style: style, Origin: compose.GeneratedOrigin{Name: fmt.Sprintf("row-%d", i)}})
		if e != nil {
			t.Fatal(e)
		}
		items = append(items, c)
	}
	container, err := compose.NewContainer("fragmented panel", items...)
	if err != nil {
		t.Fatal(err)
	}
	compositions := 0
	var heights []float32
	formatter := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		compositions++
		heights = nil
		var boxes []compose.Box
		for _, c := range r.Items {
			b, e := r.Services.Layout(c, compose.LayoutRequest{Width: r.ContentWidth})
			if e != nil {
				return compose.Box{}, e
			}
			i, _ := b.Info()
			heights = append(heights, i.Height)
			boxes = append(boxes, b)
		}
		b, e := compose.VBox(boxes...)
		if e != nil {
			return compose.Box{}, e
		}
		return compose.WithVerticalBreaks(b)
	})
	ex, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{css, text}, Formatters: []compose.FormatterBinding{{Container: container, Callback: formatter}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ex.Close()
	outer := layout.DefaultComputedStyle()
	outer.Padding = layout.EdgeLengths{Top: layout.Length{Value: 6}, Right: layout.Length{Value: 6}, Bottom: layout.Length{Value: 6}, Left: layout.Length{Value: 6}}
	outer.Border = layout.EdgeLengths{Top: layout.Length{Value: 1}, Right: layout.Length{Value: 1}, Bottom: layout.Length{Value: 1}, Left: layout.Length{Value: 1}}
	paint := content.Paint{Background: color.NRGBA{R: 252, G: 247, B: 235, A: 255}}
	for i := range paint.Borders {
		paint.Borders[i] = content.BorderPaint{Style: "solid", Color: color.NRGBA{R: 149, G: 104, B: 49, A: 255}}
	}
	input, err := compose.NewContainerContent(container, compose.BlockOptions{Style: &outer, Paint: paint})
	if err != nil {
		t.Fatal(err)
	}
	// One complete trial obtains geometry; it changes no source or flow state.
	complete, err := ex.Layout(t.Context(), input, compose.LayoutRequest{Width: 180})
	if err != nil {
		t.Fatal(err)
	}
	total, _ := complete.Box().Info()
	budget := heights[0] + heights[1] + 7
	direct, err := ex.Fill(t.Context(), input, compose.FillRequest{Width: 180, Height: budget, Policy: compose.MostProgress})
	if err != nil || !direct.Progress() || direct.Rest().Empty() {
		t.Fatal("direct prefix", err)
	}
	entry, _ := input.FlowBlock()
	state, err := flow.NewBlockFlow(registers.Register[content.Block]{}.Append(entry))
	if err != nil {
		t.Fatal(err)
	}
	first, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: 180, Height: budget}, ex)
	if err != nil || !first.Progress() || first.Count() != 0 {
		t.Fatal("flow prefix", err)
	}
	ai, _ := first.Box().Info()
	bi, _ := direct.Box().Info()
	if ai != bi {
		t.Fatal("prefix geometry", ai, bi)
	}
	next, err := first.Accept(state)
	if err != nil {
		t.Fatal(err)
	}
	// Freeze execution now: both public paths must resume without source services,
	// formatting, shaping or paragraph fitting, even at a changed receiver width.
	for _, close := range []func() error{ex.Close, css.Close, text.Close, session.Close} {
		if err := close(); err != nil {
			t.Fatal(err)
		}
	}
	calls.sealed = true
	fitter.sealed = true
	base := *calls
	fitCalls, composeCalls := fitter.calls, compositions
	fresh, err := compose.NewExecution(compose.ExecutionConfig{})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	lastDirect, err := fresh.Fill(t.Context(), direct.Rest(), compose.FillRequest{Width: 260, Height: total.Height - budget, Policy: compose.MostProgress})
	if err != nil || !lastDirect.Progress() || !lastDirect.Rest().Empty() {
		t.Fatal("direct rest", err)
	}
	last, err := flow.FillBlockFlow(t.Context(), next, content.BlockRequest{Width: 260, Height: total.Height - budget}, nil)
	if err != nil || !last.Progress() || last.Count() != 1 {
		t.Fatal("flow rest", err)
	}
	end, err := last.Accept(next)
	if err != nil || end.Register().Len() != 0 {
		t.Fatal(err)
	}
	ai, _ = last.Box().Info()
	bi, _ = lastDirect.Box().Info()
	if ai != bi {
		t.Fatal("remainder geometry", ai, bi)
	}
	output := []layout.Box{first.Box(), last.Box()}
	if _, err := compose.VBox(output...); err != nil {
		t.Fatal("coverage across fragments", err)
	}
	draw := func() string {
		var svg strings.Builder
		svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="750" height="420" viewBox="0 0 375 210"><rect width="375" height="210" fill="white"/><g font-family="sans-serif" font-size="8" fill="#333"><text x="12" y="12">First region: two intact children</text><text x="171" y="12">Wider region: fixed remainder</text></g>`)
		outliner := renderot.New()
		glyphs := 0
		var outerEdges [][2]bool
		for index, box := range output {
			d := quiet()
			d.Box = func(c content.FitContainer, r layout.Rect) error {
				info, _ := c.Box.Info()
				if info.Kind == layout.BoxCustom {
					outerEdges = append(outerEdges, [2]bool{c.First, c.Last})
				}
				p := c.Paint
				fmt.Fprintf(&svg, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g"/>`, .75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), svgColor(p.Background), float64(p.Background.A)/255)
				// Draw the retained sides individually: opening/closing edges must not be
				// invented by a generic stroked rectangle at a fragment boundary.
				edges := []struct{ x1, y1, x2, y2, w float32 }{{r.X, r.Y, r.X + r.W, r.Y, c.Edges.Border.Top}, {r.X + r.W, r.Y, r.X + r.W, r.Y + r.H, c.Edges.Border.Right}, {r.X, r.Y + r.H, r.X + r.W, r.Y + r.H, c.Edges.Border.Bottom}, {r.X, r.Y, r.X, r.Y + r.H, c.Edges.Border.Left}}
				for i, e := range edges {
					if e.w > 0 {
						fmt.Fprintf(&svg, `<path d="M %g %g L %g %g" fill="none" stroke="%s" stroke-width="%g"/>`, .75*float64(e.x1), .75*float64(e.y1), .75*float64(e.x2), .75*float64(e.y2), svgColor(p.Borders[i].Color), .75*float64(e.w))
					}
				}
				return nil
			}
			err := paintty.WalkBox(t.Context(), box, []float32{16, 228}[index], 20, outliner, d, func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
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
		if glyphs < 100 || !reflect.DeepEqual(outerEdges, [][2]bool{{true, false}, {false, true}}) {
			t.Fatal("missing fragment output", glyphs, outerEdges)
		}
		svg.WriteString("</svg>\n")
		return svg.String()
	}
	proof := draw()
	if proof != draw() || !reflect.DeepEqual(*calls, base) || fitter.calls != fitCalls || compositions != composeCalls {
		t.Fatal("replay invoked execution")
	}
	if path := os.Getenv("TYSE_API_SPLIT_FLOW_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		saved, err := os.ReadFile("../../compose/testdata/proof/split-flow.svg")
		if err != nil || string(saved) != proof {
			t.Fatal("split-flow proof changed", err)
		}
	}
}
