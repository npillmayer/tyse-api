package integration_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/render"
	"github.com/npillmayer/tyse-api/compose"
)

const catalogueHTML = `<style>
body { margin:0; font-size:20px; color:#203944; hyphens:none }
p { margin:0 }
.section { font-size:15px; font-weight:700; color:#08776c }
h1 { margin:0; font-size:32px; font-weight:700 }
.warning { padding:16px; border:1px solid #bc812c; background-color:#fff1cf; color:#683b12 }
</style>
<body>
<p class="section">BOOKSHOP NOTES / 07</p>
<h1>Stock updates</h1>
<p style="padding-top:10px;padding-bottom:20px">` + backupBefore + `</p>
<div class="warning" data-tyse-box="backup"></div>
<p style="padding-top:20px">` + backupAfter + `</p>
</body>`

const catalogueTemplates = `<style>
.sheet { height:460px; background-color:#fffdf7 }
.story { position:fixed; flow-from:main; left:36px; top:32px; height:396px }
</style><body>
<template id="wide" data-type="page"><div class="sheet" style="width:532px"><div class="story" style="width:460px"></div></div></template>
<template id="narrow" data-type="page"><div class="sheet" style="width:326px"><div class="story" style="width:254px"></div></div></template>
</body>`

const (
	backupBefore  = "Before updating the catalogue, check the following."
	backupHeading = "Keep a backup"
	backupBody    = "Save a copy of the original catalogue before you replace it."
	backupAfter   = "Continue when the copy is complete."
)

type backupFormatter struct{ measures, layouts int }

func (f *backupFormatter) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	f.measures++
	var w layout.IntrinsicWidths
	for _, item := range r.Items {
		child, err := r.Services.Intrinsic(item, compose.IntrinsicRequest{Width: r.Width})
		if err != nil {
			return layout.IntrinsicWidths{}, err
		}
		w.MinContent = max(w.MinContent, child.MinContent)
		w.MaxContent = max(w.MaxContent, child.MaxContent)
	}
	return w, nil
}

func (f *backupFormatter) Compose(r compose.ComposeRequest) (compose.Box, error) {
	f.layouts++
	heading, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
	if err != nil {
		return compose.Box{}, err
	}
	gap, err := compose.VSpace(4)
	if err != nil {
		return compose.Box{}, err
	}
	body, err := r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: r.ContentWidth})
	if err != nil {
		return compose.Box{}, err
	}
	return compose.VBox(heading, gap, body)
}

// Both warning fixtures use the same faces and service for generated paragraphs.
type warningServices struct {
	backend *prep.Backend
	calls   *services
	fitter  *boxFitter
	text    *compose.LayoutService
}

func newWarningServices(t *testing.T) warningServices {
	t.Helper()
	backend, calls := gentiumPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	text, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { text.Close() })
	return warningServices{backend, calls, fitter, text}
}

func (w warningServices) container(t *testing.T, src content.SourceInfo, name string, labels ...string) (compose.Container, error) {
	t.Helper()
	var items []compose.Content
	for _, label := range labels {
		style := src.TextStyle
		if label == backupHeading {
			style.Weight = 700
		}
		item, err := w.text.PrepareText(t.Context(), compose.TextRequest{Text: label, Style: style, Origin: compose.GeneratedOrigin{Name: label}})
		if err != nil {
			return compose.Container{}, err
		}
		items = append(items, item)
	}
	return compose.NewContainer(name, items...)
}

func (w warningServices) pagination(t *testing.T, doc *content.Document, execution *compose.Execution) pagelayout.PaginationConfig {
	t.Helper()
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, w.backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return pagelayout.PaginationConfig{Plan: plan, Prepared: prepared, Session: session, Fitter: w.fitter, Containers: execution}
}

func (w warningServices) seal(t *testing.T, execution *compose.Execution, session *content.PreparationSession) {
	t.Helper()
	for _, closeService := range []func() error{execution.Close, w.text.Close, session.Close} {
		if err := closeService(); err != nil {
			t.Fatal(err)
		}
	}
	w.calls.sealed, w.fitter.sealed = true, true
}

func TestResponsiveDocumentProof(t *testing.T) {
	w := newWarningServices(t)
	var warning compose.Container
	doc, err := content.Load(strings.NewReader(catalogueHTML), content.LoadOptions{SourceName: "catalogue.html", ResolveContainer: func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
		for _, attr := range src.Attributes {
			if attr.Key != "data-tyse-box" || attr.Val != "backup" {
				continue
			}
			var err error
			warning, err = w.container(t, src, "backup", backupHeading, backupBody)
			if err != nil {
				return content.ContainerDeclaration{}, false, err
			}
			decl, err := warning.DocumentBlock()
			return decl, true, err
		}
		return content.ContainerDeclaration{}, false, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	formatter := new(backupFormatter)
	execution, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{w.text}, Formatters: []compose.FormatterBinding{{Container: warning, Callback: formatter}}})
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	widths, err := execution.Intrinsic(t.Context(), warning, layout.ContainerRequest{Width: 460})
	if err != nil || widths.MinContent <= 0 || widths.MaxContent <= widths.MinContent || formatter.layouts != 0 {
		t.Fatal(widths, err)
	}
	catalog, err := template.Load(strings.NewReader(catalogueTemplates), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	config := w.pagination(t, doc, execution)
	config.Catalog = catalog
	choose := func(id string) *pagelayout.Sequence {
		t.Helper()
		cfg := config
		if id != "" {
			cfg.Eligible = func(_ pagelayout.State, page *template.Template) (bool, error) { return page.ID() == id, nil }
		}
		run, err := pagelayout.NewPagination(cfg)
		if err != nil {
			t.Fatal(err)
		}
		result, err := run.Paginate(t.Context(), run.InitialState())
		if err != nil || !result.Complete() || len(result.Spans()) != 1 {
			t.Fatal(id, result, err)
		}
		seq := result.Spans()[0].Selected()
		if pages := seq.Pages(); len(pages) != 1 || id != "" && pages[0].Template() != id {
			t.Fatal(id, len(pages))
		}
		return seq
	}
	wide, narrow, winner := choose("wide"), choose("narrow"), choose("")
	w.seal(t, execution, config.Session)
	before, fits, callbacks := w.calls.counts(), w.fitter.calls, *formatter
	proof := drawCatalogue(t, wide, narrow, winner)
	if proof != drawCatalogue(t, wide, narrow, winner) || before != w.calls.counts() || fits != w.fitter.calls || callbacks != *formatter {
		t.Fatal("replay changed glyphs or invoked a layout service")
	}
	if path := os.Getenv("TYSE_API_RESPONSIVE_DOCUMENT_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else if want, err := os.ReadFile("../../compose/testdata/proof/responsive-document.svg"); err != nil || string(want) != proof {
		t.Fatal("responsive document SVG proof changed", err)
	}
}

type catalogueRange struct {
	group layout.BoxSourceRef
	end   layout.ParagraphPosition
}
type cataloguePage struct {
	width, height float32
	wrapper       layout.Rect
	lines         uint64
	coverage      []catalogueRange
	svg           string
}

func drawCatalogue(t *testing.T, wide, narrow, winner *pagelayout.Sequence) string {
	t.Helper()
	glyphs := newSVGGlyphs()
	a := drawCataloguePage(t, glyphs, wide)
	b := drawCataloguePage(t, glyphs, narrow)
	if !slices.Equal(a.coverage, b.coverage) || a.lines >= b.lines || a.wrapper.H >= b.wrapper.H {
		t.Fatalf("wide %d lines %+v, narrow %d lines %+v", a.lines, a.wrapper, b.lines, b.wrapper)
	}
	selected := drawCataloguePage(t, glyphs, winner)
	want := a
	if winner.Pages()[0].Template() == "narrow" {
		want = b
	}
	if selected.svg != want.svg || !slices.Equal(selected.coverage, want.coverage) {
		t.Fatal("free search changed the selected page")
	}
	const gap = 20
	w, h := a.width+gap+b.width, max(a.height, b.height)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%g" height="%g" viewBox="0 0 %g %g">
<title>Stock updates in two frame widths</title>
<desc>The same warning wraps to %d lines in the wide frame and %d in the narrow frame.</desc>
<defs>
%s</defs>
<rect width="100%%" height="100%%" fill="#dce4e1"/>
<g>
%s</g>
<g transform="translate(%g 0)">
%s</g>
</svg>
`, 2*w, 2*h, .75*w, .75*h, a.lines, b.lines, glyphs.defs.String(), a.svg, .75*(a.width+gap), b.svg)
}

func drawCataloguePage(t *testing.T, glyphs *svgGlyphs, seq *pagelayout.Sequence) cataloguePage {
	t.Helper()
	var out cataloguePage
	var svg strings.Builder
	// Render callbacks use big points. Compare their origins in CSS pixels.
	var origins []layout.Rect
	var bodyOffset float32
	rect := func(r layout.Rect, fill string) {
		fmt.Fprintf(&svg, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s"/>`+"\n", .75*r.X, .75*r.Y, .75*r.W, .75*r.H, fill)
	}
	d := paint.Decorations{
		Page: func(p template.PageInfo) error {
			out.width, out.height = p.Width, p.Height
			rect(layout.Rect{W: p.Width, H: p.Height}, svgColor(p.Paint.Background))
			return nil
		},
		Frame: func(template.FrameInfo) error { return nil },
		Box: func(c content.FitContainer, r layout.Rect) error {
			if info, _ := c.Box.Info(); info.Kind == layout.BoxCustom {
				if out.wrapper.W != 0 || !c.First || !c.Last || r.W != out.width-72 {
					return fmt.Errorf("unexpected warning %+v", r)
				}
				out.wrapper = r
				rect(r, svgColor(c.Paint.Borders[0].Color))
				e := c.Edges.Border
				rect(layout.Rect{X: r.X + e.Left, Y: r.Y + e.Top, W: r.W - e.Left - e.Right, H: r.H - e.Top - e.Bottom}, svgColor(c.Paint.Background))
			}
			return nil
		},
	}
	text := func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
		origins = append(origins, layout.Rect{X: float32(x / .75), Y: float32(y / .75)})
		return glyphs.write(&svg, r, span, x, y)
	}
	report, err := seq.Shipout(t.Context(), func(page *pagelayout.Page) error {
		frame := page.Frames()[0]
		for _, f := range frame.Fragments() {
			// Read the retained selection in source order. The warning's two
			// generated paragraphs live in its finished interior.
			for _, node := range f.SelectedRoot().Children() {
				if !node.Interior().Valid() {
					children := node.Children()
					if len(children) != 1 {
						t.Fatal("expected one group per HTML block")
					}
					p, ok := children[0].Paragraph()
					if !ok {
						t.Fatal("missing HTML paragraph")
					}
					out.record(t, p)
					continue
				}
				parts := node.Interior().Children()
				if len(parts) != 3 {
					t.Fatal("expected heading, gap and body")
				}
				heading, _ := parts[0].Box.Info()
				bodyOffset = heading.Height + 4
				for _, i := range []int{0, 2} {
					child, err := content.BoxFragment(parts[i].Box)
					if err != nil || child == nil || len(child.Paragraphs()) != 1 {
						t.Fatal("missing generated paragraph", err)
					}
					p := child.Paragraphs()[0]
					out.record(t, p)
					lines := p.Output.(interface{ LineCount() uint64 }).LineCount()
					if i == 0 && lines != 1 {
						t.Fatal("heading wrapped")
					}
					if i == 2 {
						out.lines = lines
					}
				}
			}
		}
		return paintty.WalkPage(t.Context(), page, glyphs.backend, d, text)
	})
	if err != nil || !report.Complete() {
		t.Fatal(report, err)
	}
	w := out.wrapper
	if len(origins) != 6 || len(out.coverage) != 6 || origins[3].X != w.X+17 || origins[3].Y != w.Y+17 || origins[4].X != origins[3].X || origins[4].Y != origins[3].Y+bodyOffset || origins[5].X != w.X || origins[5].Y != w.Y+w.H+20 {
		t.Fatal(origins, w, out.lines)
	}
	out.svg = svg.String()
	t.Logf("frame %g, warning %+v, %d body lines, following paragraph y=%g", w.W, w, out.lines, origins[5].Y)
	return out
}

func (out *cataloguePage) record(t *testing.T, p content.FitParagraph) {
	t.Helper()
	if !p.Group.SourceIdentity().Valid() || !p.Complete || p.From != (layout.ParagraphPosition{}) {
		t.Fatal("partial paragraph", p.From, p.To)
	}
	out.coverage = append(out.coverage, catalogueRange{p.Group.SourceIdentity(), p.To})
}
