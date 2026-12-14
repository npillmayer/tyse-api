package integration_test

import (
	"fmt"
	"strings"

	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
)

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
