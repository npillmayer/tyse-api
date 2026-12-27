package integration_test

import (
	"context"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// The short heading changes neither width bound. Observe the actual
// groups measured, without keeping any handles or borrowed views.
type warningMeasurements struct {
	content.GroupFitter
	groups []content.Box
}

func (m *warningMeasurements) MeasureGroup(ctx context.Context, h content.GroupHandle, q content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	m.groups = append(m.groups, q.Group)
	return m.GroupFitter.MeasureGroup(ctx, h, q)
}

func TestColumnsWarningFit(t *testing.T) {
	f := preparePrefixedWarningColumns(t, columnsWarningStory(false, false))
	warning := f.produceWarning(t)
	f.checkWarningSplit(t, warning)
	p := f.program(t, warning)
	pair := p.pairs[0]
	policy, ok := pair.binding.Callback.(TwoColumns)
	if !ok || policy.Gap != 12 || len(p.interiors) != 1 {
		t.Fatal("expected one columns binding with a 12 px gap")
	}
	trace := &tracedColumns{policy: policy}
	pair.binding.Callback = trace
	refs := warningTracks(true)
	controls := [2]warningRowControl{f.directWarning(t, warning, refs[0]), f.directWarning(t, warning, refs[1])}

	groups := f.run.prepared.Groups()
	// H was prepared last and must be measured first, ahead of P1-P3 and R.
	order := []content.Box{groups[4].Group, groups[0].Group, groups[1].Group, groups[2].Group, groups[3].Group}
	backend := &warningMeasurements{GroupFitter: f.fitter.GroupFitter}
	f.fitter.GroupFitter = backend
	before := f.counts()
	for _, tc := range []struct {
		name   string
		offers []int
	}{{"wide first", []int{0, 1, 0}}, {"narrow first", []int{1, 0, 1}}} {
		t.Run(tc.name, func(t *testing.T) {
			direct := f.open(t, pair)
			document := openDocumentColumns(t, pair)
			measured := p.withFreshFitter(t)
			for _, index := range tc.offers {
				control := controls[index]
				ref := control.ref
				calls, start := f.counts(), *trace
				backend.groups = nil

				// One fit has no prior measurement or cached program.
				fresh := p.withFreshFitter(t)
				unmeasured := fresh.complete(t, openDocumentColumns(t, pair), ref.width)
				calls.fits += 5
				f.checkCalls(t, "fresh fit", calls)
				q := layout.ContainerRequest{Width: ref.width}
				expected, err := direct.Intrinsic(t.Context(), pair.binding.Container, q)
				if err != nil || expected != warningColumnBounds() || !slices.Equal(backend.groups, order) {
					t.Fatalf("direct measurement at %g px: %+v, %d groups, %v", ref.width, expected, len(backend.groups), err)
				}
				row, err := direct.Compose(t.Context(), pair.binding.Container, q)
				if err != nil {
					t.Fatal(err)
				}
				f.checkWarningRow(t, row, control)
				size, _ := row.Info()
				calls.measures += 5
				calls.fits += 5
				f.checkCalls(t, "direct measurement and layout", calls)

				backend.groups = nil
				w, err := measured.measure(t.Context(), document, ref.width)
				if err != nil || w != expected || !slices.Equal(backend.groups, order) {
					t.Fatalf("document measurement at %g px: %+v, %d groups, %v", ref.width, w, len(backend.groups), err)
				}
				afterMeasure := measured.complete(t, document, ref.width)
				for _, fragment := range []*content.FitFragment{unmeasured, afterMeasure} {
					selected := f.selectedColumns(t, fragment)
					info, _ := selected.Info()
					if info != size || fragment.AllocationBounds() != size.AllocationBounds || fragment.ContentBounds() != size.ContentBounds {
						t.Fatalf("document at %g px: got %+v, want %+v", ref.width, info, size)
					}
					f.checkWarningRow(t, selected, control)
				}
				calls.measures += 5
				calls.fits += 5
				f.checkCalls(t, "document measurement and layout", calls)
				// Both paths must ask for these exact inputs, even after W
				// has independently split and resumed at both widths.
				wantMeasures := []columnRequest{{warning, ref.width}, {f.right, ref.width}}
				wantLayouts := []columnRequest{{warning, ref.track}, {f.right, ref.track}}
				if trace.measures != start.measures+2 || trace.layouts != start.layouts+3 ||
					!slices.Equal(trace.measured[len(start.measured):], slices.Repeat(wantMeasures, 2)) ||
					!slices.Equal(trace.laidOut[len(start.laidOut):], slices.Repeat(wantLayouts, 3)) {
					t.Fatalf("wrong formatter items or offers at %g px", ref.width)
				}
				t.Logf("C %g × %.6f px, W text width %g px, R at (%g, 0)", ref.width, size.Height, ref.track-34, row.Children()[2].X)
			}
		})
	}
	t.Logf("%d preflight, %d prepared groups, one producer call", before.preflights, before.preparations)
	t.Logf("six offers, %d formatter measurements and %d compositions, %d group measurements and %d paragraph fits", trace.measures, trace.layouts, f.counts().measures-before.measures, f.counts().fits-before.fits)
}
