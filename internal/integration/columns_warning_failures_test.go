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

func TestColumnsWarningFailures(t *testing.T) {
	f := preparePrefixedWarningColumns(t, columnsWarningStory(false, false))
	warning := f.produceWarning(t)
	rest := f.checkWarningSplit(t, warning)
	p := f.program(t, warning)
	pair := p.pairs[0]
	control := f.directWarning(t, warning, warningTracks(true)[0])
	width := control.ref.width
	req := content.FitRequest{Width: width, Complete: true}
	probe := &substituteWarning{TwoColumns: pair.binding.Callback.(TwoColumns)}
	pair.binding.Callback = probe
	e := openDocumentColumns(t, pair)
	retry := func(t *testing.T) compose.Box {
		t.Helper()
		probe.substitute = compose.Content{}
		w, err := p.measure(t.Context(), e, width)
		if err != nil || w != warningColumnBounds() {
			t.Fatal("failed to retry measurement", w, err)
		}
		row := f.selectedColumns(t, p.complete(t, e, width))
		f.checkWarningRow(t, row, control)
		return row
	}
	reject := func(t *testing.T, execution *compose.Execution, cause error) {
		t.Helper()
		w, err := p.measure(t.Context(), execution, width)
		if w != (layout.IntrinsicWidths{}) {
			t.Fatal("failed measurement published bounds", w)
		}
		checkWarningFailure(t, pair, err, cause, content.StageMeasurement)
		all, err := p.fit(t.Context(), execution, req)
		if all != nil {
			t.Fatal("failed layout published a selection")
		}
		checkWarningFailure(t, pair, err, cause, content.StageFitting)
	}

	// Same visible marker and inputs, different capability. Registering
	// the direct execution here would also reenter the active session.
	other, err := f.arrange(warning)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		execution *compose.Execution
		want      error
	}{
		{"missing formatter", openDocumentColumns(t), layout.ErrInvalidCapability},
		{"different binding", openDocumentColumns(t, other), layout.ErrInvalidCapability},
		{"active document service", f.open(t, pair), content.ErrSessionBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := f.counts()
			probe.measure, probe.layouts = nil, nil
			reject(t, tc.execution, tc.want)
			if probe.measure != nil || probe.layouts != nil {
				t.Fatal("invalid binding reached the formatter")
			}
			f.checkCalls(t, "rejected execution", before)
			retry(t)
		})
	}

	items, err := warning.Items()
	if err != nil {
		t.Fatal(err)
	}
	heading, err := items[0].Content()
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := f.host.arguments()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		replacement compose.Content
		bindError   error
	}{
		{"raw section", f.section.block, content.ErrInvalidPreparation},
		{"heading alone", heading, compose.ErrUnadmittedContent},
		{"P2 alone", f.paragraphs[1], compose.ErrUnadmittedContent},
		{"P2 remainder", rest, compose.ErrUnadmittedContent},
		{"fresh extraction", fresh[0], content.ErrInvalidPreparation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := f.counts()
			wrong, err := f.arrange(tc.replacement)
			if err != nil {
				t.Fatal(err)
			}
			in, err := wrong.binding.Container.BindInterior(f.host.block)
			if in.Valid() {
				t.Fatal("invalid input published a binding")
			}
			checkColumnFailure(t, wrong, err, tc.bindError)
			f.checkCalls(t, "failed binding", before)

			probe.substitute = tc.replacement
			reject(t, e, compose.ErrUnadmittedContent)
			before.measures += 5
			before.fits += 5
			f.checkCalls(t, "ignored substitution error", before)
			if !errors.Is(probe.measure.Check(), compose.ErrExpiredInvocation) || !errors.Is(probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("failed callback retained its services")
			}
			retry(t)
		})
	}

	stale := retry(t).Children()[0].Box
	saved := probe.layouts
	for _, tc := range []struct {
		name string
		want error
	}{
		{"expired view", compose.ErrExpiredInvocation},
		{"earlier warning", content.ErrIncompleteComposition},
		{"cancel after layout", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			bad := pair
			bad.binding.Callback = compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				row, err := probe.Compose(r)
				if err != nil {
					return compose.Box{}, err
				}
				switch tc.want {
				case compose.ErrExpiredInvocation:
					return saved.Layout(r.Items[0], compose.LayoutRequest{Width: control.ref.track})
				case content.ErrIncompleteComposition:
					parts := row.Children()
					return compose.HBox(stale, parts[1].Box, parts[2].Box)
				default:
					cancel()
					return row, nil
				}
			})
			all, err := p.fit(ctx, openDocumentColumns(t, bad), req)
			if all != nil {
				t.Fatal("failed invocation published a row")
			}
			checkWarningFailure(t, pair, err, tc.want, content.StageFitting)
			if !errors.Is(probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("view remained live after failure")
			}
			retry(t)
		})
	}
}
