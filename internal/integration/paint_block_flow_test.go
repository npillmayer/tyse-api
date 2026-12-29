package integration_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func TestCustomFlowRetainedProof(t *testing.T) {
	p := preparePanel(t, "Native text keeps its original source style.")
	generated := p.generated(t, "panel-note", "Supplied text joins the same prepared-content path.")
	container, err := compose.NewContainer("stacked panel", p.whole, generated)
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
		rows, err := panelRows(r)
		if err != nil {
			return compose.Box{}, err
		}
		gap, _ := compose.VSpace(8)
		return compose.VBox(rows[0], gap, rows[1])
	})
	ex, input := p.bind(t, container, formatter)
	entry := proofBlock(t, input)
	space, _ := compose.VSpace(12)
	spacer, err := compose.NewBoxContent(space, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	state := proofFlow(t, proofBlock(t, spacer), entry)
	p.calls.sealed = true
	base := *p.calls

	// Each retry starts with the same queue and its 12 px spacer.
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
		checkProofGeometry(t, "direct/engine geometry", standalone.Box(), direct.Box())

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
	if compositions == 0 || p.fitter.calls == 0 {
		t.Fatal("trials skipped formatting or fitting")
	}
	if *p.calls != base {
		t.Fatal("trials reopened shaping", *p.calls, base)
	}

	for _, close := range []func() error{ex.Close, p.service.Close, p.text.Close, p.session.Close} {
		if err := close(); err != nil {
			t.Fatal(err)
		}
	}
	sealed = true
	p.fitter.sealed = true
	fitCalls, composeCalls := p.fitter.calls, compositions
	proof := drawCustomFlow(t, output)
	if proof != drawCustomFlow(t, output) || *p.calls != base || p.fitter.calls != fitCalls || compositions != composeCalls {
		t.Fatal("replay changed output or invoked execution")
	}
	checkSVG(t, "custom-flow.svg", "TYSE_API_CUSTOM_FLOW_PROOF", []byte(proof))
}

func drawCustomFlow(t *testing.T, output []layout.Box) string {
	t.Helper()
	svg := newSVGPaths()
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="750" height="420" viewBox="0 0 375 210"><rect width="375" height="210" fill="white"/><g font-family="sans-serif" font-size="8" fill="#333"><text x="12" y="12">180 CSS px — whole panel after prior flow</text><text x="171" y="12">260 CSS px — same content, new layout</text></g>`)

	wrappers := 0
	for i, box := range output {
		d := quiet()
		d.Box = func(c content.FitContainer, r layout.Rect) error {
			info, _ := c.Box.Info()
			if info.Kind == layout.BoxCustom {
				wrappers++
			}
			svg.frame(r, c.Paint, c.Edges.Border.Top)
			return nil
		}
		svg.box(t, box, []float32{16, 228}[i], 20, d)
	}
	if svg.glyphs < 100 || wrappers != 4 {
		t.Fatal("missing frozen output", svg.glyphs, wrappers)
	}
	svg.WriteString("</svg>\n")
	return svg.String()
}

// Both flow proofs combine an HTML block and generated text using
// the same fonts and fitter. Each proof owns its services and counters.
type panelFixture struct {
	sourceFixture
	text   *compose.LayoutService
	calls  *services
	fitter *boxFitter
}

func preparePanel(t *testing.T, native string) panelFixture {
	t.Helper()
	backend, calls := boxPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	doc, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none;color:#15304a"><section style="padding:4px;border:1px solid #337799;background-color:#edf6fb">`+native+`</section></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return panelFixture{
		sourceFixture: prepareSource(t, doc, backend, fitter),
		text:          textService(t, backend, fitter),
		calls:         calls, fitter: fitter,
	}
}

func (p panelFixture) generated(t *testing.T, name, label string) compose.Content {
	t.Helper()
	style := p.prepared.Groups()[0].TextStyle
	style.Foreground = color.NRGBA{R: 0x24, G: 0x5f, B: 0x38, A: 255}
	style.Color = "#245f38"
	c, err := p.text.PrepareText(t.Context(), compose.TextRequest{
		Text: label, Style: style, Origin: compose.GeneratedOrigin{Name: name},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (p panelFixture) bind(t *testing.T, container compose.Container, formatter compose.FormatterFunc) (*compose.Execution, compose.Content) {
	t.Helper()
	ex, err := compose.NewExecution(compose.ExecutionConfig{
		Services:   []*compose.LayoutService{p.service, p.text},
		Formatters: []compose.FormatterBinding{{Container: container, Callback: formatter}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ex.Close() })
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
	return ex, input
}

func panelRows(r compose.ComposeRequest) ([]compose.Box, error) {
	rows := make([]compose.Box, len(r.Items))
	for i, item := range r.Items {
		box, err := r.Services.Layout(item, compose.LayoutRequest{Width: r.ContentWidth})
		if err != nil {
			return nil, err
		}
		rows[i] = box
	}
	return rows, nil
}

func checkProofGeometry(t *testing.T, trial string, a, b layout.Box) {
	t.Helper()
	ai, aOK := a.Info()
	bi, bOK := b.Info()
	if !aOK || !bOK || ai != bi {
		t.Fatal(trial, ai, bi)
	}
}

func proofBlock(t *testing.T, c compose.Content) content.Block {
	t.Helper()
	block, err := c.FlowBlock()
	if err != nil {
		t.Fatal(err)
	}
	return block
}

func proofFlow(t *testing.T, entries ...content.Block) flow.BlockFlow {
	t.Helper()
	var queue registers.Register[content.Block]
	for _, entry := range entries {
		queue = queue.Append(entry)
	}
	state, err := flow.NewBlockFlow(queue)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
