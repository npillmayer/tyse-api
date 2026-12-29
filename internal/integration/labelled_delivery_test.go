package integration_test

import (
	"image/color"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

// Both pages keep the side edges. Only the opening page includes the
// top insets, and only the continuation includes the bottom insets.
func (a labelledArticle) wrapperPage(sheet columnSheet, opening bool, height float32) columnPage {
	frame := sheet.frames[0]
	body := layout.Rect{X: frame.X, Y: frame.Y, W: frame.W, H: height}
	article := layout.Rect{X: body.X + 2, Y: body.Y, W: body.W - 4, H: body.H - 2}
	if opening {
		article.Y += 2
	}
	edges := func(size float32) layout.Edges {
		e := layout.Edges{Left: size, Right: size}
		if opening {
			e.Top = size
		} else {
			e.Bottom = size
		}
		return e
	}
	return columnPage{
		id: sheet.id, frame: frame, first: opening, last: !opening,
		boxes: []columnDecoration{
			{source: a.run.doc.Residual().Root.SourceIdentity(), rect: body},
			{source: a.main.SourceIdentity(), rect: body, splitWithBody: true,
				edges: layout.BoxEdges{Padding: edges(2)}},
			{source: a.article.SourceIdentity(), rect: article, splitWithBody: true,
				edges: layout.BoxEdges{Padding: edges(3), Border: edges(1)}, borderColor: color.NRGBA{B: 255, A: 255}},
		},
	}
}

// Derive the page rectangles from the CSS and direct paragraph layouts.
// No candidate, including the rejected wide row, supplies a paint control.
func (a labelledArticle) deliveryPages(t *testing.T, first, second columnSheet, stack labelledReference) []columnPage {
	t.Helper()
	opening := a.wrapperPage(first, true, 6+authoredLineHeight)
	f := opening.frame
	intro := a.outerText(t, "A", layout.Rect{X: f.X + 6, Y: f.Y + 6, W: f.W - 12, H: authoredLineHeight})
	opening.boxes = append(opening.boxes, columnDecoration{source: intro.origin.owner, rect: intro.rect})
	opening.parts = []columnText{intro}

	last := a.wrapperPage(second, false, stack.height+authoredLineHeight+6)
	host := layout.Rect{X: last.frame.X + 6, Y: last.frame.Y, W: last.frame.W - 12, H: stack.height}
	end := a.outerText(t, "B", layout.Rect{X: host.X, Y: host.Y + host.H, W: host.W, H: authoredLineHeight})
	// B's decoration precedes the interior walk, but its text follows it.
	last.boxes = append(last.boxes, columnDecoration{source: a.sources.host, rect: host},
		columnDecoration{source: end.origin.owner, rect: end.rect})
	y := host.Y
	for i, role := range []string{"label", "description"} {
		block := stack.controls[i].block
		rect := layout.Rect{X: host.X, Y: y, W: host.W, H: block.height}
		last.parts = append(last.parts, columnText{role: role, rect: rect, lines: block.parts[0].lines})
		a.setTextControls(t, a.args[i], rect, last.parts[i:i+1])
		origin := last.parts[i].origin
		last.boxes = append(last.boxes,
			columnDecoration{source: origin.root, rect: rect, after: i},
			columnDecoration{source: origin.owner, rect: rect, after: i})
		y += rect.H + 12
	}
	last.parts = append(last.parts, end)
	return []columnPage{opening, last}
}
