package integration_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/tyse-api/compose"
)

func roomyAdmonition() []authoredPageSpec {
	return []authoredPageSpec{
		{"page1", authoredFrame{412, 520}, []authoredBreak{
			completePart("A", 1, 0, 51),
			completePart("H", 1, 0, 7),
			completePart("P1", 2, 0, 48),
			completePart("P2", 4, 0, 166),
			completePart("P3", 1, 0, 38),
			completePart("B", 1, 0, 35),
		}},
	}
}

// Identify the authored paragraphs in document order. The preparation
// also contains H, which has its own source and stays outside the inputs.
func bindAdmonition(t *testing.T, a authoredProduction, story authoredStory) (authoredSources, []content.PreparedInterior) {
	t.Helper()
	if len(a.occurrences) != 1 {
		t.Fatalf("expected one warning, got %d", len(a.occurrences))
	}
	sources := originalAuthoredSources(t, a.run, story)
	h := checkAdmonitionHeading(t, a.run.prepared, a.occurrences[0].host)
	id := h.Group.SourceIdentity()
	if _, exists := sources.groups[id]; exists || h.Generated.Template != sources.host {
		t.Fatal("heading reused an authored group or belongs to another host")
	}
	sources.groups[id] = authoredPageGroup{"H", h}
	bindings, err := a.bind(t, t.Context(), 4, func(r compose.ProduceRequest) (compose.Content, error) {
		checkAuthoredArgumentParagraphs(t, a.run, r.Inputs, story.element, story.text[1:4])
		return composeAdmonition(r)
	})
	if err != nil || len(bindings) != 1 {
		t.Fatalf("expected one mixed binding: %v", err)
	}
	a.occurrences[0].checkCounts(t, 1, 1)
	return sources, bindings
}

// Inserting a fourth HTML paragraph in the control changes the paths of
// the following siblings. Each walk has already checked source identities
// and decoded ranges within its own load. Replay and repeated searches
// still compare the complete records, including paths and unused paint.
func admonitionAppearance(pages []authoredPage) []authoredPage {
	out := slices.Clone(pages)
	for i, page := range pages {
		var heading string
		parts := slices.Clone(page.parts)
		for j := range parts {
			if parts[j].role == "H" {
				heading = parts[j].path
			}
			parts[j].path = ""
			parts[j].coverage = slices.Clone(parts[j].coverage)
			for k := range parts[j].coverage {
				parts[j].coverage[k].path = ""
			}
		}
		boxes := slices.Clone(page.boxes)
		for j := range boxes {
			box := &boxes[j]
			// The HTML heading retains CSS "none" and the current color.
			// The generated heading has no border paint.
			if heading != "" && box.path == heading && box.edges.Border == (layout.Edges{}) {
				for k, side := range box.paint.Borders {
					if side.Style == "none" {
						box.paint.Borders[k] = content.BorderPaint{}
					}
				}
			}
			box.path = ""
		}
		out[i].boxes, out[i].parts = boxes, parts
	}
	return out
}

func checkAdmonitionText(t *testing.T, pages []authoredPage) {
	t.Helper()
	var text, visible strings.Builder
	for _, page := range pages {
		for _, part := range page.parts {
			text.WriteString(part.text)
			for _, span := range part.coverage {
				r := span.processed.Source
				visible.WriteString(part.text[r.Start-part.from : r.End-part.from])
			}
		}
	}
	got := text.String()
	if got != backupBefore+"Warning"+authoredSave+authoredVerify+authoredStore+backupAfter {
		t.Fatalf("delivery changed the complete paragraph text: %q", got)
	}
	// B can wrap over two lines. A space consumed at a line end has
	// no painted coverage, but still belongs in the complete text above.
	ink := strings.ReplaceAll(visible.String(), " ", "")
	for _, once := range []string{"Warning", "catalogue.db", backupAfter} {
		if strings.Count(ink, strings.ReplaceAll(once, " ", "")) != 1 {
			t.Fatalf("expected exactly one visible %q in the delivery", once)
		}
	}
}

type admonitionTrial struct {
	name     string
	want     []authoredPageSpec
	control  *pagelayout.Sequence
	selected [2]*pagelayout.Sequence
}

func (tc admonitionTrial) replay(t *testing.T, reference, sources authoredSources, branches map[int]authoredPage) {
	t.Helper()
	want := reference.deliverPages(t, tc.control, tc.want)
	var first []authoredPage
	var walks, submissions int
	for _, seq := range tc.selected {
		for range 2 {
			pages := sources.deliverPages(t, seq, tc.want)
			checkAdmonitionText(t, pages)
			for _, page := range pages {
				walks++
				submissions += len(page.parts)
			}
			if len(pages) == 3 {
				width := tc.want[2].size.width
				checkAdmonitionCut(t, pages[1].parts[2], pages[2].parts[0], width)
				compareAuthoredPages(t, "trial vs selected suffix", []authoredPage{branches[width]}, pages[2:])
			}
			if first == nil {
				first = pages
				compareAuthoredPages(t, "authored vs generated", admonitionAppearance(want), admonitionAppearance(first))
			} else {
				compareAuthoredPages(t, "repeat selection or delivery", first, pages)
			}
		}
	}
	t.Logf("loss %d, two selections delivered twice, %d pages per walker, %d glyph submissions",
		tc.selected[0].Loss().Info().Units, walks, submissions)
}

func TestAdmonitionDelivery(t *testing.T) {
	story := authoredWarningStory()
	a, counter := admonitionProduction(t, story)
	sources, interiors := bindAdmonition(t, a, story)
	cfg := a.run.paginationConfig(nil, interiors)
	fitter := &boxFitter{GroupFitter: prep.FittingAdapter()}
	cfg.Fitter = fitter
	control, reference, binding := authoredAdmonition(t)
	controlCfg := control.paginationConfig(nil, []content.PreparedInterior{binding})

	// This catalog reuses the short first frame indefinitely. It cannot
	// finish after A, even with the opening at the top of a fresh page.
	short := admonitionPages(272)[0]
	small := authoredPageConfig(t, a.run, short.size, interiors)
	small.Fitter = fitter
	sources.checkOversizedOpening(t, small, short.size, short.parts[0])
	t.Logf("short catalog including manual trials: %d backend calls", fitter.calls)

	// Each selection uses a fresh paginator with the same preparation and
	// binding. Keep the actual sequences for delivery after both sessions close.
	trials := []admonitionTrial{
		{name: "narrow", want: admonitionPages(272)},
		{name: "wide", want: admonitionPages(412)},
		{name: "roomy", want: roomyAdmonition()},
	}
	var branches map[int]authoredPage
	for i := range trials {
		tc := &trials[i]
		_, tc.control = selectAdmonition(t, controlCfg, tc.want)
		for j := range tc.selected {
			before := fitter.calls
			r, seq := selectAdmonition(t, cfg, tc.want)
			t.Logf("%s search %d: %d backend calls", tc.name, j+1, fitter.calls-before)
			tc.selected[j] = seq
			if len(tc.want) == 1 {
				continue
			}
			sources.checkAdmonitionSuccessor(t, seq.Pages()[1].Successor())
			if tc.want[2].size.width == 272 && j == 0 {
				before = fitter.calls
				branches = sources.branchAdmonition(t, r, seq, tc.want)
				t.Logf("four trials from page 2: %d backend calls", fitter.calls-before)
			}
		}
	}

	control.seal(t)
	a.run.seal(t)
	fitter.sealed = true
	calls := fitter.calls
	for _, tc := range trials {
		t.Run(tc.name, func(t *testing.T) {
			tc.replay(t, reference, sources, branches)
		})
	}
	groups := a.run.prepared.Groups()
	if counter.preflights != 1 || len(counter.groups) != 6 || len(groups) != 6 {
		t.Fatalf("expected one preflight and six prepared groups, got %d and %d", counter.preflights, len(counter.groups))
	}
	for i, group := range groups {
		if counter.groups[i] != group.Group || group.Generated.Valid() != (i == 5) {
			t.Fatalf("expected five original groups and H prepared once, mismatch at %d", i)
		}
	}
	a.occurrences[0].checkCounts(t, 1, 1)
	if calls == 0 || fitter.calls != calls {
		t.Fatalf("expected fitting only during selection, calls before and after replay: %d and %d", calls, fitter.calls)
	}
	t.Logf("one preflight, six preparations, one producer call, %d measurements and %d fits, no replay fits",
		fitter.measures, calls-fitter.measures)
}

// Keep the standalone page cuts from TySE's PDF controls. Here we can
// also inspect the consumed space and the exact source range on resumption.
func TestAdmonitionPageControls(t *testing.T) {
	opening := admonitionPages(412)[1].parts
	story := authoredStory{
		name: "standalone.html", html: authoredPrefix + authoredWarningSection + "</body>",
		roles: []string{"P1", "P2", "P3"},
		layouts: []authoredLayout{
			{authoredFrame{412, 480}, [][]authoredBreak{roomyAdmonition()[0].parts[1:5]}},
			{authoredFrame{412, 170}, [][]authoredBreak{opening, admonitionSuffix(412)[:2]}},
			{authoredFrame{412, 110}, [][]authoredBreak{
				opening[:2],
				{{"P2", 3, 0, 136, " ", "before you install the update."}},
				{completePart("P2", 1, 136, 166), completePart("P3", 1, 0, 38)},
			}},
		},
	}
	// Keep the direct production as an independent control of the same
	// three layouts, including the four-unit work limit and exact inputs.
	a, _ := admonitionProduction(t, story)
	interiors, err := a.bind(t, t.Context(), 4, composeAdmonition)
	if err != nil || len(interiors) != 1 {
		t.Fatalf("expected one warning: %v", err)
	}
	h := checkAdmonitionHeading(t, a.run.prepared, a.occurrences[0].host)
	control := retainAuthoredPages(t, a.run, story, interiors)
	control.groups[h.Group.SourceIdentity()] = authoredPageGroup{"H", h}

	doc, seen, err := observeAuthored(story.name, story.html)
	if err != nil {
		t.Fatal(err)
	}
	client := newShowcaseClient(t, doc)
	producer, calls := client.admonition, 0
	client.admonition = compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		calls++
		if len(r.Inputs) != 3 || len(r.Parameters) != 0 {
			t.Fatal("expected three authored paragraphs and a separate prepared prefix")
		}
		return producer.Produce(r)
	})
	job := client.open(t, seen)
	if calls != 1 || len(job.bindings.Interiors) != 1 || job.bindings.Containers() != nil {
		t.Fatal("expected one producer call, one interior and no formatter execution")
	}
	run := job.authoredRun
	h = checkAdmonitionHeading(t, job.prepared, singleAuthoredHost(t, run, seen))
	selected := authoredSelection{originalAuthoredSources(t, run, story), make(map[authoredFrame]*pagelayout.Sequence)}
	selected.groups[h.Group.SourceIdentity()] = authoredPageGroup{"H", h}
	for _, trial := range story.layouts {
		catalog := authoredPageCatalog(t, trial.size)
		selected.sequences[trial.size] = job.singleSpan(t, catalog, nil).Selected()
	}
	job.close(t)
	want := [][]int{{219}, {120, 99}, {48, 113, 58}}
	for i, trial := range story.layouts {
		pages := selected.replay(t, trial)
		compareAuthoredPages(t, "bound vs direct admonition", control.replay(t, trial), pages)
		var counts []int
		for _, page := range pages {
			n := 0
			for _, part := range page.parts {
				n += len(part.glyphs)
			}
			counts = append(counts, n)
		}
		if !slices.Equal(counts, want[i]) {
			t.Fatalf("frame %+v: painted %v glyphs, want %v", trial.size, counts, want[i])
		}
	}
	if calls != 1 {
		t.Fatalf("search or delivery repeated production, got %d calls", calls)
	}
	a.occurrences[0].checkCounts(t, 1, 1)
}
