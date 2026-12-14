package integration_test

import (
	"context"
	"fmt"
	"os"
	"strconv"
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
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

const bookshopHTML = `<style>
body { margin:0; font-size:22px; color:#203944; hyphens:none }
p { margin:0 }
.section { font-size:16px; font-weight:700; color:#08776c }
h1 { margin:0; font-size:46px; font-weight:700 }
.chart { padding:24px; background-color:#103f43; color:#fffaf0; font-size:20px }
</style>
<body>
<p class="section">BOOKSHOP NOTES / Q4</p>
<h1>The holiday rush</h1>
<p style="padding-top:12px;padding-bottom:24px">We sold 480 books in the final quarter of the year.
Nearly half of them left the shop in December.</p>
<div class="chart" data-tyse-box="sales-chart"></div>
<p style="padding-top:24px">In December we sold 80 more books than in November.
By Christmas Eve, the shelves by the door were bare.</p>
</body>`

const bookshopTemplate = `<style>
.sheet { width:620px; height:530px; background-color:#fffcf5 }
.story { position:fixed; flow-from:main; left:48px; top:40px; width:524px; height:450px }
</style>
<body><template id="report" data-type="page">
<div class="sheet"><div class="story"></div></div>
</template></body>`

func TestCustomDocumentProof(t *testing.T) {
	backend, calls := gentiumPreparation(t)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	labels, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer labels.Close()

	// Only the application knows what data-tyse-box means. The loader keeps
	// the div's position, background and padding in the main document tree.
	doc, err := content.Load(strings.NewReader(bookshopHTML), content.LoadOptions{
		SourceName: "bookshop.html",
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			for _, attr := range src.Attributes {
				if attr.Key == "data-tyse-box" && attr.Val == "sales-chart" {
					chart, err := salesChart(t.Context(), labels, src.TextStyle)
					return chart, true, err
				}
			}
			return layout.Box{}, false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := labels.Close(); err != nil {
		t.Fatal(err)
	}

	// The ordinary paginator receives the whole document, including the chart.
	catalog, err := template.Load(strings.NewReader(bookshopTemplate), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{
		Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: fitter,
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := run.Paginate(t.Context(), run.InitialState())
	if err != nil || !result.Complete() {
		t.Fatalf("pagination complete=%v, error=%v", result.Complete(), err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	calls.sealed, fitter.sealed = true, true
	before, fits := calls.counts(), fitter.calls
	proof := drawBookshopPage(t, result)
	if drawBookshopPage(t, result) != proof || calls.counts() != before || fitter.calls != fits {
		t.Fatal("replay changed output or reopened a service")
	}
	if path := os.Getenv("TYSE_API_CUSTOM_DOCUMENT_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else if want, err := os.ReadFile("../../compose/testdata/proof/custom-document.svg"); err != nil || string(want) != proof {
		t.Fatal("custom document SVG proof changed", err)
	}
}

// Each bar is a supplied image. Its retained value is enough for the SVG
// consumer to draw it without consulting the original data or the resolver.
type booksSold int

func (n booksSold) Clone() layout.FitPayload { return n }

// The template leaves 476 CSS pixels inside the wrapper after padding.
// The labels use the host's resolved type and color, including for the counts.
func salesChart(ctx context.Context, labels *compose.LayoutService, style textstyle.Style) (layout.Box, error) {
	label := func(text string, width float32) (layout.Box, error) {
		c, err := labels.PrepareText(ctx, compose.TextRequest{
			Text: text, Style: style, Origin: compose.GeneratedOrigin{Name: "sales label"},
		})
		if err != nil {
			return layout.Box{}, err
		}
		selected, err := labels.Layout(ctx, c, compose.LayoutRequest{Width: width})
		if err != nil {
			return layout.Box{}, err
		}
		if !selected.Progress() || !selected.Rest().Empty() {
			return layout.Box{}, fmt.Errorf("incomplete chart label %q", text)
		}
		return selected.Box(), nil
	}
	gap, err := compose.VSpace(12)
	if err != nil {
		return layout.Box{}, err
	}
	var rows []layout.Box
	for _, sale := range []struct {
		month string
		count booksSold
	}{{"October", 120}, {"November", 140}, {"December", 220}} {
		month, err := label(sale.month, 112)
		if err != nil {
			return layout.Box{}, err
		}
		count, err := label(strconv.Itoa(int(sale.count)), 36)
		if err != nil {
			return layout.Box{}, err
		}
		info, _ := month.Info()
		bar, err := content.NewImageBox(content.ImageSpec{
			Name: sale.month, Width: 328, Height: info.Height, Output: sale.count,
		})
		if err != nil {
			return layout.Box{}, err
		}
		row, err := compose.HBox(month, bar, count)
		if err != nil {
			return layout.Box{}, err
		}
		if len(rows) > 0 {
			rows = append(rows, gap)
		}
		rows = append(rows, row)
	}
	return compose.VBox(rows...)
}

func drawBookshopPage(t *testing.T, result pagelayout.DocumentResult) string {
	t.Helper()
	glyphs := newSVGGlyphs()
	var svg, body strings.Builder
	// Use a big-point viewBox. Only decorations need conversion from CSS pixels.
	rect := func(r layout.Rect, fill string) {
		fmt.Fprintf(&body, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s"/>`+"\n",
			.75*r.X, .75*r.Y, .75*r.W, .75*r.H, fill)
	}
	var wrapper layout.Rect
	var events []string
	d := paint.Decorations{
		Page: func(p template.PageInfo) error {
			fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%g" height="%g" viewBox="0 0 %g %g">
<title>The holiday rush</title>
<desc>Illustrative bookshop sales. October, 120 books. November, 140. December, 220.</desc>
`, 2*p.Width, 2*p.Height, .75*p.Width, .75*p.Height)
			rect(layout.Rect{W: p.Width, H: p.Height}, svgColor(p.Paint.Background))
			return nil
		},
		Frame: func(template.FrameInfo) error { return nil },
		Box: func(c content.FitContainer, r layout.Rect) error {
			if info, _ := c.Box.Info(); info.Kind == layout.BoxCustom {
				if wrapper.W != 0 || r.X != 48 || r.W != 524 {
					return fmt.Errorf("unexpected chart wrapper %+v", r)
				}
				wrapper = r
				rect(r, svgColor(info.Paint.Background))
			}
			return nil
		},
		Image: func(i content.ImageInfo, r layout.Rect) error {
			n, ok := i.Output.(booksSold)
			if !ok || r.X != wrapper.X+24+112 || r.Y < wrapper.Y+24 || r.Y+r.H > wrapper.Y+wrapper.H-24 {
				return fmt.Errorf("unexpected bar %q at %+v inside %+v", i.Name, r, wrapper)
			}
			events = append(events, i.Name)
			track := layout.Rect{X: r.X, Y: r.Y + r.H/2 - 7, W: r.W - 20, H: 14}
			rect(track, "#326064")
			track.W *= float32(n) / 240
			fill := "#81d6bc"
			if i.Name == "December" {
				fill = "#ffc575"
			}
			rect(track, fill)
			return nil
		},
	}
	// Decorations precede content. Classify each paragraph by its actual
	// position relative to the wrapper, independently of callback order.
	text := func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
		switch {
		case y < .75*float64(wrapper.Y):
			events = append(events, "above")
		case y >= .75*float64(wrapper.Y+wrapper.H):
			events = append(events, "below")
		default:
			events = append(events, "label")
		}
		return glyphs.write(&body, r, span, x, y)
	}
	pages := 0
	for _, span := range result.Spans() {
		report, err := span.Selected().Shipout(t.Context(), func(page *pagelayout.Page) error {
			pages++
			return paintty.WalkPage(t.Context(), page, glyphs.backend, d, text)
		})
		if err != nil || !report.Complete() {
			t.Fatalf("shipout complete=%v, error=%v", report.Complete(), err)
		}
	}
	// Kicker, heading, paragraph, three (month, bar, count) rows, paragraph.
	const want = "above above above label October label label November label label December label below"
	if pages != 1 || strings.Join(events, " ") != want {
		t.Fatalf("got %d pages with paint order %v", pages, events)
	}
	return svg.String() + "<defs>\n" + glyphs.defs.String() + "</defs>\n" + body.String() + "</svg>\n"
}
