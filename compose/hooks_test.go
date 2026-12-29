package compose_test

import (
	"context"
	"errors"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

type hookFormatter struct {
	compose func(compose.ComposeRequest) (compose.Box, error)
	measure func(compose.MeasureRequest) (layout.IntrinsicWidths, error)
}

func (f hookFormatter) Compose(r compose.ComposeRequest) (compose.Box, error) {
	return f.compose(r)
}
func (f hookFormatter) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	return f.measure(r)
}

func hookInputs(t *testing.T, texts ...string) (*compose.LayoutService, *cellBackend, []compose.Content) {
	t.Helper()
	b := &cellBackend{}
	s, err := compose.NewTextService(b, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var inputs []compose.Content
	for _, text := range texts {
		c, err := s.PrepareText(t.Context(), labelRequest(text))
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, c)
	}
	return s, b, inputs
}

func twoColumns(r compose.ComposeRequest) (compose.Box, error) {
	var boxes []compose.Box
	for j, c := range r.Items {
		width := r.ContentWidth / 3
		if j == 1 {
			width = r.ContentWidth - width
		}
		if j > 1 {
			width = 0
		}
		box, err := r.Services.Layout(c, compose.LayoutRequest{Width: width})
		if err != nil {
			return compose.Box{}, err
		}
		boxes = append(boxes, box)
	}
	return compose.HBox(boxes...)
}

func TestHookFormatterTrialsAndScopedServices(t *testing.T) {
	s, b, inputs := hookInputs(t, "ABCDE", "AB", "")
	c, err := compose.NewContainer("columns", inputs...)
	if err != nil {
		t.Fatal(err)
	}
	// Caller changes must not alter a descriptor's captured inputs.
	inputs[0] = compose.Content{}
	var saved compose.LayoutServices
	measures, layouts := 0, 0
	f := hookFormatter{compose: func(r compose.ComposeRequest) (compose.Box, error) {
		layouts++
		checkNoGrouping(t, r.Services)
		saved = r.Services
		if err := s.Close(); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("borrowed close during invocation", err)
		}
		if _, err := s.Layout(r.Context, r.Items[0], compose.LayoutRequest{Width: 50}); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("public service re-entry", err)
		}
		// A discarded trial must not count twice in final coverage.
		if _, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: 50}); err != nil {
			return compose.Box{}, err
		}
		return twoColumns(r)
	}, measure: func(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
		measures++
		checkNoGrouping(t, r.Services)
		// Even a single layout or preparation method would be accessible
		// through a type assertion to a smaller interface.
		if typ := reflect.TypeOf(r.Services); typ.NumMethod() != reflect.TypeFor[compose.MeasurementServices]().NumMethod() {
			t.Fatalf("%v exposes methods beyond MeasurementServices", typ)
		}
		var w layout.IntrinsicWidths
		for _, c := range r.Items {
			part, err := r.Services.Intrinsic(c, compose.IntrinsicRequest{Width: r.Width})
			if err != nil {
				return w, err
			}
			w.MinContent += part.MinContent
			w.MaxContent += part.MaxContent
		}
		return w, nil
	}}
	e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{Container: c, Callback: f}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	w, err := e.Intrinsic(t.Context(), c, layout.ContainerRequest{Width: 90})
	if err != nil || w.MinContent != 30 || w.MaxContent != 300 || layouts != 0 || b.calls != 0 {
		t.Fatal("intrinsic did layout", w, err)
	}
	a, err := e.Compose(t.Context(), c, layout.ContainerRequest{Width: 60})
	if err != nil {
		t.Fatal(err)
	}
	ai, _ := a.Info()
	z, err := e.Compose(t.Context(), c, layout.ContainerRequest{Width: 120})
	if err != nil {
		t.Fatal(err)
	}
	zi, _ := z.Info()
	if ai.Width != 60 || zi.Width != 120 || ai.Height <= zi.Height || measures != 1 {
		t.Fatal(ai, zi)
	}
	if again, _ := a.Info(); again != ai {
		t.Fatal("earlier result changed")
	}
	before := b.calls
	if _, err := saved.Layout(inputs[1], compose.LayoutRequest{Width: 20}); !errors.Is(err, compose.ErrExpiredInvocation) || b.calls != before {
		t.Fatal("escaped service", err)
	}
	var native layout.ContainerExecutor = e
	if _, err := native.ComposeContainer(t.Context(), c.Capability(), layout.ContainerRequest{Width: 90}); err != nil {
		t.Fatal(err)
	}
	copy := *e
	if err := copy.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Compose(t.Context(), c, layout.ContainerRequest{Width: 60}); !errors.Is(err, compose.ErrClosedService) {
		t.Fatal(err)
	}
	if _, err := s.Layout(t.Context(), inputs[1], compose.LayoutRequest{Width: 20}); err != nil {
		t.Fatal("executor closed borrowed service", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := content.ValidateBox(a); err != nil {
		t.Fatal("output lost after closure", err)
	}
}

func TestHookFormatterCoverageAndFailure(t *testing.T) {
	for _, mode := range []string{"omitted empty", "substituted", "duplicate", "duplicate input", "foreign", "stale box", "callback", "canceled", "limit", "core limit"} {
		t.Run(mode, func(t *testing.T) {
			s, b, inputs := hookInputs(t, "AB", "")
			foreign, err := s.PrepareText(t.Context(), labelRequest("ZZ"))
			if err != nil {
				t.Fatal(err)
			}
			stale := completeLayout(t, s, foreign, 20).Box()
			priorCalls := b.calls
			if mode == "duplicate input" {
				inputs = []compose.Content{inputs[0], inputs[0]}
			}
			c, err := compose.NewContainer(mode, inputs...)
			if err != nil {
				t.Fatal(err)
			}
			cause := errors.New("formatter failed")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := error(content.ErrIncompleteComposition)
			if mode == "duplicate" {
				want = content.ErrOverlappingContent
			}
			if mode == "foreign" {
				want = compose.ErrUnadmittedContent
			}
			if mode == "callback" {
				want = cause
			}
			if mode == "canceled" {
				want = context.Canceled
			}
			limit := uint64(0)
			if mode == "limit" {
				limit = 1
				want = layout.ErrWorkLimit
			}
			if mode == "core limit" {
				limit = 3
				want = layout.ErrWorkLimit
			}
			callback := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
				if mode == "foreign" {
					_, _ = r.Services.Layout(foreign, compose.LayoutRequest{Width: 20})
					return compose.EmptyBox(0, 0)
				}
				a, err := r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: 20})
				if mode == "limit" {
					return compose.EmptyBox(0, 0)
				} // swallowed service error still fails
				if err != nil {
					return compose.Box{}, err
				}
				if mode == "callback" {
					return a, cause
				}
				if mode == "canceled" {
					cancel()
					return a, nil
				}
				if mode == "omitted empty" || mode == "duplicate input" {
					return a, nil
				}
				second, err := r.Services.Layout(r.Items[1], compose.LayoutRequest{Width: 0})
				if err != nil {
					return compose.Box{}, err
				}
				if mode == "substituted" {
					a, _ = compose.EmptyBox(20, 10)
				}
				if mode == "stale box" {
					return layout.HBox(a, second, stale)
				}
				return layout.HBox(a, a, second) // bypassing facade cannot bypass validation
			})
			e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{c, callback}}, MaxWork: limit})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			box, err := e.Compose(ctx, c, layout.ContainerRequest{Width: 20})
			var located *layout.ExtensionError
			if box.Valid() || !errors.Is(err, want) || !errors.As(err, &located) || located.Capability != c.Capability() {
				t.Fatal("failure publication/cause", box, err, want)
			}
			if mode == "callback" && strings.Count(err.Error(), cause.Error()) != 1 {
				t.Fatal("repeated formatter failure", err)
			}
			if mode == "core limit" && b.calls > priorCalls+1 {
				t.Fatal("core budget was not shared", b.calls)
			}
			if _, err := s.Layout(t.Context(), inputs[0], compose.LayoutRequest{Width: 20}); err != nil {
				t.Fatal("failed callback damaged input/reservation", err)
			}
		})
	}
}

func TestHookMeasurementAndDependencyFailures(t *testing.T) {
	s, _, inputs := hookInputs(t, "ABC")
	a, _ := compose.NewContainer("a", inputs...)
	b, _ := compose.NewContainer("b", inputs...)
	var execution *compose.Execution
	fa := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		if err := execution.Close(); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal(err)
		}
		if _, err := execution.Compose(r.Context, a, layout.ContainerRequest{Width: 30}); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal(err)
		}
		return r.Services.Compose(b, layout.ContainerRequest{Width: 30})
	})
	fb := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		return r.Services.Compose(a, layout.ContainerRequest{Width: 30})
	})
	var err error
	execution, err = compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{a, fa}, {b, fb}}})
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	if _, err := execution.Compose(t.Context(), a, layout.ContainerRequest{Width: 30}); !errors.Is(err, layout.ErrExtensionCycle) {
		t.Fatal("cycle", err)
	}
	if _, err := execution.Intrinsic(t.Context(), a, layout.ContainerRequest{Width: 30}); !errors.Is(err, layout.ErrUnsupportedCapability) {
		t.Fatal("implicit intrinsic", err)
	}
	foreign, _ := compose.NewContainer("a", inputs...)
	if _, err := execution.Compose(t.Context(), foreign, layout.ContainerRequest{Width: 30}); !errors.Is(err, layout.ErrInvalidCapability) {
		t.Fatal("name matched foreign identity", err)
	}
	for _, bad := range []layout.IntrinsicWidths{{MinContent: -1}, {MinContent: 2, MaxContent: 1}, {MaxContent: float32(math.Inf(1))}, {MinContent: float32(math.NaN())}} {
		f := hookFormatter{compose: twoColumns, measure: func(compose.MeasureRequest) (layout.IntrinsicWidths, error) { return bad, nil }}
		e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{a, f}}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.Intrinsic(t.Context(), a, layout.ContainerRequest{Width: 30})
		e.Close()
		if got != (layout.IntrinsicWidths{}) || !errors.Is(err, compose.ErrInvalidExtensionOutput) {
			t.Fatal(got, err)
		}
	}
	f := hookFormatter{compose: twoColumns, measure: func(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
		_, _ = r.Services.Intrinsic(r.Items[0], compose.IntrinsicRequest{Width: r.Width})
		return layout.IntrinsicWidths{MinContent: 1, MaxContent: 1}, nil
	}}
	e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{a, f}}, MaxWork: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	got, err := e.Intrinsic(t.Context(), a, layout.ContainerRequest{Width: 30})
	if got != (layout.IntrinsicWidths{}) || !errors.Is(err, layout.ErrWorkLimit) || strings.Count(err.Error(), layout.ErrWorkLimit.Error()) != 1 {
		t.Fatal("intrinsic budget escaped", got, err)
	}
}

func TestHookProducerPreparationAndRollback(t *testing.T) {
	s, b, inputs := hookInputs(t, "existing")
	parameters := map[string]string{"label": "Label 7"}
	p, err := compose.NewProducer("label", inputs, parameters)
	if err != nil {
		t.Fatal(err)
	}
	parameters["label"] = "changed"
	var saved compose.PreparationServices
	var escaped compose.Content
	fail := false
	calls := 0
	cause := errors.New("producer failed")
	f := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		calls++
		saved = r.Services
		if r.Parameters["label"] != "Label 7" {
			t.Fatal("caller parameters leaked")
		}
		r.Parameters["label"] = "local change"
		c, err := r.Services.PrepareText(labelRequest("Label 7"))
		if err != nil {
			return compose.Content{}, err
		}
		escaped = c
		if fail {
			return c, cause
		}
		return c, nil
	})
	e, err := compose.NewExecution(compose.ExecutionConfig{TextService: s, Producers: []compose.ProducerBinding{{p, f}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	good, err := e.Produce(t.Context(), p)
	if err != nil || good.Producer() != p.Capability() {
		t.Fatal(good, err)
	}
	for _, width := range []float32{40, 100} {
		if _, err := s.Layout(t.Context(), good, compose.LayoutRequest{Width: width}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatal("layout regenerated content")
	}
	if _, err := saved.PrepareText(labelRequest("late")); !errors.Is(err, compose.ErrExpiredInvocation) {
		t.Fatal(err)
	}
	before := b.releases
	fail = true
	bad, err := e.Produce(t.Context(), p)
	if bad.Valid() || !errors.Is(err, cause) || b.releases != before+1 {
		t.Fatal("producer rollback", bad, err, b.releases)
	}
	if _, err := s.Layout(t.Context(), escaped, compose.LayoutRequest{Width: 100}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("failed preparation remained executable", err)
	}
	if _, err := s.Layout(t.Context(), good, compose.LayoutRequest{Width: 100}); err != nil {
		t.Fatal("prior producer output damaged", err)
	}
	fail = false
	var engine content.ProducerExecutor = e
	native, err := engine.ProduceContent(t.Context(), p.Capability())
	if err != nil || !native.Valid() || native.Prepared().Document() != nil || !native.Continuation().Valid() {
		t.Fatal("native producer boundary", native, err)
	}
	if !reflect.DeepEqual(parameters, map[string]string{"label": "changed"}) {
		t.Fatal("request rewrote caller parameters")
	}
}

func bindProducer(t *testing.T, cfg compose.ExecutionConfig, name string, inputs []compose.Content, callback compose.ProducerFunc) (*compose.Execution, compose.Producer) {
	t.Helper()
	p, err := compose.NewProducer(name, inputs, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Producers = append(cfg.Producers, compose.ProducerBinding{Producer: p, Callback: callback})
	e, err := compose.NewExecution(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	})
	return e, p
}

func fixedHookInput(t *testing.T) (compose.Content, compose.Box, content.Paint) {
	t.Helper()
	box, err := compose.EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	paint := content.Paint{Background: color.NRGBA{G: 120, A: 255}}
	input, err := compose.NewBoxContent(box, compose.BlockOptions{Paint: paint})
	if err != nil {
		t.Fatal(err)
	}
	return input, box, paint
}

func TestHookProducerFixedInput(t *testing.T) {
	input, box, paint := fixedHookInput(t)
	original, err := input.FlowBlock()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	e, p := bindProducer(t, compose.ExecutionConfig{}, "identity", []compose.Content{input}, func(r compose.ProduceRequest) (compose.Content, error) {
		calls++
		return r.Inputs[0], nil
	})
	for n := 1; n <= 2; n++ {
		out, err := e.Produce(t.Context(), p)
		if err != nil || calls != n || out.Producer() != p.Capability() {
			t.Fatalf("production %d: calls=%d, result=%v, err=%v", n, calls, out, err)
		}
		block, err := out.FlowBlock()
		info, ok := block.Info()
		if err != nil || block != original || block.Custom().Fixed() != box || !ok || info.Paint != paint {
			t.Fatal("fixed input changed", block, err)
		}
		fit, err := e.Fill(t.Context(), out, compose.FillRequest{Width: 20, Height: 10, Policy: compose.MostProgress})
		if err != nil || !fit.Progress() || !fit.Rest().Empty() || calls != n {
			t.Fatal("fill", fit, calls, err)
		}
		if input.Empty() || input.Producer().Valid() || out.Empty() {
			t.Fatal("production or fitting mutated its input")
		}
	}
}

func TestHookProducerEmptyInput(t *testing.T) {
	s, _, inputs := hookInputs(t, "")
	e, p := bindProducer(t, compose.ExecutionConfig{TextService: s}, "empty", inputs, func(r compose.ProduceRequest) (compose.Content, error) {
		return r.Inputs[0], nil
	})
	out, err := e.Produce(t.Context(), p)
	if err != nil || !out.Valid() || out.Empty() {
		t.Fatal("empty paragraph", out, err)
	}
	done, err := e.Layout(t.Context(), out, compose.LayoutRequest{Width: 20})
	if err != nil || !done.Rest().Empty() {
		t.Fatal("exhausted paragraph", done, err)
	}
	for _, invalid := range []compose.Content{{}, done.Rest()} {
		if _, err := compose.NewProducer("invalid", []compose.Content{invalid}, nil); !errors.Is(err, compose.ErrInvalidContent) {
			t.Fatal("invalid or exhausted input accepted", err)
		}
	}
}

func TestHookProducerFixedAdmission(t *testing.T) {
	input, box, paint := fixedHookInput(t)
	wrapped, err := compose.NewBoxContent(box, compose.BlockOptions{Paint: paint})
	if err != nil {
		t.Fatal(err)
	}
	foreign, _, _ := fixedHookInput(t)
	for _, replacement := range []compose.Content{wrapped, foreign} {
		e, p := bindProducer(t, compose.ExecutionConfig{}, "replace", []compose.Content{input}, func(r compose.ProduceRequest) (compose.Content, error) {
			r.Inputs[0] = replacement
			return r.Inputs[0], nil
		})
		if out, err := e.Produce(t.Context(), p); out.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
			t.Fatal("replacement accepted", out, err)
		}
	}
}

func TestHookProducerResponsiveInput(t *testing.T) {
	input, _, _ := fixedHookInput(t)
	panel, _ := compose.NewContainer("panel", input)
	responsive, err := compose.NewContainerContent(panel, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	binding := compose.FormatterBinding{Container: panel, Callback: compose.FormatterFunc(func(compose.ComposeRequest) (compose.Box, error) {
		t.Fatal("producer invoked formatter")
		return compose.Box{}, nil
	})}
	for _, tc := range []struct {
		name           string
		bound, extract bool
		want           error
	}{
		{"unbound", false, false, layout.ErrInvalidCapability},
		{"bound", true, false, compose.ErrInvalidContent},
		{"extracted fixed child", true, true, compose.ErrInvalidContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := compose.ExecutionConfig{}
			if tc.bound {
				cfg.Formatters = []compose.FormatterBinding{binding}
			}
			called := false
			e, p := bindProducer(t, cfg, "identity", []compose.Content{responsive}, func(r compose.ProduceRequest) (compose.Content, error) {
				called = true
				if tc.extract {
					return childContent(t, r.Inputs[0], 0), nil
				}
				return r.Inputs[0], nil
			})
			if out, err := e.Produce(t.Context(), p); out.Valid() || !errors.Is(err, tc.want) || called != tc.bound {
				t.Fatal(out, err, called)
			}
		})
	}
}

func TestHookProducerPreparedChild(t *testing.T) {
	f := newFixture(t, "<p>text</p>")
	calls := 0
	extract := func(r compose.ProduceRequest) (compose.Content, error) {
		calls++
		return childContent(t, r.Inputs[0], 0), nil
	}
	inputs := []compose.Content{f.whole}
	unbound, p := bindProducer(t, compose.ExecutionConfig{}, "missing", inputs, extract)
	if out, err := unbound.Produce(t.Context(), p); out.Valid() || !errors.Is(err, compose.ErrInvalidContent) || calls != 0 {
		t.Fatal("missing service", out, err)
	}
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
	e, p := bindProducer(t, cfg, "extract", inputs, extract)
	out, err := e.Produce(t.Context(), p)
	if err != nil || calls != 1 || out.Producer() != p.Capability() {
		t.Fatal("prepared child", out, err)
	}
	if _, err := e.Layout(t.Context(), out, compose.LayoutRequest{Width: 100}); err != nil {
		t.Fatal(err)
	}
	f.service.Close()
	if out, err := e.Produce(t.Context(), p); out.Valid() || !errors.Is(err, compose.ErrClosedService) || calls != 1 {
		t.Fatal("closed service", out, err)
	}
}

func TestHookProducerReuseForeignAndCycle(t *testing.T) {
	s, _, inputs := hookInputs(t, "source", "foreign")
	p, _ := compose.NewProducer("reuse", inputs[:1], nil)
	for _, mode := range []string{"reuse", "foreign", "cycle"} {
		f := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
			switch mode {
			case "foreign":
				return inputs[1], nil
			case "cycle":
				return r.Services.Produce(p)
			default:
				return r.Inputs[0], nil
			}
		})
		e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Producers: []compose.ProducerBinding{{p, f}}})
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.Produce(t.Context(), p)
		e.Close()
		if mode == "reuse" {
			if err != nil || !out.Valid() {
				t.Fatal(out, err)
			}
			continue
		}
		want := compose.ErrUnadmittedContent
		if mode == "cycle" {
			want = layout.ErrExtensionCycle
		}
		if out.Valid() || !errors.Is(err, want) {
			t.Fatal(mode, out, err)
		}
	}
}
