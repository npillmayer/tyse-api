package integration_test

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

func TestPrepareGroupPaintAfterClosure(t *testing.T) {
	backend, calls := boxPreparation(t)
	doc, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none;color:#15304a">A<span style="color:#245f38">B</span></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	source, original, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}
	input, ok := source.Input(source.Groups()[0].Group)
	if !ok || len(input.Paint) != 2 {
		t.Fatal("expected two foreground colors")
	}
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	s := textService(t, backend, fitter)
	c, err := s.PrepareGroup(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := s.Layout(t.Context(), c, compose.LayoutRequest{Width: 100})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed, fitter.sealed = true, true
	before, fits := *calls, fitter.calls
	var got []submission
	if err := paintty.WalkBox(t.Context(), selected.Box(), 0, 0, renderot.New(), quiet(), record(&got)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].span != (render.IndexRange{Start: 0, End: 2}) || *calls != before || fitter.calls != fits {
		t.Fatal("paint lost glyphs or invoked preparation or fitting")
	}
	for i, span := range input.Paint {
		glyph, ok := got[0].result.Glyph(i)
		if !ok || glyph.Color != span.Color {
			t.Fatal("lost supplied foreground", i, glyph.Color)
		}
	}
}

func TestSuppliedTextRetainedProof(t *testing.T) {
	css, cssCalls, cssFitter := retainedBoxFixture(t)
	backend, calls := boxPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	s := textService(t, backend, fitter)
	style := textstyle.Initial()
	style.Hyphens = "none"
	style.Color, style.Foreground = "#245f38", color.NRGBA{R: 0x24, G: 0x5f, B: 0x38, A: 255}
	label, err := s.PrepareText(t.Context(), compose.TextRequest{Text: "Page 7", Style: style, Origin: compose.GeneratedOrigin{Name: "folio"}})
	if err != nil {
		t.Fatal(err)
	}
	preparedCalls := *calls
	wide, err := s.Layout(t.Context(), label, compose.LayoutRequest{Width: 100})
	if err != nil {
		t.Fatal(err)
	}
	narrow, err := s.Layout(t.Context(), label, compose.LayoutRequest{Width: 36})
	if err != nil {
		t.Fatal(err)
	}
	wi, _ := wide.Box().Info()
	ni, _ := narrow.Box().Info()
	if wi.Height >= ni.Height || *calls != preparedCalls {
		t.Fatal("label did not reuse preparation at two widths", wi, ni)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed, fitter.sealed = true, true
	before, cssBefore, fitCount, cssFitCount := *calls, *cssCalls, fitter.calls, cssFitter.calls
	// Retained source boxes, supplied text and an explicit caller-owned image all
	// assemble and paint after their preparation/layout services have closed.
	pixels := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			pixels.SetNRGBA(x, y, color.NRGBA{R: 0x33, G: 0x77, B: 0x99, A: 255})
		}
	}
	panel := imagePanel(t, css[0], proofImage(t, "supplied icon", pixels), wide.Box())
	proof := drawTextPanel(t, panel, style.Foreground)
	if drawTextPanel(t, panel, style.Foreground) != proof || *calls != before || *cssCalls != cssBefore || fitter.calls != fitCount || cssFitter.calls != cssFitCount {
		t.Fatal("painting changed output or reopened services")
	}
	checkSVG(t, "supplied-text.svg", "TYSE_API_TEXT_PROOF", []byte(proof))
}

func drawTextPanel(t *testing.T, panel layout.Box, foreground color.NRGBA) string {
	t.Helper()
	svg := newSVGPaths()
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="180" viewBox="0 0 240 90"><rect width="240" height="90" fill="white"/>`)
	d := quiet()
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		i, _ := c.Box.Info()
		svg.frame(r, i.Paint, c.Edges.Border.Top)
		return nil
	}
	images := 0
	d.Image = func(i content.ImageInfo, r layout.Rect) error {
		images++
		return svg.image(i, r)
	}

	svg.box(t, panel, 12, 16, d)
	if images != 1 || svg.glyphs < 15 || svg.colors[foreground] < 5 {
		t.Fatal("missing supplied/CSS output", images, svg.glyphs, svg.colors[foreground])
	}
	svg.WriteString("</svg>\n")
	return svg.String()
}
