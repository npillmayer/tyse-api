package integration_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/cords/styled"
	"github.com/npillmayer/css-box-layout/layout"
	boxtext "github.com/npillmayer/css-box-layout/text"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout/content"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	typestyle "github.com/npillmayer/typography/style"
	"github.com/npillmayer/tyse-api/compose"
	domdimen "github.com/npillmayer/w3c-dom/dimen"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

const (
	groupHTML   = `<body style="font-size:20px;hyphens:none;color:#183146">The  <b>evening train</b> left <span style="color:#08766d">Zürich</span> in the last sun<span style="color:#bc5219">light</span> of the day.</body>`
	groupText   = "The evening train left Zürich in the last sunlight of the day."
	gentiumBold = "716c4a16887550b13f40b408df5dad6c410c72a00867c5fe802a9ed483e3fb8d"
	wideWidth   = 404
	narrowWidth = 224
)

// Author the third column without consulting the loaded document or its
// extracted styles. The selected faces are supplied separately by the backend.
func authoredGroup(t *testing.T) content.GroupInput {
	t.Helper()
	regular := typestyle.Initial()
	regular.EmSize, regular.Color = 15*dimen.BP, "#183146"
	bold, teal, orange := regular, regular, regular
	bold.Weight, teal.Color, orange.Color = 700, "#08766d", "#bc5219"
	b := styled.NewTextBuilder()
	for _, run := range []struct {
		text  string
		style typestyle.Style
	}{
		{"The  ", regular}, {"evening train", bold}, {" left ", regular},
		{"Zürich", teal}, {" in the last sun", regular}, {"light", orange}, {" of the day.", regular},
	} {
		if err := b.AppendString(run.text, run.style); err != nil {
			t.Fatal(err)
		}
	}
	g, err := prep.GroupFromStyledText(prep.StyledTextRequest{
		Text: b.Text(), Owner: regular, Origin: content.GeneratedOrigin{Name: "train-caption"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

type groupTrial struct {
	wide, narrow, first, rest layout.Box
	widths                    [2]layout.IntrinsicWidths
}

func layoutGroup(t *testing.T, s *compose.LayoutService, c compose.Content) groupTrial {
	t.Helper()
	var trial groupTrial
	for i, width := range []float32{wideWidth, narrowWidth} {
		w, err := s.Intrinsic(t.Context(), c, compose.IntrinsicRequest{Width: width})
		if err != nil {
			t.Fatal(err)
		}
		trial.widths[i] = w
	}
	complete := func(input compose.Content, width float32) layout.Box {
		t.Helper()
		out, err := s.Layout(t.Context(), input, compose.LayoutRequest{Width: width})
		if err != nil || !out.Progress() || !out.Rest().Empty() {
			t.Fatal("incomplete paragraph", err)
		}
		return out.Box()
	}
	trial.wide = complete(c, wideWidth)
	trial.narrow = complete(c, narrowWidth)
	first, err := s.Fill(t.Context(), c, compose.FillRequest{Width: narrowWidth, Height: 30, Policy: compose.MostProgress})
	if err != nil || !first.Progress() || first.Rest().Empty() {
		t.Fatal("expected a partial paragraph", err)
	}
	trial.first = first.Box()
	trial.rest = complete(first.Rest(), wideWidth)
	return trial
}

func retainedGroup(t *testing.T, box layout.Box) prep.FragmentGroup {
	t.Helper()
	f, err := content.BoxFragment(box)
	if err != nil {
		t.Fatal(err)
	}
	r, err := prep.InspectFragment(f)
	if err != nil || len(r.Groups()) != 1 {
		t.Fatal("expected exactly one paragraph", err)
	}
	g, ok := r.Group(r.Groups()[0])
	if !ok || g.Input.Text != groupText {
		t.Fatal("unexpected processed text", g.Input.Text)
	}
	return g
}

// Check continuity within each preparation before comparing the columns.
func checkGroupTrial(t *testing.T, trial groupTrial) {
	t.Helper()
	wide, narrow := retainedGroup(t, trial.wide), retainedGroup(t, trial.narrow)
	first, rest := retainedGroup(t, trial.first), retainedGroup(t, trial.rest)
	if wide.Info.Lines != 2 || narrow.Info.Lines != 3 || first.Info.Lines != 1 || rest.Info.Lines != 1 ||
		wide.Info.From != narrow.Info.From || wide.Info.To != narrow.Info.To ||
		first.Info.From != wide.Info.From || first.Info.To != rest.Info.From || rest.Info.To != wide.Info.To ||
		first.Info.To.Offset != uint64(strings.Index(groupText, "Zürich")) || rest.Info.To.Offset != uint64(len(groupText)) {
		t.Fatal("wrong line breaks or changed-width continuation", wide.Info, narrow.Info, first.Info, rest.Info)
	}
	if _, err := compose.VBox(trial.first, trial.rest); err != nil {
		t.Fatal("disjoint source coverage", err)
	}
	// Byte offsets refer to the processed string. The second space after The
	// collapses, and the ü in Zürich occupies two bytes.
	g := wide.Input
	if len(g.Paint) != 5 || g.Text[g.Paint[1].Start:g.Paint[1].End] != "Zürich" ||
		g.Text[g.Paint[3].Start:g.Paint[3].End] != "light" || g.Paint[2].Color == g.Paint[3].Color {
		t.Fatal("wrong paint boundaries", g.Paint)
	}
	word := uint64(strings.Index(groupText, "sunlight"))
	shared, bold := false, false
	frozen := wide.Paragraph.Frozen()
	for i := range frozen.KnotCount() {
		text, ok := frozen.CopyText(i)
		if !ok {
			continue
		}
		knot, _ := frozen.Knot(i)
		span := knot.Source.Bytes
		want := gentiumRegular
		if span.Start >= uint64(len("The ")) && span.End <= uint64(len("The evening train")) {
			want, bold = gentiumBold, true
		}
		face, ok := text.Context.Params.Font.Face().(*glyphot.Face)
		if !ok || face.Resource().SHA256() != want {
			t.Fatal("wrong font for", g.Text[span.Start:span.End])
		}
		run := text.Context.Input.Bytes
		if run.Start <= word && run.End >= word+uint64(len("sunlight")) {
			shared = true
		}
	}
	if !shared || !bold {
		t.Fatal("missing bold run or paint split the shaping of sunlight")
	}
}

type groupProofRow struct {
	y     float32
	boxes [3]layout.Box // HTML, supplied HTML group, independently authored styled.Text
}

// The two spaces after "The" are the only transformation in the authored
// string. Every processed boundary after that space moves forward one byte
// in the original, including the start of Zürich in the resumed fragment.
func authoredRange(start, end uint64) boxtext.TextRange {
	original := func(pos uint64) uint64 {
		if pos >= uint64(len("The ")) {
			return pos + 1
		}
		return pos
	}
	return boxtext.TextRange{Start: original(start), End: original(end)}
}

func compareGroupBoxes(t *testing.T, boxes [3]layout.Box, authored content.GroupInput) {
	t.Helper()
	html := retainedGroup(t, boxes[0])
	supplied := retainedGroup(t, boxes[1])
	generated := retainedGroup(t, boxes[2])
	if html.Info.From.Incarnation == supplied.Info.From.Incarnation ||
		html.Info.From.Incarnation == generated.Info.From.Incarnation ||
		supplied.Info.From.Incarnation == generated.Info.From.Incarnation {
		t.Fatal("columns shared a preparation")
	}
	want, _ := boxes[0].Info()
	for i, g := range []prep.FragmentGroup{supplied, generated} {
		got, _ := boxes[i+1].Info()
		g.Info.From.Incarnation, g.Info.To.Incarnation = html.Info.From.Incarnation, html.Info.To.Incarnation
		if got != want || g.Info != html.Info || g.X != html.X || g.Y != html.Y ||
			g.Paragraph.Box() != html.Paragraph.Box() || !slices.Equal(g.Paragraph.Lines(), html.Paragraph.Lines()) {
			t.Fatalf("column %d differs in fragment or line geometry: %v vs %v", i+2, g.Info, html.Info)
		}
		if g.Input.TextStyle != html.Input.TextStyle || !slices.Equal(g.Input.Styles, html.Input.Styles) ||
			!slices.Equal(g.Input.Paint, html.Input.Paint) {
			t.Fatalf("column %d differs in processed styles or paint: %v vs %v", i+2, g.Input.Styles, html.Input.Styles)
		}
		if !slices.EqualFunc(html.Input.TextSources, g.Input.TextSources, func(x, y content.TextSourceSpan) bool {
			return x.Start == y.Start && x.End == y.End && x.Kind == y.Kind && x.Style == y.Style
		}) {
			t.Fatalf("column %d differs in processed text ranges or whitespace transforms", i+2)
		}
		if len(g.Coverage) == 0 || !slices.EqualFunc(html.Coverage, g.Coverage, func(x, y prep.FragmentSource) bool {
			return x.Start == y.Start && x.End == y.End && x.Coverage == y.Coverage
		}) {
			t.Fatalf("column %d differs in processed source coverage", i+2)
		}
	}

	// Only the first two columns share HTML identities and node-local ranges.
	if html.Input.Group.SourceIdentity() != supplied.Input.Group.SourceIdentity() ||
		!slices.EqualFunc(html.Coverage, supplied.Coverage, func(x, y prep.FragmentSource) bool {
			return x.Box.SourceIdentity() == y.Box.SourceIdentity() && x.Source == y.Source && x.Range == y.Range
		}) {
		t.Fatal("supplied paragraph lost its HTML source")
	}
	g := generated.Input
	if g.Group.SourceIdentity() == html.Input.Group.SourceIdentity() || g.Group.SourceIdentity() != authored.Group.SourceIdentity() ||
		g.Owner.SourceIdentity() != authored.Owner.SourceIdentity() || g.Generated != authored.Generated ||
		!g.Generated.Valid() || g.Source != (content.SourceRef{}) || len(g.TextSources) != len(authored.TextSources) {
		t.Fatal("styled.Text lost its independent generated source")
	}
	for i, s := range g.TextSources {
		if s.Source != (content.SourceRef{}) || s.Box.SourceIdentity() != authored.TextSources[i].Box.SourceIdentity() ||
			s.Range != authoredRange(s.Start, s.End) {
			t.Fatal("wrong original styled.Text span", s)
		}
	}
	for _, c := range generated.Coverage {
		if c.Generated != authored.Generated || c.Source != (content.SourceRef{}) || c.Range != authoredRange(c.Start, c.End) {
			t.Fatal("wrong original styled.Text coverage", c)
		}
	}
}

func TestPrepareGroupRetainedProof(t *testing.T) {
	authored := authoredGroup(t)
	regular := boxTestFace(t, "../../../opentype/testdata/fonts/GentiumPlus-R.ttf", gentiumRegular)
	bold := boxTestFace(t, "../../../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf", gentiumBold)
	backend, calls := selectedBoxPreparation(t, glyphing.SelectedFonts{
		Default: regular.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{regular, bold},
		Rules: []glyphing.SelectedRule{{Weight: 700, ResourceID: bold.Resource.ID()}},
	})
	doc, err := content.Load(strings.NewReader(groupHTML), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	html, err := compose.NewLayoutService(p, session, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer html.Close()
	whole, err := compose.NewContent(p, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := whole.Items()
	if err != nil || len(items) != 1 {
		t.Fatal("source paragraph", err)
	}
	source, err := items[0].Content()
	if err != nil {
		t.Fatal(err)
	}
	input, ok := p.Input(p.Groups()[0].Group)
	if !ok || input.Text != groupText {
		t.Fatal("source group", input.Text)
	}
	text, err := compose.NewTextService(backend, fitter)
	if err != nil {
		t.Fatal(err)
	}
	defer text.Close()
	supplied, err := text.PrepareGroup(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := text.PrepareGroup(t.Context(), authored)
	if err != nil {
		t.Fatal(err)
	}
	captions := groupCaptions(t, text, input.TextStyle)
	calls.sealed = true
	before := *calls
	a := layoutGroup(t, html, source)
	b := layoutGroup(t, text, supplied)
	c := layoutGroup(t, text, generated)
	if a.widths != b.widths || a.widths != c.widths || *calls != before {
		t.Fatal("intrinsic widths differ or base preparation repeated", a.widths, b.widths, c.widths)
	}
	if err := text.Close(); err != nil {
		t.Fatal(err)
	}
	if err := html.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	fitter.sealed = true
	fits := fitter.calls
	checkGroupTrial(t, a)
	checkGroupTrial(t, b)
	checkGroupTrial(t, c)
	rows := []groupProofRow{
		{76, [3]layout.Box{a.wide, b.wide, c.wide}},
		{165, [3]layout.Box{a.narrow, b.narrow, c.narrow}},
		{282, [3]layout.Box{a.first, b.first, c.first}},
		{338, [3]layout.Box{a.rest, b.rest, c.rest}},
	}
	for _, row := range rows {
		compareGroupBoxes(t, row.boxes, authored)
	}
	proof := drawGroupProof(t, rows, captions)
	if drawGroupProof(t, rows, captions) != proof || *calls != before || fitter.calls != fits {
		t.Fatal("replay changed output or reopened a service")
	}
	if path := os.Getenv("TYSE_API_GROUP_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else if want, err := os.ReadFile("../../compose/testdata/proof/supplied-group.svg"); err != nil || string(want) != proof {
		t.Fatal("supplied-group SVG proof changed", err)
	}
}

// Prepare the figure labels up front too. The SVG needs no installed fonts.
func groupCaptions(t *testing.T, s *compose.LayoutService, style textstyle.Style) []layout.Placement {
	t.Helper()
	var labels []layout.Placement
	label := func(title string, x, y float32, size, weight int) {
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
		labels = append(labels, layout.Placement{Box: out.Box(), X: x, Y: y})
	}
	label("Receiver", 26, 18, 24, 700)
	label("HTML paragraph", 154, 18, 24, 700)
	label("Supplied GroupInput", 504, 18, 24, 700)
	label("Authored styled.Text", 854, 18, 24, 700)
	label("Wide", 26, 76, 20, 700)
	label("404 px", 26, 98, 18, 400)
	label("Narrow", 26, 169, 20, 700)
	label("224 px", 26, 191, 18, 400)
	label("First line", 26, 273, 20, 700)
	label("224 px", 26, 294, 18, 400)
	label("Remainder", 26, 329, 20, 700)
	label("404 px", 26, 350, 18, 400)
	return labels
}

func drawGroupProof(t *testing.T, rows []groupProofRow, labels []layout.Placement) string {
	t.Helper()
	outliner := renderot.New()
	var defs, body strings.Builder
	seen := map[string]bool{}
	// Each glyph gets one definition per face. The placements are compared
	// before column translation, including font, glyph ID, scale and color.
	draw := func(box layout.Box) string {
		t.Helper()
		var out strings.Builder
		err := paintty.WalkBox(t.Context(), box, 0, 0, outliner, quiet(), func(r *render.FragmentResult, span render.IndexRange, x, y float64) error {
			for j := span.Start; j < span.End; j++ {
				g, _ := r.Glyph(j)
				f, _ := r.Font(g.Font)
				face := f.Instance.Face().(*glyphot.Face)
				id := fmt.Sprintf("g%s-%d", face.Resource().SHA256()[:8], g.GlyphID)
				if !seen[id] {
					outline, err := outliner.Outline(face, g.GlyphID)
					if err != nil {
						return err
					}
					fmt.Fprintf(&defs, `<path id="%s" d="%s"/>`+"\n", id, outline.Path)
					seen[id] = true
				}
				fmt.Fprintf(&out, `<use xlink:href="#%s" transform="translate(%g %g) scale(%g)" fill="%s"/>`+"\n",
					id, x+g.X, y+g.Y, f.UnitsToBP, svgColor(g.Color))
			}
			return nil
		})
		if err != nil || out.Len() == 0 {
			t.Fatal("empty or failed glyph replay", err)
		}
		return out.String()
	}
	place := func(x, y float32, glyphs string) {
		fmt.Fprintf(&body, `<g transform="translate(%g %g)">`+"\n%s</g>\n", x, y, glyphs)
	}
	for _, l := range labels {
		place(l.X, l.Y, draw(l.Box))
	}
	for _, row := range rows {
		var expected string
		for i, x := range [...]float32{154, 504, 854} {
			box := row.boxes[i]
			glyphs := draw(box)
			if i == 0 {
				expected = glyphs
			} else if glyphs != expected {
				t.Fatalf("glyph placements or paint differ in column %d at y=%g", i+1, row.y)
			}
			info, _ := box.Info()
			fmt.Fprintf(&body, `<rect x="%g" y="%g" width="%g" height="%g" fill="#eaf4f1"/>`+"\n", x, row.y, .75*info.Width, .75*info.Height)
			place(x, row.y, glyphs)
		}
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="2380" height="780" viewBox="0 0 1190 390">
<title>HTML, supplied GroupInput and authored styled.Text at two widths with a changed-width continuation</title>
<defs>
` + defs.String() + `</defs>
<rect width="1190" height="390" fill="white"/>
<path d="M26 54 H1164" stroke="#08766d" stroke-width="2"/>
<path d="M26 143 H1164 M26 254 H1164 M480 65 V368 M830 65 V368" stroke="#cddbdc"/>
` + body.String() + "</svg>\n"
}
