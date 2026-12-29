package integration_test

import (
	"bytes"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
	domdimen "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

// Ordinary runs only read the reference. Each proof has its own opt-in
// variable whose value is the exact destination for a fresh copy.
func checkSVG(t *testing.T, name, outputEnv string, got []byte) {
	t.Helper()
	if path := os.Getenv(outputEnv); path != "" {
		if err := os.WriteFile(path, got, 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	path := filepath.Join("../../compose/testdata/proof", name)
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		offset := 0
		for offset < min(len(got), len(want)) && got[offset] == want[offset] {
			offset++
		}
		t.Fatalf("%s differs at byte offset %d (got %d bytes, want %d)", path, offset, len(got), len(want))
	}
}

// Set proof labels separately so the figure can be replayed with all text
// services closed. The label origins use the SVG view box's big points.
func proofLabel(t *testing.T, s *compose.LayoutService, style textstyle.Style, title string, x, y float32, size, weight int) layout.Placement {
	t.Helper()
	style.FontSize, style.Weight = domdimen.DU(size)*domdimen.PX, weight
	c, err := s.PrepareText(t.Context(), compose.TextRequest{Text: title, Style: style,
		Origin: compose.GeneratedOrigin{Name: "proof label"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Layout(t.Context(), c, compose.LayoutRequest{Width: 400})
	if err != nil {
		t.Fatal(err)
	}
	return layout.Placement{Box: out.Box(), X: x, Y: y}
}

func svgColor(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// The box proofs emit an inline path for every glyph in paint order.
// A new writer for each replay keeps its renderer and counts independent.
type svgPaths struct {
	strings.Builder
	backend *renderot.Services
	glyphs  int
	colors  map[color.NRGBA]int
}

func newSVGPaths() *svgPaths {
	return &svgPaths{backend: renderot.New(), colors: make(map[color.NRGBA]int)}
}

func (s *svgPaths) box(t *testing.T, box layout.Box, x, y float32, d paint.Decorations) {
	t.Helper()
	if err := paintty.WalkBox(t.Context(), box, x, y, s.backend, d, s.write); err != nil {
		t.Fatal(err)
	}
}

func (s *svgPaths) write(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
	for j := span.Start; j < span.End; j++ {
		g, _ := r.Glyph(j)
		f, _ := r.Font(g.Font)
		outline, err := s.backend.Outline(f.Instance.Face(), g.GlyphID)
		if err != nil {
			return err
		}
		fmt.Fprintf(s, `<path d="%s" transform="translate(%g %g) scale(%g)" fill="%s"/>`,
			outline.Path, x+g.X, y+g.Y, f.UnitsToBP, svgColor(g.Color))
		s.glyphs++
		s.colors[g.Color]++
	}
	return nil
}

// Box coordinates are CSS pixels. The SVG view box and glyphs use big points.
func (s *svgPaths) frame(r layout.Rect, p content.Paint, border float32) {
	fmt.Fprintf(s, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g" stroke="%s" stroke-width="%g"/>`,
		.75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H),
		svgColor(p.Background), float64(p.Background.A)/255, svgColor(p.Borders[0].Color), .75*float64(border))
}

func (s *svgPaths) background(r layout.Rect, bg color.NRGBA) {
	fmt.Fprintf(s, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s" fill-opacity="%g"/>`,
		.75*float64(r.X), .75*float64(r.Y), .75*float64(r.W), .75*float64(r.H), svgColor(bg), float64(bg.A)/255)
}

// Draw each retained edge separately. A stroked rectangle would invent
// opening or closing edges where a box was split between regions.
func (s *svgPaths) borders(r layout.Rect, c content.FitContainer) {
	b := c.Edges.Border
	edges := [...]struct{ x1, y1, x2, y2, width float32 }{
		{r.X, r.Y, r.X + r.W, r.Y, b.Top},
		{r.X + r.W, r.Y, r.X + r.W, r.Y + r.H, b.Right},
		{r.X, r.Y + r.H, r.X + r.W, r.Y + r.H, b.Bottom},
		{r.X, r.Y, r.X, r.Y + r.H, b.Left},
	}
	for i, edge := range edges {
		if edge.width > 0 {
			fmt.Fprintf(s, `<path d="M %g %g L %g %g" fill="none" stroke="%s" stroke-width="%g"/>`,
				.75*float64(edge.x1), .75*float64(edge.y1), .75*float64(edge.x2), .75*float64(edge.y2),
				svgColor(c.Paint.Borders[i].Color), .75*float64(edge.width))
		}
	}
}

// Keep one outline per face and glyph across all the text in an SVG proof.
// Both the callback origins and the glyph placements are in big points.
type svgGlyphs struct {
	backend *renderot.Services
	defs    strings.Builder
	seen    map[string]bool
}

func newSVGGlyphs() *svgGlyphs {
	return &svgGlyphs{backend: renderot.New(), seen: make(map[string]bool)}
}

func (s *svgGlyphs) write(out *strings.Builder, r *render.FragmentResult, span render.IndexRange, x, y float64) error {
	for j := span.Start; j < span.End; j++ {
		g, _ := r.Glyph(j)
		f, _ := r.Font(g.Font)
		face := f.Instance.Face().(*glyphot.Face)
		id := fmt.Sprintf("g%s-%d", face.Resource().SHA256()[:8], g.GlyphID)
		if !s.seen[id] {
			outline, err := s.backend.Outline(face, g.GlyphID)
			if err != nil {
				return err
			}
			fmt.Fprintf(&s.defs, `<path id="%s" d="%s"/>`+"\n", id, outline.Path)
			s.seen[id] = true
		}
		fmt.Fprintf(out, `<use xlink:href="#%s" transform="translate(%g %g) scale(%g)" fill="%s"/>`+"\n",
			id, x+g.X, y+g.Y, f.UnitsToBP, svgColor(g.Color))
	}
	return nil
}
