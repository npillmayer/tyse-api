package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// First get a valid result from the real formatter. Corrupt the callback's
// private argument slice and ignore the subsequent service error. Neither
// the previous result nor that slice can authorize a different child.
type substituteWarning struct {
	TwoColumns
	substitute compose.Content
	measure    compose.MeasurementServices
	layouts    compose.LayoutServices
}

func (s *substituteWarning) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	s.measure = r.Services
	w, err := s.TwoColumns.Intrinsic(r)
	if err == nil && s.substitute.Valid() {
		r.Items[0] = s.substitute
		_, _ = r.Services.Intrinsic(r.Items[0], compose.IntrinsicRequest{Width: r.Width})
	}
	return w, err
}

func (s *substituteWarning) Compose(r compose.ComposeRequest) (compose.Box, error) {
	s.layouts = r.Services
	row, err := s.TwoColumns.Compose(r)
	if err == nil && s.substitute.Valid() {
		r.Items[0] = s.substitute
		_, _ = r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: (r.ContentWidth - s.Gap) / 2})
	}
	return row, err
}

func checkWarningFailure(t *testing.T, pair arrangement, err, cause error, stage content.PreparationStage) {
	t.Helper()
	checkColumnFailure(t, pair, err, cause)
	var at *content.PreparationError
	if !errors.As(err, &at) || at.Source != pair.host || at.Stage != stage {
		t.Fatalf("expected failure at %s during %v: %v", pair.host.Path, stage, err)
	}
}

// Each failure gets its own document, probe and execution. Only the
// failed call and its successful retry share the issued warning.
type warningFailureTrial struct {
	warningColumnFixture
	warning   compose.Content
	program   columnsProgram
	pair      arrangement
	control   warningRowControl
	probe     *substituteWarning
	execution *compose.Execution
}

func newWarningFailureTrial(t *testing.T) warningFailureTrial {
	t.Helper()
	f := preparePrefixedWarningColumns(t, columnsWarningStory(false, false))
	warning := f.produceWarning(t)
	p := f.program(t, warning)
	pair := p.pairs[0]
	control := f.directWarning(t, warning, warningTracks(true)[0])
	probe := &substituteWarning{TwoColumns: pair.binding.Callback.(TwoColumns)}
	pair.binding.Callback = probe
	return warningFailureTrial{
		warningColumnFixture: f, warning: warning, program: p, pair: pair,
		control: control, probe: probe, execution: openDocumentColumns(t, pair),
	}
}

func (f warningFailureTrial) request() content.FitRequest {
	return content.FitRequest{Width: f.control.ref.width, Complete: true}
}

func (f warningFailureTrial) retry(t *testing.T) compose.Box {
	t.Helper()
	f.probe.substitute = compose.Content{}
	width := f.control.ref.width
	w, err := f.program.measure(t.Context(), f.execution, width)
	if err != nil || w != warningColumnBounds() {
		t.Fatal("failed to retry measurement", w, err)
	}
	row := f.selectedColumns(t, f.program.complete(t, f.execution, width))
	f.checkWarningRow(t, row, f.control)
	return row
}

func (f warningFailureTrial) reject(t *testing.T, execution *compose.Execution, cause error) {
	t.Helper()
	w, err := f.program.measure(t.Context(), execution, f.control.ref.width)
	if w != (layout.IntrinsicWidths{}) {
		t.Fatal("failed measurement published bounds", w)
	}
	checkWarningFailure(t, f.pair, err, cause, content.StageMeasurement)
	all, err := f.program.fit(t.Context(), execution, f.request())
	if all != nil {
		t.Fatal("failed layout published a selection")
	}
	checkWarningFailure(t, f.pair, err, cause, content.StageFitting)
}

func TestColumnsWarningFailures(t *testing.T) {
	t.Run("missing formatter", func(t *testing.T) {
		f := newWarningFailureTrial(t)
		f.rejectBinding(t, openDocumentColumns(t), layout.ErrInvalidCapability)
	})
	t.Run("different binding", func(t *testing.T) {
		f := newWarningFailureTrial(t)
		// Same visible marker and inputs, different capability.
		other, err := f.arrange(f.warning)
		if err != nil {
			t.Fatal(err)
		}
		f.rejectBinding(t, openDocumentColumns(t, other), layout.ErrInvalidCapability)
	})
	t.Run("active document service", func(t *testing.T) {
		f := newWarningFailureTrial(t)
		f.rejectBinding(t, f.open(t, f.pair), content.ErrSessionBusy)
	})

	for _, tc := range []struct {
		name      string
		bindError error
		replace   func(*testing.T, warningFailureTrial) compose.Content
	}{
		{"raw section", content.ErrInvalidPreparation, func(_ *testing.T, f warningFailureTrial) compose.Content {
			return f.section.block
		}},
		{"heading alone", compose.ErrUnadmittedContent, func(t *testing.T, f warningFailureTrial) compose.Content {
			return extensionChild(t, f.warning, 0)
		}},
		{"P2 alone", compose.ErrUnadmittedContent, func(_ *testing.T, f warningFailureTrial) compose.Content {
			return f.paragraphs[1]
		}},
		{"P2 remainder", compose.ErrUnadmittedContent, func(t *testing.T, f warningFailureTrial) compose.Content {
			return f.checkWarningSplit(t, f.warning)
		}},
		{"fresh extraction", content.ErrInvalidPreparation, func(t *testing.T, f warningFailureTrial) compose.Content {
			fresh, err := f.host.arguments()
			if err != nil {
				t.Fatal(err)
			}
			return fresh[0]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWarningFailureTrial(t)
			replacement := tc.replace(t, f)
			before := f.counts()
			wrong, err := f.arrange(replacement)
			if err != nil {
				t.Fatal(err)
			}
			in, err := wrong.binding.Container.BindInterior(f.host.block)
			if in.Valid() {
				t.Fatal("invalid input published a binding")
			}
			checkColumnFailure(t, wrong, err, tc.bindError)
			f.checkCalls(t, "failed binding", before)

			f.probe.substitute = replacement
			f.reject(t, f.execution, compose.ErrUnadmittedContent)
			before.measures += 5
			before.fits += 5
			f.checkCalls(t, "ignored substitution error", before)
			if !errors.Is(f.probe.measure.Check(), compose.ErrExpiredInvocation) || !errors.Is(f.probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("failed callback retained its services")
			}
			f.retry(t)
		})
	}
	checkInterruptedWarningLayout(t)
}

func (f warningFailureTrial) rejectBinding(t *testing.T, execution *compose.Execution, cause error) {
	t.Helper()
	before := f.counts()
	f.reject(t, execution, cause)
	if f.probe.measure != nil || f.probe.layouts != nil {
		t.Fatal("invalid binding reached the formatter")
	}
	f.checkCalls(t, "rejected execution", before)
	f.retry(t)
}

func checkInterruptedWarningLayout(t *testing.T) {
	t.Helper()
	for _, tc := range []struct {
		name string
		want error
	}{
		{"expired view", compose.ErrExpiredInvocation},
		{"earlier warning", content.ErrIncompleteComposition},
		{"cancel after layout", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWarningFailureTrial(t)
			stale := f.retry(t).Children()[0].Box
			saved := f.probe.layouts
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			bad := f.pair
			bad.binding.Callback = compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				row, err := f.probe.Compose(r)
				if err != nil {
					return compose.Box{}, err
				}
				switch tc.want {
				case compose.ErrExpiredInvocation:
					return saved.Layout(r.Items[0], compose.LayoutRequest{Width: f.control.ref.track})
				case content.ErrIncompleteComposition:
					parts := row.Children()
					return compose.HBox(stale, parts[1].Box, parts[2].Box)
				default:
					cancel()
					return row, nil
				}
			})
			all, err := f.program.fit(ctx, openDocumentColumns(t, bad), f.request())
			if all != nil {
				t.Fatal("failed invocation published a row")
			}
			checkWarningFailure(t, f.pair, err, tc.want, content.StageFitting)
			if !errors.Is(f.probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("view remained live after failure")
			}
			f.retry(t)
		})
	}
}
