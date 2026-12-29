package integration_test

import (
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func TestSplitFlowRetainedProof(t *testing.T) {
	p := preparePanel(t, "Native content stays intact across regions.")
	container, err := compose.NewContainer("fragmented panel", p.whole,
		p.generated(t, "row-0", "Supplied text uses the same prepared path."),
		p.generated(t, "row-1", "The fixed remainder resumes at a wider region."),
	)
	if err != nil {
		t.Fatal(err)
	}
	compositions := 0
	var rows []compose.Box
	formatter := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		compositions++
		var err error
		rows, err = panelRows(r)
		if err != nil {
			return compose.Box{}, err
		}
		b, err := compose.VBox(rows...)
		if err != nil {
			return compose.Box{}, err
		}
		return compose.WithVerticalBreaks(b)
	})
	ex, input := p.bind(t, container, formatter)

	// A complete trial gives us the height of the first two children.
	// Add the opening border and padding only.
	complete, err := ex.Layout(t.Context(), input, compose.LayoutRequest{Width: 180})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatal("expected three panel rows", len(rows))
	}
	total, _ := complete.Box().Info()
	firstRow, _ := rows[0].Info()
	secondRow, _ := rows[1].Info()
	budget := firstRow.Height + secondRow.Height + 7
	direct, err := ex.Fill(t.Context(), input, compose.FillRequest{Width: 180, Height: budget, Policy: compose.MostProgress})
	if err != nil || !direct.Progress() || direct.Rest().Empty() {
		t.Fatal("direct prefix", err)
	}
	checkPanelSuffix(t, proofBlock(t, direct.Rest()), rows[2])
	state := proofFlow(t, proofBlock(t, input))
	first, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: 180, Height: budget}, ex)
	if err != nil || !first.Progress() || first.Count() != 0 {
		t.Fatal("flow prefix", err)
	}
	checkProofGeometry(t, "prefix geometry", first.Box(), direct.Box())
	next, err := first.Accept(state)
	if err != nil {
		t.Fatal(err)
	}
	queued, ok := next.Register().First()
	if !ok || next.Register().Len() != 1 {
		t.Fatal("expected a single queued suffix")
	}
	checkPanelSuffix(t, queued, rows[2])

	// Both paths must resume at a new width after all source services close.
	for _, close := range []func() error{ex.Close, p.service.Close, p.text.Close, p.session.Close} {
		if err := close(); err != nil {
			t.Fatal(err)
		}
	}
	p.calls.sealed = true
	p.fitter.sealed = true
	base := *p.calls
	fitCalls, composeCalls := p.fitter.calls, compositions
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
	checkProofGeometry(t, "remainder geometry", last.Box(), lastDirect.Box())
	output := []layout.Box{first.Box(), last.Box()}
	if _, err := compose.VBox(output...); err != nil {
		t.Fatal("coverage across fragments", err)
	}
	proof := drawSplitFlow(t, output)
	if proof != drawSplitFlow(t, output) || *p.calls != base || p.fitter.calls != fitCalls || compositions != composeCalls {
		t.Fatal("replay changed output or invoked execution")
	}
	checkSVG(t, "split-flow.svg", "TYSE_API_SPLIT_FLOW_PROOF", []byte(proof))
}

// Compare with the last child issued for this trial. The two trials
// lay out independent boxes even though their geometry agrees.
func checkPanelSuffix(t *testing.T, suffix content.Block, last compose.Box) {
	t.Helper()
	children := suffix.Custom().Fixed().Children()
	if len(children) != 1 || children[0].Box != last {
		t.Fatal("split lost the exact final row")
	}
}

func drawSplitFlow(t *testing.T, output []layout.Box) string {
	t.Helper()
	svg := newSVGPaths()
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="750" height="420" viewBox="0 0 375 210"><rect width="375" height="210" fill="white"/><g font-family="sans-serif" font-size="8" fill="#333"><text x="12" y="12">First region: two intact children</text><text x="171" y="12">Wider region: fixed remainder</text></g>`)

	var outerEdges [][2]bool
	for index, box := range output {
		d := quiet()
		d.Box = func(c content.FitContainer, r layout.Rect) error {
			info, _ := c.Box.Info()
			if info.Kind == layout.BoxCustom {
				outerEdges = append(outerEdges, [2]bool{c.First, c.Last})
			}
			svg.background(r, c.Paint.Background)
			svg.borders(r, c)
			return nil
		}
		svg.box(t, box, []float32{16, 228}[index], 20, d)
	}
	if svg.glyphs < 100 || !reflect.DeepEqual(outerEdges, [][2]bool{{true, false}, {false, true}}) {
		t.Fatal("missing fragment output", svg.glyphs, outerEdges)
	}
	svg.WriteString("</svg>\n")
	return svg.String()
}
