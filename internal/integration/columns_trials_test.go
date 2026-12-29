package integration_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

type columnsFormatter interface {
	compose.ContainerFormatter
	compose.IntrinsicFormatter
}

// Trace the actual scoped calls. The auto-width divs have the same intrinsic
// bounds at both widths, so their answers alone cannot prove which width
// was forwarded. Keep the services local to each invocation.
type columnRequest struct {
	item  compose.Content
	width float32
}

type tracedColumns struct {
	policy            columnsFormatter
	measures, layouts int
	measured, laidOut []columnRequest
}

// Record one real formatter per marker, including any from a discarded batch.
type columnTraces []*tracedColumns

func (traces *columnTraces) newFormatter(gap float32) compose.ContainerFormatter {
	trace := &tracedColumns{policy: TwoColumns{Gap: gap}}
	*traces = append(*traces, trace)
	return trace
}

func (traces columnTraces) checkIdle(t *testing.T, want int) {
	t.Helper()
	if len(traces) != want {
		t.Fatalf("constructed %d formatters, want %d", len(traces), want)
	}
	for i, trace := range traces {
		if trace.measures != 0 || trace.layouts != 0 {
			t.Fatalf("formatter %d ran during declaration: %+v", i, trace)
		}
	}
}

type columnMeasurements struct {
	compose.MeasurementServices
	trace *tracedColumns
}

func (s columnMeasurements) Intrinsic(item compose.Content, q compose.IntrinsicRequest) (layout.IntrinsicWidths, error) {
	s.trace.measured = append(s.trace.measured, columnRequest{item, q.Width})
	return s.MeasurementServices.Intrinsic(item, q)
}

type columnLayouts struct {
	compose.LayoutServices
	trace *tracedColumns
}

// A formatter can measure through the layout service during Compose.
func (s columnLayouts) Intrinsic(item compose.Content, q compose.IntrinsicRequest) (layout.IntrinsicWidths, error) {
	return columnMeasurements{s.LayoutServices, s.trace}.Intrinsic(item, q)
}

func (s columnLayouts) Layout(item compose.Content, q compose.LayoutRequest) (compose.Box, error) {
	s.trace.laidOut = append(s.trace.laidOut, columnRequest{item, q.Width})
	return s.LayoutServices.Layout(item, q)
}

func (c *tracedColumns) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	c.measures++
	r.Services = columnMeasurements{r.Services, c}
	return c.policy.Intrinsic(r)
}

func (c *tracedColumns) Compose(r compose.ComposeRequest) (compose.Box, error) {
	c.layouts++
	r.Services = columnLayouts{r.Services, c}
	return c.policy.Compose(r)
}

// Declare against the exact handles used by the direct controls. Opening
// another execution for this pair leaves the container and panel intact.
func (f columnsFixture) declare(t *testing.T, formatter compose.ContainerFormatter) arrangement {
	t.Helper()
	pair, err := arrange(f.host.src.Source, "columns", formatter, f.args...)
	if err != nil {
		t.Fatal(err)
	}
	if err := pair.makePanel(); err != nil {
		t.Fatal(err)
	}
	return pair
}

func (d columnsDocument) open(t *testing.T, pairs ...arrangement) *compose.Execution {
	t.Helper()
	_, execution, err := bindArrangements(d.service, pairs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := execution.Close(); err != nil {
			t.Error(err)
		}
	})
	return execution
}

func (f columnsFixture) measureColumns(t *testing.T, e *compose.Execution, pair arrangement, width float32, want layout.IntrinsicWidths) {
	t.Helper()
	trace := pair.binding.Callback.(*tracedColumns)
	before := *trace
	calls := f.counts()
	got, err := e.Intrinsic(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: width})
	if err != nil || got != want {
		t.Fatalf("intrinsic at %g px: got %+v, %v, want %+v", width, got, err, want)
	}
	requests := trace.measured[len(before.measured):]
	if trace.measures != before.measures+1 || trace.layouts != before.layouts ||
		len(trace.laidOut) != len(before.laidOut) ||
		!slices.Equal(requests, []columnRequest{{f.args[0], width}, {f.args[1], width}}) {
		t.Fatalf("intrinsic at %g px: expected one measurement of L then R, got %v", width, requests)
	}
	calls.measures += 2
	f.checkCalls(t, "formatter measurement", calls)
}

func (f columnsFixture) composeColumns(t *testing.T, e *compose.Execution, pair arrangement, width, track float32) compose.Box {
	t.Helper()
	trace := pair.binding.Callback.(*tracedColumns)
	before := *trace
	calls := f.counts()
	box, err := e.Compose(t.Context(), pair.binding.Container, layout.ContainerRequest{Width: width})
	if err != nil {
		t.Fatalf("compose at %g px: %v", width, err)
	}
	requests := trace.laidOut[len(before.laidOut):]
	if trace.layouts != before.layouts+1 || trace.measures != before.measures ||
		!slices.Equal(requests, []columnRequest{{f.args[0], track}, {f.args[1], track}}) {
		t.Fatalf("compose at %g px: expected L then R at %g px, got %v", width, track, requests)
	}
	calls.fits += 2
	f.checkCalls(t, "formatter layout", calls)
	return box
}

func checkColumnSpacer(t *testing.T, gap compose.Box, width, height float32) {
	t.Helper()
	info, ok := gap.Info()
	a, err := gap.Attachment()
	if !ok || info.Width != width || info.Height != height || len(gap.Children()) != 0 ||
		err != nil || a.Payload != nil || len(a.Paragraphs) != 0 || len(a.Allocations) != 0 {
		t.Fatalf("expected a source-free %g x %g spacer, got %+v, %v", width, height, info, err)
	}
}

func (s authoredSources) checkColumnChildren(t *testing.T, children []compose.Placement, track float32, controls [2]columnControl) {
	t.Helper()
	s.checkBlockPair(t, children, [2]float32{track, track}, controls)
}

// Compare the native blocks with direct layouts at the width each was
// offered, independently of how the formatter placed them around the gap.
func (s authoredSources) checkBlockPair(t *testing.T, children []compose.Placement, tracks [2]float32, controls [2]columnControl) {
	t.Helper()
	for i, control := range controls {
		track := tracks[i]
		child := children[2*i].Box
		size, _ := child.Info()
		if size.Width != track || size.Height != control.block.height {
			t.Fatalf("track %d allocated %+v, want %g x %g", i, size, track, control.block.height)
		}
		if control.block.width > track {
			nested := child.Children()
			if len(nested) != 1 || nested[0].X != 0 || nested[0].Y != 0 {
				t.Fatalf("track %d lost its overflowing child", i)
			}
			child = nested[0].Box
		}
		got := s.readColumnLayout(t, child, track)
		if got.root != control.block.root || !reflect.DeepEqual(got, control.block) {
			t.Fatalf("child %d differs from direct layout at %g px", i, track)
		}
	}
}
