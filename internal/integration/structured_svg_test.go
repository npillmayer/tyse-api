package integration_test

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/render"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// Only whole frames are translated. The comparison omits the unused area
// of each 520px square page. All figure coordinates are in big points.
var warningColumns = [...]float32{202, 567, 778}
var warningRows = [...]float32{100, 278}

func warningCaptions(t *testing.T, seq *pagelayout.Sequence) []layout.Placement {
	t.Helper()
	w := newWarningServices(t)
	style := textstyle.Initial()
	style.Hyphens = "none"
	style.Color, style.Foreground = "#203e47", color.NRGBA{0x20, 0x3e, 0x47, 0xff}
	var labels []layout.Placement
	label := func(title string, x, y float32, size, weight int) {
		t.Helper()
		labels = append(labels, proofLabel(t, w.text, style, title, x, y, size, weight))
	}
	label("One warning, three frames", 26, 10, 32, 700)
	label("Whole paragraphs", 26, warningRows[0], 24, 700)
	label("Each paragraph moves", 26, warningRows[0]+34, 20, 400)
	label("as a unit.", 26, warningRows[0]+55, 20, 400)
	label("Flowing body", 26, warningRows[1], 24, 700)
	label("Body text can continue", 26, warningRows[1]+34, 20, 400)
	label("in the next frame.", 26, warningRows[1]+55, 20, 400)
	style.Color, style.Foreground = "#21685e", color.NRGBA{0x21, 0x68, 0x5e, 0xff}
	label("Break policy", 26, 64, 20, 700)
	for i, candidate := range seq.Pages() {
		r := candidate.Page().Frames()[0].Frame.ContentBox
		label(fmt.Sprintf("Frame %d · %g × %g px", i+1, r.W, r.H), warningColumns[i], 64, 20, 700)
	}
	if err := w.text.Close(); err != nil {
		t.Fatal(err)
	}
	w.calls.sealed, w.fitter.sealed = true, true
	before, fits := w.calls.counts(), w.fitter.calls
	t.Cleanup(func() {
		if before != w.calls.counts() || fits != w.fitter.calls {
			t.Error("caption replay invoked a layout service")
		}
	})
	return labels
}

func drawWarningFrame(t *testing.T, glyphs *svgGlyphs, page *pagelayout.Page) string {
	t.Helper()
	var frame strings.Builder
	rect := func(r layout.Rect, fill string) {
		if r.W == 0 || r.H == 0 {
			return
		}
		fmt.Fprintf(&frame, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s"/>`+"\n", .75*r.X, .75*r.Y, .75*r.W, .75*r.H, fill)
	}
	d := paint.Decorations{
		Page: func(template.PageInfo) error { return nil },
		Frame: func(f template.FrameInfo) error {
			rect(f.ContentBox, "#ffffff")
			return nil
		},
		Box: func(c content.FitContainer, r layout.Rect) error {
			if c.Paint.Background.A != 0 {
				// Draw only the selected edges. A border-colored underlay
				// can leave a faint seam where the fragment is open.
				rect(r, svgColor(c.Paint.Background))
				b, ink := c.Edges.Border, svgColor(c.Paint.Borders[0].Color)
				rect(layout.Rect{X: r.X, Y: r.Y, W: b.Left, H: r.H}, ink)
				rect(layout.Rect{X: r.X + r.W - b.Right, Y: r.Y, W: b.Right, H: r.H}, ink)
				rect(layout.Rect{X: r.X, Y: r.Y, W: r.W, H: b.Top}, ink)
				rect(layout.Rect{X: r.X, Y: r.Y + r.H - b.Bottom, W: r.W, H: b.Bottom}, ink)
			}
			return nil
		},
	}
	err := paintty.WalkPage(t.Context(), page, glyphs.backend, d, func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
		return glyphs.write(&frame, r, span, x, y)
	})
	if err != nil {
		t.Fatal(err)
	}
	return frame.String()
}

func drawStructuredProof(t *testing.T, labels []layout.Placement, whole, flowing *pagelayout.Sequence) string {
	t.Helper()
	glyphs := newSVGGlyphs()
	var body strings.Builder
	for _, l := range labels {
		err := paintty.WalkBox(t.Context(), l.Box, 0, 0, glyphs.backend, quiet(), func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
			return glyphs.write(&body, r, span, float64(l.X)+x, float64(l.Y)+y)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var opening string
	for row, seq := range []*pagelayout.Sequence{whole, flowing} {
		for col, candidate := range seq.Pages() {
			frame := drawWarningFrame(t, glyphs, candidate.Page())
			if col == 0 {
				if row == 1 && opening != frame {
					t.Fatal("the break policy changed the opening frame")
				}
				opening = frame
			}
			fmt.Fprintf(&body, `<g transform="translate(%g %g)">`+"\n%s</g>\n", warningColumns[col], warningRows[row], frame)
		}
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="2300" height="896" viewBox="0 0 1150 448">
<title>One warning, three frames</title>
<desc>Both layouts keep the heading with the first paragraph. The top row keeps each remaining paragraph whole. The bottom row starts the final paragraph in the narrow frame and finishes it in the wide frame.</desc>
<defs>
` + glyphs.defs.String() + `</defs>
<rect width="1150" height="448" fill="#ecf2f0"/>
<path d="M26 54 H1123" stroke="#21685e" stroke-width="1.5"/>
<path d="M26 260 H1123" stroke="#bdcfcb"/>
` + body.String() + "</svg>\n"
}
