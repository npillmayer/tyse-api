package compose_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func checkTrialSlot(t *testing.T, err error, op string, want int) *layout.ExtensionError {
	t.Helper()
	var failure *layout.ExtensionError
	if !errors.As(err, &failure) || failure.Op != op {
		t.Fatalf("want %s failure, got %v", op, err)
	}
	if got, ok := compose.TrialSlot(failure); got != want || ok != (want >= 0) {
		t.Fatalf("TrialSlot = (%d, %t), want (%d, %t) for %v", got, ok, want, want >= 0, err)
	}
	return failure
}

func TestTrialSlotMeasurement(t *testing.T) {
	x := newArrangementTrial(t)
	cause := errors.New("measurement failed")
	backend := &intrinsicCells{cellBackend: x.backend, hook: func(context.Context, content.InlineMeasureRequest) error {
		return cause
	}}
	var wrapped error
	e := x.execution(t, hookFormatter{measure: func(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
		// Editing the callback's copy cannot change the admitted ordinal.
		r.Items[0], r.Items[1] = r.Items[1], r.Items[0]
		w, err := r.Services.Intrinsic(r.Items[0], compose.IntrinsicRequest{Width: r.Width})
		if err != nil {
			wrapped = fmt.Errorf("measuring right column: %w", err)
			return w, wrapped
		}
		return w, nil
	}}, compose.ExecutionConfig{})
	measure := func() error {
		_, err := x.fitter.MeasureIntrinsic(t.Context(), x.prepared, x.session, content.IntrinsicRequest{Width: 60, Containers: e}, backend)
		return err
	}
	err := measure()
	failure := checkTrialSlot(t, err, "intrinsic", 1)
	if !errors.Is(err, cause) || !errors.Is(err, wrapped) || failure.Err.Error() != wrapped.Error() {
		t.Fatal("lost measurement cause or changed callback text", err)
	}
	other, err := layout.NewCapability(x.container.Capability().Name())
	if err != nil {
		t.Fatal(err)
	}
	foreign := &layout.ExtensionError{Capability: other, Op: failure.Op, Err: failure.Err}
	checkTrialSlot(t, foreign, "intrinsic", -1)
	if slot, ok := compose.TrialSlot(nil); ok || slot != -1 {
		t.Fatal("nil failure has a slot", slot)
	}
	backend.hook = nil
	if err := measure(); err != nil {
		t.Fatal("retry", err)
	}
}

func TestTrialSlotFirstFailure(t *testing.T) {
	x := newArrangementTrial(t)
	cause := errors.New("layout failed")
	callback := errors.New("formatter failed")
	x.backend.before = func(content.GroupFitRequest) error { return cause }
	e := x.execution(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		_, err := r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: 20})
		if !errors.Is(err, cause) {
			t.Fatal("first layout", err)
		}
		if _, err := r.Services.Intrinsic(r.Items[0], compose.IntrinsicRequest{Width: 20}); !errors.Is(err, cause) {
			t.Fatal("second access lost the first error", err)
		}
		return compose.Box{}, callback
	}), compose.ExecutionConfig{})
	err := x.fit(t, e)
	if !errors.Is(err, cause) || !errors.Is(err, callback) {
		t.Fatal("missing service or callback error", err)
	}
	checkTrialSlot(t, err, "compose", 1)
}

func TestTrialSlotIsolation(t *testing.T) {
	x := newArrangementTrial(t)
	var report error
	e := x.execution(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		row, err := twoColumns(r)
		if err != nil {
			return compose.Box{}, err
		}
		return row, report
	}), compose.ExecutionConfig{})
	x.backend.before = func(content.GroupFitRequest) error { return context.Canceled }
	first := x.fit(t, e)
	failure := checkTrialSlot(t, first, "compose", 0)
	x.backend.before = nil
	if err := x.fit(t, e); err != nil {
		t.Fatal("retry", err)
	}
	// A callback may report an earlier trial alongside its own error.
	// Neither the old slot nor the last successful access belongs to it.
	report = errors.Join(errors.New("layout slot 1"), first)
	checkTrialSlot(t, x.fit(t, e), "compose", -1)
	// Even the direct cause can be returned on a later invocation.
	report = failure.Err
	err := x.fit(t, e)
	if !errors.Is(err, report) || !errors.Is(err, context.Canceled) {
		t.Fatal("lost the returned cause", err)
	}
	checkTrialSlot(t, err, "compose", -1)
}

func TestTrialSlotEarlierServiceFailure(t *testing.T) {
	x := newArrangementTrial(t)
	var service compose.LayoutServices
	e := x.execution(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		service = r.Services
		return twoColumns(r)
	}), compose.ExecutionConfig{})
	cause := errors.New("backend failed after reentry")
	x.backend.before = func(content.GroupFitRequest) error {
		if err := service.Check(); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("reentered busy service", err)
		}
		return cause
	}
	err := x.fit(t, e)
	if !errors.Is(err, compose.ErrServiceBusy) || !errors.Is(err, cause) {
		t.Fatal("missing reentry or backend failure", err)
	}
	checkTrialSlot(t, err, "compose", -1)
}

func TestTrialSlotDirectComposition(t *testing.T) {
	x := newArrangementTrial(t)
	e := x.execution(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		return r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: -1})
	}), compose.ExecutionConfig{Services: []*compose.LayoutService{x.service}})
	_, err := e.Compose(t.Context(), x.container, layout.ContainerRequest{Width: 60})
	if !errors.Is(err, compose.ErrInvalidRequest) {
		t.Fatal("direct layout", err)
	}
	checkTrialSlot(t, err, "compose", -1)
}
