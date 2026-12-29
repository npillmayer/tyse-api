package integration_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func checkColumnFailure(t *testing.T, pair arrangement, err, cause error) {
	t.Helper()
	var ext *layout.ExtensionError
	if !errors.As(err, &ext) || ext.Capability != pair.binding.Container.Capability() || !errors.Is(ext.Err, cause) {
		t.Fatalf("expected this formatter's capability and cause %v, got %v", cause, err)
	}
}

// Drain the unused part of a reference trial's outer budget. The cost
// includes charges from the formatter, its children and any enclosing fit.
func measuredWork(t *testing.T, ctx context.Context, budget uint64) uint64 {
	t.Helper()
	for cost := budget; cost > 0; cost-- {
		if err := layout.ChargeWork(ctx); errors.Is(err, layout.ErrWorkLimit) {
			return cost
		} else if err != nil {
			t.Fatal(err)
		}
	}
	return 0
}

func TestColumnsFailures(t *testing.T) {
	t.Run("coverage", checkColumnsCoverage)
	t.Run("work limit", checkColumnsWorkLimit)

	cause := errors.New("columns stopped after L")
	for _, tc := range []struct {
		name string
		want error
	}{
		{"callback", cause},
		{"cancel between children", context.Canceled},
		{"reserved service", compose.ErrServiceBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := prepareColumns(t)
			controls := f.direct(t, 200)
			normal := TwoColumns{Gap: 12}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var saved compose.LayoutServices
			req := compose.LayoutRequest{Width: 200}
			pair := f.declare(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				if saved != nil {
					if !errors.Is(saved.Check(), compose.ErrExpiredInvocation) {
						t.Fatal("retry revived the previous invocation")
					}
					return normal.Compose(r)
				}
				saved = r.Services
				left, err := r.Services.Layout(r.Items[0], req)
				if err != nil {
					return compose.Box{}, err
				}
				switch tc.want {
				case context.Canceled:
					cancel()
					return r.Services.Layout(r.Items[1], req)
				case compose.ErrServiceBusy:
					sel, err := f.service.Layout(r.Context, r.Items[1], req)
					if sel.Valid() {
						t.Fatal("bypassed the reserved service")
					}
					return left, err
				default:
					return left, cause // even a valid partial result must be discarded
				}
			}))
			e := f.open(t, pair)
			before := f.counts()
			sel, err := e.Fill(ctx, pair.panel, compose.FillRequest{Width: 412, Height: 118, Policy: compose.MostProgress})
			if sel.Valid() || sel.Progress() || sel.Box().Valid() || sel.Rest().Valid() {
				t.Fatal("failed fill published a selection")
			}
			checkColumnFailure(t, pair, err, tc.want)
			if saved == nil || !errors.Is(saved.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("formatter service did not expire")
			}
			if box, err := saved.Layout(f.args[1], req); box.Valid() || !errors.Is(err, compose.ErrExpiredInvocation) {
				t.Fatalf("expired layout: %v", err)
			}
			before.fits++
			f.checkCalls(t, "failure after L", before)
			full := fillColumnPanel(t, e, pair.panel, 412, 118, true)
			panel, _ := pair.panel.Info()
			inside := columnInterior(t, full.Box(), panel.Block.SourceIdentity())
			f.sources.checkEqualRow(t, inside, 412, 12, controls)
		})
	}
}

// Obtain both current receipts before substituting a bad row. Use
// layout.HBox so the execution validates the returned coverage itself.
func checkColumnsCoverage(t *testing.T) {
	t.Helper()
	for _, tc := range []struct {
		name    string
		replace func(left, gap, stale compose.Box) (compose.Box, error)
		want    error
	}{
		{"missing R", func(l, _, _ compose.Box) (compose.Box, error) { return l, nil },
			&content.CompositionCoverageError{Input: 1}},
		{"repeated L", func(l, gap, _ compose.Box) (compose.Box, error) { return layout.HBox(l, gap, l) },
			&content.CoverageError{Path: []int{2}}},
		{"previous R", func(l, gap, stale compose.Box) (compose.Box, error) { return layout.HBox(l, gap, stale) },
			&content.CompositionCoverageError{Input: -1, Path: []int{2}}},
		{"unrelated replacement", func(l, gap, stale compose.Box) (compose.Box, error) {
			size, _ := stale.Info()
			blank, err := compose.EmptyBox(size.Width, size.Height)
			if err != nil {
				return compose.Box{}, err
			}
			return layout.HBox(l, gap, blank)
		}, &content.CompositionCoverageError{Input: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := prepareColumns(t)
			controls := f.direct(t, 200)
			normal := TwoColumns{Gap: 12}
			q := layout.ContainerRequest{Width: 412}
			var stale compose.Box
			pair := f.declare(t, compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				row, err := normal.Compose(r)
				if err != nil || !stale.Valid() {
					return row, err
				}
				p := row.Children()
				return tc.replace(p[0].Box, p[1].Box, stale)
			}))
			e := f.open(t, pair)
			success := func() compose.Box {
				t.Helper()
				row, err := e.Compose(t.Context(), pair.binding.Container, q)
				if err != nil {
					t.Fatal(err)
				}
				f.sources.checkEqualRow(t, row, 412, 12, controls)
				return row
			}
			stale = success().Children()[2].Box
			box, err := e.Compose(t.Context(), pair.binding.Container, q)
			stale = compose.Box{}
			if box.Valid() {
				t.Fatal("invalid composition published a box")
			}
			checkColumnFailure(t, pair, err, errors.Unwrap(tc.want))
			switch want := tc.want.(type) {
			case *content.CoverageError:
				var overlap *content.CoverageError
				if !errors.As(err, &overlap) || !slices.Equal(overlap.Path, want.Path) {
					t.Fatalf("expected overlap at the second L, got %v", err)
				}
			case *content.CompositionCoverageError:
				var missing *content.CompositionCoverageError
				if !errors.As(err, &missing) || missing.Input != want.Input || !slices.Equal(missing.Path, want.Path) {
					t.Fatalf("expected %v, got %v", want, err)
				}
			}
			success()
		})
	}
}

func checkColumnsWorkLimit(t *testing.T) {
	t.Helper()
	f := prepareColumns(t)
	controls := f.direct(t, 200)
	normal := TwoColumns{Gap: 12}
	q := layout.ContainerRequest{Width: 412}
	pair := f.declare(t, normal)
	e := f.open(t, pair)
	// Measure this trial's actual cost by spending the unused part of
	// a shared outer budget. The child fitters charge it as well.
	const budget = 256
	ctx := layout.WithWorkLimit(t.Context(), budget)
	row, err := e.Compose(ctx, pair.binding.Container, q)
	if err != nil {
		t.Fatal(err)
	}
	f.sources.checkEqualRow(t, row, 412, 12, controls)
	cost := measuredWork(t, ctx, budget)
	if cost <= 1 {
		t.Fatalf("expected a shared charge for both children, got %d", cost)
	}
	t.Logf("wide row cost %d work units", cost)
	row, err = e.Compose(layout.WithWorkLimit(t.Context(), cost-1), pair.binding.Container, q)
	if row.Valid() {
		t.Fatal("insufficient budget published a row")
	}
	checkColumnFailure(t, pair, err, layout.ErrWorkLimit)
	row, err = e.Compose(layout.WithWorkLimit(t.Context(), cost), pair.binding.Container, q)
	if err != nil {
		t.Fatal(err)
	}
	f.sources.checkEqualRow(t, row, 412, 12, controls)
}
