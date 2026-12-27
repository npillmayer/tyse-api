package integration_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
)

// Both warnings have identical body text. The first is a main-flow
// sequence titled Caution. The second belongs to the left track of C.
func mixedWarnings(t *testing.T) (authoredProduction, warningColumnFixture) {
	t.Helper()
	story := columnsWarningStory(false, false)
	standalone := strings.Replace(authoredWarningSection, "Warning", "Caution", 1)
	doc, seen, err := observeAuthored("mixed-warnings.html", authoredPrefix+standalone+strings.TrimPrefix(story.html, authoredPrefix))
	if err != nil || len(seen.hosts) != 3 {
		t.Fatalf("expected a standalone warning and a marked pair: %v", err)
	}
	first, pair := seen, seen
	first.hosts, pair.hosts = seen.hosts[:1], seen.hosts[1:]
	a, err := admonitionPrefix(first.document, first.hosts[0])
	if err != nil {
		t.Fatal(err)
	}
	b, err := columnWarningPrefix(pair)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	run := prepareAuthoredContent(t, doc, a, b)
	run.plan = plan
	single, err := newAuthoredProduction(run, first)
	if err != nil {
		t.Fatal(err)
	}
	f, err := openColumnsDocument(t, run, pair).warningColumns()
	if err != nil {
		t.Fatal(err)
	}
	groups := doc.Groups(doc.Residual().Tree)
	outer, _ := f.host.block.Info()
	f.sources = authoredHostSources(t, run, outer.Root.SourceIdentity(), groups[3:], story.roles)
	h := checkAdmonitionHeading(t, run.prepared, f.section)
	f.sources.groups[h.Group.SourceIdentity()] = authoredPageGroup{"H", h}
	return single, f
}

func TestColumnsWarningSearchMixed(t *testing.T) {
	single, f := mixedWarnings(t)
	interiors, err := single.bind(t, t.Context(), 4, composeAdmonition)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("expected one standalone binding: %v", err)
	}
	w := f.produceWarning(t)
	o := &single.occurrences[0]
	first, _ := o.host.block.Info()
	h, ok := f.run.prepared.Prefix(first.Root)
	title, _ := f.run.prepared.GeneratedText(h.Root())
	groups := f.run.prepared.Groups()
	if !ok || title != "Caution" || len(groups) != 9 || h.Root() != groups[7].Owner ||
		h.Root().SourceIdentity() == groups[8].Owner.SourceIdentity() || w.Producer() == o.producer.Capability() {
		t.Fatal("expected independent headings and producer capabilities")
	}
	f.checkWarningSplit(t, w)
	p := f.program(t, w)
	pair := p.pairs[0]
	key := pair.binding.Container.Capability()
	if key == w.Producer() || key == o.producer.Capability() {
		t.Fatal("panel and producer capabilities overlap")
	}
	refs := warningTracks(true)
	wide, narrow := f.directWarning(t, w, refs[0]), f.directWarning(t, w, refs[1])
	e := &columnOffers{Execution: openDocumentColumns(t, pair)}
	catalog := loadColumnSheetsAtSize(t, 900, 720, columnReceiver("short", 412, 104),
		columnReceiver("first", 412, 170), columnReceiver("wide", 836, 297), columnReceiver("narrow", 556, 357))
	cfg := p.pageConfig(catalog, e)
	cfg.Interiors = append(interiors, p.interiors...)
	cfg.Eligible = columnsPageOrder("first", "wide", "narrow")
	for range 2 {
		r := startColumnRun(t, cfg)
		input := r.InitialState()
		r.noFit(t, input, "short") // The standalone heading cannot travel alone.
		e.trials = nil
		report := r.search(t, input, "first", "wide", "narrow")
		pages := report.Selected().Pages()
		checkStandaloneWarningPages(t, pages[:2], first.Root, groups)
		f.checkPendingColumns(t, pages[1].Successor(), 3)
		row := f.storyPage(t, pages[2], "C")
		f.checkWarningRetry(t, e, pair, wide, narrow, row)
		t.Logf("standalone split at byte 88, panel on page 3, page attempts=%d, formatter calls=%d", report.Stats().Attempts, len(e.trials))
		slices.Reverse(cfg.Interiors)
	}
	o.checkCounts(t, 1, 1)
	if calls := f.counts(); calls.preflights != 1 || calls.preparations != 9 {
		t.Fatal("expected seven authored groups and two headings prepared once", calls)
	}
	t.Log("one preflight, nine prepared groups, one producer call per warning")
}

func checkStandaloneWarningPages(t *testing.T, pages []*pagelayout.Candidate, host content.Box, groups []content.GroupInfo) {
	t.Helper()
	pos := pages[0].Successor().Info().Heads[0].Position
	if !pos.IsText() || pos.Info().Group != groups[1].Group || pos.Info().Offset != 88 {
		t.Fatal("expected the first warning's P2 checkpoint at byte 88", pos.Info())
	}
	var cut layout.ParagraphPosition
	for i, want := range [][]int{{7, 0, 1}, {1, 2}} {
		parts := pages[i].Page().Frames()[0].Fragments()
		if len(parts) != 1 || len(parts[0].SelectedRoot().Children()) != 1 {
			t.Fatal("only the standalone warning should appear on this page")
		}
		child := parts[0].SelectedRoot().Children()[0]
		box, ok := child.Container()
		paras := parts[0].Paragraphs()
		if !ok || child.Box() != host || box.First != (i == 0) || box.Last != (i == 1) || len(paras) != len(want) {
			t.Fatal("unexpected warning fragment on page", i+1)
		}
		for j, index := range want {
			p := paras[j]
			if p.Group != groups[index].Group || p.Owner != groups[index].Owner || p.Complete != (index != 1 || i == 1) {
				t.Fatal("lost the original paragraph or mixed warning occurrences", i, j)
			}
		}
		if i == 0 {
			cut = paras[2].To
		} else if cut.Offset != 88 || paras[0].From != cut {
			t.Fatal("second page did not resume the exact P2 split")
		}
	}
}
