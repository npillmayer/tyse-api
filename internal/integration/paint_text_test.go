package integration_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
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
	s, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
	s, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
	var data bytes.Buffer
	if err := png.Encode(&data, pixels); err != nil {
		t.Fatal(err)
	}
	icon, err := content.NewImageBox(content.ImageSpec{Name: "supplied icon", Width: 40, Height: 40, Output: imageBytes(data.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	clear(data.Bytes())
	vspace, _ := compose.VSpace(8)
	right, err := compose.VBox(icon, vspace, wide.Box())
	if err != nil {
		t.Fatal(err)
	}
	hspace, _ := compose.HSpace(12)
	panel, err := compose.HBox(css[0], hspace, right)
	if err != nil {
		t.Fatal(err)
	}
	draw := func() string {
		var svg strings.Builder
		svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="480" height="180" viewBox="0 0 240 90"><rect width="240" height="90" fill="white"/>`)
		d := quiet()
		d.Box = func(c content.FitContainer, r layout.Rect) error {
			i, _ := c.Box.Info()
			p := i.Paint
			fmt.Fprintf(&svg, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g" stroke="%s" stroke-width="%g"/>`, .75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), svgColor(p.Background), float64(p.Background.A)/255, svgColor(p.Borders[0].Color), .75*float64(c.Edges.Border.Top))
			return nil
		}
		images, glyphs, green := 0, 0, 0
		d.Image = func(i content.ImageInfo, r layout.Rect) error {
			images++
			if _, err := png.Decode(bytes.NewReader(i.Output.(imageBytes))); err != nil {
				return err
			}
			fmt.Fprintf(&svg, `<image x="%g" y="%g" width="%g" height="%g" href="data:image/png;base64,%s"/>`, .75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), base64.StdEncoding.EncodeToString(i.Output.(imageBytes)))
			return nil
		}
		outliner := renderot.New()
		err := paintty.WalkBox(t.Context(), panel, 12, 16, outliner, d, func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
			for j := span.Start; j < span.End; j++ {
				g, _ := r.Glyph(j)
				f, _ := r.Font(g.Font)
				o, err := outliner.Outline(f.Instance.Face(), g.GlyphID)
				if err != nil {
					return err
				}
				fmt.Fprintf(&svg, `<path d="%s" transform="translate(%g %g) scale(%g)" fill="%s"/>`, o.Path, x+g.X, y+g.Y, f.UnitsToBP, svgColor(g.Color))
				glyphs++
				if g.Color == style.Foreground {
					green++
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if images != 1 || glyphs < 15 || green < 5 {
			t.Fatal("missing supplied/CSS output", images, glyphs, green)
		}
		svg.WriteString("</svg>\n")
		return svg.String()
	}
	proof := draw()
	if draw() != proof || *calls != before || *cssCalls != cssBefore || fitter.calls != fitCount || cssFitter.calls != cssFitCount {
		t.Fatal("painting changed output or reopened services")
	}
	if path := os.Getenv("TYSE_API_TEXT_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		expected, err := os.ReadFile("../../compose/testdata/proof/supplied-text.svg")
		if err != nil || string(expected) != proof {
			t.Fatal("supplied-text SVG proof changed", err)
		}
	}
}
