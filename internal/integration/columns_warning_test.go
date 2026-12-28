package integration_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Replace only the left div. Keep the two markers, indentation, right
// child and surrounding paragraphs identical across the two controls.
func columnsWarningStory(heading, surrounding bool) authoredStory {
	section := authoredWarningSection
	roles := []string{"P1", "P2", "P3", "R"}
	text := []string{authoredSave, authoredVerify, authoredStore, authoredRight}
	if heading {
		section = strings.Replace(section, "<p>Save", `<p style="font-weight:700">Warning</p>`+"\n    <p>Save", 1)
		roles = slices.Insert(roles, 0, "H")
		text = slices.Insert(text, 0, "Warning")
	}
	panel := strings.Replace(authoredColumnsDiv, "<div><p>"+authoredLeft+"</p></div>", section, 1)
	if surrounding {
		panel = "<p>A</p>\n" + panel + "\n<p>B</p>"
		roles = append(slices.Insert(roles, 0, "A"), "B")
		text = append(slices.Insert(text, 0, "A"), "B")
	}
	return authoredStory{name: "columns-warning.html", html: authoredPrefix + panel + "</body>", roles: roles, text: text}
}

type warningColumnFixture struct {
	columnHost
	section    authoredHost
	paragraphs []compose.Content
	right      compose.Content
}

var errWarningPair = errors.New("expected a marked warning section and a div directly inside columns")

// Check the source relationship before preparation. Only W supplies a
// title. The index of C also identifies the body item to extract later.
func (seen authoredObservation) warningPair() (int, content.SourceInfo, error) {
	if len(seen.hosts) != 2 {
		return 0, content.SourceInfo{}, errWarningPair
	}
	index := slices.IndexFunc(seen.hosts, func(s content.SourceInfo) bool {
		name, _ := authoredAttribute(s, "data-tyse")
		return name == "columns" && s.Name == "div"
	})
	if index < 0 {
		return 0, content.SourceInfo{}, errColumnsMarker
	}
	warning := seen.hosts[1-index]
	name, _ := authoredAttribute(warning, "data-tyse")
	if warning.Name != "section" || name != "admonition" || warning.Parent != seen.hosts[index].Source.NodeID {
		return 0, content.SourceInfo{}, fmt.Errorf("%s: %w", warning.Source.Path, errWarningPair)
	}
	return index, warning, nil
}

// Extract W from the exact C used to obtain R. Check both normalized
// slots independently of the original source relationship.
func (d columnsDocument) warningColumns() (warningColumnFixture, error) {
	index, warning, err := d.seen.warningPair()
	if err != nil {
		return warningColumnFixture{}, err
	}
	outer, err := d.seen.preparedHost(d.run, index)
	if err != nil {
		return warningColumnFixture{}, err
	}
	return d.warningChildren(outer, warning)
}

// Keep the panel handle the caller reached through the prepared document.
func (d columnsDocument) warningChildren(outer authoredHost, warning content.SourceInfo) (warningColumnFixture, error) {
	args, err := outer.arguments()
	if err != nil {
		return warningColumnFixture{}, err
	}
	if len(args) != 2 {
		return warningColumnFixture{}, fmt.Errorf("%s: %w", outer.src.Source.Path, errWarningPair)
	}
	left, _ := args[0].Info()
	leftBox, _ := left.Root.Info()
	right, _ := args[1].Info()
	rightBox, _ := right.Root.Info()
	node, ok := d.run.doc.NodeSource(rightBox.Source.NodeID)
	if leftBox.Source != warning.Source || !ok || node.Name != "div" || node.Parent != outer.src.Source.NodeID {
		return warningColumnFixture{}, fmt.Errorf("%s: %w", outer.src.Source.Path, errWarningPair)
	}
	section := authoredHost{warning, args[0], d.run.prepared}
	paras, err := section.arguments()
	if err != nil {
		return warningColumnFixture{}, err
	}
	return warningColumnFixture{columnHost{columnsDocument: d, host: outer}, section, paras, args[1]}, nil
}

func (f warningColumnFixture) arrange(left compose.Content) (arrangement, error) {
	gap, err := columnsGap(f.host.src)
	if err != nil {
		return arrangement{}, err
	}
	return arrange(f.host.src.Source, "columns", TwoColumns{Gap: gap}, left, f.right)
}

func (f warningColumnFixture) program(t *testing.T, left compose.Content) columnsProgram {
	t.Helper()
	before := f.counts()
	pair, err := f.arrange(left)
	if err != nil {
		t.Fatal(err)
	}
	in, err := pair.binding.Container.BindInterior(f.host.block)
	if err != nil {
		t.Fatal(err)
	}
	p := columnsProgram{columnsDocument: f.columnsDocument, pairs: []arrangement{pair}, interiors: []content.PreparedInterior{in}}
	p = p.withFreshFitter(t)
	f.checkCalls(t, "bind warning columns", before)
	return p
}

// Only the HTML reference gives H an authored paragraph owner.
func checkAuthoredColumnHeading(t *testing.T, f warningColumnFixture, h content.GroupInput) {
	t.Helper()
	src, ok := f.run.doc.NodeSource(h.Source.NodeID)
	if !ok || src.Parent != f.section.src.Source.NodeID || h.Generated.Valid() || h.Text != "Warning" || h.TextStyle.Weight != 700 {
		t.Fatalf("%s: expected a bold authored heading in the warning", h.Source.Path)
	}
}

func prepareWarningColumns(t *testing.T, story authoredStory) warningColumnFixture {
	t.Helper()
	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	d := openColumnsDocument(t, prepareAuthored(t, doc), seen)
	d.checkPreparation(t, story.text)
	return d.checkWarningArguments(t, story)
}

func (d columnsDocument) checkWarningArguments(t *testing.T, story authoredStory) warningColumnFixture {
	t.Helper()
	before := d.counts()
	groups := d.run.doc.Groups(d.run.doc.Residual().Tree)
	f, err := d.warningColumns()
	if err != nil {
		t.Fatal(err)
	}
	f.sources = originalAuthoredSources(t, d.run, story)
	outer, _ := f.host.block.Info()
	if outer.Root.SourceIdentity() != f.sources.host || len(f.host.src.Children) != 5 || len(f.section.src.Children) != 2*len(f.paragraphs)+1 {
		t.Fatal("expected indented original columns and warning hosts")
	}
	first, last := slices.Index(story.roles, "H"), slices.Index(story.roles, "R")
	if first < 0 {
		first = slices.Index(story.roles, "P1")
	}
	if first < 0 || last < 0 || len(f.paragraphs) != last-first {
		t.Fatalf("got %d warning arguments, want %d", len(f.paragraphs), last-first)
	}
	for i, arg := range f.paragraphs {
		j := first + i
		input := checkArgumentParagraph(t, d.run, arg, "p", groups[j], story.text[j])
		switch story.roles[j] {
		case "H":
			checkAuthoredColumnHeading(t, f, input)
		case "P1":
			checkAuthoredFilename(t, d.run, input)
		}
	}
	checkArgumentParagraph(t, d.run, f.right, "div", groups[last], story.text[last])
	d.checkCalls(t, "inspect warning columns", before)
	return f
}

func TestColumnsWarningArguments(t *testing.T) {
	story := columnsWarningStory(false, false)
	f := prepareWarningColumns(t, story)
	before := f.counts()
	if _, err := declareColumns(f.host, equalColumns); !errors.Is(err, errColumnsChildren) {
		t.Fatalf("ordinary two-div example accepted the warning section: %v", err)
	}

	// Re-extract the same original section through a second handle for C.
	// The sources match. The extraction scopes must remain distinct.
	other, err := f.columnsDocument.warningColumns()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := f.section.block.Info()
	b, _ := other.section.block.Info()
	if a.Root != b.Root || a.Preparation != b.Preparation || f.host.block == other.host.block || f.section.block == other.section.block {
		t.Fatal("expected independent extractions of the same original C and W")
	}
	for _, tc := range []struct {
		name string
		left compose.Content
	}{
		{"P1 in place of W", f.paragraphs[0]},
		{"W from another C handle", other.section.block},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pair, err := f.arrange(tc.left)
			if err != nil {
				t.Fatal(err)
			}
			if in, err := pair.binding.Container.BindInterior(f.host.block); in.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
				t.Fatalf("expected rejection at binding, got %v", err)
			}
		})
	}
	f.checkCalls(t, "rejected inputs", before)
	f.program(t, f.section.block)

	t.Run("foreign observations", func(t *testing.T) {
		d := prepareColumnsDocument(t, story.html)
		d.seen = f.seen
		if _, err := d.warningColumns(); !errors.Is(err, errAuthoredDocument) {
			t.Fatalf("accepted observations of an identical document: %v", err)
		}
	})
	for _, tc := range []struct {
		name, old, replacement string
		cause                  error
	}{
		{"wrong parent", authoredWarningSection, "<div>" + authoredWarningSection + "</div>", errWarningPair},
		{"wrong right block", "<div><p>" + authoredRight + "</p></div>", "<section><p>" + authoredRight + "</p></section>", errWarningPair},
		{"mixed columns", "</section>", "</section>visible", errAuthoredInline},
		{"mixed warning", "<p>Save", "visible<p>Save", errAuthoredInline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := prepareColumnsDocument(t, strings.Replace(story.html, tc.old, tc.replacement, 1))
			before := d.counts()
			if _, err := d.warningColumns(); !errors.Is(err, tc.cause) {
				t.Fatalf("expected %v, got %v", tc.cause, err)
			}
			d.checkCalls(t, "reject malformed pair", before)
		})
	}
}
