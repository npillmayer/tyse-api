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

func TestCustomFlowRetainedProof(t *testing.T) {
	backend, calls := boxPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	doc, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none;color:#15304a"><section style="padding:4px;border:1px solid #337799;background-color:#edf6fb">Native text keeps its original source style.</section></body>`), content.LoadOptions{})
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
	style := prepared.Groups()[0].TextStyle
	style.Foreground = color.NRGBA{R: 0x24, G: 0x5f, B: 0x38, A: 255}
	style.Color = "#245f38"
	generated, err := text.PrepareText(t.Context(), compose.TextRequest{Text: "Supplied text joins the same prepared-content path.", Style: style, Origin: compose.GeneratedOrigin{Name: "panel-note"}})
	if err != nil {
		t.Fatal(err)
	}
	container, err := compose.NewContainer("stacked panel", native, generated)
	if err != nil {
		t.Fatal(err)
	}
	compositions := 0
	sealed := false
	formatter := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		if sealed {
			t.Fatal("formatter called during replay")
		}
		compositions++
		a, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
		if err != nil {
			return compose.Box{}, err
		}
		b, err := r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: r.ContentWidth})
		if err != nil {
			return compose.Box{}, err
		}
		gap, _ := compose.VSpace(8)
		return compose.VBox(a, gap, b)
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
	entry, err := input.FlowBlock()
	if err != nil {
		t.Fatal(err)
	}
	space, _ := compose.VSpace(12)
	spacer, err := compose.NewBoxContent(space, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	prefix, _ := spacer.FlowBlock()
	state, err := flow.NewBlockFlow(registers.Register[content.Block]{}.Append(prefix).Append(entry))
	if err != nil {
		t.Fatal(err)
	}
	base := *calls
	calls.sealed = true
	base.sealed = true
	var output []layout.Box
	for _, width := range []float32{180, 260} {
		complete, err := ex.Layout(t.Context(), input, compose.LayoutRequest{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		i, _ := complete.Box().Info()
		no, err := ex.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: i.Height - 1, Policy: compose.MostProgress})
		if err != nil || no.Progress() || no.Rest() != input {
			t.Fatal("partial custom fill", err)
		}
		direct, err := ex.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: i.Height, Policy: compose.MostProgress})
		if err != nil || !direct.Progress() {
			t.Fatal("exact direct fill", err)
		}
		standalone, err := content.FitBlocks(t.Context(), []content.Block{entry}, content.BlockRequest{Width: width, Height: i.Height}, ex)
		if err != nil {
			t.Fatal(err)
		}
		si, _ := standalone.Box().Info()
		di, _ := direct.Box().Info()
		if si != di {
			t.Fatal("direct/engine geometry mismatch", si, di)
		}
		rejected, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: width, Height: i.Height + 11}, ex)
		if err != nil || rejected.Count() != 1 {
			t.Fatal("remaining height ignored", rejected.Count(), err)
		}
		if state.Register().Len() != 2 {
			t.Fatal("trial advanced register")
		}
		accepted, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: width, Height: i.Height + 12}, ex)
		if err != nil || accepted.Count() != 2 {
			t.Fatal("retry failed", accepted.Count(), i, err)
		}
		next, err := accepted.Accept(state)
		if err != nil || next.Register().Len() != 0 {
			t.Fatal(err)
		}
		output = append(output, accepted.Box())
	}
	if *calls != base {
		t.Fatal("trials reopened shaping", *calls, base)
	}
	if err := ex.Close(); err != nil {
		t.Fatal(err)
	}
	if err := css.Close(); err != nil {
		t.Fatal(err)
	}
	if err := text.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	sealed = true
	fitter.sealed = true
	before := fitter.calls
	composeBefore := compositions
	draw := func() string {
		var svg strings.Builder
		svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="750" height="420" viewBox="0 0 375 210"><rect width="375" height="210" fill="white"/><g font-family="sans-serif" font-size="8" fill="#333"><text x="12" y="12">180 CSS px — whole panel after prior flow</text><text x="171" y="12">260 CSS px — same content, new layout</text></g>`)
		outliner := renderot.New()
		glyphs, wrappers := 0, 0
		for i, box := range output {
			d := quiet()
			d.Box = func(c content.FitContainer, r layout.Rect) error {
				info, _ := c.Box.Info()
				if info.Kind == layout.BoxCustom {
					wrappers++
				}
				p := c.Paint
				fmt.Fprintf(&svg, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g" stroke="%s" stroke-width="%g"/>`, .75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), svgColor(p.Background), float64(p.Background.A)/255, svgColor(p.Borders[0].Color), .75*float64(c.Edges.Border.Top))
				return nil
			}
			err := paintty.WalkBox(t.Context(), box, []float32{16, 228}[i], 20, outliner, d, func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
				for j := span.Start; j < span.End; j++ {
					g, _ := r.Glyph(j)
					f, _ := r.Font(g.Font)
					o, err := outliner.Outline(f.Instance.Face(), g.GlyphID)
					if err != nil {
						return err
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
		if glyphs < 100 || wrappers != 4 {
			t.Fatal("missing frozen output", glyphs, wrappers)
		}
		svg.WriteString("</svg>\n")
		return svg.String()
	}
	proof := draw()
	if proof != draw() || !reflect.DeepEqual(*calls, base) || fitter.calls != before || compositions != composeBefore {
		t.Fatal("replay invoked execution")
	}
	if path := os.Getenv("TYSE_API_CUSTOM_FLOW_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		saved, err := os.ReadFile("../../compose/testdata/proof/custom-flow.svg")
		if err != nil || string(saved) != proof {
			t.Fatal("custom-flow proof changed", err)
		}
	}
}
