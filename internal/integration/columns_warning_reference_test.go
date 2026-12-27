package integration_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

// Pin the breaks of whole paragraphs. In particular P2 at 272 px starts
// at byte zero, unlike the resumed suffix in the standalone warning.
type warningTrack struct {
	width, track, height float32
	lines                [][]string
}

// The heading is too short to change either bound in these fixtures.
func warningColumnBounds() layout.IntrinsicWidths {
	return layout.IntrinsicWidths{MinContent: 303.2422, MaxContent: 2740.7617}
}

func warningTracks(heading bool) [2]warningTrack {
	tracks := [2]warningTrack{
		{836, 412, 268.375, [][]string{
			{"Warning"},
			{"Save a copy of catalogue.db before replacing", "it."},
			{"Verify that the backup can be opened and", "contains all expected entries. Check the first",
				"and last entries against the original catalogue", "before you install the update."},
			{authoredStore},
		}},
		{556, 272, 356.265625, [][]string{
			{"Warning"},
			{"Save a copy of catalogue.db", "before replacing it."},
			{"Verify that the backup can be", "opened and contains all", "expected entries. Check the",
				"first and last entries against", "the original catalogue before", "you install the update."},
			{"Store the backup on a", "separate device."},
		}},
	}
	if !heading {
		for i := range tracks {
			tracks[i].height -= authoredLineHeight
			tracks[i].lines = tracks[i].lines[1:]
		}
	}
	return tracks
}

// readColumnBlock checks the original group, owner, text, styles and
// coverage. Additionally require the section's own CSS on the outer box
// and one inset rectangle for each complete paragraph.
func (f warningColumnFixture) readWarning(t *testing.T, box compose.Box, ref warningTrack) columnLayout {
	t.Helper()
	section, _ := f.section.block.Info()
	root := section.Root.SourceIdentity()
	frame := warningFrame{width: int(ref.track), wrapper: warningWrapper{first: true, last: true, height: ref.height}}
	rects := make(map[layout.BoxSourceRef]layout.Rect)
	block := f.sources.readColumnBlock(t, box, paint.Decorations{Box: func(c content.FitContainer, r layout.Rect) error {
		id := c.Box.SourceIdentity()
		if _, ok := rects[id]; ok {
			t.Fatalf("repeated decoration at %+v", r)
		}
		rects[id] = r
		if id == root {
			checkWarningWrapper(t, frame, c, r)
		} else if !c.First || !c.Last || c.Edges != (layout.BoxEdges{}) {
			t.Fatalf("unexpected paragraph decoration at %+v", r)
		}
		return nil
	}})
	if _, ok := rects[root]; !ok || block.root != root || block.width != ref.track || block.height != ref.height ||
		len(block.parts) != len(ref.lines) || len(rects) != len(block.parts)+1 {
		t.Fatalf("expected the whole %g × %g warning, got %g × %g with %d paragraphs", ref.track, ref.height, block.width, block.height, len(block.parts))
	}
	roles := []string{"H", "P1", "P2", "P3"}
	roles = roles[len(roles)-len(ref.lines):]
	y := float32(17)
	for i, p := range block.parts {
		group := f.sources.groups[p.group]
		lines := ref.lines[i]
		rect := layout.Rect{X: 17, Y: y, W: ref.track - 34, H: float32(len(lines)) * authoredLineHeight}
		if group.role != roles[i] || p.from != 0 || p.to != uint64(len(group.input.Text)) || !slices.Equal(p.lines, lines) {
			t.Fatalf("%g px: got %s [%d,%d) %q, want complete %s %q", ref.track, group.role, p.from, p.to, p.lines, roles[i], lines)
		}
		if r := rects[group.input.Owner.SourceIdentity()]; r != rect || p.x != rect.X || p.y != rect.Y {
			t.Fatalf("%s at (%g,%g) in %+v, want %+v", group.role, p.x, p.y, r, rect)
		}
		y += rect.H
	}
	return block
}

type warningRowControl struct {
	ref         warningTrack
	left, right columnLayout
}

// Obtain both controls without asking the formatter or document fitter.
func (f warningColumnFixture) directWarning(t *testing.T, warning compose.Content, ref warningTrack) warningRowControl {
	t.Helper()
	left := f.readWarning(t, f.wholeBox(t, warning, ref.track), ref)
	right := f.sources.readColumnLayout(t, f.wholeBox(t, f.right, ref.track), ref.track)
	r, _ := f.right.Info()
	lines := columnLines(t, ref.track)[1]
	if right.root != r.Root.SourceIdentity() || right.width != ref.track || right.height != float32(len(lines))*authoredLineHeight || len(right.parts) != 1 {
		t.Fatalf("expected a whole right column at %g px", ref.track)
	}
	p := right.parts[0]
	if f.sources.groups[p.group].role != "R" || p.x != 0 || p.y != 0 || !slices.Equal(p.lines, lines) {
		t.Fatalf("right column at %g px: got %q at (%g,%g)", ref.track, p.lines, p.x, p.y)
	}
	return warningRowControl{ref, left, right}
}

func (f warningColumnFixture) checkWarningRow(t *testing.T, row compose.Box, want warningRowControl) {
	t.Helper()
	ref := want.ref
	children := checkEqualTracks(t, row, ref.width, ref.height, 12)
	left := f.readWarning(t, children[0].Box, ref)
	right := f.sources.readColumnLayout(t, children[2].Box, ref.track)
	if !reflect.DeepEqual(left, want.left) || !reflect.DeepEqual(right, want.right) {
		t.Fatalf("row at %g px differs from independent child layouts at %g px", ref.width, ref.track)
	}
}

// Paginate the original document without either binding. At one track's
// width both blocks should use their direct breaks, with R just below W.
func (f warningColumnFixture) checkWarningStack(t *testing.T, want warningRowControl, surrounding bool) {
	t.Helper()
	width := want.ref.track
	height := want.left.height + want.right.height
	parts := slices.Concat(want.left.parts, want.right.parts)
	parts[len(parts)-1].y = want.left.height
	if surrounding {
		groups := f.run.doc.Groups(f.run.doc.Residual().Tree)
		for i := range parts {
			parts[i].y += authoredLineHeight
		}
		parts = slices.Insert(parts, 0, columnParagraph{group: groups[0].Group.SourceIdentity(), lines: []string{"A"}})
		parts = append(parts, columnParagraph{group: groups[len(groups)-1].Group.SourceIdentity(), lines: []string{"B"}, y: height + authoredLineHeight})
		height += 2 * authoredLineHeight
	}
	sheet := columnReceiver("plain", width, 500)
	cfg := f.run.paginationConfig(loadColumnSheetsAtSize(t, 900, 720, sheet), nil)
	cfg.Fitter = f.fitter
	r := startColumnRun(t, cfg)
	c := r.attempt(t, r.InitialState(), "plain")
	frame := c.Page().Frames()[0]
	if !c.Successor().DocumentComplete() || len(frame.Fragments()) != 1 || frame.Extent().H != height {
		t.Fatalf("expected the original section and div stacked at %g px", width)
	}
	outer, _ := f.host.block.Info()
	host, ok := frame.Fragments()[0].Selected(outer.Root)
	children := host.Children()
	if !ok || host.Interior().Valid() || len(children) != 2 ||
		children[0].Box().SourceIdentity() != want.left.root || children[1].Box().SourceIdentity() != want.right.root {
		t.Fatal("unbound C lost its two original children")
	}
	ends := make(map[layout.BoxSourceRef]layout.ParagraphPosition)
	origin := frame.Frame.ContentBox
	d := quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(template.FrameInfo) error { return nil }
	err := paint.WalkPage(t.Context(), c.Page(), d, func(p paint.Paragraph, _ func(content.Box) error) error {
		part, _ := f.sources.readParagraph(t, p, ends)
		if len(parts) == 0 || p.Occurrence.Valid() || !part.complete || p.Info.Group.SourceIdentity() != parts[0].group ||
			part.x != origin.X+parts[0].x || part.y != origin.Y+parts[0].y || !slices.Equal(part.lineText(), parts[0].lines) {
			t.Fatalf("unexpected unbound %s at (%g,%g): %q", part.role, part.x, part.y, part.lineText())
		}
		parts = parts[1:]
		return nil
	})
	if err != nil || len(parts) != 0 {
		t.Fatalf("incomplete unbound page: %d missing paragraphs, %v", len(parts), err)
	}
}

func TestColumnsWarningReference(t *testing.T) {
	for _, tc := range []struct {
		name    string
		heading bool
	}{{"raw", false}, {"html_heading", true}} {
		t.Run(tc.name, func(t *testing.T) {
			story := columnsWarningStory(tc.heading, false)
			f := prepareWarningColumns(t, story)
			p := f.program(t, f.section.block)
			e := openDocumentColumns(t, p.pairs...)
			var controls [2]warningRowControl
			for i, ref := range warningTracks(tc.heading) {
				direct := f.directWarning(t, f.section.block, ref)
				controls[i] = direct
				bounds, err := p.measure(t.Context(), e, ref.width)
				if err != nil || bounds != warningColumnBounds() {
					t.Fatalf("at %g px: intrinsic widths %+v, %v", ref.width, bounds, err)
				}
				row := f.selectedColumns(t, p.complete(t, e, ref.width))
				f.checkWarningRow(t, row, direct)
				f.checkWarningStack(t, direct, false)
				size, _ := row.Info()
				t.Logf("C %g × %.6f px, W text width %g, R at (%g,0)", size.Width, size.Height, ref.track-34, row.Children()[2].X)
			}
			f.checkWarningReceivers(t, p, controls[0], controls[1], tc.heading)
			f.checkPreparation(t, story.text)
			t.Logf("C alone: one preflight, %d original groups, no producer", f.counts().preparations)
			t.Run("surrounding", func(t *testing.T) { checkWarningStory(t, tc.heading) })
		})
	}
}
