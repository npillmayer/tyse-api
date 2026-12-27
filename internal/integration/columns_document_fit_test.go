package integration_test

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Keep the immutable document program separate from each executable
// policy. A later execution can supply different callbacks for the same keys.
type columnsProgram struct {
	columnsDocument
	pairs     []arrangement
	interiors []content.PreparedInterior
	main      *content.Fitter
}

// Bind each declaration while the exact host used for extraction is in
// hand. Finish the whole batch before registering any callback.
func (d columnsDocument) documentColumns(t *testing.T, factory columnsFactory, hosts ...authoredHost) columnsProgram {
	t.Helper()
	before := d.counts()
	var pairs []arrangement
	var interiors []content.PreparedInterior
	for _, host := range hosts {
		pair, err := declareColumns(host, factory)
		if err != nil {
			t.Fatal(err)
		}
		in, err := pair.binding.Container.BindInterior(host.block)
		if err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, pair)
		interiors = append(interiors, in)
	}
	p := columnsProgram{columnsDocument: d, pairs: pairs, interiors: interiors}
	p = p.withFreshFitter(t)
	d.checkCalls(t, "bind document columns", before)
	return p
}

// Open a fresh parent program with the same child declarations and session.
func (p columnsProgram) withFreshFitter(t *testing.T) columnsProgram {
	t.Helper()
	main, err := content.NewFitterWithInteriors(p.run.prepared, p.run.session, p.run.doc.Residual().Root, p.interiors...)
	if err != nil {
		t.Fatal(err)
	}
	p.main = main
	return p
}

// The document fitter already owns access to the borrowed preparation.
// Keep the public service exclusively for independent B1.5 controls.
func openDocumentColumns(t *testing.T, pairs ...arrangement) *compose.Execution {
	t.Helper()
	var cfg compose.ExecutionConfig
	for _, pair := range pairs {
		cfg.Formatters = append(cfg.Formatters, pair.binding)
	}
	e, err := compose.NewExecution(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	})
	return e
}

func (p columnsProgram) measure(ctx context.Context, e *compose.Execution, width float32) (layout.IntrinsicWidths, error) {
	return p.main.MeasureIntrinsic(ctx, p.run.prepared, p.run.session, content.IntrinsicRequest{Width: width, Containers: e}, p.fitter)
}

func (p columnsProgram) fit(ctx context.Context, e *compose.Execution, q content.FitRequest) ([]content.FitAlternative, error) {
	q.Containers = e
	return content.Fit(ctx, p.run.prepared, p.run.session, p.main, q, p.fitter)
}

func (p columnsProgram) complete(t *testing.T, e *compose.Execution, width float32) *content.FitFragment {
	t.Helper()
	all, err := p.fit(t.Context(), e, content.FitRequest{Width: width, Complete: true})
	if err != nil || len(all) != 1 || !all[0].Progress() || !all[0].Complete() {
		t.Fatalf("complete document at %g px: %d choices, %v", width, len(all), err)
	}
	return all[0].Fragment()
}

func (f columnHost) selectedColumns(t *testing.T, frag *content.FitFragment) compose.Box {
	t.Helper()
	if len(frag.Paragraphs()) != 0 {
		t.Fatal("expected only arranged content in this fragment")
	}
	return f.selectedColumnInterior(t, frag)
}

func (f columnHost) selectedColumnInterior(t *testing.T, frag *content.FitFragment) compose.Box {
	t.Helper()
	src, _ := f.host.block.Info()
	host, ok := frag.Selected(src.Root)
	wrapper, placed := host.Container()
	if !ok || !placed || !wrapper.First || !wrapper.Last || host.Box().SourceIdentity() != f.sources.host ||
		!host.Interior().Valid() || len(host.Children()) != 0 {
		t.Fatal("expected exactly one interior under the original host and no ordinary child paragraphs")
	}
	return host.Interior()
}

func TestColumnsDocumentFit(t *testing.T) {
	f := prepareColumns(t)
	p := f.documentColumns(t, equalColumns, f.host)
	for _, policy := range columnPolicies() {
		t.Run(policy.name, func(t *testing.T) {
			// Substitute only the callback, keeping the declaration and fitter.
			pair := p.pairs[0]
			pair.binding.Callback = policy.formatter
			direct := f.open(t, pair)
			layoutOnly := openDocumentColumns(t, pair)
			measured := openDocumentColumns(t, pair)
			below := columnOffer{319, 153.5}
			if policy.name == "adaptive" {
				below.track = 319
			}
			for _, trial := range []columnOffer{policy.trials[0], policy.trials[1], below, {320, 154}, policy.trials[0]} {
				width := trial.width
				control := f.direct(t, trial.track)
				q := layout.ContainerRequest{Width: width}
				expected, err := direct.Intrinsic(t.Context(), pair.binding.Container, q)
				if err != nil {
					t.Fatal(err)
				}
				row, err := direct.Compose(t.Context(), pair.binding.Container, q)
				if err != nil {
					t.Fatal(err)
				}
				size, _ := row.Info()
				check := f.sources.checkEqualRow
				if width == trial.track {
					check = f.sources.checkColumnStack
				}
				check(t, row, width, 12, control)
				checkDocument := func(frag *content.FitFragment) {
					t.Helper()
					box := f.selectedColumns(t, frag)
					info, _ := box.Info()
					if info != size || frag.AllocationBounds() != size.AllocationBounds || frag.ContentBounds() != size.ContentBounds {
						t.Fatalf("document at %g px: got %+v, want %+v", width, info, size)
					}
					check(t, box, width, 12, control)
				}
				before := f.counts()
				checkDocument(p.complete(t, layoutOnly, width))
				before.fits += 2
				f.checkCalls(t, "without prior measurement", before)
				w, err := p.measure(t.Context(), measured, width)
				if err != nil || w != expected {
					t.Fatalf("at %g px: got %+v, want %+v: %v", width, w, expected, err)
				}
				before.measures += 2
				f.checkCalls(t, "document intrinsic", before)
				checkDocument(p.complete(t, measured, width))
				before.fits += 2
				f.checkCalls(t, "after measurement", before)
				right := row.Children()[2]
				t.Logf("%g x %g px, R=(%g,%g)", width, size.Height, right.X, right.Y)
			}
		})
	}
	// The same host, two original groups and public service still stack.
	ordinary := f.layout(t, f.host.block, 412, 2)
	if ordinary.parts[1].x != 0 || ordinary.parts[1].y != authoredLineHeight {
		t.Fatal("unbound source changed")
	}
}

func TestColumnsDocumentFitLimits(t *testing.T) {
	f := prepareColumns(t)
	p := f.documentColumns(t, equalColumns, f.host)
	e := openDocumentColumns(t, p.pairs...)
	for _, trial := range []columnOffer{{412, 200}, {272, 130}, {140, 64}} {
		width := trial.width
		row := f.selectedColumns(t, p.complete(t, e, width))
		f.sources.checkEqualRow(t, row, width, 12, f.direct(t, trial.track))
		info, _ := row.Info()
		if (info.AllocationBounds.W > width) != (width == 140) {
			t.Fatal("unexpected physical width", info)
		}
		for _, height := range []float32{math.Nextafter32(info.Height, 0), info.Height} {
			want := width != 140 && height == info.Height
			all, err := p.fit(t.Context(), e, content.FitRequest{Width: width, Height: height})
			if err != nil || !want && len(all) != 0 || want && (len(all) != 1 || !all[0].Complete()) {
				t.Fatalf("at %g x %g: expected fit %t, got %d choices, %v", width, height, want, len(all), err)
			}
		}
	}
}

func TestColumnsDocumentFitSiblings(t *testing.T) {
	d := prepareColumnsDocument(t, siblingColumns(12, 20))
	hosts := d.occurrences(t, [2]float32{12, 20})
	p := d.documentColumns(t, equalColumns, hosts[0].host, hosts[1].host)
	// A lookalike key for the first host must fail before either callback.
	before := d.counts()
	unbound := openDocumentColumns(t, hosts[0].pair, p.pairs[1])
	all, err := p.fit(t.Context(), unbound, content.FitRequest{Width: 272, Complete: true})
	if all != nil {
		t.Fatal("unbound formatter published output")
	}
	checkColumnFailure(t, p.pairs[0], err, layout.ErrInvalidCapability)
	d.checkCalls(t, "unbound formatter", before)

	for _, pairs := range [][]arrangement{p.pairs, {p.pairs[1], p.pairs[0]}} {
		e := openDocumentColumns(t, pairs...)
		full := p.complete(t, e, 272)
		var order []layout.BoxSourceRef
		for _, child := range full.SelectedRoot().Children() {
			order = append(order, child.Box().SourceIdentity())
		}
		if !slices.Equal(order, []layout.BoxSourceRef{hosts[0].sources.host, hosts[1].sources.host}) {
			t.Fatal("registration changed source order")
		}
		for _, h := range hosts {
			row := h.selectedColumns(t, full)
			h.sources.checkEqualRow(t, row, 272, h.gap, h.direct(t, (272-h.gap)/2))
		}
	}
}
