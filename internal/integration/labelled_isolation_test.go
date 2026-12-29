package integration_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Two identical texts in one preparation. At 330 px a 12 px gap leaves
// room for the word, while a 20 px gap forces the second occurrence to stack.
func labelledSiblings(t *testing.T) [2]columnOccurrence {
	t.Helper()
	m := labelledMaterial{"Requires", 700, labelledWord}
	second := strings.Replace(m.html(), `data-gap="12"`, `data-gap="20"`, 1)
	d := prepareObservedDocument(t, "labelled.html", authoredPrefix+m.html()+second+"</body>")
	groups := d.checkPreparation(t, []string{m.label, m.description, m.label, m.description})
	var out [2]columnOccurrence
	for i, gap := range []float32{12, 20} {
		h, err := d.seen.preparedHost(d.run, i)
		if err != nil {
			t.Fatal(err)
		}
		pair, args, err := declareLabelled(h)
		if err != nil {
			t.Fatal(err)
		}
		if err := pair.makePanel(); err != nil {
			t.Fatal(err)
		}
		info, _ := h.block.Info()
		local := groups[2*i : 2*i+2]
		sources := authoredHostSources(t, d.run, info.Root.SourceIdentity(), local, []string{"label", "description"})
		f := columnsFixture{columnHost{d, h, sources}, args, local}
		out[i] = columnOccurrence{f, pair, gap}
	}
	if out[0].pair.binding.Container.Capability() == out[1].pair.binding.Container.Capability() {
		t.Fatal("two labelled occurrences shared a capability")
	}
	return out
}

// Only this test probe keeps expired interfaces for negative checks.
// The actual formatter still measures and lays out its own two inputs.
type labelledScopeProbe struct {
	LabelledBlock
	measurement compose.MeasurementServices
	layouts     compose.LayoutServices
	foreign     compose.Content
	replace     func(compose.LayoutRequest) (compose.Box, error)
}

func (p *labelledScopeProbe) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	p.measurement = r.Services
	if p.foreign.Valid() {
		r.Items[1] = p.foreign
	}
	return p.LabelledBlock.Intrinsic(r)
}

func (p *labelledScopeProbe) Compose(r compose.ComposeRequest) (compose.Box, error) {
	p.layouts = r.Services
	if p.replace != nil {
		r.Services = labelledDescriptionService{r.Services, r.Items[1], p.replace}
	}
	return p.LabelledBlock.Compose(r)
}

// Interrupt only the description layout, after both measurements and the
// complete label. This exercises the real formatter's partial failure path.
type labelledDescriptionService struct {
	compose.LayoutServices
	description compose.Content
	replace     func(compose.LayoutRequest) (compose.Box, error)
}

func (s labelledDescriptionService) Layout(item compose.Content, q compose.LayoutRequest) (compose.Box, error) {
	if item == s.description {
		return s.replace(q)
	}
	return s.LayoutServices.Layout(item, q)
}

func checkLabelledFailure(t *testing.T, pair arrangement, sel compose.Selection, err, cause error) {
	t.Helper()
	if sel.Valid() || sel.Progress() || sel.Box().Valid() || sel.Rest().Valid() || !errors.Is(err, cause) {
		t.Fatalf("expected no selection and %v, got %+v, %v", cause, sel, err)
	}
	// The outer structural fit can also run out of work after Compose
	// has succeeded. Only errors inside the callback carry its capability.
	var ext *layout.ExtensionError
	if cause != layout.ErrWorkLimit || errors.As(err, &ext) {
		checkColumnFailure(t, pair, err, cause)
	}
}

func TestLabelledIsolation(t *testing.T) {
	t.Run("work-limit", checkLabelledWorkLimit)
	siblings := labelledSiblings(t)
	a, b := siblings[0], siblings[1]
	probe := &labelledScopeProbe{LabelledBlock: a.pair.binding.Callback.(LabelledBlock)}
	a.pair.binding.Callback = probe
	e := a.open(t, a.pair, b.pair)
	row := labelledTrial{330, 29.296875, true, [2]float32{76.640625, 241.359375}}
	stack := labelledTrial{330, 78.59375, false, [2]float32{330, 330}}
	left, bounds := row.controls(t, a.columnsFixture, a.gap)
	right, _ := stack.controls(t, b.columnsFixture, b.gap)
	fill := func(t *testing.T, o columnOccurrence, trial labelledTrial, controls [2]columnControl) compose.Box {
		t.Helper()
		sel := fillColumnPanel(t, e, o.pair.panel, trial.width, trial.height, true)
		panel, _ := o.pair.panel.Info()
		inside := columnInterior(t, sel.Box(), panel.Block.SourceIdentity())
		trial.check(t, o.sources, inside, o.gap, controls)
		return inside
	}
	first := fill(t, a, row, left)
	fill(t, b, stack, right)
	saved := probe.layouts
	stale := first.Children()[2].Box
	description := a.args[1]

	t.Run("capabilities", func(t *testing.T) {
		// In the shared execution the gap alone changes the arrangement.
		// A second execution binding only A cannot dispatch B by name.
		fill(t, a, row, left)
		fill(t, b, stack, right)
		onlyA := a.open(t, a.pair)
		before := a.counts()
		sel, err := onlyA.Fill(t.Context(), b.pair.panel, compose.FillRequest{
			Width: stack.width, Height: stack.height, Policy: compose.MostProgress,
		})
		checkLabelledFailure(t, b.pair, sel, err, layout.ErrInvalidCapability)
		a.checkCalls(t, "unbound second occurrence", before)
		fillColumnPanel(t, onlyA, a.pair.panel, row.width, row.height, true)
	})

	t.Run("measurement", func(t *testing.T) {
		c := a.pair.binding.Container
		q := layout.ContainerRequest{Width: row.width}
		probe.foreign = b.args[1]
		got, err := e.Intrinsic(t.Context(), c, q)
		if got != (layout.IntrinsicWidths{}) {
			t.Fatal("foreign description returned widths", got)
		}
		checkColumnFailure(t, a.pair, err, compose.ErrUnadmittedContent)
		expired := probe.measurement
		probe.foreign = compose.Content{}
		if got, err := e.Intrinsic(t.Context(), c, q); err != nil || got != bounds {
			t.Fatalf("measurement retry: %+v, %v, want %+v", got, err, bounds)
		}
		for _, s := range []compose.MeasurementServices{expired, probe.measurement, saved} {
			got, err := s.Intrinsic(description, compose.IntrinsicRequest{Width: row.width})
			if got != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrExpiredInvocation) {
				t.Fatalf("expired measurement returned %+v, %v", got, err)
			}
		}
	})

	for _, tc := range []struct {
		name  string
		cause error
	}{
		{"foreign-child", compose.ErrUnadmittedContent},
		{"expired-service", compose.ErrExpiredInvocation},
		{"previous-box", content.ErrIncompleteComposition},
		{"cancellation", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			probe.replace = func(q compose.LayoutRequest) (compose.Box, error) {
				switch tc.cause {
				case compose.ErrUnadmittedContent:
					return probe.layouts.Layout(b.args[1], q)
				case compose.ErrExpiredInvocation:
					return saved.Layout(description, q)
				case content.ErrIncompleteComposition:
					return stale, nil
				case context.Canceled:
					cancel()
					return probe.layouts.Layout(description, q)
				}
				t.Fatal("unknown description failure", tc.cause)
				return compose.Box{}, tc.cause
			}
			before := a.counts()
			sel, err := e.Fill(ctx, a.pair.panel, compose.FillRequest{Width: row.width, Height: row.height, Policy: compose.MostProgress})
			probe.replace = nil
			checkLabelledFailure(t, a.pair, sel, err, tc.cause)
			before.measures += 2
			before.fits++
			a.checkCalls(t, "interrupted description", before)
			if !errors.Is(probe.layouts.Check(), compose.ErrExpiredInvocation) {
				t.Fatal("failed invocation left its layout service live")
			}
			fill(t, b, stack, right)
			fill(t, a, row, left)
		})
	}
}

func checkLabelledWorkLimit(t *testing.T) {
	f, pair := (labelledMaterial{"Operating system", 700, labelledDescription}).declare(t)
	if err := pair.makePanel(); err != nil {
		t.Fatal(err)
	}
	e := f.open(t, pair)
	panel, _ := pair.panel.Info()
	origins := f.columnOrigins()
	q := compose.FillRequest{Width: 540, Height: 100, Policy: compose.MostProgress}
	complete := func(ctx context.Context) columnProof {
		t.Helper()
		sel, err := e.Fill(ctx, pair.panel, q)
		return origins.proof(t, completeColumnPanel(t, sel, err), panel.Block.SourceIdentity())
	}
	const budget = 512
	ctx := layout.WithWorkLimit(t.Context(), budget)
	want := complete(ctx)
	cost := measuredWork(t, ctx, budget)
	if cost <= 1 {
		t.Fatalf("expected a shared cost for the complete fit, got %d", cost)
	}
	t.Logf("wide labelled fit cost %d work units", cost)
	for _, limit := range []uint64{cost / 2, cost - 1} {
		sel, err := e.Fill(layout.WithWorkLimit(t.Context(), limit), pair.panel, q)
		checkLabelledFailure(t, pair, sel, err, layout.ErrWorkLimit)
		if !reflect.DeepEqual(complete(layout.WithWorkLimit(t.Context(), cost)), want) {
			t.Fatalf("retry at exact cost after limit %d changed the row", limit)
		}
	}
}
