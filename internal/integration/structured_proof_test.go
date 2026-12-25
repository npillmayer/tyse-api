package integration_test

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/tyse-api/compose"
)

func backupStructure(src content.SourceInfo, policy warningPolicy) (content.Structure, error) {
	part := func(name, text string, gap float32) compose.Paragraph {
		return compose.Paragraph{
			Text:        compose.TextRequest{Text: text, Style: src.TextStyle, Origin: compose.GeneratedOrigin{Name: "backup." + name}},
			SpaceBefore: gap,
		}
	}
	h := part("heading", backupHeading, 0)
	h.Text.Style.Weight = 700
	first := compose.KeepTogether(h, part("first", backupBody, 4))
	p2, p3 := part("second", backupVerify, 4), part("third", backupStore, 4)
	if policy == wholeParagraphs {
		return content.NewStructure(first, compose.KeepTogether(p2), compose.KeepTogether(p3))
	}
	return content.NewStructure(first, compose.Paragraphs(p2, p3))
}

// Count the actual backend calls, independently of how often the paginator
// measures or fits a prepared group.
type warningPreparer struct {
	content.Preparer
	preflights int
	groups     []content.Box
}

func (p *warningPreparer) Preflight(inputs []content.GroupInput) error {
	p.preflights++
	return p.Preparer.Preflight(inputs)
}

func (p *warningPreparer) PrepareGroup(input content.GroupInput) (content.GroupPreparation, error) {
	p.groups = append(p.groups, input.Group)
	return p.Preparer.PrepareGroup(input)
}

func checkStructuredInput(t *testing.T, p *content.PreparedSnapshot, host content.SourceRef) {
	t.Helper()
	doc := p.Document()
	children, err := p.Children(doc.Residual().Root, content.FitContinuation{})
	if err != nil || len(children) != 3 {
		t.Fatal("expected A, one section and B", err)
	}
	wrapper := children[1].Box
	info, ok := wrapper.Info()
	if !ok || info.Kind != layout.BoxBlock || info.Source != host {
		t.Fatal("lost the original section")
	}
	owners, err := p.Children(wrapper, content.FitContinuation{})
	if err != nil || len(owners) != 4 {
		t.Fatal("expected four ordinary paragraph owners", err)
	}
	texts := []string{backupBefore, backupHeading, backupBody, backupVerify, backupStore, backupAfter}
	groups := p.Groups()
	if len(groups) != len(texts) {
		t.Fatalf("prepared %d groups, want %d", len(groups), len(texts))
	}
	seen := make(map[layout.BoxSourceRef]bool)
	for i, g := range groups {
		input, ok := p.Input(g.Group)
		if !ok || input.Text != texts[i] {
			t.Fatalf("group %d: got %q, want %q", i, input.Text, texts[i])
		}
		if i == 0 || i == len(groups)-1 {
			if g.Generated.Valid() || g.Source == host {
				t.Fatal("HTML paragraph inside the warning", i)
			}
			continue
		}
		id := g.Group.SourceIdentity()
		if !g.Generated.Valid() || !id.Valid() || seen[id] || g.Source != host || g.Owner != owners[i-1].Box {
			t.Fatal("wrong generated occurrence", i)
		}
		seen[id] = true
	}
}

// Check consumption against the supplied string, including the space at a
// line break. Glyph coverage alone cannot account for that byte. In this
// fixture each processed span maps one-to-one to its original UTF-8 bytes.
func checkStorePart(t *testing.T, p *content.PreparedSnapshot, page *pagelayout.Page, start, end uint64, lines ...string) paragraph.PrefixInfo {
	t.Helper()
	g := p.Groups()[4].Group
	input, ok := p.Input(g)
	frames := page.Frames()
	if !ok || len(input.TextSources) == 0 || len(frames) != 1 || len(frames[0].Fragments()) != 1 {
		t.Fatal("expected a single frame fragment and the prepared P3 source")
	}
	fragment, err := prep.InspectFragment(frames[0].Fragments()[0])
	if err != nil {
		t.Fatal(err)
	}
	var part prep.FragmentGroup
	for _, id := range fragment.Groups() {
		item, _ := fragment.Group(id)
		if item.Input.Group.SourceIdentity() == g.SourceIdentity() {
			if part.Input.Group.Valid() {
				t.Fatal("duplicate P3 on one page")
			}
			part = item
		}
	}
	if part.Info.From.Offset != start || part.Info.To.Offset != end || part.Input.Text != backupStore ||
		part.Input.Generated != input.Generated || len(part.Input.TextSources) != len(input.TextSources) {
		t.Fatalf("wrong P3 selection %+v, want [%d,%d)", part.Info, start, end)
	}
	width := .75 * float64(frames[0].Frame.ContentBox.W-34)
	for _, line := range part.Paragraph.Lines() {
		if got := line.Horizontal.TargetWidth.Points(); got != width {
			t.Fatalf("P3 line target %g bp, want %g bp", got, width)
		}
	}
	leaf, _ := input.TextSources[0].Box.Info()
	raw, ok := p.Document().TextSource(leaf.Text.Source)
	if !ok || raw.Source != (content.SourceRef{}) || raw.Text != backupStore {
		t.Fatal("missing original P3 string")
	}
	next := start
	for i, span := range part.Input.TextSources {
		original := input.TextSources[i]
		if span.Box.SourceIdentity() != original.Box.SourceIdentity() || span.Source != (content.SourceRef{}) ||
			span.Start != original.Start || span.End != original.End || span.Kind != original.Kind ||
			span.Range != original.Range || span.Range.Start != span.Start || span.Range.End != span.End {
			t.Fatal("P3 source span changed", i)
		}
		lo, hi := max(start, span.Start), min(end, span.End)
		if lo >= hi {
			continue
		}
		if lo != next || raw.Text[lo:hi] != part.Input.Text[lo:hi] {
			t.Fatalf("P3 source discontinuity after %d at [%d,%d)", next, lo, hi)
		}
		next = hi
	}
	if next != end {
		t.Fatalf("P3 source ends at %d, want %d", next, end)
	}

	// Check the words on each line independently of the selected byte count.
	got := make([]string, part.Info.Lines)
	for _, c := range part.Coverage {
		if c.Start < start || c.End > end || c.Range.Start != c.Start || c.Range.End != c.End ||
			c.Box.SourceIdentity() != input.TextSources[0].Box.SourceIdentity() || c.Generated != input.Generated {
			t.Fatal("P3 coverage escaped its selection", c)
		}
		got[c.Coverage.Line] += raw.Text[c.Start:c.End]
	}
	if !slices.Equal(got, lines) {
		t.Fatalf("P3 lines %q, want %q", got, lines)
	}
	return part.Info
}

// PageAttempt takes an explicit template. Both existing frames have room
// for the entire suffix and B. Reuse the selected successor in both orders.
func branchStore(t *testing.T, p *content.PreparedSnapshot, run *pagelayout.Pagination, seq *pagelayout.Sequence) {
	t.Helper()
	pages := seq.Pages()
	state := pages[1].Successor()
	before := state.Info()
	head := before.Heads[0]
	const split, end = uint64(len(storePrefix)), uint64(len(backupStore))
	if !head.HasContinuation || head.Position.Info().Group != p.Groups()[4].Group || head.Position.Info().Offset != split {
		t.Fatal("missing continuation inside P3", head)
	}
	prefix := checkStorePart(t, p, pages[1].Page(), 0, split, "Store the backup", "separately until the")
	suffix := backupStore[split:]
	selected := checkStorePart(t, p, pages[2].Page(), split, end, suffix)
	if prefix.To != selected.From {
		t.Fatal("P3 selections do not meet at the same logical position")
	}
	narrow := []string{"installation has completed", "successfully."}
	wide := []string{suffix}
	for _, order := range [][]string{{"page2", "page3"}, {"page3", "page2"}} {
		var first *pagelayout.Page
		var firstLines []string
		for _, id := range order {
			out, err := run.PageAttempt(t.Context(), state, id)
			c := out.Candidate()
			if err != nil || c == nil || !c.Successor().SpanComplete() {
				t.Fatal("incomplete P3 trial", id, err)
			}
			lines := wide
			if id == "page2" {
				lines = narrow
			}
			got := checkStorePart(t, p, c.Page(), split, end, lines...)
			if got.From != prefix.To || got.To != selected.To {
				t.Fatal("P3 suffix changed its logical interval", id)
			}
			if first == nil {
				first, firstLines = c.Page(), lines
			}
		}
		checkStorePart(t, p, first, split, end, firstLines...)
	}
	if !reflect.DeepEqual(state.Info(), before) {
		t.Fatal("width trials advanced the selected state")
	}
}

func rejectWarningHeading(t *testing.T, page *pagelayout.Page, heading content.Box) {
	t.Helper()
	stop := errors.New("stop at heading")
	d := quiet()
	d.Page = func(template.PageInfo) error { return nil }
	d.Frame = func(template.FrameInfo) error { return nil }
	visits := 0
	err := paint.WalkPage(t.Context(), page, d, func(p paint.Paragraph, _ func(content.Box) error) error {
		visits++
		if p.Info.Group.SourceIdentity() == heading.SourceIdentity() {
			return stop
		}
		return nil
	})
	var where *paint.Error
	if !errors.Is(err, stop) || !errors.As(err, &where) || where.Page != 1 || visits != 2 ||
		where.Box.SourceIdentity() != heading.SourceIdentity() {
		t.Fatal("paint failed to stop at the heading", visits, err)
	}
}

func structuredWarningPages(t *testing.T, policy warningPolicy) *pagelayout.Sequence {
	t.Helper()
	var host content.SourceRef
	var visits, matches int
	resolve := func(src content.SourceInfo) (content.Structure, bool, error) {
		visits++
		for _, attr := range src.Attributes {
			if src.Name == "section" && attr.Key == "data-tyse-structure" && attr.Val == "backup" {
				host, matches = src.Source, matches+1
				warning, err := backupStructure(src, policy)
				return warning, true, err
			}
		}
		return content.Structure{}, false, nil
	}
	doc, err := content.Load(strings.NewReader(fmt.Sprintf(warningStory, "", "")), content.LoadOptions{
		SourceName: "backup.html", ResolveStructure: resolve,
	})
	if err != nil || visits != 4 || matches != 1 {
		t.Fatalf("warning loader: %d visits, %d matches, %v", visits, matches, err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	backend, calls := gentiumPreparation(t)
	counter := &warningPreparer{Preparer: backend}
	p, session, err := content.Prepare(doc, counter)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	checkStructuredInput(t, p, host)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	cfg := pagelayout.PaginationConfig{Plan: plan, Prepared: p, Session: session, Fitter: fitter}
	calls.sealed = true
	before := calls.counts()
	selected := make(map[string]*pagelayout.Sequence)
	cases := warningCases(policy)
	for _, tc := range cases {
		run, seq := selectWarningPages(t, cfg, tc.frames)
		selected[tc.name] = seq
		if tc.name == "three-frames" {
			if policy == flowingBody {
				branchStore(t, p, run, seq)
			} else {
				checkStorePart(t, p, seq.Pages()[2].Page(), 0, uint64(len(backupStore)),
					"Store the backup separately until the installation has", "completed successfully.")
			}
		}
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	fitter.sealed = true
	fits := fitter.calls
	t.Cleanup(func() {
		if visits != 4 || matches != 1 || counter.preflights != 1 || len(counter.groups) != 6 ||
			before != calls.counts() || fits == 0 || fits != fitter.calls {
			t.Errorf("%s: repeated loading, preparation or layout during replay", policy)
		}
	})

	reference := selectWarningReference(t, policy)
	for _, tc := range cases {
		seq := selected[tc.name]
		want := observeWarning(t, reference[tc.name], tc.frames)
		got := observeWarning(t, seq, tc.frames)
		if tc.name == "three-frames" {
			rejectWarningHeading(t, seq.Pages()[0].Page(), p.Groups()[1].Group)
		}
		replay := observeWarning(t, seq, tc.frames)
		if !reflect.DeepEqual(got, replay) || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s/%s: retained output differs from replay or reference", policy, tc.name)
		}
	}
	return selected["three-frames"]
}

func TestStructuredDocumentProof(t *testing.T) {
	whole := structuredWarningPages(t, wholeParagraphs)
	flowing := structuredWarningPages(t, flowingBody)
	labels := warningCaptions(t, whole)
	proof := drawStructuredProof(t, labels, whole, flowing)
	if replay := drawStructuredProof(t, labels, whole, flowing); replay != proof {
		t.Fatal("structured warning SVG changed during replay")
	}
	if path := os.Getenv("TYSE_API_STRUCTURED_DOCUMENT_PROOF"); path != "" {
		if err := os.WriteFile(path, []byte(proof), 0644); err != nil {
			t.Fatal(err)
		}
	} else if want, err := os.ReadFile("../../compose/testdata/proof/structured-document.svg"); err != nil || string(want) != proof {
		t.Fatal("structured document SVG proof changed", err)
	}
}
