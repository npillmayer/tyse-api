package integration_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

// Observe the document path at dispatch. A successful formatter call can
// still be rejected by the frame or by search. Keep no borrowed child view.
type columnTrial struct {
	key   layout.Capability
	width float32
	row   compose.Box
}

type columnOffers struct {
	*compose.Execution
	trials []columnTrial
}

func (e *columnOffers) ComposeArrangement(ctx context.Context, key layout.Capability, q layout.ContainerRequest, children content.ChildLayouts) (compose.Box, error) {
	row, err := e.Execution.ComposeArrangement(ctx, key, q, children)
	e.trials = append(e.trials, columnTrial{key, q.Width, row})
	return row, err
}

// Check the rejected offer independently of the selected object. Search
// can try additional alternatives in any order.
func (e *columnOffers) checkRetry(t *testing.T, pair arrangement, rejected, selected float32, row compose.Box) {
	t.Helper()
	key := pair.binding.Container.Capability()
	tried := slices.ContainsFunc(e.trials, func(a columnTrial) bool {
		return a.key == key && a.width == rejected && a.row.Valid() && a.row != row
	})
	if !tried || !row.Valid() || !slices.Contains(e.trials, columnTrial{key, selected, row}) {
		t.Fatalf("expected a rejected %g px offer and a selected %g px box for %s, got %+v", rejected, selected, pair.host.Path, e.trials)
	}
}

type columnRun struct {
	*pagelayout.Pagination
	catalog *template.Catalog
}

func startColumnRun(t *testing.T, cfg pagelayout.PaginationConfig) columnRun {
	t.Helper()
	r, err := pagelayout.NewPagination(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return columnRun{r, cfg.Catalog}
}

// State equality checks the actual immutable version, including its opaque
// checkpoint. Equal logical coordinates alone cannot establish this chain.
func (r columnRun) checkPage(t *testing.T, input pagelayout.State, id string, c *pagelayout.Candidate) {
	t.Helper()
	page := c.Page()
	n := input.Info().NextPage
	if c.Origin() != input || c.Template() != id || page.Template() != id || page.Number() != n || c.Successor().Info().NextPage != n+1 {
		t.Fatalf("expected %s on page %d from the exact predecessor", id, n)
	}
	if err := r.Validate(c.Successor()); err != nil {
		t.Fatal(err)
	}
	tpl, ok := r.catalog.Lookup(id)
	frames := page.Frames()
	if !ok || len(frames) != len(tpl.Frames()) {
		t.Fatalf("unexpected receivers for %s", id)
	}
	for i, want := range tpl.Frames() {
		if frames[i].Frame != want || want.ID != template.FrameID(i+1) || want.Flow != "main" {
			t.Fatalf("%s: wrong main frame %d", id, i+1)
		}
	}
}

func (r columnRun) attempt(t *testing.T, input pagelayout.State, id string) *pagelayout.Candidate {
	t.Helper()
	out, err := r.PageAttempt(t.Context(), input, id)
	if err != nil || out.Outcome() != pagelayout.Constructed || out.Candidate() == nil {
		t.Fatalf("%s: page attempt %v, %v", id, out.Outcome(), err)
	}
	r.checkPage(t, input, id, out.Candidate())
	return out.Candidate()
}

func (r columnRun) noFit(t *testing.T, input pagelayout.State, id string) {
	t.Helper()
	before := input.Info()
	out, err := r.PageAttempt(t.Context(), input, id)
	if err != nil || out.Outcome() != pagelayout.NoFit || out.Candidate() != nil || !reflect.DeepEqual(before, input.Info()) {
		t.Fatalf("%s: expected a non-consuming NoFit, got %v, %v", id, out.Outcome(), err)
	}
}

// All successful cases here cover one remaining span, including retries
// starting at a later span's preserved entry.
func (r columnRun) search(t *testing.T, input pagelayout.State, ids ...string) pagelayout.SearchReport {
	t.Helper()
	before := input.Info()
	result, err := r.Paginate(t.Context(), input)
	if err != nil || !result.Complete() || len(result.Spans()) != 1 || !reflect.DeepEqual(before, input.Info()) {
		t.Fatalf("search for %v: outcome %v, %v", ids, result.LastSearch().Outcome(), err)
	}
	report := result.Spans()[0]
	seq := report.Selected()
	pages := seq.Pages()
	if report.Outcome() != pagelayout.SearchComplete || report.HeuristicTruncated() || len(pages) != len(ids) {
		t.Fatalf("expected %v, got %d pages, stats %+v", ids, len(pages), report.Stats())
	}
	state := input
	for i, c := range pages {
		r.checkPage(t, state, ids[i], c)
		state = c.Successor()
	}
	if state != seq.FinalState() || state != result.State() || !state.DocumentComplete() || state.Bank().Len() != 0 || len(state.Info().Heads) != 0 {
		t.Fatal("selected sequence did not exhaust the document")
	}
	return report
}

func (f columnHost) checkBeforeColumns(t *testing.T, s pagelayout.State) {
	t.Helper()
	f.checkPendingColumns(t, s, 2)
}

func (f columnHost) checkPendingColumns(t *testing.T, s pagelayout.State, page uint64) {
	t.Helper()
	info := s.Info()
	root := f.run.doc.Residual().Root
	head, ok := s.Bank().First("main")
	if !ok || head != root || info.Preparation != f.run.prepared.ID() || info.NextPage != page || s.DocumentComplete() ||
		len(info.Heads) != 1 || info.Heads[0].Channel != "main" || info.Heads[0].Box != root || !info.Heads[0].HasContinuation {
		t.Fatal("expected the original main register with a checkpoint before the pending host", info)
	}
	next := info.Heads[0].Position
	host, _ := f.host.block.Info()
	if next.IsText() || next.Info().Edge != layout.BoundaryBefore || next.Info().Box != host.Root {
		t.Fatal("expected the opening edge of the original C", next.Info())
	}
}

// Inspect the selected main children and ordinary paragraphs independently
// of the child paragraphs inside C. This also catches a second copy of L/R.
func (f columnHost) storyPage(t *testing.T, c *pagelayout.Candidate, want string) compose.Box {
	t.Helper()
	frame := c.Page().Frames()[0]
	parts := frame.Fragments()
	if len(parts) != 1 {
		t.Fatalf("%s: expected one main fragment", want)
	}
	frag := parts[0]
	children, paras := frag.SelectedRoot().Children(), frag.Paragraphs()
	if len(children) != len(want) {
		t.Fatalf("%s: got %d main blocks", want, len(children))
	}
	var row compose.Box
	var y float32
	for i, role := range want {
		child := children[i]
		if role == 'C' {
			row = f.selectedColumnInterior(t, frag)
			info, _ := row.Info()
			wrapper, _ := child.Container()
			if child.Box().SourceIdentity() != f.sources.host || wrapper.Geometry.Content != (layout.Rect{Y: y, W: frame.Frame.ContentBox.W, H: info.Height}) {
				t.Fatal("wrong placement of C", wrapper.Geometry.Content)
			}
			y += info.Height
			continue
		}
		if len(paras) == 0 {
			t.Fatalf("missing %c", role)
		}
		p := paras[0]
		paras = paras[1:]
		source := f.sources.groups[p.Group.SourceIdentity()]
		if source.role != string(role) || child.Box() != source.input.Owner || p.Owner != child.Box() || p.Group != source.input.Group ||
			p.From != (layout.ParagraphPosition{}) || p.To.Offset != 1 || !p.Complete || p.Extent.H != authoredLineHeight || p.Y != y {
			t.Fatalf("expected complete one-line %c at y=%g", role, y)
		}
		y += authoredLineHeight
	}
	if len(paras) != 0 || frame.Extent().H != y {
		t.Fatalf("%s: extra paragraphs or wrong occupied height %g, want %g", want, frame.Extent().H, y)
	}
	return row
}

// Recompose through the independent B1.5 service at the final width.
// Check both selections against the original groups and pinned line breaks.
func (f columnsFixture) checkFinalColumns(t *testing.T, pair arrangement, offer columnOffer, gap float32, rows ...compose.Box) {
	t.Helper()
	control := f.referenceColumns(t, offer.track)
	direct := f.open(t, pair)
	fresh, err := direct.Compose(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: offer.width})
	if err != nil {
		t.Fatal(err)
	}
	check := f.sources.checkEqualRow
	if offer.width == offer.track {
		check = f.sources.checkColumnStack
	}
	check(t, fresh, offer.width, gap, control)
	size, _ := fresh.Info()
	for _, row := range rows {
		if got, ok := row.Info(); !ok || got != size || row == fresh {
			t.Fatalf("expected independent result with bounds %+v, got %+v", size, got)
		}
		check(t, row, offer.width, gap, control)
	}
}

func TestColumnsDocumentSearch(t *testing.T) {
	catalog := columnsCatalog(t)
	f := prepareColumnsStory(t, surroundingColumnsStory())
	p := f.documentColumns(t, equalColumns, f.host)
	for _, direction := range []struct {
		name, first, last string
		from, to          int
	}{{"wide_to_narrow", "first", "second", 0, 1}, {"narrow_to_wide", "reverse", "full", 1, 0}} {
		t.Run(direction.name, func(t *testing.T) {
			// A and B have one line each at the actual receiver widths.
			ordinary := []ordinaryColumnsPage{{direction.first, []string{"AL"}}, {direction.last, []string{"RB"}}}
			f.checkOrdinaryPages(t, catalog, ordinary...)
			for _, policy := range columnPolicies() {
				t.Run(policy.name, func(t *testing.T) {
					pair := p.pairs[0]
					pair.binding.Callback = policy.formatter
					e := &columnOffers{Execution: openDocumentColumns(t, pair)}
					cfg := p.pageConfig(catalog, e)
					cfg.Eligible = columnsPageOrder(direction.first, direction.last)
					r := startColumnRun(t, cfg)
					input := r.InitialState()
					from, to := policy.trials[direction.from], policy.trials[direction.to]
					first := r.attempt(t, input, direction.first)
					f.storyPage(t, first, "A")
					pending := first.Successor()
					f.checkBeforeColumns(t, pending)
					if pending.SpanComplete() {
						t.Fatal("C and B must remain in this span")
					}
					foreign := startColumnRun(t, cfg)
					if out, err := foreign.PageAttempt(t.Context(), pending, direction.last); !errors.Is(err, pagelayout.ErrInvalidRequest) || out.Candidate() != nil {
						t.Fatal("another paginator accepted the continuation", err)
					}
					second := r.attempt(t, pending, direction.last)
					trial := f.storyPage(t, second, "CB")
					if !second.Successor().DocumentComplete() {
						t.Fatal("B did not finish the document")
					}
					e.checkRetry(t, pair, from.width, to.width, trial)

					e.trials = nil
					before := f.counts()
					report := r.search(t, input, direction.first, direction.last)
					after := f.counts()
					pages := report.Selected().Pages()
					f.storyPage(t, pages[0], "A")
					f.checkBeforeColumns(t, pages[0].Successor())
					selected := f.storyPage(t, pages[1], "CB")
					e.checkRetry(t, pair, from.width, to.width, selected)
					f.checkFinalColumns(t, pair, to, 12, trial, selected)
					t.Logf("%g to %g px: selected A then C+B (%g px), %d page attempts, %d formatter offers, %d measurements and %d fits",
						from.width, to.width, float64(pages[1].Page().Frames()[0].Extent().H), report.Stats().Attempts,
						len(e.trials), after.measures-before.measures, after.fits-before.fits)
					f.checkOrdinaryPages(t, catalog, ordinary...)
				})
			}
		})
	}
	f.checkPreparation(t, surroundingColumnsStory().text)
}

func (f columnHost) chainedRow(t *testing.T, c *pagelayout.Candidate) compose.Box {
	t.Helper()
	frames := c.Page().Frames()
	if !c.Successor().DocumentComplete() || len(frames) != 2 || len(frames[0].Fragments()) != 0 ||
		frames[0].Extent() != (layout.InlineExtent{}) || len(frames[1].Fragments()) != 1 {
		t.Fatal("only the second receiver should contain material and finish C")
	}
	return f.selectedColumns(t, frames[1].Fragments()[0])
}

func TestColumnsDocumentSearchHost(t *testing.T) {
	f := prepareColumns(t)
	p := f.documentColumns(t, equalColumns, f.host)
	catalog := columnsCatalog(t)
	for _, policy := range columnPolicies() {
		t.Run(policy.name, func(t *testing.T) {
			pair := p.pairs[0]
			pair.binding.Callback = policy.formatter
			e := &columnOffers{Execution: openDocumentColumns(t, pair)}
			cfg := p.pageConfig(catalog, e)
			// Both templates are eligible at the same state on page 1.
			cfg.Eligible = func(s pagelayout.State, tpl *template.Template) (bool, error) {
				return s.Info().NextPage == 1 && (tpl.ID() == "wide" || tpl.ID() == "narrow"), nil
			}
			r := startColumnRun(t, cfg)
			input := r.InitialState()
			r.noFit(t, input, "wide")
			trial := r.attempt(t, input, "narrow")
			row := f.storyPage(t, trial, "C")
			if !trial.Successor().DocumentComplete() {
				t.Fatal("C alone must exhaust main")
			}
			e.checkRetry(t, pair, 412, 272, row)
			e.trials = nil
			report := r.search(t, input, "narrow")
			if stats := report.Stats(); stats.Attempts != 2 || stats.NoFit != 1 {
				t.Fatal("expected one rejection and one fit", stats)
			}
			selected := f.storyPage(t, report.Selected().Pages()[0], "C")
			e.checkRetry(t, pair, 412, 272, selected)

			// In the chained template both offers belong to one page.
			cfg.Eligible = columnsPageOrder("chain")
			chain := startColumnRun(t, cfg)
			start := chain.InitialState()
			e.trials = nil
			chainTrial := f.chainedRow(t, chain.attempt(t, start, "chain"))
			e.checkRetry(t, pair, 412, 272, chainTrial)
			e.trials = nil
			chained := f.chainedRow(t, chain.search(t, start, "chain").Selected().Pages()[0])
			e.checkRetry(t, pair, 412, 272, chained)
			f.checkFinalColumns(t, pair, policy.trials[1], 12, row, selected, chainTrial, chained)

			// At 100px the adaptive stack has less than one pixel to spare.
			cfg.Eligible = columnsPageOrder("stack")
			stack := startColumnRun(t, cfg)
			s := stack.InitialState()
			if policy.name == "equal" {
				stack.noFit(t, s, "stack")
				checkColumnInfeasible(t, stack, s, 1)
			} else {
				c := stack.attempt(t, s, "stack")
				winner := stack.search(t, s, "stack").Selected().Pages()[0]
				f.checkFinalColumns(t, pair, policy.trials[1], 12, f.storyPage(t, c, "C"), f.storyPage(t, winner, "C"))
			}
			f.checkOrdinaryPages(t, catalog, ordinaryColumnsPage{"chain", []string{"L", "R"}})
		})
	}
	f.checkPreparation(t, authoredColumnsStory().text)
}

func TestColumnsDocumentSearchSiblings(t *testing.T) {
	source, seen, err := observeAuthored("siblings.html", siblingColumns(12, 20))
	if err != nil {
		t.Fatal(err)
	}
	d := openColumnsDocument(t, prepareAuthored(t, source), seen)
	hosts := d.occurrences(t, [2]float32{12, 20})
	p := d.documentColumns(t, equalColumns, hosts[0].host, hosts[1].host)
	catalog := columnsCatalog(t)
	// One narrow receiver holds just one row. On the first page the
	// second host can be tried but cannot be consumed.
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		e := &columnOffers{Execution: openDocumentColumns(t, p.pairs[order[0]], p.pairs[order[1]])}
		cfg := p.pageConfig(catalog, e)
		cfg.Interiors = []content.PreparedInterior{p.interiors[order[0]], p.interiors[order[1]]}
		cfg.Eligible = columnsPageOrder("narrow", "narrow")
		r := startColumnRun(t, cfg)
		pages := r.search(t, r.InitialState(), "narrow", "narrow").Selected().Pages()
		for i, h := range hosts {
			c := pages[i]
			parts := c.Page().Frames()[0].Fragments()
			if len(parts) != 1 || len(parts[0].SelectedRoot().Children()) != 1 {
				t.Fatal("expected exactly one host per page")
			}
			row := h.selectedColumns(t, parts[0])
			key := p.pairs[i].binding.Container.Capability()
			if !slices.Contains(e.trials, columnTrial{key, 272, row}) {
				t.Fatal("selected another host's trial", i)
			}
			h.checkFinalColumns(t, p.pairs[i], columnOffer{272, (272 - h.gap) / 2}, h.gap, row)
		}
		hosts[1].checkBeforeColumns(t, pages[0].Successor())
	}
	if calls := d.counts(); calls.preflights != 1 || calls.preparations != 4 {
		t.Fatal("sibling search repeated preparation", calls)
	}
}
