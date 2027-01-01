package compose_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

const arrangementSection = "<section><div>AB</div><div>CD</div></section>"

func arrangementContainer(t *testing.T, items ...compose.Content) compose.Container {
	t.Helper()
	c, err := compose.NewContainer("columns", items...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestArrangementBinding(t *testing.T) {
	f := newFixture(t, arrangementSection+arrangementSection)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	c := arrangementContainer(t, args...)
	panel, err := compose.NewContainerContent(c, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	info, _ := host.Info()
	again, err := compose.NewContent(f.prepared, info.Root)
	if err != nil {
		t.Fatal(err)
	}
	sibling := childContent(t, f.whole, 1)
	partial := fill(t, f.service, args[0], 10, 10).Rest()
	rest := fill(t, f.service, host, 20, 10).Rest()
	exhausted := fill(t, f.service, host, 20, 20).Rest()
	if partial.Empty() || rest.Empty() || !exhausted.Empty() {
		t.Fatal("expected a partial child, continued host and exhausted host")
	}
	if _, err := compose.NewContainer("empty", exhausted); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal(err)
	}
	calls := f.backend.calls
	for _, tc := range []struct {
		name      string
		container compose.Container
		host      compose.Content
		want      error
	}{
		{"zero container", compose.Container{}, host, layout.ErrInvalidCapability},
		{"zero host", c, compose.Content{}, compose.ErrInvalidContent},
		{"rewrapped host", c, again, compose.ErrUnadmittedContent},
		{"another extraction", c, childContent(t, f.whole, 0), compose.ErrUnadmittedContent},
		{"sibling", c, sibling, compose.ErrUnadmittedContent},
		{"exhausted", c, exhausted, compose.ErrInvalidContent},
		{"continued", arrangementContainer(t, sequenceInputs(t, rest)...), rest, compose.ErrInvalidContent},
		{"partial child", arrangementContainer(t, partial, args[1]), host, compose.ErrUnadmittedContent},
		{"panel", arrangementContainer(t, sequenceInputs(t, panel)...), host, compose.ErrUnadmittedContent},
		{"swapped", arrangementContainer(t, args[1], args[0]), host, compose.ErrUnadmittedContent},
		{"missing", arrangementContainer(t, args[0]), host, compose.ErrUnadmittedContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, err := tc.container.BindInterior(tc.host)
			var ext *layout.ExtensionError
			var detail *compose.Error
			src, _ := tc.host.Info()
			if in.Valid() || !errors.Is(err, tc.want) || !errors.As(err, &ext) || ext.Capability != tc.container.Capability() || !errors.As(err, &detail) || detail.Root != src.Root {
				t.Fatalf("expected a located %v, got %v", tc.want, err)
			}
		})
	}
	if err := errors.Join(f.service.Close(), f.session.Close()); err != nil {
		t.Fatal(err)
	}
	if in, err := c.BindInterior(host); err != nil || !in.Valid() || f.backend.calls != calls {
		t.Fatal("binding required a live session or ran layout", err)
	}
}

type arrangementTrial struct {
	fixture
	host      compose.Content
	items     []compose.Content
	container compose.Container
	fitter    *content.Fitter
}

func newArrangementTrial(t *testing.T) arrangementTrial {
	t.Helper()
	f := newFixture(t, arrangementSection)
	host := childContent(t, f.whole, 0)
	items := sequenceInputs(t, host)
	c := arrangementContainer(t, items...)
	in, err := c.BindInterior(host)
	if err != nil {
		t.Fatal(err)
	}
	fitter, err := content.NewFitterWithInteriors(f.prepared, f.session, f.doc.Residual().Root, in)
	if err != nil {
		t.Fatal(err)
	}
	return arrangementTrial{f, host, items, c, fitter}
}

func (x arrangementTrial) execution(t *testing.T, cb compose.ContainerFormatter, cfg compose.ExecutionConfig) *compose.Execution {
	t.Helper()
	cfg.Formatters = append(cfg.Formatters, compose.FormatterBinding{Container: x.container, Callback: cb})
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

func (x arrangementTrial) fit(t *testing.T, e *compose.Execution) error {
	t.Helper()
	all, err := content.Fit(t.Context(), x.prepared, x.session, x.fitter, content.FitRequest{Width: 60, Complete: true, Containers: e}, x.backend)
	if err != nil {
		var ext *layout.ExtensionError
		if all != nil || !errors.As(err, &ext) || ext.Capability != x.container.Capability() {
			t.Fatal("failed fit published output or lost its capability", err)
		}
		return err
	}
	if len(all) != 1 || !all[0].Complete() || len(all[0].Fragment().SelectedRoot().Children()[0].Interior().Children()) != 2 {
		t.Fatal("expected one complete row")
	}
	return nil
}

func TestArrangementExecution(t *testing.T) {
	x := newArrangementTrial(t)
	var measure compose.MeasurementServices
	var layouts compose.LayoutServices
	check := func(items []compose.Content) {
		t.Helper()
		if !slices.Equal(items, x.items) || !errors.Is(x.session.Check(x.prepared), content.ErrSessionBusy) {
			t.Fatal("wrong arguments or missing parent reservation")
		}
	}
	cb := hookFormatter{
		measure: func(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
			check(r.Items)
			measure = r.Services
			if _, ok := measure.(compose.LayoutServices); ok {
				t.Fatal("measurement granted layout access")
			}
			defer clear(r.Items)
			return r.Services.Intrinsic(r.Items[1], compose.IntrinsicRequest{Width: r.Width})
		},
		compose: func(r compose.ComposeRequest) (compose.Box, error) {
			check(r.Items)
			layouts = r.Services
			defer clear(r.Items)
			if _, err := layouts.Intrinsic(r.Items[0], compose.IntrinsicRequest{Width: r.ContentWidth}); err != nil {
				return compose.Box{}, err
			}
			return twoColumns(r)
		},
	}
	busy := x.execution(t, cb, compose.ExecutionConfig{Services: []*compose.LayoutService{x.service}})
	measureHost := func(e *compose.Execution) (layout.IntrinsicWidths, error) {
		return x.fitter.MeasureIntrinsic(t.Context(), x.prepared, x.session, content.IntrinsicRequest{Width: 60, Containers: e}, x.backend)
	}
	if w, err := measureHost(busy); !errors.Is(err, content.ErrSessionBusy) || w != (layout.IntrinsicWidths{}) || measure != nil {
		t.Fatal("entered busy measurement", err)
	}
	if err := x.fit(t, busy); !errors.Is(err, content.ErrSessionBusy) || layouts != nil {
		t.Fatal("entered busy layout", err)
	}

	e := x.execution(t, cb, compose.ExecutionConfig{})
	for range 2 {
		w, err := measureHost(e)
		if err != nil || w != (layout.IntrinsicWidths{MinContent: 10, MaxContent: 100}) || !errors.Is(measure.Check(), compose.ErrExpiredInvocation) {
			t.Fatal(w, err)
		}
		if err := x.fit(t, e); err != nil || !errors.Is(layouts.Check(), compose.ErrExpiredInvocation) {
			t.Fatal(err)
		}
	}
	if _, err := e.Compose(t.Context(), x.container, layout.ContainerRequest{Width: 60}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("direct composition inherited borrowed access", err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := x.fit(t, e); !errors.Is(err, compose.ErrClosedService) {
		t.Fatal(err)
	}
}

// The native binding can be made without the facade. Reuse the key on a
// different, identical-looking host. Both operations must check the actual
// ordered native inputs before any application code runs.
func TestArrangementExecutionMismatch(t *testing.T) {
	f := newFixture(t, arrangementSection+arrangementSection)
	first, second := childContent(t, f.whole, 0), childContent(t, f.whole, 1)
	c := arrangementContainer(t, sequenceInputs(t, first)...)
	input := func(v compose.Content) content.PreparedInput {
		t.Helper()
		info, _ := v.Info()
		in, err := content.NewPreparedInput(f.prepared, info.Root, content.FitContinuation{})
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	children := sequenceInputs(t, second)
	in, err := content.BindArrangement(input(second), c.Capability(), input(children[0]), input(children[1]))
	if err != nil {
		t.Fatal(err)
	}
	fitter, err := content.NewFitterWithInteriors(f.prepared, f.session, f.doc.Residual().Root, in)
	if err != nil {
		t.Fatal(err)
	}
	x := arrangementTrial{fixture: f, container: c, fitter: fitter}
	x.rejectMismatch(t)
}

func (x arrangementTrial) rejectMismatch(t *testing.T) {
	t.Helper()
	e := x.execution(t, hookFormatter{
		measure: func(compose.MeasureRequest) (layout.IntrinsicWidths, error) {
			t.Fatal("mismatched inputs reached measurement")
			return layout.IntrinsicWidths{}, nil
		},
		compose: func(compose.ComposeRequest) (compose.Box, error) {
			t.Fatal("mismatched inputs reached layout")
			return compose.Box{}, nil
		},
	}, compose.ExecutionConfig{})
	w, err := x.fitter.MeasureIntrinsic(t.Context(), x.prepared, x.session, content.IntrinsicRequest{Width: 60, Containers: e}, x.backend)
	if w != (layout.IntrinsicWidths{}) || !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal(w, err)
	}
	if err := x.fit(t, e); !errors.Is(err, content.ErrInvalidPreparation) {
		t.Fatal(err)
	}
}

// Two productions of the same section share the source, slot, preparation
// and producer capability. Only the exact checked sequence can match.
func TestArrangementSequenceIdentity(t *testing.T) {
	x := newSequenceChildTrial(t)
	production, producer := x.execution(t, 4, childOpening)
	produce := func() compose.Content {
		t.Helper()
		w, err := production.ProduceSequenceChild(t.Context(), x.child, producer)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	warning, other := produce(), produce()
	if err := production.Close(); err != nil {
		t.Fatal(err)
	}
	left := childContent(t, x.panel, 0)
	c := arrangementContainer(t, left, warning)
	native := func(v compose.Content) content.PreparedInput {
		t.Helper()
		in, err := exportPreparedInput(t, x.service, v)
		if err != nil {
			t.Fatal(err)
		}
		return in
	}
	open := func(in content.PreparedInterior, err error) arrangementTrial {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		f, err := content.NewFitterWithInteriors(x.prepared, x.session, x.doc.Residual().Root, in)
		if err != nil {
			t.Fatal(err)
		}
		return arrangementTrial{fixture: x.fixture, container: c, fitter: f}
	}
	panel, first := native(x.panel), native(left)
	wrong := open(content.BindArrangement(panel, c.Capability(), first, native(other)))
	wrong.rejectMismatch(t)
	if x.backend.calls != 0 {
		t.Fatal("mismatched dispatch reached the fitting backend")
	}

	bound := open(c.BindInterior(x.panel))
	exported := open(content.BindArrangement(panel, c.Capability(), first, native(warning)))
	e := bound.execution(t, compose.FormatterFunc(twoColumns), compose.ExecutionConfig{})
	for _, trial := range []arrangementTrial{bound, exported} {
		if err := trial.fit(t, e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArrangementExecutionScope(t *testing.T) {
	x := newArrangementTrial(t)
	descendant := childContent(t, x.items[0], 0)
	nested := arrangementContainer(t, x.items...)
	q := layout.ContainerRequest{Width: 60}
	good := x.execution(t, compose.FormatterFunc(twoColumns), compose.ExecutionConfig{})
	for _, tc := range []struct {
		name string
		want error
		slot int
		call func(compose.ComposeRequest) error
	}{
		{"layout descendant", compose.ErrUnadmittedContent, -1, func(r compose.ComposeRequest) error {
			_, err := r.Services.Layout(descendant, compose.LayoutRequest{Width: 20})
			return err
		}},
		{"measure descendant", compose.ErrUnadmittedContent, -1, func(r compose.ComposeRequest) error {
			_, err := r.Services.Intrinsic(descendant, compose.IntrinsicRequest{Width: 20})
			return err
		}},
		{"compose nested", layout.ErrUnsupportedCapability, -1, func(r compose.ComposeRequest) error {
			_, err := r.Services.Compose(nested, q)
			return err
		}},
		{"measure nested", layout.ErrUnsupportedCapability, -1, func(r compose.ComposeRequest) error {
			_, err := r.Services.MeasureContainer(nested, q)
			return err
		}},
		{"recursive", layout.ErrExtensionCycle, -1, func(r compose.ComposeRequest) error {
			_, err := r.Services.Compose(x.container, q)
			return err
		}},
		{"step cap", layout.ErrFitLimit, 0, func(r compose.ComposeRequest) error {
			_, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: 20, MaxSteps: 1})
			return err
		}},
		{"negative width", compose.ErrInvalidRequest, 1, func(r compose.ComposeRequest) error {
			_, err := r.Services.Intrinsic(r.Items[1], compose.IntrinsicRequest{Width: -1})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := x.execution(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				row, err := twoColumns(r)
				if err != nil {
					return compose.Box{}, err
				}
				if err := tc.call(r); !errors.Is(err, tc.want) {
					t.Fatalf("want %v, got %v", tc.want, err)
				}
				return row, nil // Deliberately ignore the service failure.
			}), compose.ExecutionConfig{Formatters: []compose.FormatterBinding{{Container: nested, Callback: hookFormatter{}}}})
			err := x.fit(t, e)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			checkTrialSlot(t, err, "compose", tc.slot)
			if err := x.fit(t, good); err != nil {
				t.Fatal(err)
			}
		})
	}
	// With one unit, the first Layout call fails before input admission.
	early := x.execution(t, compose.FormatterFunc(twoColumns), compose.ExecutionConfig{MaxWork: 1})
	err := x.fit(t, early)
	if !errors.Is(err, layout.ErrWorkLimit) {
		t.Fatal(err)
	}
	checkTrialSlot(t, err, "compose", -1)
	// The invocation and two Layout calls would cost only three units
	// if the child fitter did not inherit this execution's budget.
	limited := x.execution(t, compose.FormatterFunc(twoColumns), compose.ExecutionConfig{MaxWork: 3})
	err = x.fit(t, limited)
	if !errors.Is(err, layout.ErrWorkLimit) {
		t.Fatal(err)
	}
	checkTrialSlot(t, err, "compose", 0)
	if err := x.fit(t, good); err != nil {
		t.Fatal(err)
	}
}
