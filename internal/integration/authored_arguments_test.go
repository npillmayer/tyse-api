package integration_test

import (
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Keep the indentation inside both hosts. It belongs to the HTML source even
// though it contributes no paragraphs to the normalized document.
const authoredPrefix = `<style>
body { margin:0; color:#25364b; font-size:20px; hyphens:none }
body > p { color:#315958 }
p { margin:0 }
section.warning { padding:16px; border:1px solid #bc812c; background-color:#fff1cf; color:#623508 }
strong { font-weight:700; color:#503060 }
</style><body>`

// Expected paragraph text for the control and for the extracted arguments.
const (
	authoredSave = "Save a copy of catalogue.db before replacing it."
	// The longer second paragraph spans two pages in the narrow reference layout.
	authoredVerify = backupVerify + " Check the first and last entries against the original catalogue before you install the update."
	authoredStore  = "Store the backup on a separate device."
	authoredLeft   = "Save the original catalogue."
	authoredRight  = "Verify the copy before installing the update."
)

const authoredWarningSection = `<section data-tyse="admonition" class="warning" data-title="Warning">
    <p>Save a copy of <strong>catalogue.db</strong> before replacing it.</p>
    <p>` + authoredVerify + `</p>
    <p>Store the backup on a separate device.</p>
</section>`

const authoredWarningHTML = authoredPrefix + `<p>` + backupBefore + `</p>` + "\n" +
	authoredWarningSection + "\n" + `<p>` + backupAfter + `</p></body>`

const authoredColumnsDiv = `<div data-tyse="columns" data-gap="12">
    <div><p>Save the original catalogue.</p></div>
    <div><p>Verify the copy before installing the update.</p></div>
</div>`

const authoredColumnsHTML = authoredPrefix + authoredColumnsDiv + `</body>`

// Each load owns its preparation and font services. Pagination trials at
// different widths share a plan. Inspection-only runs can leave it nil.
type authoredRun struct {
	doc      *content.Document
	plan     *pagelayout.SpanPlan
	prepared *content.PreparedSnapshot
	session  *content.PreparationSession
	calls    *services
	preparer *warningPreparer
}

func prepareAuthored(t *testing.T, doc *content.Document) authoredRun {
	t.Helper()
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthoredContent(t, doc)
	run.plan = plan
	return run
}

// Inspection alone needs no span plan. In particular, a routed note can
// be prepared without introducing an owning link just for pagination.
func prepareAuthoredContent(t *testing.T, doc *content.Document, prefixes ...content.ParagraphPrefix) authoredRun {
	t.Helper()
	run, err := tryPrepareAuthoredContent(t, doc, prefixes...)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func tryPrepareAuthoredContent(t *testing.T, doc *content.Document, prefixes ...content.ParagraphPrefix) (authoredRun, error) {
	t.Helper()
	backend, calls := gentiumPreparation(t)
	counter := &warningPreparer{Preparer: backend}
	prepared, session, err := content.PrepareWithPrefixes(doc, counter, prefixes...)
	if err != nil {
		return authoredRun{}, err
	}
	trackAuthoredSession(t, session, calls)
	return authoredRun{doc: doc, prepared: prepared, session: session, calls: calls, preparer: counter}, nil
}

func trackAuthoredSession(t *testing.T, session *content.PreparationSession, calls *services) {
	t.Helper()
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close document preparation: %v", err)
		}
		if calls.finishes != calls.factories {
			t.Errorf("finished %d of %d shapers", calls.finishes, calls.factories)
		}
	})
}

func TestAuthoredControl(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		paragraphs []string
	}{
		{"warning.html", authoredWarningHTML, []string{backupBefore, authoredSave, authoredVerify, authoredStore, backupAfter}},
		{"columns.html", authoredColumnsHTML, []string{authoredLeft, authoredRight}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Leave every resolver unset so the control is independent of host discovery.
			doc, err := content.Load(strings.NewReader(tc.html), content.LoadOptions{SourceName: tc.name})
			if err != nil {
				t.Fatal(err)
			}
			run := prepareAuthored(t, doc)
			if !run.plan.Matches(run.prepared.Document()) {
				t.Fatal("plan and preparation refer to different documents")
			}
			if err := run.session.Check(run.prepared); err != nil {
				t.Fatal(err)
			}
			if run.calls.shapes == 0 {
				t.Fatal("document preparation did not shape any text")
			}
			checkAuthoredParagraphs(t, run, tc.paragraphs)
		})
	}
}

func checkAuthoredParagraphs(t *testing.T, run authoredRun, want []string) {
	t.Helper()
	tree := run.doc.Residual()
	main := run.doc.Branches("main")
	if len(main) != 1 || main[0].Tree != tree.Tree || main[0].Root != tree.Root || !run.prepared.Covers(tree.Root) {
		t.Fatal("expected one prepared main branch covering the residual tree")
	}
	groups := run.doc.Groups(tree.Tree)
	if len(groups) != len(want) {
		t.Fatalf("got %d main groups, want %d", len(groups), len(want))
	}
	checkAuthoredGroupOrder(t, run, groups)
	for i, g := range groups {
		node, ok := run.doc.NodeSource(g.Source.NodeID)
		if !ok || node.Name != "p" || node.Tree != tree.Tree || node.Classification != content.SourceResidual {
			t.Fatalf("paragraph %d: expected an authored main-flow p at %s", i+1, g.Source.Path)
		}
		input, ok := run.prepared.Input(g.Group)
		if !ok || input.Group != g.Group || input.Owner != g.Owner || input.Source != g.Source {
			t.Fatalf("missing or mismatched prepared input at %s", g.Source.Path)
		}
		if input.Generated.Valid() {
			t.Fatalf("unexpected generated paragraph at %s", g.Source.Path)
		}
		if input.Text != want[i] {
			t.Fatalf("paragraph %d at %s: got %q, want %q", i+1, g.Source.Path, input.Text, want[i])
		}
	}
}

// Preparation covers the residual tree first, then each named branch.
// Account for every original group and owner exactly once.
func checkAuthoredGroupOrder(t *testing.T, run authoredRun, want []content.GroupInfo) {
	t.Helper()
	got := run.prepared.Groups()
	if len(got) != len(want) {
		t.Fatalf("got %d prepared groups across all trees, want %d", len(got), len(want))
	}
	for i, g := range got {
		src := want[i]
		if g.Group != src.Group || g.Owner != src.Owner || g.Source != src.Source {
			t.Fatalf("prepared group %d at %s does not match %s", i, g.Source.Path, src.Source.Path)
		}
		if g.Generated.Valid() || src.Generated.Valid() {
			t.Fatalf("unexpected generated group at %s", g.Source.Path)
		}
	}
}

// Node IDs in the copied source records belong to one successful load.
type authoredObservation struct {
	document content.SourceID
	visits   []content.SourceInfo
	hosts    []content.SourceInfo
}

func authoredAttribute(src content.SourceInfo, key string) (string, bool) {
	for _, attr := range src.Attributes {
		if attr.Namespace == "" && attr.Key == key {
			return attr.Val, true
		}
	}
	return "", false
}

func observeAuthored(name, markup string, sheets ...content.Stylesheet) (*content.Document, authoredObservation, error) {
	var seen authoredObservation
	doc, err := content.Load(strings.NewReader(markup), content.LoadOptions{
		SourceName:  name,
		Stylesheets: sheets,
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			seen.visits = append(seen.visits, src)
			if _, marked := authoredAttribute(src, "data-tyse"); marked {
				seen.hosts = append(seen.hosts, src)
			}
			// Decline even on a match so the loader retains the ordinary children.
			return layout.Box{}, false, nil
		},
	})
	if err != nil {
		return nil, authoredObservation{}, err
	}
	seen.document = doc.SourceID()
	return doc, seen, nil
}

func TestAuthoredHosts(t *testing.T) {
	for _, tc := range []struct {
		name, markup    string
		element, marker string
		attributes      map[string]string
		walk, children  []string
		paragraphs      int
	}{
		{
			name: "warning.html", markup: authoredWarningHTML,
			element: "section", marker: "admonition",
			attributes: map[string]string{"class": "warning", "data-title": "Warning"},
			walk:       []string{"body", "p", "section", "p", "strong", "p", "p", "p"},
			children:   []string{"\n    ", "p", "\n    ", "p", "\n    ", "p", "\n"},
			paragraphs: 5,
		},
		{
			name: "columns.html", markup: authoredColumnsHTML,
			element: "div", marker: "columns",
			attributes: map[string]string{"data-gap": "12"},
			walk:       []string{"body", "div", "div", "p", "div", "p"},
			children:   []string{"\n    ", "div", "\n    ", "div", "\n"},
			paragraphs: 2,
		},
		{
			// The resolver visits the main tree, but the section still
			// lists the original children from before flow partitioning.
			name: "partition.html",
			markup: authoredPrefix + `<section data-tyse="admonition" data-title="Note"><p>Visible</p>` +
				`<aside style="flow-into:notes">Routed</aside><div style="display:none">Hidden</div></section></body>`,
			element: "section", marker: "admonition",
			attributes: map[string]string{"data-title": "Note"},
			walk:       []string{"body", "section", "p"},
			children:   []string{"p", "aside", "div"},
			paragraphs: 1,
		},
	} {
		t.Run(tc.name+"/marked", func(t *testing.T) {
			doc, seen := checkAuthoredWalk(t, tc.name, tc.markup, tc.walk, tc.paragraphs)
			if len(seen.hosts) != 1 {
				t.Fatalf("got %d marked hosts, want one", len(seen.hosts))
			}
			host := seen.hosts[0]
			if host.Name != tc.element || host.Parent != seen.visits[0].Source.NodeID {
				t.Fatalf("got %s, want a %s directly under body", host.Source.Path, tc.element)
			}
			if marker, ok := authoredAttribute(host, "data-tyse"); !ok || marker != tc.marker {
				t.Fatalf("%s: got marker %q, want %q", host.Source.Path, marker, tc.marker)
			}
			for key, want := range tc.attributes {
				if got, ok := authoredAttribute(host, key); !ok || got != want {
					t.Errorf("%s: got %s=%q, want %q", host.Source.Path, key, got, want)
				}
			}
			var children []string
			for _, id := range host.Children {
				child, ok := doc.NodeSource(id)
				if !ok || child.Parent != host.Source.NodeID {
					t.Fatalf("%s: invalid child %d", host.Source.Path, id)
				}
				children = append(children, child.Name)
			}
			if !slices.Equal(children, tc.children) {
				t.Errorf("%s: got source children %q, want %q", host.Source.Path, children, tc.children)
			}
		})
		t.Run(tc.name+"/unmarked", func(t *testing.T) {
			markup := strings.Replace(tc.markup, ` data-tyse="`+tc.marker+`"`, "", 1)
			_, seen := checkAuthoredWalk(t, tc.name, markup, tc.walk, tc.paragraphs)
			if len(seen.hosts) != 0 {
				t.Fatalf("recorded %d hosts without a marker", len(seen.hosts))
			}
		})
	}
}

func checkAuthoredWalk(t *testing.T, name, markup string, want []string, paragraphs int) (*content.Document, authoredObservation) {
	t.Helper()
	doc, seen, err := observeAuthored(name, markup)
	if err != nil {
		t.Fatal(err)
	}
	if !seen.document.Valid() || seen.document != doc.SourceID() {
		t.Fatal("resolver records do not belong to this document")
	}
	tree := doc.Residual().Tree
	var names []string
	for _, src := range seen.visits {
		node, ok := doc.NodeSource(src.Source.NodeID)
		if !ok || !reflect.DeepEqual(src, node) {
			t.Fatalf("resolver source differs from the loaded document at %s", src.Source.Path)
		}
		if src.Classification != content.SourceResidual || src.Tree != tree || src.Channel != "main" || !src.HasTextStyle {
			t.Fatalf("expected a styled main-flow element at %s", src.Source.Path)
		}
		names = append(names, src.Name)
	}
	if !slices.Equal(names, want) {
		t.Fatalf("resolver visited %v, want %v", names, want)
	}
	groups := doc.Groups(tree)
	if len(groups) != paragraphs {
		t.Fatalf("got %d main paragraphs, want %d", len(groups), paragraphs)
	}
	for _, g := range groups {
		node, ok := doc.NodeSource(g.Source.NodeID)
		if !ok || node.Name != "p" || g.Generated.Valid() {
			t.Fatalf("expected an ordinary paragraph at %s", g.Source.Path)
		}
	}
	return doc, seen
}

type authoredHost struct {
	src      content.SourceInfo
	block    compose.Content
	prepared *content.PreparedSnapshot
}

var (
	errAuthoredDocument = errors.New("host observations and preparation belong to different documents")
	errAuthoredInline   = errors.New("unsupported inline content among direct block arguments")
)

// This lookup handles fixtures with hosts directly under body. An anonymous block
// can share the host's style context, so match the actual source element.
func (seen authoredObservation) preparedHost(run authoredRun, index int) (authoredHost, error) {
	doc := run.prepared.Document()
	if !seen.document.Valid() || seen.document != run.doc.SourceID() || seen.document != doc.SourceID() {
		return authoredHost{}, errAuthoredDocument
	}
	if index < 0 || index >= len(seen.hosts) {
		return authoredHost{}, fmt.Errorf("host index %d outside %d observations", index, len(seen.hosts))
	}
	src := seen.hosts[index]
	tree := doc.Residual()
	body, err := compose.NewContent(run.prepared, tree.Root)
	if err != nil {
		return authoredHost{}, err
	}
	items, err := body.Items()
	if err != nil {
		return authoredHost{}, err
	}
	var match compose.Item
	for i, item := range items {
		info, ok := item.Info()
		if !ok {
			return authoredHost{}, fmt.Errorf("invalid body item %d", i)
		}
		box, ok := info.Box.Info()
		if !ok {
			return authoredHost{}, fmt.Errorf("missing box for body item %d", i)
		}
		if info.Kind != compose.BlockItem || box.Tree != tree.Tree || box.Source != src.Source {
			continue
		}
		if match.Valid() {
			return authoredHost{}, fmt.Errorf("%s: multiple body blocks for one host", src.Source.Path)
		}
		match = item
	}
	if !match.Valid() {
		return authoredHost{}, fmt.Errorf("%s: no matching body block", src.Source.Path)
	}
	block, err := match.Content()
	if err != nil {
		return authoredHost{}, fmt.Errorf("%s: extract host: %w", src.Source.Path, err)
	}
	return authoredHost{src: src, block: block, prepared: run.prepared}, nil
}

// ResolveBox visits elements only. Collect direct elements in source order
// independently of layout. Any visible text alongside them must still be
// accounted for by the normalized item check below.
func authoredChildren(doc *content.Document, host content.SourceInfo) ([]content.SourceInfo, error) {
	var children []content.SourceInfo
	for _, id := range host.Children {
		child, ok := doc.NodeSource(id)
		if !ok || child.Parent != host.Source.NodeID {
			return nil, fmt.Errorf("%s: invalid child %d", host.Source.Path, id)
		}
		if child.Kind != host.Kind || child.Classification != content.SourceResidual {
			continue
		}
		if child.Tree != host.Tree || child.Channel != "main" {
			return nil, fmt.Errorf("%s: child %s outside the main tree", host.Source.Path, child.Source.Path)
		}
		children = append(children, child)
	}
	return children, nil
}

// Only direct, intact block children are supported in this experiment.
// Extract from the retained parent so each argument has its own bounded scope.
func (h authoredHost) arguments() ([]compose.Content, error) {
	sources, err := authoredChildren(h.prepared.Document(), h.src)
	if err != nil {
		return nil, err
	}
	items, err := h.block.Items()
	if err != nil {
		return nil, err
	}
	path := h.src.Source.Path
	args := make([]compose.Content, 0, len(items))
	for i, item := range items {
		info, ok := item.Info()
		if !ok {
			return nil, fmt.Errorf("%s: invalid item %d", path, i)
		}
		box, ok := info.Box.Info()
		if ok && (info.Kind == compose.ParagraphItem || box.Kind == layout.BoxAnonymousBlock) {
			return nil, fmt.Errorf("%s: %w at ordinal %d (box %d)", path, errAuthoredInline, i, box.ID)
		}
		if !ok || info.Kind != compose.BlockItem || info.Continued || info.Ordinal != i || box.Source.NodeID == 0 {
			return nil, fmt.Errorf("%s: expected a fresh authored block at ordinal %d, got box %d (%s)", path, i, box.ID, box.Source.Path)
		}
		if box.Tree != h.src.Tree || i >= len(sources) || box.Source != sources[i].Source {
			return nil, fmt.Errorf("%s: unmatched block at ordinal %d, box %d, source %q", path, i, box.ID, box.Source.Path)
		}
		arg, err := item.Content()
		if err != nil {
			return nil, fmt.Errorf("%s: extract child %d (%s, box %d): %w", path, i, box.Source.Path, box.ID, err)
		}
		got, ok := arg.Info()
		if !ok || !arg.Valid() || arg.Empty() || got.Root != info.Box ||
			!h.prepared.Covers(got.Root) || got.Preparation != h.prepared.ID() {
			return nil, fmt.Errorf("%s: invalid argument %d (%s, box %d)", path, i, box.Source.Path, box.ID)
		}
		args = append(args, arg)
	}
	if len(args) != len(sources) {
		return nil, fmt.Errorf("%s: missing block for child %d (%s)", path, len(args), sources[len(args)].Source.Path)
	}
	return args, nil
}

func singleAuthoredHost(t *testing.T, run authoredRun, seen authoredObservation) authoredHost {
	t.Helper()
	if len(seen.hosts) != 1 {
		t.Fatalf("got %d marked hosts, want one", len(seen.hosts))
	}
	host, err := seen.preparedHost(run, 0)
	if err != nil {
		t.Fatal(err)
	}
	return host
}

// Compare both extractions from the same parent with its initial checkpoint.
// Each extraction can issue new handles for the same prepared roots.
func checkAuthoredArguments(t *testing.T, run authoredRun, seen authoredObservation, count int) []compose.Content {
	t.Helper()
	host := singleAuthoredHost(t, run, seen)
	info, ok := host.block.Info()
	if !ok || info.Preparation != run.prepared.ID() {
		t.Fatalf("%s: invalid host preparation", host.src.Source.Path)
	}
	initial, err := run.prepared.Children(info.Root, content.FitContinuation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(initial) != count {
		t.Fatalf("%s: got %d prepared children, want %d", host.src.Source.Path, len(initial), count)
	}
	var args []compose.Content
	for range 2 {
		args, err = host.arguments()
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != len(initial) {
			t.Fatalf("%s: got %d arguments, want %d", host.src.Source.Path, len(args), len(initial))
		}
		for i, arg := range args {
			got, ok := arg.Info()
			if !ok || got.Root != initial[i].Box || initial[i].Ordinal != i || initial[i].Continued {
				t.Fatalf("%s: argument %d differs from the initial prepared child", host.src.Source.Path, i)
			}
		}
	}
	return args
}

func TestAuthoredArguments(t *testing.T) {
	compact := strings.NewReplacer(">\n    <", "><", ">\n<", "><")
	warning := []string{authoredSave, authoredVerify, authoredStore}
	columns := []string{authoredLeft, authoredRight}
	for _, tc := range []struct {
		name, markup string
		element      string
		sourceNodes  int
		paragraphs   []string
	}{
		{"warning.html", authoredWarningHTML, "p", 7, warning},
		{"warning-compact.html", compact.Replace(authoredWarningHTML), "p", 3, warning},
		{"columns.html", authoredColumnsHTML, "div", 5, columns},
		{"columns-compact.html", compact.Replace(authoredColumnsHTML), "div", 2, columns},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, seen, err := observeAuthored(tc.name, tc.markup)
			if err != nil {
				t.Fatal(err)
			}
			run := prepareAuthored(t, doc)
			inspectAuthoredArguments(t, run, seen, tc.element, tc.paragraphs)
			if n := len(seen.hosts[0].Children); n != tc.sourceNodes {
				t.Fatalf("got %d original child nodes, want %d", n, tc.sourceNodes)
			}
		})
	}
}

// Use the same inspection before pagination to exercise the exact arguments
// on the document whose selected pages will be compared with the control.
func inspectAuthoredArguments(t *testing.T, run authoredRun, seen authoredObservation, element string, paragraphs []string) {
	t.Helper()
	before := run.calls.counts()
	args := checkAuthoredArguments(t, run, seen, len(paragraphs))
	checkAuthoredArgumentParagraphs(t, run, args, element, paragraphs)
	if after := run.calls.counts(); after != before {
		t.Fatalf("typography calls changed during inspection: %v to %v", before, after)
	}
}

// Check the supplied blocks against the document's original prepared groups.
// The producer test uses this on the inputs received inside the callback.
func checkAuthoredArgumentParagraphs(t *testing.T, run authoredRun, args []compose.Content, element string, paragraphs []string) {
	t.Helper()
	if len(args) != len(paragraphs) {
		t.Fatalf("got %d arguments, want %d", len(args), len(paragraphs))
	}
	groups := run.doc.Groups(run.doc.Residual().Tree)
	if element == "p" {
		// Exclude the surrounding paragraphs A and B.
		if len(groups) != 5 {
			t.Fatalf("got %d warning document groups, want 5", len(groups))
		}
		groups = groups[1:4]
	}
	if len(groups) != len(args) {
		t.Fatalf("got %d paragraph groups for %d arguments", len(groups), len(args))
	}
	for i, arg := range args {
		input := checkArgumentParagraph(t, run, arg, element, groups[i], paragraphs[i])
		if element == "p" && i == 0 {
			checkAuthoredFilename(t, run, input)
		}
	}
}

func onlyAuthoredItem(t *testing.T, parent compose.Content, path string, kind compose.ItemKind) (compose.Item, compose.ItemInfo) {
	t.Helper()
	items, err := parent.Items()
	if err != nil {
		t.Fatalf("%s: inspect children: %v", path, err)
	}
	if len(items) != 1 {
		t.Fatalf("%s: got %d items, want one", path, len(items))
	}
	info, ok := items[0].Info()
	if !ok || info.Kind != kind || info.Ordinal != 0 || info.Continued {
		t.Fatalf("%s: expected one fresh item of kind %d, got %+v", path, kind, info)
	}
	return items[0], info
}

// Inspect the paragraph inside the argument. A column's div remains the
// argument even when we descend into its paragraph to look up the group.
func checkArgumentParagraph(t *testing.T, run authoredRun, arg compose.Content, element string, want content.GroupInfo, text string) content.GroupInput {
	t.Helper()
	info, ok := arg.Info()
	if !ok {
		t.Fatalf("%s: invalid argument", want.Source.Path)
	}
	box, ok := info.Root.Info()
	if !ok {
		t.Fatalf("%s: missing argument root", want.Source.Path)
	}
	src, ok := run.doc.NodeSource(box.Source.NodeID)
	if !ok || src.Name != element {
		t.Fatalf("%s: got argument %q, want %q", box.Source.Path, src.Name, element)
	}
	paragraph := arg
	if element == "div" {
		child, _ := onlyAuthoredItem(t, arg, box.Source.Path, compose.BlockItem)
		var err error
		paragraph, err = child.Content()
		if err != nil {
			t.Fatalf("%s: extract column paragraph: %v", box.Source.Path, err)
		}
	}
	p, ok := paragraph.Info()
	if !ok || p.Root != want.Owner || p.Preparation != run.prepared.ID() {
		t.Fatalf("%s: expected the prepared paragraph block for %s", box.Source.Path, want.Source.Path)
	}
	_, group := onlyAuthoredItem(t, paragraph, want.Source.Path, compose.ParagraphItem)
	input, ok := run.prepared.Input(group.Box)
	if !ok || group.Box != want.Group || input.Group != group.Box || input.Owner != p.Root ||
		input.Source != want.Source || input.Generated.Valid() {
		t.Fatalf("%s: paragraph item lost its authored group or owner", want.Source.Path)
	}
	if input.Text != text {
		t.Fatalf("%s: got %q, want %q", want.Source.Path, input.Text, text)
	}
	return input
}

// Each run in P1 comes from a distinct text node. Start and end are
// processed paragraph offsets, including the spaces around the filename.
type warningTextRun struct {
	start, end   uint64
	weight       int
	ink          color.NRGBA
	node, parent layout.NodeID
}

func checkAuthoredFilename(t *testing.T, run authoredRun, input content.GroupInput) {
	t.Helper()
	if len(input.Text) != 48 || input.Text[15:27] != "catalogue.db" {
		t.Fatalf("P1: expected the filename at bytes [15,27) in %q", input.Text)
	}
	p, ok := run.doc.NodeSource(input.Source.NodeID)
	if !ok || p.Source != input.Source || p.Name != "p" || len(p.Children) != 3 {
		t.Fatalf("%s: expected text, strong, text in P1", input.Source.Path)
	}
	strong, ok := run.doc.NodeSource(p.Children[1])
	if !ok || strong.Name != "strong" || strong.Parent != p.Source.NodeID || len(strong.Children) != 1 {
		t.Fatalf("%s: expected one text node inside strong", p.Source.Path)
	}

	plain := color.NRGBA{0x62, 0x35, 0x08, 0xff}
	bold := color.NRGBA{0x50, 0x30, 0x60, 0xff}
	runs := []warningTextRun{
		{0, 15, 400, plain, p.Children[0], p.Source.NodeID},
		{15, 27, 700, bold, strong.Children[0], strong.Source.NodeID},
		{27, 48, 400, plain, p.Children[2], p.Source.NodeID},
	}
	// Style, paint and source spans may subdivide a run independently.
	// Each list must cover P1 in order without crossing a change of value.
	runFor := func(field string, previousEnd, start, end uint64) warningTextRun {
		t.Helper()
		if start != previousEnd || end <= start {
			t.Fatalf("P1: %s span [%d,%d) does not continue at byte %d", field, start, end, previousEnd)
		}
		for _, r := range runs {
			if r.start <= start && end <= r.end {
				return r
			}
		}
		t.Fatalf("P1: %s span [%d,%d) crosses a run boundary", field, start, end)
		return warningTextRun{}
	}
	var styled, painted, mapped uint64
	for _, s := range input.Styles {
		r := runFor("style", styled, s.Start, s.End)
		if s.Style.Weight != r.weight || s.Style.Foreground != r.ink {
			t.Fatalf("P1 [%d,%d): got weight %d and ink %v, want %d and %v", s.Start, s.End,
				s.Style.Weight, s.Style.Foreground, r.weight, r.ink)
		}
		styled = s.End
	}
	for _, s := range input.Paint {
		r := runFor("paint", painted, s.Start, s.End)
		if s.Color != r.ink {
			t.Fatalf("P1 [%d,%d): got paint %v, want %v", s.Start, s.End, s.Color, r.ink)
		}
		painted = s.End
	}
	for _, s := range input.TextSources {
		r := runFor("source", mapped, s.Start, s.End)
		checkWarningTextSource(t, run, s, r, input.Text[r.start:r.end])
		mapped = s.End
	}
	if n := uint64(len(input.Text)); styled != n || painted != n || mapped != n {
		t.Fatalf("P1: style, paint and source coverage ends at %d, %d and %d, want %d", styled, painted, mapped, n)
	}
}

func checkWarningTextSource(t *testing.T, run authoredRun, s content.TextSourceSpan, want warningTextRun, text string) {
	t.Helper()
	box, ok := s.Box.Info()
	if !ok || !run.prepared.Covers(s.Box) || box.Kind != layout.BoxText || box.Source != s.Source || s.Source.NodeID != want.node {
		t.Fatalf("P1 [%d,%d): expected a text box for node %d, got %s", s.Start, s.End, want.node, s.Source.Path)
	}
	raw, ok := run.doc.TextSource(box.Text.Source)
	if !ok || raw.ID != box.Text.Source || raw.Source != s.Source || raw.Text != text {
		t.Fatalf("%s: expected decoded text %q, got %q", s.Source.Path, text, raw.Text)
	}
	node, ok := run.doc.NodeSource(raw.Source.NodeID)
	if !ok || node.Source != raw.Source || node.Parent != want.parent {
		t.Fatalf("%s: expected a text node under node %d", raw.Source.Path, want.parent)
	}
	if s.Style.Weight != want.weight || s.Style.Foreground != want.ink {
		t.Fatalf("%s: source style differs from P1 [%d,%d)", raw.Source.Path, s.Start, s.End)
	}
	// Each node contributes its full text unchanged, so decoded offsets
	// start at zero even for the filename beginning at byte 15 in P1.
	start, end := s.Start-want.start, s.End-want.start
	if s.Range.Start != start || s.Range.End != end {
		t.Fatalf("%s: P1 [%d,%d) mapped to decoded [%d,%d), want [%d,%d)", raw.Source.Path,
			s.Start, s.End, s.Range.Start, s.Range.End, start, end)
	}
	if start < box.Text.Range.Start || end > box.Text.Range.End {
		t.Fatalf("%s: decoded [%d,%d) outside text box range %v", raw.Source.Path, start, end, box.Text.Range)
	}
}

// Keep P1 and P2 on either side of the extra material so skipping or
// merging an argument is observable. These documents omit A and B.
func warningWithChild(extra string) string {
	section := strings.Replace(authoredWarningSection, "</p>", "</p>\n    "+extra, 1)
	return authoredPrefix + section + "</body>"
}

func TestAuthoredExcludedChildren(t *testing.T) {
	const hidden = `<p style="display:none">Hidden</p>`
	const note = `<aside style="flow-into:notes">Note</aside>`
	const marked = `<p data-tyse="hidden" style="display:none">Hidden</p>` +
		`<aside data-tyse="note" style="flow-into:notes">Note</aside>`
	for _, tc := range []struct {
		name, extra string
		excluded    []content.SourceClass
		marked      bool
	}{
		{"hidden.html", hidden, []content.SourceClass{content.SourceSuppressed}, false},
		{"routed.html", note, []content.SourceClass{content.SourceNamed}, false},
		{"marked.html", marked, []content.SourceClass{content.SourceSuppressed, content.SourceNamed}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			walk := []string{"body", "section", "p", "strong", "p", "p"}
			doc, seen := checkAuthoredWalk(t, tc.name, warningWithChild(tc.extra), walk, 3)
			run := prepareAuthoredContent(t, doc)
			args := checkAuthoredArguments(t, run, seen, 3)
			main := doc.Groups(doc.Residual().Tree)
			for i, text := range []string{authoredSave, authoredVerify, authoredStore} {
				checkArgumentParagraph(t, run, args[i], "p", main[i], text)
			}

			// Read the original IDs retained by the resolver, including
			// elements that never received a resolver call of their own.
			host := seen.hosts[0]
			var elements []content.SourceInfo
			for _, id := range host.Children {
				child, ok := doc.NodeSource(id)
				if !ok || child.Parent != host.Source.NodeID {
					t.Fatalf("%s: invalid source child %d", host.Source.Path, id)
				}
				if child.Kind == host.Kind {
					elements = append(elements, child)
				}
			}
			if len(elements) != 3+len(tc.excluded) || elements[0].Source != main[0].Source ||
				elements[len(elements)-2].Source != main[1].Source || elements[len(elements)-1].Source != main[2].Source {
				t.Fatal("expected the excluded elements between P1 and P2 in the original section")
			}
			wantGroups := main
			for i, class := range tc.excluded {
				child := elements[i+1]
				_, marked := authoredAttribute(child, "data-tyse")
				if child.Classification != class || marked != tc.marked {
					t.Fatalf("%s: got class %q, marked %t, want %q, %t", child.Source.Path, child.Classification, marked, class, tc.marked)
				}
				switch class {
				case content.SourceSuppressed:
					if child.Name != "p" || child.Tree != 0 {
						t.Fatalf("%s: expected a suppressed paragraph without a tree", child.Source.Path)
					}
				case content.SourceNamed:
					wantGroups = append(wantGroups, checkAuthoredNote(t, run, child))
				}
			}
			checkAuthoredGroupOrder(t, run, wantGroups)
		})
	}
}

func checkAuthoredNote(t *testing.T, run authoredRun, note content.SourceInfo) content.GroupInfo {
	t.Helper()
	branches := run.doc.Branches("notes")
	if note.Name != "aside" || note.Channel != "notes" || note.BranchRoot != note.Source.NodeID ||
		note.Tree == run.doc.Residual().Tree ||
		len(branches) != 1 || branches[0].Source != note.Source || branches[0].Tree != note.Tree {
		t.Fatalf("%s: expected the aside to be the sole notes branch", note.Source.Path)
	}
	groups := run.doc.Groups(note.Tree)
	if len(groups) != 1 || groups[0].Owner != branches[0].Root {
		t.Fatalf("%s: expected one paragraph owned by the note", note.Source.Path)
	}
	input, ok := run.prepared.Input(groups[0].Group)
	if !ok || input.Group != groups[0].Group || input.Owner != branches[0].Root ||
		input.Source != note.Source || input.Generated.Valid() || input.Text != "Note" {
		t.Fatalf("%s: missing or mismatched prepared note", note.Source.Path)
	}
	return groups[0]
}

func TestAuthoredRepeatedHosts(t *testing.T) {
	markup := authoredPrefix + strings.Repeat(authoredWarningSection, 2) + "</body>"
	walk := []string{"body", "section", "p", "strong", "p", "p", "section", "p", "strong", "p", "p"}
	doc, seen := checkAuthoredWalk(t, "repeated.html", markup, walk, 6)
	body := seen.visits[0]
	if len(seen.hosts) != 2 || len(body.Children) != 2 {
		t.Fatal("expected two marked sections directly under body")
	}
	run := prepareAuthored(t, doc)
	groups := doc.Groups(doc.Residual().Tree)

	// Both markers and all paragraph texts repeat. Each section and its
	// three arguments must still have their own source nodes and boxes.
	nodes := make(map[layout.NodeID]bool)
	roots := make(map[content.Box]bool)
	checkDistinct := func(block compose.Content) {
		t.Helper()
		info, ok := block.Info()
		if !ok {
			t.Fatal("invalid block in repeated section")
		}
		box, ok := info.Root.Info()
		if !ok || box.Source.NodeID == 0 || nodes[box.Source.NodeID] || roots[info.Root] {
			t.Fatalf("missing or reused source node or box at %s (box %d)", box.Source.Path, box.ID)
		}
		nodes[box.Source.NodeID], roots[info.Root] = true, true
	}
	for i, src := range seen.hosts {
		if src.Source.NodeID != body.Children[i] || src.Parent != body.Source.NodeID {
			t.Fatalf("host %d at %s is out of source order", i, src.Source.Path)
		}
		host, err := seen.preparedHost(run, i)
		if err != nil {
			t.Fatal(err)
		}
		checkDistinct(host.block)
		args, err := host.arguments()
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != 3 {
			t.Fatalf("%s: got %d arguments, want 3", src.Source.Path, len(args))
		}
		for j, text := range []string{authoredSave, authoredVerify, authoredStore} {
			checkDistinct(args[j])
			checkArgumentParagraph(t, run, args[j], "p", groups[3*i+j], text)
		}
	}
}

func TestAuthoredMixedContent(t *testing.T) {
	doc, seen, err := observeAuthored("mixed.html", warningWithChild("Direct text"))
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthoredContent(t, doc)
	host, err := seen.preparedHost(run, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The HTML is valid. Normalization preserves the visible text as
	// its own paragraph between P1 and P2, with no authored block.
	items, err := host.block.Items()
	if err != nil {
		t.Fatal(err)
	}
	groups := doc.Groups(doc.Residual().Tree)
	if len(items) != 4 || len(groups) != 4 {
		t.Fatalf("got %d items and %d groups, want P1, direct text, P2, P3", len(items), len(groups))
	}
	item, ok := items[1].Info()
	if !ok || item.Ordinal != 1 {
		t.Fatal("missing item between P1 and P2")
	}
	box, ok := item.Box.Info()
	if !ok || box.Source.NodeID != 0 || box.Context != host.src.Source {
		t.Fatal("expected an anonymous item in the section's style context")
	}
	wrapper := item.Kind == compose.BlockItem && box.Kind == layout.BoxAnonymousBlock && item.Box == groups[1].Owner
	paragraph := item.Kind == compose.ParagraphItem && item.Box == groups[1].Group
	if !wrapper && !paragraph {
		t.Fatal("direct text has no anonymous wrapper or paragraph item")
	}
	input, ok := run.prepared.Input(groups[1].Group)
	if !ok || input.Text != "Direct text" {
		t.Fatalf("expected the direct text in a separate paragraph, got %q", input.Text)
	}
	if args, err := host.arguments(); !errors.Is(err, errAuthoredInline) || len(args) != 0 {
		t.Fatalf("expected unsupported inline content and no partial arguments, got %d arguments, %v", len(args), err)
	}
}

func TestAuthoredDocumentIdentity(t *testing.T) {
	loadWarning := func() (authoredRun, authoredObservation) {
		t.Helper()
		doc, seen, err := observeAuthored("warning.html", authoredWarningHTML)
		if err != nil {
			t.Fatal(err)
		}
		return prepareAuthored(t, doc), seen
	}
	first, seen := loadWarning()
	second, other := loadWarning()
	if seen.document == other.document {
		t.Fatal("two loads of the same HTML share a document identity")
	}
	host, err := seen.preparedHost(first, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, ok := host.block.Info()
	if !ok || !first.prepared.Covers(info.Root) || second.prepared.Covers(info.Root) {
		t.Fatal("only the original preparation should cover the first host")
	}
	if _, err := seen.preparedHost(second, 0); !errors.Is(err, errAuthoredDocument) {
		t.Fatalf("expected a document mismatch for observations from the first load, got %v", err)
	}
}
