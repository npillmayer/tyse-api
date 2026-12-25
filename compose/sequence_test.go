package compose_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Only an interior producer should receive these additional operations.
type sequenceBuilder interface {
	compose.PreparationServices
	Prefix() (compose.Content, error)
	Sequence(...compose.Content) (compose.Content, error)
	Keep(...compose.Content) (compose.Content, error)
}

type sequenceOperation func(sequenceBuilder, ...compose.Content) (compose.Content, error)

func testSequenceOperations(t *testing.T, test func(*testing.T, sequenceOperation)) {
	t.Helper()
	t.Run("Sequence", func(t *testing.T) { test(t, sequenceBuilder.Sequence) })
	t.Run("Keep", func(t *testing.T) { test(t, sequenceBuilder.Keep) })
}

func checkNoGrouping(t *testing.T, services any) {
	t.Helper()
	if _, ok := services.(interface {
		Prefix() (compose.Content, error)
	}); ok {
		t.Fatalf("%T offers Prefix outside interior production", services)
	}
	if _, ok := services.(interface {
		Sequence(...compose.Content) (compose.Content, error)
	}); ok {
		t.Fatalf("%T offers Sequence outside interior production", services)
	}
	if _, ok := services.(interface {
		Keep(...compose.Content) (compose.Content, error)
	}); ok {
		t.Fatalf("%T offers Keep outside interior production", services)
	}
}

func sequenceInputs(t *testing.T, host compose.Content) []compose.Content {
	t.Helper()
	items, err := host.Items()
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]compose.Content, len(items))
	for j, item := range items {
		inputs[j], err = item.Content()
		if err != nil {
			t.Fatal(err)
		}
	}
	return inputs
}

func sequenceExecution(t *testing.T, cfg compose.ExecutionConfig, inputs []compose.Content, callback compose.ProducerFunc) (*compose.Execution, compose.Producer) {
	t.Helper()
	p, err := compose.NewProducer("admonition", inputs, map[string]string{"title": "Warning"})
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

func checkSequenceFailure(t *testing.T, e *compose.Execution, host compose.Content, p compose.Producer, want error) {
	t.Helper()
	out, err := e.ProduceInterior(t.Context(), host, p)
	checkSequenceError(t, host, p, out, err, want)
}

func checkSequenceError(t *testing.T, host compose.Content, p compose.Producer, out content.PreparedInterior, err, want error) {
	t.Helper()
	var extension *layout.ExtensionError
	var location *compose.Error
	info, _ := host.Info()
	if out.Valid() || !errors.Is(err, want) ||
		!errors.As(err, &extension) || extension.Capability != p.Capability() ||
		!errors.As(err, &location) || location.Root != info.Root {
		t.Fatalf("expected no binding and a located %v, got valid=%v, err=%v", want, out.Valid(), err)
	}
}

const sequenceSection = `<section><p id="a">A<strong>B</strong></p><p id="b">AB</p><p id="c"></p></section>`

func TestSequenceGroupingAndInspection(t *testing.T) {
	for _, shape := range []string{"flat", "left", "right", "kept"} {
		t.Run(shape, func(t *testing.T) {
			f := newFixture(t, sequenceSection)
			host := childContent(t, f.whole, 0)
			inputs := sequenceInputs(t, host)
			var saved sequenceBuilder
			var result compose.Content
			calls := 0
			callback := func(r compose.ProduceRequest) (compose.Content, error) {
				calls++
				saved = r.Services.(sequenceBuilder)
				if err := saved.Check(); err != nil {
					return compose.Content{}, err
				}
				if !slices.Equal(r.Inputs, inputs) || r.Parameters["title"] != "Warning" {
					t.Fatal("wrong producer request")
				}
				a, b, c := r.Inputs[0], r.Inputs[1], r.Inputs[2]
				// Building a subgroup does not consume any of its members.
				one, err := saved.Sequence(b)
				if err != nil || childContent(t, one, 0) != b {
					t.Fatalf("lost singleton input: %v", err)
				}
				switch shape {
				case "flat":
					result, err = saved.Sequence(r.Inputs...)
				case "kept":
					result, err = saved.Keep(r.Inputs...)
				case "left":
					var left compose.Content
					left, err = saved.Sequence(a, b)
					if err != nil {
						return compose.Content{}, err
					}
					result, err = saved.Sequence(left, c)
				case "right":
					var right compose.Content
					right, err = saved.Sequence(b, c)
					if err != nil {
						return compose.Content{}, err
					}
					result, err = saved.Sequence(a, right)
				}
				clear(r.Inputs)
				clear(r.Parameters)
				return result, err
			}
			cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
			e, p := sequenceExecution(t, cfg, inputs, callback)
			bound, err := e.ProduceInterior(t.Context(), host, p)
			if err != nil || !bound.Valid() || calls != 1 || f.backend.calls != 0 {
				t.Fatalf("binding valid=%v, calls=%d, fits=%d: %v", bound.Valid(), calls, f.backend.calls, err)
			}
			if _, err := saved.Sequence(inputs...); !errors.Is(err, compose.ErrExpiredInvocation) {
				t.Fatalf("sequence service survived the call: %v", err)
			}
			if got, err := saved.Keep(inputs...); got.Valid() || !errors.Is(err, compose.ErrExpiredInvocation) {
				t.Fatalf("keep service survived the call: %v", err)
			}
			if err := errors.Join(e.Close(), f.service.Close(), f.session.Close()); err != nil {
				t.Fatal(err)
			}
			info, ok := result.Info()
			if !ok || result.Empty() || info.Preparation != f.prepared.ID() ||
				info.Root.Valid() || info.Block.Valid() || result.Producer() != p.Capability() {
				t.Fatalf("invalid sequence identity: %+v", info)
			}
			items := inspectItems(t, f.doc, result, itemWant{"a", 0, compose.BlockItem, false},
				itemWant{"b", 1, compose.BlockItem, false}, itemWant{"c", 2, compose.BlockItem, false})
			clear(items)
			if !slices.Equal(sequenceInputs(t, result), inputs) {
				t.Fatal("inspection must preserve the issued handles and their extraction scopes")
			}
		})
	}
}

func TestSequenceChecksHostBeforeCallback(t *testing.T) {
	f := newFixture(t, sequenceSection)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	a, b, c := args[0], args[1], args[2]
	info, _ := a.Info()
	wrapped, err := compose.NewContent(f.prepared, info.Root)
	if err != nil {
		t.Fatal(err)
	}
	partial := fill(t, f.service, a, 10, 10).Rest()
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
	fail := func(compose.ProduceRequest) (compose.Content, error) {
		t.Fatal("invalid host or inputs reached the callback")
		return compose.Content{}, nil
	}
	for _, tc := range []struct {
		name string
		host compose.Content
		args []compose.Content
	}{
		{"same root from another extraction", childContent(t, f.whole, 0), args},
		{"missing", host, args[:2]},
		{"swapped", host, []compose.Content{b, a, c}},
		{"rewrapped", host, []compose.Content{wrapped, b, c}},
		{"continued", host, []compose.Content{partial, b, c}},
		{"paragraph", host, []compose.Content{childContent(t, a, 0), b, c}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, p := sequenceExecution(t, cfg, tc.args, fail)
			checkSequenceFailure(t, e, tc.host, p, compose.ErrUnadmittedContent)
		})
	}
	e, p := sequenceExecution(t, cfg, args, fail)
	checkSequenceFailure(t, e, compose.Content{}, p, compose.ErrInvalidContent)
	checkSequenceFailure(t, e, host, compose.Producer{}, layout.ErrInvalidCapability)
	missing, p := sequenceExecution(t, compose.ExecutionConfig{}, args, fail)
	checkSequenceFailure(t, missing, host, p, compose.ErrInvalidContent)
}

func TestSequenceCoverage(t *testing.T) {
	testSequenceOperations(t, checkSequenceCoverage)
}

func checkSequenceCoverage(t *testing.T, build sequenceOperation) {
	f := newFixture(t, sequenceSection+`<section><p>AB</p><p>AB</p><p></p></section>`)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	a, b, c := args[0], args[1], args[2]
	info, _ := b.Info()
	wrapped, err := compose.NewContent(f.prepared, info.Root)
	if err != nil {
		t.Fatal(err)
	}
	foreign := childContent(t, childContent(t, f.whole, 1), 1)
	fresh := childContent(t, host, 1)
	descendant := childContent(t, b, 0)
	for _, tc := range []struct {
		name  string
		parts []compose.Content
		want  error
	}{
		{"empty", nil, compose.ErrInvalidExtensionOutput},
		{"omission", []compose.Content{a, c}, compose.ErrInvalidExtensionOutput},
		{"missing empty paragraph", []compose.Content{a, b}, compose.ErrInvalidExtensionOutput},
		{"extra", []compose.Content{a, b, c, a}, compose.ErrInvalidExtensionOutput},
		{"duplicate", []compose.Content{a, a, c}, compose.ErrInvalidExtensionOutput},
		{"swapped", []compose.Content{b, a, c}, compose.ErrInvalidExtensionOutput},
		{"foreign", []compose.Content{a, foreign, c}, compose.ErrUnadmittedContent},
		{"rewrapped", []compose.Content{a, wrapped, c}, compose.ErrUnadmittedContent},
		{"re-extracted", []compose.Content{a, fresh, c}, compose.ErrUnadmittedContent},
		{"descendant", []compose.Content{a, descendant, c}, compose.ErrUnadmittedContent},
		{"invalid", []compose.Content{a, {}, c}, compose.ErrUnadmittedContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
			e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
				return build(r.Services.(sequenceBuilder), tc.parts...)
			})
			checkSequenceFailure(t, e, host, p, tc.want)
		})
	}
}

func TestSequenceFailedServicesPreventPublication(t *testing.T) {
	f := newFixture(t, sequenceSection)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	text, _, _ := hookInputs(t)
	group, ok := f.prepared.Input(f.prepared.Groups()[0].Group)
	if !ok {
		t.Fatal("missing prepared input")
	}
	nested, err := compose.NewProducer("nested", args, nil)
	if err != nil {
		t.Fatal(err)
	}
	never := compose.ProducerFunc(func(compose.ProduceRequest) (compose.Content, error) {
		t.Fatal("nested producer ran")
		return compose.Content{}, nil
	})
	for _, tc := range []struct {
		name string
		want error
	}{
		{"overlap", compose.ErrInvalidExtensionOutput},
		{"keep overlap", compose.ErrInvalidExtensionOutput},
		{"empty keep", compose.ErrInvalidExtensionOutput},
		{"missing prefix", layout.ErrUnsupportedCapability},
		{"prepare text", layout.ErrUnsupportedCapability},
		{"prepare group", layout.ErrUnsupportedCapability},
		{"nested producer", layout.ErrUnsupportedCapability},
		{"budget", layout.ErrWorkLimit},
		{"keep budget", layout.ErrWorkLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := compose.ExecutionConfig{
				Services: []*compose.LayoutService{f.service}, TextService: text,
				Producers: []compose.ProducerBinding{{Producer: nested, Callback: never}},
			}
			if tc.want == layout.ErrWorkLimit {
				cfg.MaxWork = 2 // enter the producer and construct one sequence
			}
			e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
				s := r.Services.(sequenceBuilder)
				good, err := s.Sequence(r.Inputs...)
				if err != nil {
					t.Fatal(err)
				}
				var bad compose.Content
				switch tc.name {
				case "overlap", "keep overlap":
					var left, right compose.Content
					left, err = s.Sequence(args[0], args[1])
					if err != nil {
						t.Fatal(err)
					}
					right, err = s.Keep(args[1], args[2])
					if err != nil {
						t.Fatal(err)
					}
					if tc.name == "keep overlap" {
						bad, err = s.Keep(left, right)
					} else {
						bad, err = s.Sequence(left, right)
					}
				case "empty keep":
					bad, err = s.Keep()
				case "missing prefix":
					bad, err = s.Prefix()
				case "prepare text":
					bad, err = s.PrepareText(labelRequest("Heading"))
				case "prepare group":
					bad, err = s.PrepareGroup(group)
				case "nested producer":
					bad, err = s.Produce(nested)
				case "budget":
					bad, err = s.Sequence(args[0])
				case "keep budget":
					bad, err = s.Keep(args[0])
				}
				if bad.Valid() || !errors.Is(err, tc.want) || !errors.Is(s.Check(), tc.want) {
					t.Fatalf("scoped operation did not preserve %v: %v", tc.want, err)
				}
				return good, nil // ignoring the failed operation must still abort the call
			})
			checkSequenceFailure(t, e, host, p, tc.want)
		})
	}
}

func TestSequenceProductionErrors(t *testing.T) {
	testSequenceOperations(t, checkSequenceProductionErrors)
}

func checkSequenceProductionErrors(t *testing.T, build sequenceOperation) {
	f := newFixture(t, sequenceSection+`<section><div><p>Nested</p></div></section>`)
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
	host := childContent(t, f.whole, 0)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	e, p := sequenceExecution(t, cfg, sequenceInputs(t, host), func(r compose.ProduceRequest) (compose.Content, error) {
		s := r.Services.(sequenceBuilder)
		out, err := build(s, r.Inputs...)
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		if bad, err := build(s, r.Inputs...); bad.Valid() || !errors.Is(err, context.Canceled) {
			t.Fatalf("grouping ignored cancellation: %v", err)
		}
		return out, nil
	})
	out, err := e.ProduceInterior(ctx, host, p)
	checkSequenceError(t, host, p, out, err, context.Canceled)
	cause := errors.New("producer failed after grouping")
	e, p = sequenceExecution(t, cfg, sequenceInputs(t, host), func(r compose.ProduceRequest) (compose.Content, error) {
		out, err := build(r.Services.(sequenceBuilder), r.Inputs...)
		if err != nil {
			t.Fatal(err)
		}
		return out, cause
	})
	checkSequenceFailure(t, e, host, p, cause)

	// A direct block containing another block passes extraction. The native
	// binding checks that each returned block actually owns a paragraph.
	nested := childContent(t, f.whole, 1)
	e, p = sequenceExecution(t, cfg, sequenceInputs(t, nested), func(r compose.ProduceRequest) (compose.Content, error) {
		return build(r.Services.(sequenceBuilder), r.Inputs...)
	})
	out, err = e.ProduceInterior(t.Context(), nested, p)
	checkSequenceError(t, nested, p, out, err, layout.ErrUnsupportedCapability)
	var detail *content.PreparationError
	info, _ := nested.Info()
	if !errors.As(err, &detail) || detail.Owner != info.Root || detail.Source.Path == "" {
		t.Fatalf("lost native binding error: %v", err)
	}
}

func TestSequenceInvocationIdentity(t *testing.T) {
	f := newFixture(t, sequenceSection)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
	var saved compose.Content
	var savedServices sequenceBuilder
	var mode string
	e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
		s := r.Services.(sequenceBuilder)
		if !slices.Equal(r.Inputs, args) || r.Parameters["title"] != "Warning" {
			t.Fatal("an earlier request changed the registered producer")
		}
		switch mode {
		case "save", "save keep":
			savedServices = s
			var err error
			if mode == "save keep" {
				saved, err = s.Keep(r.Inputs...)
			} else {
				saved, err = s.Sequence(r.Inputs...)
			}
			clear(r.Inputs)
			clear(r.Parameters)
			return saved, err
		case "return old":
			return saved, nil
		case "nest old":
			return s.Sequence(saved)
		case "keep old":
			return s.Keep(saved)
		case "raw":
			return r.Inputs[0], nil
		case "mutate":
			r.Inputs[0], r.Inputs[1] = r.Inputs[1], r.Inputs[0]
			return s.Keep(r.Inputs...)
		}
		return s.Sequence(r.Inputs...)
	})
	// Reuse the same producer capability and original inputs throughout.
	for _, save := range []string{"save", "save keep"} {
		mode = save
		if got, err := e.ProduceInterior(t.Context(), host, p); err != nil || !got.Valid() {
			t.Fatalf("%s failed: %v", save, err)
		}
		for _, reuse := range []string{"return old", "nest old", "keep old"} {
			mode = reuse
			checkSequenceFailure(t, e, host, p, compose.ErrUnadmittedContent)
		}
	}
	mode = "raw"
	checkSequenceFailure(t, e, host, p, compose.ErrInvalidExtensionOutput)
	mode = "mutate"
	checkSequenceFailure(t, e, host, p, compose.ErrInvalidExtensionOutput)
	mode = "fresh"
	if got, err := e.ProduceInterior(t.Context(), host, p); err != nil || !got.Valid() {
		t.Fatalf("failed attempts damaged the next invocation: %v", err)
	}
	if err := savedServices.Check(); !errors.Is(err, compose.ErrExpiredInvocation) {
		t.Fatalf("saved service remained available: %v", err)
	}
}

func TestSequenceRequiresHostForExecution(t *testing.T) {
	testSequenceOperations(t, checkSequenceRequiresHost)
}

func checkSequenceRequiresHost(t *testing.T, build sequenceOperation) {
	t.Helper()
	f := newFixture(t, sequenceSection)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
	var saved compose.Content
	e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
		var err error
		saved, err = build(r.Services.(sequenceBuilder), r.Inputs...)
		return saved, err
	})
	if _, err := e.ProduceInterior(t.Context(), host, p); err != nil {
		t.Fatal(err)
	}
	checkSequenceCannotExecute(t, f, e, args, saved)
}

func checkSequenceCannotExecute(t *testing.T, f fixture, e *compose.Execution, args []compose.Content, saved compose.Content) {
	t.Helper()
	ctx := t.Context()
	if c, err := compose.NewContainer("row", saved); c.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("container accepted a sequence: %v", err)
	}
	if p, err := compose.NewProducer("other", []compose.Content{saved}, nil); p.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("producer accepted a sequence: %v", err)
	}
	if b, err := saved.FlowBlock(); b.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("sequence became a flow block: %v", err)
	}
	for _, service := range []interface {
		Layout(context.Context, compose.Content, compose.LayoutRequest) (compose.Selection, error)
		Fill(context.Context, compose.Content, compose.FillRequest) (compose.Selection, error)
	}{f.service, e} {
		if sel, err := service.Layout(ctx, saved, compose.LayoutRequest{Width: 100}); sel.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
			t.Fatalf("standalone layout via %T: %v", service, err)
		}
		if sel, err := service.Fill(ctx, saved, compose.FillRequest{Width: 100, Height: 20, Policy: compose.MostProgress}); sel.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
			t.Fatalf("standalone fill via %T: %v", service, err)
		}
	}
	if _, err := f.service.Intrinsic(ctx, saved, compose.IntrinsicRequest{Width: 100}); !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatalf("standalone measurement: %v", err)
	}
	if f.backend.calls != 0 {
		t.Fatal("sequence reached the standalone fitter")
	}

	// Ordinary producers still have a single prepared root. Neither entry
	// point offers the builder or accepts a captured declaration as output.
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
	ordinary, producer := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
		checkNoGrouping(t, r.Services)
		return saved, nil
	})
	if got, err := ordinary.Produce(ctx, producer); got.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
		t.Fatalf("ordinary producer returned a sequence: %v", err)
	}
	if got, err := ordinary.ProduceContent(ctx, producer.Capability()); got.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
		t.Fatalf("native producer returned a sequence: %v", err)
	}
}
