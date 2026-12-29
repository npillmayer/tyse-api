package integration_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

type imageBytes []byte

func (p imageBytes) Clone() layout.FitPayload { return slices.Clone(p) }

// Returns only finished boxes and sealed counters, never Content/Selection or
// preparation. Assembly and painting below therefore cannot reopen that input.
func retainedBoxFixture(t *testing.T) ([]layout.Box, *services, *boxFitter) {
	t.Helper()
	backend, svc := boxPreparation(t)
	doc, err := content.Load(strings.NewReader(`<body style="font-size:20px;hyphens:none;color:#15304a"><section style="padding:6px;border:1px solid #337799;margin-top:4px;background-color:#edf6fb">Alpha <span style="display:inline-block;width:24px;color:#a52244">X</span> omega.</section><section style="padding:6px;border:1px solid #337799;color:#245f38;background-color:#eef8ee">Retained text.</section></body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	src := prepareSource(t, doc, backend, fitter)
	items, err := src.whole.Items()
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	var boxes []layout.Box
	for i, item := range items {
		child, err := item.Content()
		if err != nil {
			t.Fatal(err)
		}
		selection, err := src.service.Layout(t.Context(), child, compose.LayoutRequest{Width: []float32{180, 160}[i]})
		if err != nil || !selection.Progress() || !selection.Rest().Empty() {
			t.Fatal(selection, err)
		}
		boxes = append(boxes, selection.Box())
	}
	if err := src.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := src.session.Close(); err != nil {
		t.Fatal(err)
	}
	svc.sealed, fitter.sealed = true, true
	if _, err := src.service.Layout(t.Context(), src.whole, compose.LayoutRequest{Width: 180}); !errors.Is(err, compose.ErrClosedService) {
		t.Fatal("closed execution", err)
	}
	return boxes, svc, fitter
}

// Clearing the caller's encoded bytes forces replay to use the retained copy.
func proofImage(t *testing.T, name string, pixels image.Image) layout.Box {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	box, err := content.NewImageBox(content.ImageSpec{Name: name, Width: 40, Height: 40, Output: imageBytes(encoded.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	clear(encoded.Bytes())
	return box
}

func imagePanel(t *testing.T, left, imageBox, below layout.Box) layout.Box {
	t.Helper()
	vspace, _ := compose.VSpace(8)
	right, err := compose.VBox(imageBox, vspace, below)
	if err != nil {
		t.Fatal(err)
	}
	gap, _ := compose.HSpace(12)
	panel, err := compose.HBox(left, gap, right)
	if err != nil {
		t.Fatal(err)
	}
	return panel
}

func (s *svgPaths) image(i content.ImageInfo, r layout.Rect) error {
	data := i.Output.(imageBytes)
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return err
	}
	fmt.Fprintf(s, `<image x="%g" y="%g" width="%g" height="%g" href="data:image/png;base64,%s"/>`,
		.75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), base64.StdEncoding.EncodeToString(data))
	return nil
}

func TestRetainedBoxTextImageProof(t *testing.T) {
	children, svc, fitter := retainedBoxFixture(t)
	before, calls := *svc, fitter.calls
	if calls == 0 || svc.shapes == 0 || svc.factories == 0 {
		t.Fatal("fixture did no preparation/layout")
	}
	pixels := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			c := color.NRGBA{R: 0x33, G: 0x77, B: 0x99, A: 255}
			if (x/2+y/2)%2 == 0 {
				c = color.NRGBA{R: 0xcc, G: 0xe8, B: 0xf4, A: 255}
			}
			pixels.SetNRGBA(x, y, c)
		}
	}
	panel := imagePanel(t, children[0], proofImage(t, "checker", pixels), children[1])
	info, _ := panel.Info()
	if info.Width != 352 {
		t.Fatal("allocation", info)
	}
	var paths [][]int
	if err := layout.WalkBox(panel, func(v layout.BoxVisit) error { paths = append(paths, v.Occurrence.Path()); return nil }); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(paths, [][]int{nil, {0}, {1}, {2}, {2, 0}, {2, 1}, {2, 2}}) {
		t.Fatal("nested occurrences", paths)
	}
	proof := drawBoxPanel(t, panel)
	again := drawBoxPanel(t, panel)
	if proof != again {
		t.Fatal("replay changed")
	}
	if *svc != before || fitter.calls != calls {
		t.Fatal("assembly/rendering called layout or preparation")
	}
	checkSVG(t, "box-composition.svg", "TYSE_API_BOX_PROOF", []byte(proof))

	// Each admission failure must precede the first drawing callback.
	duplicate, err := layout.HBox(children[0], children[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		box  layout.Box
		want error
	}{
		{"missing image callback", panel, paint.ErrInvalidRequest},
		{"cancellation", panel, context.Canceled},
		{"duplicate", duplicate, content.ErrOverlappingContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.want == context.Canceled {
				cancel()
			}
			output := 0
			d := quiet()
			d.Box = func(content.FitContainer, layout.Rect) error { output++; return nil }
			if tc.want != paint.ErrInvalidRequest {
				d.Image = func(content.ImageInfo, layout.Rect) error { output++; return nil }
			}
			glyphs := func(*render.FragmentResult, render.IndexRange, float64, float64) error { output++; return nil }
			err := paintty.WalkBox(ctx, tc.box, 0, 0, renderot.New(), d, glyphs)
			if !errors.Is(err, tc.want) || output != 0 {
				t.Fatal(err, output)
			}
		})
	}
	t.Run("callback failure", func(t *testing.T) {
		sentinel := errors.New("draw failed")
		d := quiet()
		d.Box = func(content.FitContainer, layout.Rect) error { return sentinel }
		d.Image = func(content.ImageInfo, layout.Rect) error { return nil }
		var output []submission
		err := paintty.WalkBox(t.Context(), panel, 0, 0, renderot.New(), d, record(&output))
		var pe *paint.Error
		if !errors.Is(err, sentinel) || !errors.As(err, &pe) || !reflect.DeepEqual(pe.Occurrence.Path(), []int{0}) {
			t.Fatal("callback context", err)
		}
	})
}

func drawBoxPanel(t *testing.T, panel layout.Box) string {
	t.Helper()
	svg := newSVGPaths()
	fmt.Fprintf(svg, `<svg xmlns="http://www.w3.org/2000/svg" width="564" height="180" viewBox="0 0 282 90"><rect width="282" height="90" fill="white"/>`)
	d := quiet()
	boxes, images := 0, 0
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		boxes++
		i, _ := c.Box.Info()
		svg.frame(r, i.Paint, c.Edges.Border.Top)
		return nil
	}
	d.Image = func(i content.ImageInfo, r layout.Rect) error {
		images++
		if i.Name != "checker" || r != (layout.Rect{X: 204, Y: 16, W: 40, H: 40}) {
			t.Fatal("image placement", i, r)
		}
		return svg.image(i, r)
	}

	svg.box(t, panel, 12, 16, d)
	if boxes != 3 || images != 1 || svg.glyphs < 20 {
		t.Fatal("missing retained output", boxes, images, svg.glyphs)
	}
	svg.WriteString("</svg>\n")
	return svg.String()
}
