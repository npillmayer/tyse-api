package integration_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	"github.com/npillmayer/pagelayout/template"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

// Declare each occurrence once, before the document fitter offers any widths.
func (a wrappedArticle) bind(t *testing.T) (columnsProgram, [2]compose.Content) {
	t.Helper()
	interiors, err := a.single.bind(t, t.Context(), 4, composeAdmonition)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("expected the standalone warning binding: %v", err)
	}
	p := columnsProgram{columnsDocument: a.columnsDocument, interiors: interiors}
	var children [2]compose.Content
	for i, f := range a.panels {
		children[i] = f.produceWarning(t)
		pair, err := f.arrange(children[i])
		if err != nil {
			t.Fatal(err)
		}
		in, err := pair.binding.Container.BindInterior(f.host.block)
		if err != nil {
			t.Fatal(err)
		}
		probe := &substituteWarning{TwoColumns: pair.binding.Callback.(TwoColumns)}
		pair.binding.Callback = &tracedColumns{policy: probe}
		p.pairs = append(p.pairs, pair)
		p.interiors = append(p.interiors, in)
	}
	if a.counts().fits != 0 || a.counts().measures != 0 {
		t.Fatal("declaring the three bindings ran layout")
	}
	return p.withFreshFitter(t), children
}

func TestWrappedArticleLayout(t *testing.T) {
	a := prepareWrappedArticle(t)
	p, children := a.bind(t)
	refs := warningTracks(true)
	var controls [2][2]warningRowControl

	// Split and resume an independent view. The whole issued child must
	// still fill the left track, starting at its heading on every trial.
	a.panels[0].checkWarningSplit(t, children[0])
	for i, f := range a.panels {
		for j, ref := range refs {
			controls[i][j] = f.directWarning(t, children[i], ref)
		}
	}
	if err := a.service.Close(); err != nil {
		t.Fatal(err)
	}
	e := openDocumentColumns(t, p.pairs...)

	// Main contributes 2 px on each side and article contributes 4 px.
	// Keep the frame tall enough to compare the entire article in one walk.
	catalog := loadColumnSheetsAtSize(t, 900, 1200, columnReceiver("wide", 848, 1150), columnReceiver("narrow", 568, 1150))
	run := startColumnRun(t, p.pageConfig(catalog, e))
	start := run.InitialState()
	var pages []*pagelayout.Page
	for _, j := range []int{0, 1, 0} {
		ref := refs[j]
		for _, pair := range p.pairs {
			trace := pair.binding.Callback.(*tracedColumns)
			trace.measured, trace.laidOut = nil, nil
		}
		// Intrinsic measurement sees the containing width. Layout sees
		// the space left for the panel after the two wrapper insets.
		width := ref.width + 12
		wantBounds := warningColumnBounds()
		wantBounds.MinContent += 12
		wantBounds.MaxContent += 12
		if bounds, err := p.measure(t.Context(), e, width); err != nil || bounds != wantBounds {
			t.Fatalf("article at %g px: bounds %+v, want %+v: %v", width, bounds, wantBounds, err)
		}
		c := run.attempt(t, start, []string{"wide", "narrow"}[j])
		frame := c.Page().Frames()[0]
		if !c.Successor().DocumentComplete() || len(frame.Fragments()) != 1 {
			t.Fatalf("incomplete article at %g px", ref.width)
		}
		frag := frame.Fragments()[0]
		// The standalone warning takes five lines at full width and six
		// at the narrower offer. A and B take one line each.
		lines := 5 + j
		height := 12 + 34 + float32(lines+2)*authoredLineHeight + 2*ref.height
		if frame.Extent().H != height {
			t.Fatalf("at %g px: height %g, want %g", width, frame.Extent().H, height)
		}
		for i, f := range a.panels {
			trace := p.pairs[i].binding.Callback.(*tracedColumns)
			probe := trace.policy.(*substituteWarning)
			measures := []columnRequest{{children[i], width}, {f.right, width}}
			want := []columnRequest{{children[i], ref.track}, {f.right, ref.track}}
			if !slices.Equal(trace.measured, measures) || !slices.Equal(trace.laidOut, want) {
				t.Fatalf("panel %d at %g px: measured %v, laid out %v", i, ref.width, trace.measured, trace.laidOut)
			}
			if !errors.Is(probe.measure.Check(), compose.ErrExpiredInvocation) ||
				!errors.Is(probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("formatter service survived the trial")
			}
			f.checkWarningRow(t, f.selectedColumnInterior(t, frag), controls[i][j])
		}
		t.Logf("%g px article, %g px tracks, %g px total height", ref.width, ref.track, frame.Extent().H)
		pages = append(pages, c.Page())
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	a.run.seal(t)
	a.single.occurrences[0].checkCounts(t, 1, 1)
	if calls := a.counts(); calls.preflights != 1 || calls.preparations != 16 {
		t.Fatal("expected one preflight, 13 authored paragraphs and three headings", calls)
	}
	first := a.readPage(t, pages[0], refs[0])
	a.readPage(t, pages[1], refs[1])
	last := a.readPage(t, pages[2], refs[0])
	compareAuthoredPages(t, "wide after narrow", []authoredPage{first}, []authoredPage{last})
}

// Heading groups follow the authored groups in preparation. At delivery
// each one precedes the three paragraphs of its own warning. The middle
// ten paragraphs belong to the two finished rows, five per panel.
func (a wrappedArticle) readPage(t *testing.T, page *pagelayout.Page, ref warningTrack) authoredPage {
	t.Helper()
	g := a.run.prepared.Groups()
	order := []int{
		0,           // A
		13, 1, 2, 3, // standalone heading and P1–P3
		14, 4, 5, 6, 7, // first panel, including R
		15, 8, 9, 10, 11, // second panel
		12, // B
	}
	var out authoredPage
	d := quiet()
	d.Page = func(info template.PageInfo) error { out.pagePaint = info.Paint; return nil }
	d.Frame = func(info template.FrameInfo) error { out.framePaint = info.Paint; return nil }
	var draws []submission
	if err := paintty.WalkPage(t.Context(), page, renderot.New(), d, record(&draws)); err != nil || len(draws) != len(order) {
		t.Fatalf("expected %d glyph submissions, got %d: %v", len(order), len(draws), err)
	}
	d.Box = func(c content.FitContainer, r layout.Rect) error {
		info, _ := c.Box.Info()
		out.boxes = append(out.boxes, authoredBox{info.Source.Path, r, c.First, c.Last, c.Edges, c.Paint})
		return nil
	}
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		i := len(out.parts)
		inPanel := i >= 5 && i < 15
		if i >= len(order) || p.Info.Group.SourceIdentity() != g[order[i]].Group.SourceIdentity() || p.Occurrence.Valid() != inPanel {
			t.Fatalf("unexpected paragraph or panel occurrence at %d", i)
		}
		part, group := a.sources.readParagraph(t, p, ends)
		if !part.complete || part.from != 0 {
			t.Fatalf("partial %s at %s", part.role, part.path)
		}
		width := ref.width
		if inPanel {
			width = ref.track
		}
		switch part.role {
		case "A", "B":
			y := float32(23 + 6)
			if part.role == "B" {
				y = 23 + page.Frames()[0].Extent().H - 6 - authoredLineHeight
			}
			if part.text != part.role || part.x != 13+6 || part.y != y {
				t.Fatalf("changed ordinary sibling %s at (%g, %g)", part.text, part.x, part.y)
			}
		case "R":
			if part.text != authoredRight || part.x != 13+6+ref.track+12 {
				t.Fatal("wrong right column")
			}
		default:
			width -= 34 // the warning's own border and padding
		}
		part.checkGlyphs(t, width, group, draws[i])
		out.parts = append(out.parts, part)
		return nil
	})
	if err != nil || len(out.parts) != len(order) {
		t.Fatalf("got %d of %d paragraphs: %v", len(out.parts), len(order), err)
	}
	return out
}

// An opening that needs 152.1875 px must move intact past a 152 px
// frame. All three continuations resume inside the same paragraph.
func TestWrappedAdmonitionContinuation(t *testing.T) {
	html := authoredPrefix + `<main style="padding:8px;border:2px solid #264653">
<article style="padding:7px;border:1px solid #40736b;background-color:#eef6f5">
<h1 style="margin:0;font-size:20px;font-weight:400">Installing the application</h1>
<p>Check the following before you begin.</p>` + authoredWarningSection + `
<p>Continue when the copy is complete.</p></article>
<article style="padding:7px;border:1px solid #40736b;background-color:#eef6f5">
<h1 style="margin:0;font-size:20px;font-weight:400">After installation</h1>
<p>Open the new catalogue.</p></article></main></body>`
	// Author the heading as a real paragraph in an independent tall frame.
	plain := strings.Replace(html, "<p>Save", `<p style="font-weight:700">Warning</p><p>Save`, 1)
	doc, err := content.Load(strings.NewReader(plain), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	control := prepareAuthored(t, doc)
	tall := loadColumnSheetsAtSize(t, 900, 720, columnReceiver("sheet", 468, 670))
	reference := selectAuthoredPages(t, control.paginationConfig(tall, nil))
	control.seal(t)
	if len(reference.Pages()) != 1 {
		t.Fatal("expected a single authored page")
	}
	_, want := installationGlyphs(t, reference.Pages()[0].Page())
	if len(want) != 342 {
		t.Fatalf("authored control has %d glyphs", len(want))
	}

	run, seen, _ := prepareShowcases(t, authoredStory{name: "installation.html", html: html})
	root, err := compose.NewContent(run.prepared, run.doc.Residual().Root)
	if err != nil || len(seen.hosts) != 1 {
		t.Fatalf("expected one warning: %v", err)
	}
	article := wrappedBlock(t, wrappedBlock(t, root, 0), 0)
	host := authoredHost{seen.hosts[0], wrappedBlock(t, article, 2), run.prepared}
	args, err := host.arguments()
	if err != nil {
		t.Fatal(err)
	}
	call, err := newAuthoredProducer(host, args)
	if err != nil {
		t.Fatal(err)
	}
	a := authoredProduction{run, []authoredProducer{call}}
	interiors, err := a.bind(t, t.Context(), 4, composeAdmonition)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("warning binding: %v", err)
	}
	info, _ := host.block.Info()
	groups := run.doc.Groups(run.doc.Residual().Tree)
	sources := authoredHostSources(t, run, info.Root.SourceIdentity(), groups, []string{"title", "intro", "P1", "P2", "P3", "after", "title2", "end"})
	heading := checkAdmonitionHeading(t, run.prepared, host)
	sources.groups[heading.Group.SourceIdentity()] = authoredPageGroup{"H", heading}

	short := layout.Rect{X: 13, Y: 23, W: 468, H: 211}
	wide := []string{"last entries against the original catalogue before", "you install the update."}
	narrow := []string{"last entries against the original", "catalogue before you install the", "update."}
	trials := []struct {
		name     string
		frames   []layout.Rect
		counts   []int
		lines    []string
		selected *pagelayout.Sequence
	}{
		{"repeated", []layout.Rect{short}, []int{179, 143, 20}, wide, nil},
		{"narrow", []layout.Rect{short, {X: 13, Y: 241, W: 332, H: 460}}, []int{342}, narrow, nil},
		{"deferred", []layout.Rect{{X: 13, Y: 23, W: 468, H: 152}, {X: 13, Y: 182, W: 468, H: 135}, {X: 13, Y: 325, W: 332, H: 380}}, []int{342}, narrow, nil},
	}
	for i, tc := range trials {
		catalog := loadColumnSheetsAtSize(t, 900, 720, columnSheet{"sheet", tc.frames})
		trials[i].selected = selectAuthoredPages(t, run.paginationConfig(catalog, interiors))
	}
	a.occurrences[0].checkCounts(t, 1, 1)
	run.seal(t)
	for _, tc := range trials {
		t.Run(tc.name, func(t *testing.T) {
			ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
			var cuts []authoredPart
			var counts []int
			var got []authoredGlyph
			last := tc.frames[len(tc.frames)-1]
			d := quiet()
			d.Page = func(template.PageInfo) error { return nil }
			d.Frame = func(template.FrameInfo) error { return nil }
			report, err := tc.selected.Shipout(t.Context(), func(page *pagelayout.Page) error {
				draws, glyphs := installationGlyphs(t, page)
				got = append(got, glyphs...)
				i, n := 0, 0
				err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
					part, group := sources.readParagraph(t, p, ends)
					if i >= len(draws) {
						t.Fatal("missing glyph submission")
					}
					if part.role == "H" {
						top := float32(23 + 18 + 17 + 2*authoredLineHeight)
						if tc.name == "deferred" {
							top = 182 + 17
						}
						if n != 56 || part.x != 48 || part.y != top {
							t.Fatalf("heading after %d glyphs at %g, %g", n, part.x, part.y)
						}
					}
					if part.role == "P2" {
						width := float32(468 - 2*(18+17))
						if part.from != 0 {
							width = last.W - 2*(18+17)
						}
						part.checkGlyphs(t, width, group, draws[i])
						cuts = append(cuts, part)
					}
					n += draws[i].span.End - draws[i].span.Start
					i++
					return nil
				})
				if i != len(draws) {
					t.Fatal("extra glyph submission")
				}
				counts = append(counts, n)
				return err
			})
			if err != nil || !report.Complete() || !slices.Equal(counts, tc.counts) || len(cuts) != 2 {
				t.Fatalf("glyphs %v, %d P2 fragments: %v", counts, len(cuts), err)
			}
			// Match identity and style for the entire article. Only the
			// resumed lines may reflow. The opening can move vertically.
			if len(got) != len(want) {
				t.Fatalf("got %d glyphs, want %d", len(got), len(want))
			}
			for i, g := range got {
				ref := want[i]
				if i >= 179 {
					ref.x, ref.y = g.x, g.y
				} else if i >= 56 && tc.name == "deferred" {
					ref.y += .75 * (182 - (23 + 18 + 2*authoredLineHeight))
				}
				if g != ref {
					t.Fatalf("glyph %d: %+v, want %+v", i, g, ref)
				}
			}
			first, rest := cuts[0], cuts[1]
			if first.end != rest.start || first.text+rest.text != authoredVerify || first.tail != " " ||
				rest.x != 48 || rest.y != last.Y || !slices.Equal(rest.lineText(), tc.lines) {
				t.Fatalf("P2 resumed at (%g,%g) with %q", rest.x, rest.y, rest.lineText())
			}
		})
	}
}

func installationGlyphs(t *testing.T, page *pagelayout.Page) ([]submission, []authoredGlyph) {
	t.Helper()
	d := quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(template.FrameInfo) error { return nil }
	var draws []submission
	if err := paintty.WalkPage(t.Context(), page, renderot.New(), d, record(&draws)); err != nil {
		t.Fatal(err)
	}
	var glyphs []authoredGlyph
	for _, draw := range draws {
		glyphs = append(glyphs, readAuthoredGlyphs(t, draw)...)
	}
	return draws, glyphs
}
