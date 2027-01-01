package extensions

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/signature"
)

func TestNoFormatter(t *testing.T) {
	for _, html := range []string{"<p>Text</p>", section, `<aside data-call><p>A</p><p>B</p></aside>`} {
		j := prepareJob(t, html)
		b := j.bind(t)
		if b.Containers() != nil || b.sources != nil || len(b.Interiors) != len(j.calls) || len(j.log.events) != len(j.calls) {
			t.Fatalf("unexpected bindings for %q: %+v", html, b)
		}
		if err := b.Close(); err != nil || j.s.Check(j.p) != nil {
			t.Fatalf("close: %v", err)
		}
	}
}

func TestLateBindingFailure(t *testing.T) {
	j := prepareJob(t, section+panel("<p>Valid</p>")+panel("<p>A</p><div>Text<p>B</p></div>"))
	b, err := j.Bind(t.Context(), j.p, j.s, j.backend)
	j.failed(t, b, err)
	var at *CallError
	var child *content.InteriorChildError
	if !errors.As(err, &at) || at.Source != j.calls[2].host || at.Op != "bind" || at.Slot != 1 ||
		!errors.Is(err, layout.ErrUnsupportedCapability) || !errors.As(err, &child) || child.Ordinal != 1 ||
		!strings.Contains(err.Error(), j.calls[2].children[1].Path) ||
		!slices.Equal(j.log.events, []string{"produce"}) {
		t.Fatalf("invalid last child: %v, %v", err, j.log.events)
	}
}

func TestInvalidFormatter(t *testing.T) {
	j := prepareJob(t, panel("<p>A</p>"))
	for _, bad := range []compose.ContainerFormatter{nil, (*stacker)(nil), compose.FormatterFunc(nil)} {
		j.log.onBuild = func() compose.ContainerFormatter { return bad }
		b, err := j.Bind(t.Context(), j.p, j.s, nil)
		j.failed(t, b, err)
		var at *CallError
		if !errors.Is(err, layout.ErrInvalidCapability) || !errors.As(err, &at) || at.Op != "bind" || at.Source != j.calls[0].host {
			t.Fatalf("nil callback: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	j.log.onBuild = func() compose.ContainerFormatter { cancel(); return new(stacker) }
	b, err := j.Bind(ctx, j.p, j.s, nil)
	j.failed(t, b, err)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	j.log.onBuild = nil
	_, hosts := j.stage(t)
	plan, err := stageBindings(t.Context(), hosts)
	if err != nil {
		t.Fatal(err)
	}
	// The native execution also rejects a missing callback at registration.
	callback := plan.formatters[0].Callback
	plan.formatters[0].Callback = nil
	b, err = plan.open(t.Context())
	j.failed(t, b, err)
	if !errors.Is(err, layout.ErrInvalidCapability) {
		t.Fatalf("missing registration callback: %v", err)
	}
	plan.formatters[0].Callback = callback
	plan.formatters = append(plan.formatters, plan.formatters[0])
	b, err = plan.open(t.Context())
	j.failed(t, b, err)
	if !errors.Is(err, layout.ErrInvalidCapability) {
		t.Fatalf("duplicate registration: %v", err)
	}
}

// Exercise the document path. The fitter already owns access to the
// session while measurement and layout callbacks borrow its services.
type trial struct {
	job
	Bindings
	main *content.Fitter
}

func (j job) trial(t *testing.T, b Bindings) trial {
	t.Helper()
	main, err := content.NewFitterWithInteriors(j.p, j.s, j.p.Document().Residual().Root, b.Interiors...)
	if err != nil {
		t.Fatal(err)
	}
	return trial{j, b, main}
}

func (r trial) fit(t *testing.T, w float32) ([]content.FitAlternative, error) {
	t.Helper()
	return content.Fit(t.Context(), r.p, r.s, r.main, content.FitRequest{Complete: true, Width: w, Containers: r.Containers()}, r.backend)
}

func (r trial) measure(t *testing.T, w float32) (layout.IntrinsicWidths, error) {
	t.Helper()
	return r.main.MeasureIntrinsic(t.Context(), r.p, r.s, content.IntrinsicRequest{Width: w, Containers: r.Containers()}, r.backend)
}

func (r trial) complete(t *testing.T, w float32) {
	t.Helper()
	all, err := r.fit(t, w)
	if err != nil || len(all) != 1 || !all[0].Complete() || !all[0].Progress() {
		t.Fatalf("complete fit at %g px: %d choices, %v", w, len(all), err)
	}
}

func TestFormatterDispatch(t *testing.T) {
	j := prepareJob(t, "<article data-call><p>First</p></article>"+panel(section+section)+panel("<p>Last</p>"))
	// Bind must use the original ranges without asking for the signature again.
	j.log.spec = signature.Spec{}
	b := j.bind(t)
	if len(b.Interiors) != 3 || b.Containers() == nil || len(j.log.built) != 2 || j.backend.measurements != 0 || j.backend.fits != 0 {
		t.Fatal("wrong number of bindings or eager layout")
	}
	r := j.trial(t, b)
	if _, err := r.measure(t, 556); err != nil {
		t.Fatal(err)
	}
	for i, f := range j.log.built {
		if f.measure == nil || !errors.Is(f.measure.Check(), compose.ErrExpiredInvocation) || len(f.offers) != 0 || len(f.items) != 2-i || f.slots.Count() != 2-i {
			t.Fatalf("measurement for occurrence %d: %+v", i, f)
		}
	}
	for _, width := range []float32{556, 836, 556} {
		r.complete(t, width)
	}
	if !slices.Equal(j.log.events, []string{"produce", "produce", "produce", "construct", "construct"}) ||
		!slices.Equal(j.log.produced, []content.SourceRef{j.calls[0].host, j.calls[2].host, j.calls[3].host}) ||
		j.backend.measurements == 0 || j.backend.fits == 0 {
		t.Fatalf("unexpected callbacks: %v", j.log.events)
	}
	for i, f := range j.log.built {
		if !errors.Is(f.layout.Check(), compose.ErrExpiredInvocation) || !slices.Equal(f.offers, []float32{556, 836, 556}) {
			t.Fatalf("layout for occurrence %d: %v", i, f.offers)
		}
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if all, err := r.fit(t, 556); all != nil || !errors.Is(err, compose.ErrClosedService) || j.s.Check(j.p) != nil {
		t.Fatalf("formatter must close before session: %v", err)
	}
}

func TestUnprefixedGroup(t *testing.T) {
	j := prepareJob(t, panel(`<p>A</p><aside data-call><p>B</p><p>C</p><p>D</p></aside><p>E</p>`))
	if len(j.Prefixes()) != 0 {
		t.Fatal("unexpected prefix")
	}
	j.trial(t, j.bind(t)).complete(t, 556)
	items := j.log.built[0].items
	if len(items) != 3 || items[1].Producer().Name() != "group" {
		t.Fatal("missing nested group")
	}
	parts, err := items[1].Items()
	if err != nil || len(parts) != 3 {
		t.Fatalf("expected all three inputs: %v", err)
	}
}

func repeatedPanelTrial(t *testing.T) (trial, stagedCall) {
	t.Helper()
	pair := panel(section + section)
	j := prepareJob(t, pair+pair)
	_, hosts := j.stage(t)
	plan, err := stageBindings(t.Context(), hosts)
	if err != nil {
		t.Fatal(err)
	}
	// The second panel in the source is first in the executor. Both
	// have the same name, the same contents and the same factory.
	slices.Reverse(plan.formatters)
	b, err := plan.open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	return j.trial(t, b), hosts[1]
}

func TestTrialError(t *testing.T) {
	r, host := repeatedPanelTrial(t)
	second := r.log.built[1]
	for _, cause := range []error{compose.ErrInvalidRequest, content.ErrIncompleteComposition, content.ErrOverlappingContent} {
		second.fault = cause
		all, err := r.fit(t, 556)
		var at *CallError
		var inner *layout.ExtensionError
		if all != nil || !errors.As(r.TrialError(err), &at) || at.Source != host.decl.host || at.Name != "panel" || at.Slot != -1 ||
			!errors.As(at, &inner) || at.Op != inner.Op || !errors.Is(at, cause) || !errors.Is(at, err) ||
			!errors.Is(second.layout.Check(), compose.ErrExpiredInvocation) {
			t.Fatalf("expected %v at second host: %v", cause, err)
		}
		second.fault = nil
		r.complete(t, 556)
	}
	other, err := layout.NewCapability("panel")
	if err != nil {
		t.Fatal(err)
	}
	foreign := &layout.ExtensionError{Capability: other, Op: "compose", Err: compose.ErrInvalidRequest}
	if r.TrialError(foreign) != foreign || r.TrialError(context.Canceled) != context.Canceled || r.TrialError(nil) != nil {
		t.Fatal("unrelated failure attributed to a panel")
	}
}

func TestTrialErrorSlot(t *testing.T) {
	r, host := repeatedPanelTrial(t)
	other := r.bind(t) // Same document and sources, fresh capabilities.
	cause := errors.New("heading failed")
	cleanup := errors.New("cleanup failed")
	for _, tc := range []struct {
		op   string
		slot int
	}{
		{"intrinsic", 1},
		{"compose", 0},
	} {
		t.Run(tc.op, func(t *testing.T) {
			// A heading inside a produced sequence belongs to the whole
			// direct child in the enclosing formatter's original slot.
			item, _ := host.items[tc.slot].Info()
			heading, ok := r.p.Prefix(item.Root)
			if !ok {
				t.Fatal("missing prepared heading")
			}
			r.backend.faultOwner, r.backend.fault = heading.Root(), cause
			var err error
			if tc.op == "intrinsic" {
				var widths layout.IntrinsicWidths
				widths, err = r.measure(t, 556)
				if widths != (layout.IntrinsicWidths{}) {
					t.Fatal("failed measurement returned widths", widths)
				}
			} else {
				var all []content.FitAlternative
				all, err = r.fit(t, 556)
				if all != nil {
					t.Fatal("failed layout returned alternatives")
				}
			}
			r.backend.fault = nil
			joined := errors.Join(err, cleanup)
			var at *CallError
			var inner *layout.ExtensionError
			located := r.TrialError(joined)
			if !errors.As(located, &at) || at.Source != host.decl.host || at.Name != "panel" || at.Op != tc.op || at.Attribute != "" {
				t.Fatalf("want %s failure in second panel, got %v", tc.op, located)
			}
			if at.Slot != tc.slot {
				t.Fatalf("got slot %d, want %d", at.Slot, tc.slot)
			}
			if at.Err != joined || !errors.As(at, &inner) || !errors.Is(at, cause) || !errors.Is(at, cleanup) {
				t.Fatal("lost original trial or cleanup error", at)
			}
			if other.TrialError(joined) != joined {
				t.Fatal("another binding claimed this failure")
			}
			if _, err := r.measure(t, 556); err != nil {
				t.Fatal("measurement retry", err)
			}
			r.complete(t, 556)
		})
	}
}

func TestSetupError(t *testing.T) {
	html := panel("<p>First</p>") + panel(`<p>L</p><section data-call><p>Before</p><p style="break-before:page">R</p></section>`)
	j := prepareJob(t, html)
	b := j.bind(t)
	doc := j.p.Document()
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		t.Fatal(err)
	}
	const sheet = `<body><template id="sheet" data-type="page"><div style="width:900px;height:720px"><div style="position:fixed;flow-from:main;width:412px;height:480px;left:13px;top:23px"></div></div></template></body>`
	catalog, err := template.Load(strings.NewReader(sheet), template.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pagelayout.NewPagination(pagelayout.PaginationConfig{Plan: plan, Catalog: catalog, Prepared: j.p, Session: j.s, Fitter: j.backend, Interiors: b.Interiors, Containers: b.Containers()})
	var at *CallError
	var detail *content.PreparationError
	if !errors.As(j.SetupError(doc, err), &at) || at.Source != j.calls[1].host || at.Name != "panel" || at.Slot != 1 || at.Op != "validate" ||
		!errors.Is(at, err) || !errors.As(at, &detail) || !errors.Is(at, layout.ErrUnsupportedFit) || j.backend.fits != 0 {
		t.Fatalf("expected a forced break in the second panel's last slot: %v", err)
	}
	other, _ := observe(t, html)
	if j.SetupError(other, err) != err || j.SetupError(doc, context.Canceled) != context.Canceled || j.SetupError(doc, nil) != nil {
		t.Fatal("unrelated setup failure attributed to a panel")
	}
}
