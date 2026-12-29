package integration_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

type labelledArticle struct {
	columnsFixture
	main, article content.Box
	pair          arrangement
	interior      content.PreparedInterior
}

// Follow body > main > article > (A, labelled, B). Retain the exact
// host that supplied the arguments, including its scope under article.
func prepareLabelledArticle(t *testing.T) labelledArticle {
	t.Helper()
	m := labelledMaterial{"Operating system", 700, labelledDescription}
	doc, seen, err := observeAuthored("labelled-article.html", wrappedArticleHTML(m.html()))
	if err != nil || len(seen.hosts) != 1 || seen.document != doc.SourceID() {
		t.Fatalf("expected one observed labelled host: %v", err)
	}
	run := prepareAuthored(t, doc)
	d := openColumnsDocument(t, run, seen)
	before := d.counts()
	texts := []string{"A", m.label, m.description, "B"}
	groups := d.checkPreparation(t, texts)
	root, err := compose.NewContent(run.prepared, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	main := wrappedBlock(t, root, 0)
	article := wrappedBlock(t, main, 0)
	host := authoredHost{seen.hosts[0], wrappedBlock(t, article, 1), run.prepared}
	pair, args, err := declareLabelled(host)
	if err != nil {
		t.Fatal(err)
	}
	interior, err := pair.binding.Container.BindInterior(host.block)
	if err != nil || pair.panel.Valid() {
		t.Fatalf("expected the original host to supply the wrapper: %v", err)
	}
	for i, arg := range args {
		checkArgumentParagraph(t, run, arg, "div", groups[i+1], texts[i+1])
	}
	info, _ := host.block.Info()
	sources := authoredHostSources(t, run, info.Root.SourceIdentity(), groups, []string{"A", "label", "description", "B"})
	f := columnsFixture{columnHost{d, host, sources}, args, groups[1:3]}
	m.checkWeights(t, f)
	d.checkCalls(t, "labelled article declaration", before)
	outer, _ := main.Info()
	inner, _ := article.Info()
	return labelledArticle{f, outer.Root, inner.Root, pair, interior}
}

func (a labelledArticle) tracedPair() (arrangement, *tracedColumns) {
	pair := a.pair
	trace := &tracedColumns{policy: pair.binding.Callback.(LabelledBlock)}
	pair.binding.Callback = trace
	return pair, trace
}

// Only the formatter and the original host's binding belong to the
// document. The parent fitter lends the scoped services during each call.
func (a labelledArticle) program() (columnsProgram, *tracedColumns) {
	pair, trace := a.tracedPair()
	return columnsProgram{
		columnsDocument: a.columnsDocument,
		pairs:           []arrangement{pair},
		interiors:       []content.PreparedInterior{a.interior},
	}, trace
}

// Keep the direct child layouts and a standalone composition made before
// closing the public service. Document callbacks must use the parent fitter.
type labelledReference struct {
	labelledTrial
	controls [2]columnControl
	proof    columnProof
}

func (a labelledArticle) reference(t *testing.T, trial labelledTrial) labelledReference {
	t.Helper()
	controls, bounds := trial.controls(t, a.columnsFixture, 12)
	pair, _ := a.tracedPair()
	e := a.open(t, pair)
	a.measureColumns(t, e, pair, trial.width, bounds)
	box := a.composeLabelled(t, e, pair, trial.width, trial.tracks)
	trial.check(t, a.sources, box, 12, controls)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	return labelledReference{trial, controls, a.columnOrigins().proof(t, box, layout.BoxSourceRef{})}
}

func (a labelledArticle) checkInterior(t *testing.T, box compose.Box, want labelledReference) {
	t.Helper()
	want.check(t, a.sources, box, 12, want.controls)
	if got := a.columnOrigins().proof(t, box, layout.BoxSourceRef{}); !reflect.DeepEqual(got, want.proof) {
		t.Fatalf("document placements or glyphs differ from standalone layout at %g px", want.width)
	}
}

func TestLabelledArticle(t *testing.T) {
	a := prepareLabelledArticle(t)
	stack := a.reference(t, labelledTrial{448, 99.890625, false, [2]float32{448, 448}})
	if err := a.service.Close(); err != nil {
		t.Fatal(err)
	}
	for _, prior := range []bool{false, true} {
		p, trace := a.program()
		p = p.withFreshFitter(t)
		e := openDocumentColumns(t, p.pairs...)
		if prior {
			// At 460 px the label fits in one third. Include its natural
			// width, the gap and both wrapper insets in the row bounds.
			want := stack.controls[1].bounds
			extra := stack.controls[0].bounds.MaxContent + 12 + 2*6
			want.MinContent += extra
			want.MaxContent += extra
			got, err := p.measure(t.Context(), e, 460)
			if err != nil || got != want || trace.measures != 1 || trace.layouts != 0 || len(trace.laidOut) != 0 ||
				!slices.Equal(trace.measured, []columnRequest{{a.args[0], 460}, {a.args[1], 460}}) {
				t.Fatalf("expected row measurement at 460 px, got %+v, want %+v, calls %+v: %v", got, want, trace, err)
			}
		}
		// The same fitter resolves the host to 448 px. Both children
		// must be measured again, even after the wider intrinsic request.
		before := *trace
		frag := p.complete(t, e, 460)
		a.checkLabelledRequests(t, trace, before, stack.width, stack.tracks)
		a.checkInterior(t, a.selectedColumnInterior(t, frag), stack)
		if got := frag.Extent(); got.W != 460 || got.H != 2*(6+authoredLineHeight)+stack.height {
			t.Fatalf("article with prior measurement=%t: extent %+v", prior, got)
		}
		if err := e.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// Ordinary paragraphs stay in the main fragment. The two arguments appear
// there only in the control run with the binding omitted.
func (a labelledArticle) fragment(t *testing.T, c *pagelayout.Candidate, height float32, roles ...string) *content.FitFragment {
	t.Helper()
	frame := c.Page().Frames()[0]
	frags := frame.Fragments()
	want := layout.InlineExtent{W: frame.Frame.ContentBox.W, H: height}
	if len(frags) != 1 || frame.Extent() != want {
		t.Fatalf("%s: expected one fragment in %+v, got %d in %+v", c.Template(), want, len(frags), frame.Extent())
	}
	if got := frags[0].Extent(); got != want {
		t.Fatalf("%s: fragment extent %+v, want %+v", c.Template(), got, want)
	}
	parts := frags[0].Paragraphs()
	if len(parts) != len(roles) || c.Successor().DocumentComplete() != slices.Contains(roles, "B") {
		t.Fatalf("%s: expected ordinary paragraphs %v, got %d, complete=%t", c.Template(), roles, len(parts), c.Successor().DocumentComplete())
	}
	for i, part := range parts {
		src := a.sources.groups[part.Group.SourceIdentity()]
		if src.role != roles[i] || part.Group != src.input.Group || part.Owner != src.input.Owner ||
			part.From != (layout.ParagraphPosition{}) || part.To.Offset != uint64(len(src.input.Text)) || !part.Complete {
			t.Fatalf("%s: expected complete original paragraph %s at index %d", c.Template(), roles[i], i)
		}
	}
	return frags[0]
}

func (a labelledArticle) pending(t *testing.T, first *pagelayout.Candidate) pagelayout.State {
	t.Helper()
	frag := a.fragment(t, first, 6+authoredLineHeight, "A")
	host, _ := a.host.block.Info()
	if _, ok := frag.Selected(host.Root); ok {
		t.Fatal("opening fragment included the rejected host")
	}
	state := first.Successor()
	a.checkBeforeColumns(t, state)
	return state
}

func TestLabelledRetry(t *testing.T) {
	a := prepareLabelledArticle(t)
	row := a.reference(t, labelledTrial{540, 58.59375, true, [2]float32{152.6171875, 375.3828125}})
	stack := a.reference(t, labelledTrial{360, 99.890625, false, [2]float32{360, 360}})
	first, second := columnReceiver("first", 552, 93), columnReceiver("second", 372, 136)
	catalog := loadColumnSheetsAtSize(t, 650, 420, first, second,
		columnReceiver("short", 372, 99), columnReceiver("tall", 552, 220))
	want := a.deliveryPages(t, first, second, stack)
	if err := a.service.Close(); err != nil {
		t.Fatal(err)
	}

	p, trace := a.program()
	e := &columnOffers{Execution: openDocumentColumns(t, p.pairs...)}
	cfg := p.pageConfig(catalog, e)
	r := startColumnRun(t, cfg)
	start := r.InitialState()
	tall := a.fragment(t, r.attempt(t, start, "tall"), 2*(6+authoredLineHeight)+row.height, "A", "B")
	a.checkInterior(t, a.selectedColumnInterior(t, tall), row)

	// The first frame misses the row by less than a pixel. A second
	// miss at the new width must still leave the exact same host pending.
	pending := a.pending(t, r.attempt(t, start, "first"))
	before := *trace
	r.noFit(t, pending, "short")
	a.checkLabelledRequests(t, trace, before, stack.width, stack.tracks)
	a.checkBeforeColumns(t, pending)
	height := stack.height + authoredLineHeight + 6
	retry := a.fragment(t, r.attempt(t, pending, "second"), height, "B")
	a.checkInterior(t, a.selectedColumnInterior(t, retry), stack)

	// Search from scratch. Only offers from this search can establish
	// the rejected row and the identity of the selected stack.
	e.trials = nil
	cfg.Eligible = columnsPageOrder(first.id, second.id)
	search := startColumnRun(t, cfg)
	seq := search.search(t, search.InitialState(), first.id, second.id).Selected()
	pages := seq.Pages()
	a.pending(t, pages[0])
	last := a.fragment(t, pages[1], height, "B")
	selected := a.selectedColumnInterior(t, last)
	e.checkRetry(t, p.pairs[0], row.width, stack.width, selected)
	a.checkInterior(t, selected, stack)
	for _, offer := range e.trials {
		if offer.width == row.width {
			a.checkInterior(t, offer.row, row)
		}
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}

	// Reuse the original preparation without a formatter. Both children
	// are ordinary blocks again, with no formatter gap between them.
	plain := columnsProgram{columnsDocument: a.columnsDocument}
	unbound := startColumnRun(t, plain.pageConfig(catalog, nil))
	frag := a.fragment(t, unbound.attempt(t, unbound.InitialState(), "tall"), 12+5*authoredLineHeight, "A", "label", "description", "B")
	info, _ := a.host.block.Info()
	host, ok := frag.Selected(info.Root)
	if !ok || host.Interior().Valid() || len(host.Children()) != 2 {
		t.Fatal("binding changed the unbound article")
	}

	a.fitter.sealed = true
	a.run.seal(t)
	calls, measures, layouts, offers := a.counts(), trace.measures, trace.layouts, len(e.trials)
	if calls.preflights != 1 || calls.preparations != 4 {
		t.Fatal("expected one preflight and four original paragraph preparations", calls)
	}
	one := a.sources.deliverColumns(t, seq, want)
	two := a.sources.deliverColumns(t, seq, want)
	compareAuthoredPages(t, "labelled article replay", one, two)
	a.checkCalls(t, "labelled article replay", calls)
	if trace.measures != measures || trace.layouts != layouts || len(e.trials) != offers {
		t.Fatal("replay called the formatter")
	}
}
