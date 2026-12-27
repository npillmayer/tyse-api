package integration_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

func surroundingColumnsStory() authoredStory {
	return authoredStory{
		name: "surrounding.html", element: "div",
		html:  authoredPrefix + "<p>A</p>\n" + authoredColumnsDiv + "\n<p>B</p></body>",
		roles: []string{"A", "L", "R", "B"},
		text:  []string{"A", authoredLeft, authoredRight, "B"},
	}
}

type columnSheet struct {
	id     string
	frames []layout.Rect
}

func columnReceiver(id string, width, height float32) columnSheet {
	return columnSheet{id, []layout.Rect{{X: 13, Y: 23, W: width, H: height}}}
}

// Use the same receivers separately and in one main chain. Keep a taller
// wide frame for observing the complete unbound host at its original width.
func columnsCatalog(t *testing.T) *template.Catalog {
	t.Helper()
	wide := columnReceiver("wide", 412, 58)
	narrow := columnReceiver("narrow", 272, 118)
	chained := narrow.frames[0]
	chained.Y = 103
	return loadColumnSheets(t, wide, narrow,
		columnSheet{"chain", []layout.Rect{wide.frames[0], chained}},
		columnReceiver("full", 412, 118), columnReceiver("overflow", 140, 480),
		columnReceiver("first", 412, 87), columnReceiver("second", 272, 148),
		columnReceiver("reverse", 272, 87), columnReceiver("stack", 272, 100))
}

func loadColumnSheets(t *testing.T, sheets ...columnSheet) *template.Catalog {
	t.Helper()
	return loadColumnSheetsAtSize(t, 520, 520, sheets...)
}

func loadColumnSheetsAtSize(t *testing.T, width, height int, sheets ...columnSheet) *template.Catalog {
	t.Helper()
	var html strings.Builder
	html.WriteString("<body>")
	for _, sheet := range sheets {
		fmt.Fprintf(&html, `<template id="%s" data-type="page"><div style="width:%dpx;height:%dpx">`, sheet.id, width, height)
		for _, r := range sheet.frames {
			fmt.Fprintf(&html, `<div style="position:fixed;flow-from:main;left:%gpx;top:%gpx;width:%gpx;height:%gpx"></div>`, r.X, r.Y, r.W, r.H)
		}
		html.WriteString("</div></template>")
	}
	html.WriteString("</body>")
	catalog, err := template.Load(strings.NewReader(html.String()), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, sheet := range sheets {
		tpl, ok := catalog.Lookup(sheet.id)
		frames := tpl.FramesForFlow("main")
		if !ok || len(frames) != len(sheet.frames) || len(tpl.Frames()) != len(frames) {
			t.Fatalf("%s: expected %d main receivers", sheet.id, len(sheet.frames))
		}
		for i, frame := range frames {
			if frame.ID != template.FrameID(i+1) || frame.ContentBox != sheet.frames[i] || frame.BorderBox != frame.ContentBox {
				t.Fatalf("%s: receiver %d got %+v, want %+v", sheet.id, i+1, frame, sheet.frames[i])
			}
		}
	}
	return catalog
}

func columnsPageOrder(ids ...string) pagelayout.TemplateEligibility {
	return func(state pagelayout.State, tpl *template.Template) (bool, error) {
		n := state.Info().NextPage
		return n > 0 && n <= uint64(len(ids)) && tpl.ID() == ids[n-1], nil
	}
}

// Each string lists the complete paragraphs in one frame in paint order.
type ordinaryColumnsPage struct {
	id     string
	frames []string
}

func (f columnsFixture) checkOrdinaryPages(t *testing.T, catalog *template.Catalog, want ...ordinaryColumnsPage) {
	t.Helper()
	ids := make([]string, len(want))
	for i, page := range want {
		ids[i] = page.id
	}
	cfg := f.run.paginationConfig(catalog, nil)
	cfg.Fitter = f.fitter
	cfg.Eligible = columnsPageOrder(ids...)
	before := f.counts()
	pages := selectAuthoredPages(t, cfg).Pages()
	after := f.counts()
	if len(pages) != len(want) || after.fits <= before.fits || after.preflights != before.preflights || after.preparations != before.preparations {
		t.Fatalf("%v: got %d pages, calls %+v to %+v", ids, len(pages), before, after)
	}
	t.Logf("%v: %d measurements, %d fits during search", ids, after.measures-before.measures, after.fits-before.fits)

	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	for i, candidate := range pages {
		page, ref := candidate.Page(), want[i]
		tpl, ok := catalog.Lookup(ref.id)
		if !ok || page.Template() != ref.id || page.Number() != uint64(i+1) || len(tpl.Frames()) != len(ref.frames) {
			t.Fatalf("unexpected page %d, template %q", page.Number(), page.Template())
		}
		f.sources.checkOrdinaryColumnsPage(t, page, tpl.Frames(), ref.frames, ends)
	}
	f.checkCalls(t, "ordinary page inspection", after)
}

func (s authoredSources) checkOrdinaryColumnsPage(t *testing.T, page *pagelayout.Page, frames []template.FrameInfo,
	want []string, ends map[layout.BoxSourceRef]layout.ParagraphPosition) {
	t.Helper()
	id := page.Template()
	var roles []string
	var hosts int
	var rect layout.Rect
	var y float32
	d := quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(frame template.FrameInfo) error {
		if len(roles) >= len(frames) || frame != frames[len(roles)] {
			t.Fatalf("%s: unexpected frame %+v", id, frame)
		}
		rect, y = frame.ContentBox, frame.ContentBox.Y
		roles = append(roles, "")
		return nil
	}
	// In these controls every receiver gets some part of C. Ordinary
	// HTML may open the host in one frame and close it in another.
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		if c.Box.SourceIdentity() == s.host {
			i := len(roles) - 1
			if hosts != i || c.First != strings.Contains(want[i], "L") || c.Last != strings.Contains(want[i], "R") ||
				r.X != rect.X || r.W != rect.W || c.Edges != (layout.BoxEdges{}) {
				t.Fatalf("%s: unexpected host at %+v, first=%t last=%t", id, r, c.First, c.Last)
			}
			hosts++
		}
		return nil
	}
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		part, _ := s.readParagraph(t, p, ends)
		lines := []string{part.text}
		switch part.role {
		case "L":
			lines = columnLines(t, rect.W)[0]
		case "R":
			lines = columnLines(t, rect.W)[1]
		}
		height := float32(len(lines)) * authoredLineHeight
		if !part.complete || part.from != 0 || p.Occurrence.Valid() || p.Info.Extent.H != height {
			t.Fatalf("%s: expected one ordinary, complete %s paragraph of height %g", id, part.role, height)
		}
		if part.x != rect.X || part.y != y || !slices.Equal(part.lineText(), lines) {
			t.Fatalf("%s: %s at (%g,%g) %q, want (%g,%g) %q", id, part.role, part.x, part.y, part.lineText(), rect.X, y, lines)
		}
		roles[len(roles)-1] += part.role
		y += height
		return nil
	})
	if err != nil || hosts != len(frames) || !slices.Equal(roles, want) {
		t.Fatalf("%s: got %q with %d host fragments, want %q: %v", id, roles, hosts, want, err)
	}
}

// Holding L's handle reserves the entire preparation, even for requests
// concerning R. The same service must work again as soon as L is released.
func (f columnsFixture) checkBusyColumns(t *testing.T) {
	t.Helper()
	before := f.counts()
	left, right := f.groups[0], f.args[1]
	err := f.run.session.WithGroup(f.run.prepared, left.Group, left.Owner, func(content.GroupHandle) error {
		bounds, err := f.service.Intrinsic(t.Context(), right, compose.IntrinsicRequest{Width: 200})
		if !errors.Is(err, content.ErrSessionBusy) || bounds != (layout.IntrinsicWidths{}) {
			t.Fatalf("measurement during a reservation: %+v, %v", bounds, err)
		}
		sel, err := f.service.Layout(t.Context(), right, compose.LayoutRequest{Width: 200})
		if !errors.Is(err, content.ErrSessionBusy) || sel.Valid() {
			t.Fatalf("layout during a reservation: %+v, %v", sel, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.checkCalls(t, "busy document service", before)
}

func (f columnsFixture) checkDirectColumns(t *testing.T) {
	t.Helper()
	want := f.counts()
	pair := f.declare(t, TwoColumns{Gap: 12})
	checkColumnsPanel(t, f.host, pair) // also rejects DocumentBlock for authored divs
	for _, policy := range columnPolicies() {
		pair.binding.Callback = &tracedColumns{policy: policy.formatter}
		execution := f.open(t, pair)
		for _, trial := range policy.trials {
			controls := f.referenceColumns(t, trial.track)
			box := f.composeColumns(t, execution, pair, trial.width, trial.track)
			check := f.sources.checkEqualRow
			if trial.track == trial.width {
				check = f.sources.checkColumnStack
			}
			check(t, box, trial.width, 12, controls)
			// Each reference child is measured and fitted once. The
			// formatter then fits both again from the same preparation.
			want.measures += 2
			want.fits += 4
			f.checkCalls(t, "direct references and formatter", want)
			size, _ := box.Info()
			right := box.Children()[2]
			t.Logf("%s %g × %g px, R=(%g,%g)", policy.name, trial.width, size.Height, right.X, right.Y)
		}
	}
}

func TestColumnsDocumentControls(t *testing.T) {
	catalog := columnsCatalog(t)
	t.Run("host", func(t *testing.T) {
		f := prepareColumns(t)
		f.checkBusyColumns(t)
		f.checkOrdinaryPages(t, catalog, ordinaryColumnsPage{"full", []string{"LR"}})
		f.checkDirectColumns(t)
		f.checkOrdinaryPages(t, catalog, ordinaryColumnsPage{"narrow", []string{"LR"}})
		f.checkOrdinaryPages(t, catalog,
			ordinaryColumnsPage{"wide", []string{"L"}},
			ordinaryColumnsPage{"narrow", []string{"R"}})
		f.checkOrdinaryPages(t, catalog, ordinaryColumnsPage{"chain", []string{"L", "R"}})
	})
	t.Run("surrounding", func(t *testing.T) {
		f := prepareColumnsStory(t, surroundingColumnsStory())
		f.checkOrdinaryPages(t, catalog,
			ordinaryColumnsPage{"first", []string{"AL"}},
			ordinaryColumnsPage{"second", []string{"RB"}})
		f.checkDirectColumns(t)
	})
}
