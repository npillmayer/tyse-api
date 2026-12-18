package integration_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
	domdimen "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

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
