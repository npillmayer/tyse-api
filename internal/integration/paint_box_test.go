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
	"os"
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

type boxFitter struct {
	content.GroupFitter
	sealed          bool
	calls, measures int // calls includes both fitting and measurement
}

func (f *boxFitter) FitGroup(ctx context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	if f.sealed {
		return layout.FitFailed, errors.New("fitting after closure")
	}
	f.calls++
	return f.GroupFitter.FitGroup(ctx, h, r, yield)
}
func (f *boxFitter) MeasureGroup(ctx context.Context, h content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if f.sealed {
		return layout.IntrinsicWidths{}, errors.New("measurement after closure")
	}
	f.calls++
	f.measures++
	return f.GroupFitter.(content.GroupMeasurer).MeasureGroup(ctx, h, r)
}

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
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	service, err := compose.NewLayoutService(prepared, session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := whole.Items()
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	var boxes []layout.Box
	for i, item := range items {
		child, err := item.Content()
		if err != nil {
			t.Fatal(err)
		}
		selection, err := service.Layout(t.Context(), child, compose.LayoutRequest{Width: []float32{180, 160}[i]})
		if err != nil || !selection.Progress() || !selection.Rest().Empty() {
			t.Fatal(selection, err)
		}
		boxes = append(boxes, selection.Box())
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	svc.sealed, fitter.sealed = true, true
	if _, err := service.Layout(t.Context(), whole, compose.LayoutRequest{Width: 180}); !errors.Is(err, compose.ErrClosedService) {
		t.Fatal("closed execution", err)
	}
	return boxes, svc, fitter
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
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	imageBox, err := content.NewImageBox(content.ImageSpec{Name: "checker", Width: 40, Height: 40, Output: imageBytes(encoded.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	clear(encoded.Bytes()) // The retained image owns its cloned bytes.
	vspace, _ := compose.VSpace(8)
	right, err := compose.VBox(imageBox, vspace, children[1])
	if err != nil {
		t.Fatal(err)
	}
	gap, _ := compose.HSpace(12)
	panel, err := compose.HBox(children[0], gap, right)
	if err != nil {
		t.Fatal(err)
	}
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
	draw := func() (string, int, int) {
		var svg strings.Builder
		fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" width="564" height="180" viewBox="0 0 282 90"><rect width="282" height="90" fill="white"/>`)
		d := quiet()
		boxes, images, glyphs := 0, 0, 0
		d.Box = func(c content.FitContainer, r layout.Rect) error {
			boxes++
			i, _ := c.Box.Info()
			p := i.Paint
			fmt.Fprintf(&svg, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g" stroke="%s" stroke-width="%g"/>`, .75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), svgColor(p.Background), float64(p.Background.A)/255, svgColor(p.Borders[0].Color), .75*float64(c.Edges.Border.Top))
			return nil
		}
		d.Image = func(i content.ImageInfo, r layout.Rect) error {
			images++
			if i.Name != "checker" || r != (layout.Rect{X: 204, Y: 16, W: 40, H: 40}) {
				t.Fatal("image placement", i, r)
			}
			data := i.Output.(imageBytes)
			if _, err := png.Decode(bytes.NewReader(data)); err != nil {
				return err
			}
			fmt.Fprintf(&svg, `<image x="%g" y="%g" width="30" height="30" href="data:image/png;base64,%s"/>`, .75*float64(r.X), .75*float64(r.Y), base64.StdEncoding.EncodeToString(data))
			return nil
		}
		outliner := renderot.New()
		err := paintty.WalkBox(t.Context(), panel, 12, 16, renderot.New(), d, func(r *render.FragmentResult, s render.IndexRange, x, y float64) error {
			for j := s.Start; j < s.End; j++ {
				g, _ := r.Glyph(j)
				f, _ := r.Font(g.Font)
				outline, err := outliner.Outline(f.Instance.Face(), g.GlyphID)
				if err != nil {
					return err
				}
				fmt.Fprintf(&svg, `<path d="%s" transform="translate(%g %g) scale(%g)" fill="%s"/>`, outline.Path, x+g.X, y+g.Y, f.UnitsToBP, svgColor(g.Color))
				glyphs++
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if boxes != 3 || images != 1 || glyphs < 20 {
			t.Fatal("missing retained output", boxes, images, glyphs)
		}
		svg.WriteString("</svg>\n")
		return svg.String(), boxes, glyphs
	}
	proof, _, _ := draw()
	again, _, _ := draw()
	if proof != again {
		t.Fatal("replay changed")
	}
	if *svc != before || fitter.calls != calls {
		t.Fatal("assembly/rendering called layout or preparation")
	}
	if path := os.Getenv("TYSE_API_BOX_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		expected, err := os.ReadFile("../../compose/testdata/proof/box-composition.svg")
		if err != nil || string(expected) != proof {
			t.Fatal("retained SVG proof changed", err)
		}
	}
	// Admission failures must produce no drawing, even when discovered after a
	// native child. Callback failures preserve their cause and occurrence.
	output := 0
	d := quiet()
	d.Box = func(content.FitContainer, layout.Rect) error { output++; return nil }
	glyphs := func(*render.FragmentResult, render.IndexRange, float64, float64) error { output++; return nil }
	if err := paintty.WalkBox(t.Context(), panel, 0, 0, renderot.New(), d, glyphs); !errors.Is(err, paint.ErrInvalidRequest) || output != 0 {
		t.Fatal("missing image callback", err, output)
	}
	d.Image = func(content.ImageInfo, layout.Rect) error { output++; return nil }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := paintty.WalkBox(ctx, panel, 0, 0, renderot.New(), d, glyphs); !errors.Is(err, context.Canceled) || output != 0 {
		t.Fatal("cancellation", err, output)
	}
	duplicate, _ := layout.HBox(children[0], children[0])
	if err := paintty.WalkBox(t.Context(), duplicate, 0, 0, renderot.New(), d, glyphs); !errors.Is(err, content.ErrOverlappingContent) || output != 0 {
		t.Fatal("duplicate", err, output)
	}
	sentinel := errors.New("draw failed")
	d.Box = func(content.FitContainer, layout.Rect) error { return sentinel }
	err = paintty.WalkBox(t.Context(), panel, 0, 0, renderot.New(), d, glyphs)
	var pe *paint.Error
	if !errors.Is(err, sentinel) || !errors.As(err, &pe) || !reflect.DeepEqual(pe.Occurrence.Path(), []int{0}) {
		t.Fatal("callback context", err)
	}
}

func svgColor(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
