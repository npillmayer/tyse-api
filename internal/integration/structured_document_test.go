package integration_test

import (
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

const (
	backupVerify = "Verify that the backup can be opened and contains all expected entries."
	backupStore  = "Store the backup separately until the installation has completed successfully."
	// The trailing space is consumed at the break even though it has no glyph.
	storePrefix = "Store the backup separately until the "
)

const warningStory = `<style>
body { margin:0; color:#25364b; font-size:20px; hyphens:none }
body > p { color:#315958 }
p { margin:0 }
section.warning { padding:16px; border:1px solid #bc812c; background-color:#fff1cf; color:#623508 }
%s
</style><body><p>` + backupBefore + `</p><section class="warning" data-tyse-structure="backup">%s</section><p>` + backupAfter + `</p></body>`

type warningPolicy string

const (
	wholeParagraphs warningPolicy = "whole-paragraphs"
	flowingBody     warningPolicy = "flowing-body"
)

// The two controls differ only in the last two children of the section.
// The heading and first paragraph always occupy one responsive interior.
func referenceWarning(t *testing.T, w warningServices, policy warningPolicy) (*content.Document, *compose.Execution) {
	t.Helper()
	children := `<div style="margin:0"></div>`
	groups := [][]string{{backupHeading, backupBody}}
	if policy == wholeParagraphs {
		children += `<div></div><div></div>`
		groups = append(groups, []string{backupVerify}, []string{backupStore})
	} else {
		children += "<p>" + backupVerify + "</p><p>" + backupStore + "</p>"
	}
	var bindings []compose.FormatterBinding
	resolve := func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
		if src.Name != "div" {
			return content.ContainerDeclaration{}, false, nil
		}
		i := len(bindings)
		if i >= len(groups) {
			return content.ContainerDeclaration{}, false, fmt.Errorf("unexpected warning child %d", i)
		}
		box, err := w.container(t, src, fmt.Sprintf("backup-%d", i), groups[i]...)
		if err != nil {
			return content.ContainerDeclaration{}, false, err
		}
		var format compose.ContainerFormatter = new(backupFormatter)
		if i > 0 {
			format = compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				return r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
			})
		}
		bindings = append(bindings, compose.FormatterBinding{Container: box, Callback: format})
		declaration, err := box.DocumentBlock()
		return declaration, true, err
	}
	html := fmt.Sprintf(warningStory, "section p, section div { margin-top:4px }", children)
	doc, err := content.Load(strings.NewReader(html), content.LoadOptions{
		SourceName: "backup.html", ResolveContainer: resolve,
	})
	if err != nil || len(bindings) != len(groups) {
		t.Fatalf("bound %d of %d warning children: %v", len(bindings), len(groups), err)
	}
	execution, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{w.text}, Formatters: bindings})
	if err != nil {
		t.Fatal(err)
	}
	return doc, execution
}

// All positions below are page-local CSS pixels. A zero wrapper means
// the entire warning was deferred, including its opening decoration.
type warningPart struct {
	text  string
	lines int
	y     float32
}

type warningWrapper struct {
	y, height   float32
	first, last bool
}

type warningFrame struct {
	width, height int
	wrapper       warningWrapper
	parts         []warningPart
}

type warningCase struct {
	name   string
	frames []warningFrame
}

func warningCases(policy warningPolicy) []warningCase {
	const line = 29.296875 // CSS px for both pinned Gentium faces at 20 px
	before := warningPart{backupBefore, 1, 0}
	opening := warningFrame{460, 150, warningWrapper{line, 17 + 3*line + 4, true, false}, []warningPart{
		before, {backupHeading, 1, line + 17}, {backupBody, 2, 2*line + 21},
	}}
	middle := warningFrame{254, 171, warningWrapper{4, 3 * line, false, false}, []warningPart{
		{backupVerify, 3, 4},
	}}
	end := warningFrame{460, 190, warningWrapper{4, 2*line + 17, false, true}, []warningPart{
		{backupStore, 2, 4}, {backupAfter, 1, 2*line + 21},
	}}
	if policy == flowingBody {
		middle.wrapper.height += 4 + 2*line
		middle.parts = append(middle.parts, warningPart{storePrefix, 2, 3*line + 8})
		end = warningFrame{460, 190, warningWrapper{0, line + 17, false, true}, []warningPart{
			{backupStore[len(storePrefix):], 1, 0}, {backupAfter, 1, line + 17},
		}}
	}
	// The full warning has seven lines, three gaps and two decorated edges.
	full := func(y float32) warningFrame {
		const height = 7*line + 3*4 + 2*17
		return warningFrame{460, 396, warningWrapper{y, height, true, true}, []warningPart{
			{backupHeading, 1, y + 17}, {backupBody, 2, y + line + 21},
			{backupVerify, 2, y + 3*line + 25}, {backupStore, 2, y + 5*line + 29},
			{backupAfter, 1, y + height},
		}}
	}
	roomy := full(line)
	roomy.parts = append([]warningPart{before}, roomy.parts...)
	// At 90 px A and the heading would fit, even with the opening edge.
	short := warningFrame{460, 90, warningWrapper{}, []warningPart{before}}
	return []warningCase{
		{"three-frames", []warningFrame{opening, middle, end}},
		{"roomy", []warningFrame{roomy}},
		{"deferred", []warningFrame{short, full(0)}},
	}
}

// Keep the run available for trials from a selected page's exact successor.
func selectWarningPages(t *testing.T, cfg pagelayout.PaginationConfig, frames []warningFrame) (*pagelayout.Pagination, *pagelayout.Sequence) {
	t.Helper()
	var markup strings.Builder
	markup.WriteString("<body>")
	for i, f := range frames {
		fmt.Fprintf(&markup, `<template id="page%d" data-type="page"><div style="width:520px;height:520px"><div style="position:fixed;flow-from:main;left:0;top:0;width:%dpx;height:%dpx"></div></div></template>`, i+1, f.width, f.height)
	}
	catalog, err := template.Load(strings.NewReader(markup.String()+"</body>"), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Catalog = catalog
	cfg.Eligible = func(state pagelayout.State, page *template.Template) (bool, error) {
		return page.ID() == fmt.Sprint("page", state.Info().NextPage), nil
	}
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !result.Complete() || len(result.Spans()) != 1 {
		t.Fatalf("warning pagination: %v, %v", result, err)
	}
	seq := result.Spans()[0].Selected()
	if n := len(seq.Pages()); n != len(frames) {
		t.Fatalf("selected %d pages, want %d", n, len(frames))
	}
	return run, seq
}

// Compare selected content across documents by text and placement. Source
// identities are meaningful only within one document, including a resumed P3.
type warningOutput struct {
	warningPart
	coverage []paragraph.SourceCoverage
	glyphs   []render.PositionedGlyph
}

func readWarningPart(t *testing.T, p paint.Paragraph, ends map[string]catalogueRange) warningOutput {
	t.Helper()
	fragment, err := prep.InspectFragment(p.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := fragment.Group(p.Info.ID)
	if !ok || g.Input.Group != p.Info.Group {
		t.Fatal("missing selected warning paragraph")
	}
	text := g.Input.Text
	group := p.Info.Group.SourceIdentity()
	prev, resumed := ends[text]
	from, to := p.Info.From, p.Info.To
	if !group.Valid() || resumed && group != prev.group || from != prev.end || from.Offset >= to.Offset ||
		to.Offset > uint64(len(text)) || p.Info.Complete != (to.Offset == uint64(len(text))) {
		t.Fatalf("discontinuous selection of %q: previous end %+v, selected %+v to %+v", text, prev.end, from, to)
	}
	ends[text] = catalogueRange{group, to}
	out := warningOutput{warningPart: warningPart{text[from.Offset:to.Offset], g.Info.Lines, p.PageY}}

	// Each paragraph has one literal source. A break can consume an unpainted
	// space, but selected coverage must include every other byte exactly once.
	end := from.Offset
	for _, c := range g.Coverage {
		if c.Start < end || c.Start >= c.End || c.End > to.Offset || strings.Trim(text[end:c.Start], " ") != "" {
			t.Fatalf("invalid source coverage for %q after byte %d: %+v", text, end, c)
		}
		if c.Range.Start != c.Start || c.Range.End != c.End || c.Coverage.Source.Start != c.Start ||
			c.Coverage.Source.End != c.End || c.Generated != g.Input.Generated || c.Generated.Valid() != (c.Source.NodeID == 0) {
			t.Fatalf("incorrect source mapping for %q: %+v", text, c)
		}
		out.coverage = append(out.coverage, c.Coverage)
		end = c.End
	}
	if strings.Trim(text[end:to.Offset], " ") != "" {
		t.Fatalf("uncovered tail of %q from byte %d to %d", text, end, to.Offset)
	}
	return out
}

func (out *warningOutput) checkGlyphs(t *testing.T, s submission, frameWidth int) {
	t.Helper()
	x, width := 17, frameWidth-34
	ink, face := color.NRGBA{0x62, 0x35, 0x08, 0xff}, gentiumRegular
	switch out.text {
	case backupBefore, backupAfter:
		x, width = 0, frameWidth
		ink = color.NRGBA{0x31, 0x59, 0x58, 0xff}
	case backupHeading:
		face = gentiumBold
	}
	// With no atomic items there is one complete glyph submission per part.
	r := s.result
	if s.x != .75*float64(x) || s.y != .75*float64(out.y) || r.LineCount() != out.lines ||
		s.span.Start != 0 || s.span.End != r.GlyphCount() || s.span.End == 0 {
		t.Fatalf("unexpected glyph submission for %q at (%g,%g), span %+v", out.text, s.x, s.y, s.span)
	}
	for i := range r.LineCount() {
		line, _ := r.Line(i)
		if line.TargetWidth != .75*float64(width) {
			t.Fatalf("%q line %d target %g bp, want %d CSS px", out.text, i, line.TargetWidth, width)
		}
	}
	// All glyphs in this fixture's paragraph use one face. Check its digest
	// once, even when the render result has a font entry per text piece.
	var previous *glyphot.Face
	for i := range r.GlyphCount() {
		g, _ := r.Glyph(i)
		f, ok := r.Font(g.Font)
		actual, _ := f.Instance.Face().(*glyphot.Face)
		if !ok || actual == nil || actual != previous && actual.Resource().SHA256() != face || g.Color != ink {
			t.Fatalf("unexpected face or color for %q glyph %d: %+v", out.text, i, g)
		}
		previous = actual
		g.Font = 0 // The result-local font index has no meaning across documents.
		out.glyphs = append(out.glyphs, g)
	}
}

func checkWarningWrapper(t *testing.T, f warningFrame, c content.FitContainer, r layout.Rect) {
	t.Helper()
	want := f.wrapper
	rect := layout.Rect{Y: want.y, W: float32(f.width), H: want.height}
	border := layout.Edges{Left: 1, Right: 1}
	padding := layout.Edges{Left: 16, Right: 16}
	if want.first {
		border.Top, padding.Top = 1, 16
	}
	if want.last {
		border.Bottom, padding.Bottom = 1, 16
	}
	if r != rect || c.First != want.first || c.Last != want.last || c.Edges.Border != border || c.Edges.Padding != padding {
		t.Fatalf("warning %+v first=%t last=%t edges %+v, want %+v", r, c.First, c.Last, c.Edges, want)
	}
	if c.Paint.Background != (color.NRGBA{0xff, 0xf1, 0xcf, 0xff}) {
		t.Fatal("warning background", c.Paint.Background)
	}
	for _, side := range c.Paint.Borders {
		if side.Color != (color.NRGBA{0xbc, 0x81, 0x2c, 0xff}) || side.Style != "solid" {
			t.Fatal("warning border", side)
		}
	}
}

func observeWarning(t *testing.T, seq *pagelayout.Sequence, frames []warningFrame) [][]warningOutput {
	t.Helper()
	var pages [][]warningOutput
	ends := make(map[string]catalogueRange)
	orderer := renderot.New()
	report, err := seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
		i := len(pages)
		if i >= len(frames) || page.Number() != uint64(i+1) || page.Template() != fmt.Sprint("page", i+1) {
			t.Fatalf("unexpected page %d, template %q", page.Number(), page.Template())
		}
		f := frames[i]
		if len(page.Frames()) != 1 || page.Frames()[0].Frame.ContentBox != (layout.Rect{W: float32(f.width), H: float32(f.height)}) {
			t.Fatalf("unexpected frame on page %d", i+1)
		}
		var parts []warningOutput
		var wrapped bool
		d := paint.Decorations{
			Page:  func(template.PageInfo) error { return nil },
			Frame: func(template.FrameInfo) error { return nil },
			Box: func(c content.FitContainer, r layout.Rect) error {
				if c.Paint.Background.A != 0 || c.Edges.Border != (layout.Edges{}) {
					if wrapped {
						t.Fatalf("multiple warning wrappers on page %d", i+1)
					}
					wrapped = true
					checkWarningWrapper(t, f, c, r)
				}
				return nil
			},
		}
		err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
			parts = append(parts, readWarningPart(t, p, ends))
			return nil
		})
		if err != nil {
			return err
		}
		if wrapped != (f.wrapper.height > 0) || len(parts) != len(f.parts) {
			t.Fatalf("page %d: wrapped=%t, %d paragraphs, want %+v", i+1, wrapped, len(parts), f)
		}

		// Join the glyph bridge to the neutral walk by selected paint order.
		var glyphs []submission
		d.Box = quiet().Box
		if err := paintty.WalkPage(t.Context(), page, orderer, d, record(&glyphs)); err != nil {
			return err
		}
		if len(glyphs) != len(parts) {
			t.Fatalf("page %d: %d submissions for %d paragraphs", i+1, len(glyphs), len(parts))
		}
		for j, want := range f.parts {
			if got := parts[j].warningPart; got != want {
				t.Fatalf("page %d part %d: got %+v, want %+v", i+1, j+1, got, want)
			}
			parts[j].checkGlyphs(t, glyphs[j], f.width)
		}
		pages = append(pages, parts)
		return nil
	})
	if err != nil || !report.Complete() || len(pages) != len(frames) {
		t.Fatal(report, err)
	}
	for _, text := range []string{backupBefore, backupHeading, backupBody, backupVerify, backupStore, backupAfter} {
		if ends[text].end.Offset != uint64(len(text)) {
			t.Fatalf("incomplete coverage of %q", text)
		}
	}
	return pages
}

func selectWarningReference(t *testing.T, policy warningPolicy) map[string]*pagelayout.Sequence {
	t.Helper()
	w := newWarningServices(t)
	doc, execution := referenceWarning(t, w, policy)
	defer execution.Close()
	cfg := w.pagination(t, doc, execution)
	selected := make(map[string]*pagelayout.Sequence)
	for _, tc := range warningCases(policy) {
		_, selected[tc.name] = selectWarningPages(t, cfg, tc.frames)
	}
	w.seal(t, execution, cfg.Session)
	before, fits := w.calls.counts(), w.fitter.calls
	t.Cleanup(func() {
		if before != w.calls.counts() || fits != w.fitter.calls {
			t.Error("warning reference replay invoked a layout service")
		}
	})
	return selected
}

func runWarningReference(t *testing.T, policy warningPolicy) map[string][][]warningOutput {
	t.Helper()
	selected := selectWarningReference(t, policy)
	observations := make(map[string][][]warningOutput)
	for _, tc := range warningCases(policy) {
		t.Run(tc.name, func(t *testing.T) {
			first := observeWarning(t, selected[tc.name], tc.frames)
			replay := observeWarning(t, selected[tc.name], tc.frames)
			if !reflect.DeepEqual(first, replay) {
				t.Fatal("replay changed the selected output")
			}
			observations[tc.name] = first
		})
	}
	return observations
}

func TestStructuredDocumentReference(t *testing.T) {
	var whole, flowing map[string][][]warningOutput
	t.Run(string(wholeParagraphs), func(t *testing.T) {
		whole = runWarningReference(t, wholeParagraphs)
	})
	t.Run(string(flowingBody), func(t *testing.T) {
		flowing = runWarningReference(t, flowingBody)
	})
	// Only P3 and the following paragraph move when line breaks are allowed.
	for name, pages := range whole {
		other := flowing[name]
		if other == nil { // A focused -run may select just one control.
			continue
		}
		if name == "three-frames" {
			if !reflect.DeepEqual(pages[0], other[0]) || !reflect.DeepEqual(pages[1][0], other[1][0]) {
				t.Error("the two policies differ before the last body paragraph")
			}
		} else if !reflect.DeepEqual(pages, other) {
			t.Errorf("%s: whole and flowing warning output differ", name)
		}
	}
}
