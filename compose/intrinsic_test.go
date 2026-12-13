package compose_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

type intrinsicCells struct {
	*cellBackend
	calls int
	seen  []cellPayload
	hook  func(context.Context, content.InlineMeasureRequest) error
}

func (b *intrinsicCells) MeasureGroup(ctx context.Context, h content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	b.calls++
	if b.hook != nil {
		if err := b.hook(ctx, r); err != nil {
			return layout.IntrinsicWidths{}, err
		}
	}
	text := h.(*cellHandle).input.Text
	if r.Checkpoint != nil {
		cp, ok := r.Checkpoint.(*cellPayload)
		if !ok || cp.end != r.From.Offset || cp.serial <= 0 {
			return layout.IntrinsicWidths{}, content.ErrPreparationProtocol
		}
		b.seen = append(b.seen, *cp)
		cp.end, cp.serial = 9999, -1 // cannot mutate the retained continuation
	} else if r.From != (layout.ParagraphPosition{}) {
		return layout.IntrinsicWidths{}, content.ErrPreparationProtocol
	}
	text = strings.TrimSpace(text[int(r.From.Offset):])
	out := layout.IntrinsicWidths{MaxContent: float32(len(text)) * 10}
	for _, word := range strings.Fields(text) {
		out.MinContent = max(out.MinContent, float32(len(word))*10)
	}
	return out, nil
}
func intrinsicFixture(t *testing.T, html string) (fixture, *intrinsicCells) {
	t.Helper()
	f := newFixture(t, html)
	b := &intrinsicCells{cellBackend: f.backend}
	var err error
	f.service, err = compose.NewLayoutService(f.prepared, f.session, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.service.Close() })
	return f, b
}
func measure(t *testing.T, s *compose.LayoutService, c compose.Content, w float32) layout.IntrinsicWidths {
	t.Helper()
	got, err := s.Intrinsic(t.Context(), c, compose.IntrinsicRequest{Width: w})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestIntrinsicExactScopesAndSourceSizing(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		t.Run(map[bool]string{false: "auto", true: "fixed"}[fixed], func(t *testing.T) {
			css := "padding:3px 5px;border:1px solid black;margin:2px"
			if fixed {
				css += ";width:300px"
			}
			f, b := intrinsicFixture(t, `<section style="`+css+`">AAAA BBB CC</section><p>TAIL</p>`)
			f.backend.ties = true
			block := childContent(t, f.whole, 0)
			para := childContent(t, block, 0)
			if got := measure(t, f.service, block, 400); got != (layout.IntrinsicWidths{MinContent: 52, MaxContent: 122}) && !fixed {
				t.Fatal("whole auto", got)
			}
			calls := b.calls
			if fixed && measure(t, f.service, block, 200) != (layout.IntrinsicWidths{MinContent: 312, MaxContent: 312}) {
				t.Fatal("fixed width changed")
			}
			if fixed && b.calls != calls {
				t.Fatal("fixed contribution measured text")
			}
			if got := measure(t, f.service, para, 0); got != (layout.IntrinsicWidths{MinContent: 40, MaxContent: 110}) {
				t.Fatal("paragraph inherited owner", got)
			}
			// A parent whose fixed-width child exceeds the receiver cannot be filled.
			// Use its paragraph to obtain a continued paragraph; auto mode also proves
			// continued blocks, nested containers and consumed opening decoration.
			input := f.whole
			width, height := float32(66), float32(16)
			if fixed {
				input = para
				width = 50
				height = 10
			}
			prefix := fill(t, f.service, input, width, height)
			if fragmentText(prefix) != "AAAA " {
				t.Fatal("fixture prefix", fragmentText(prefix))
			}
			proof := selectedFragment(prefix).Paragraphs()[0].Output.(*cellPayload)
			rest := prefix.Rest()
			var scopes []compose.Content
			if fixed {
				scopes = []compose.Content{rest}
			} else {
				child := childContent(t, rest, 0)
				paragraph := childContent(t, child, 0)
				scopes = []compose.Content{paragraph, child, rest}
			}
			for i, c := range scopes {
				want := layout.IntrinsicWidths{MinContent: 30, MaxContent: 60}
				if i > 0 {
					want = layout.IntrinsicWidths{MinContent: 42, MaxContent: 72}
				}
				if i == 2 {
					want = layout.IntrinsicWidths{MinContent: 46, MaxContent: 76}
				}
				got := measure(t, f.service, c, 200)
				if got != want {
					t.Fatal("remaining scope", i, got, want)
				}
				seen := b.seen[len(b.seen)-1]
				if seen.serial != proof.serial || seen.variant != proof.variant || seen.end != proof.end {
					t.Fatal("checkpoint substituted", seen, proof)
				}
				if again := measure(t, f.service, c, 100); again != got {
					t.Fatal("repeat changed input", again, got)
				}
			}
			if got := completeLayout(t, f.service, scopes[0], 100); fragmentText(got) != "BBB CC" {
				t.Fatal("measurement consumed input")
			}
			// Measuring a whole view never binds it to the measuring service.
			other, err := compose.NewLayoutService(f.prepared, f.session, b)
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			if measure(t, other, para, 400) != (layout.IntrinsicWidths{MinContent: 40, MaxContent: 110}) {
				t.Fatal("whole view rebound")
			}
		})
	}
}

func TestIntrinsicConsumedWideChildAndPercentContext(t *testing.T) {
	f, b := intrinsicFixture(t, `<p style="width:300px">A</p><p style="padding:0 2px">BBB CC</p>`)
	if got := measure(t, f.service, f.whole, 400); got != (layout.IntrinsicWidths{MinContent: 300, MaxContent: 300}) {
		t.Fatal(got)
	}
	first := fill(t, f.service, f.whole, 400, 10)
	if fragmentText(first) != "A" {
		t.Fatal("fixture", fragmentText(first))
	}
	if got := measure(t, f.service, first.Rest(), 400); got != (layout.IntrinsicWidths{MinContent: 34, MaxContent: 64}) {
		t.Fatal("consumed child remained", got)
	}
	percent, _ := intrinsicFixture(t, `<p style="width:50%;padding:0 5%">A</p>`)
	block := childContent(t, percent.whole, 0)
	for _, w := range []float32{100, 200, 0} {
		if got := measure(t, percent.service, block, w); got != (layout.IntrinsicWidths{MinContent: w / 10 * 6, MaxContent: w / 10 * 6}) {
			t.Fatal("percentage context", w, got)
		}
	}
	if got, err := percent.service.Intrinsic(t.Context(), percent.whole, compose.IntrinsicRequest{Width: 200}); err == nil || got != (layout.IntrinsicWidths{}) {
		t.Fatal("invented auto-child percentage basis", got, err)
	}
	// A late backend failure returns no earlier partial maximum.
	boom := errors.New("measurement failed")
	b.hook = func(context.Context, content.InlineMeasureRequest) error { return boom }
	if got, err := f.service.Intrinsic(t.Context(), first.Rest(), compose.IntrinsicRequest{Width: 200}); !errors.Is(err, boom) || got != (layout.IntrinsicWidths{}) {
		t.Fatal(got, err)
	}
	b.hook = nil
	if measure(t, f.service, first.Rest(), 400) != (layout.IntrinsicWidths{MinContent: 34, MaxContent: 64}) {
		t.Fatal("failed query altered input")
	}
}

func TestIntrinsicValidationEmptyAndLifetime(t *testing.T) {
	f, b := intrinsicFixture(t, "<p></p><p>ABC DEF</p>")
	emptyPara := childContent(t, childContent(t, f.whole, 0), 0)
	if got := measure(t, f.service, emptyPara, 0); got != (layout.IntrinsicWidths{}) || emptyPara.Empty() {
		t.Fatal("empty versus exhausted", got)
	}
	done := completeLayout(t, f.service, emptyPara, 0).Rest()
	calls := b.calls
	if got := measure(t, f.service, done, 0); got != (layout.IntrinsicWidths{}) || b.calls != calls {
		t.Fatal("exhaustion did work")
	}
	first := fill(t, f.service, f.whole, 30, 10)
	rest := first.Rest()
	request := compose.IntrinsicRequest{Width: 100}
	check := func(s *compose.LayoutService, ctx context.Context, c compose.Content, r compose.IntrinsicRequest, want error) {
		t.Helper()
		got, err := s.Intrinsic(ctx, c, r)
		if got != (layout.IntrinsicWidths{}) || !errors.Is(err, want) {
			t.Fatal(got, err, want)
		}
		var detail *compose.Error
		if !errors.As(err, &detail) || detail.Op != "intrinsic" {
			t.Fatal("error context", err)
		}
	}
	for _, c := range []compose.Content{rest, done} {
		for _, w := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
			check(f.service, t.Context(), c, compose.IntrinsicRequest{Width: w}, compose.ErrInvalidRequest)
		}
		check(f.service, nil, c, request, compose.ErrInvalidRequest)
	}
	check(f.service, t.Context(), compose.Content{}, request, compose.ErrInvalidContent)
	other, err := compose.NewLayoutService(f.prepared, f.session, b)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	check(other, t.Context(), rest, request, compose.ErrInvalidContent)
	check(other, t.Context(), done, request, compose.ErrInvalidContent)
	before := sourceGeometry(selectedFragment(first))
	b.hook = func(ctx context.Context, r content.InlineMeasureRequest) error {
		check(f.service, ctx, rest, request, compose.ErrServiceBusy)
		if err := f.service.Close(); !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("reentrant close", err)
		}
		return nil
	}
	saved := measure(t, f.service, rest, 100)
	b.hook = nil
	ctx, cancel := context.WithCancel(t.Context())
	b.hook = func(context.Context, content.InlineMeasureRequest) error { cancel(); return nil }
	check(f.service, ctx, rest, request, context.Canceled)
	b.hook = nil
	if got := measure(t, f.service, rest, 100); got != saved || !reflect.DeepEqual(before, sourceGeometry(selectedFragment(first))) {
		t.Fatal("measurement changed input/output")
	}
	f.session.Close()
	check(f.service, t.Context(), rest, request, content.ErrClosedSession)
	check(f.service, t.Context(), done, request, content.ErrClosedSession)
	f.service.Close()
	check(f.service, t.Context(), rest, request, compose.ErrClosedService)
}

type stepMeasurer struct{ stepFitter }

func (b stepMeasurer) MeasureGroup(_ context.Context, _ content.GroupHandle, r content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	cp, ok := r.Checkpoint.(*cellPayload)
	if !ok || cp.serial != 7 || r.From != (layout.ParagraphPosition{Step: 1}) {
		return layout.IntrinsicWidths{}, content.ErrPreparationProtocol
	}
	cp.serial = -1
	return layout.IntrinsicWidths{MinContent: 10, MaxContent: 10}, nil
}
func TestIntrinsicPreservesWithinOffsetEvidence(t *testing.T) {
	f := newFixture(t, "<section><p>X</p></section><p>Z</p>")
	s, err := compose.NewLayoutService(f.prepared, f.session, stepMeasurer{stepFitter{f.backend}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	parent := fill(t, s, f.whole, 10, 0)
	block := childContent(t, childContent(t, parent.Rest(), 0), 0)
	para := childContent(t, block, 0)
	for _, c := range []compose.Content{block, para} {
		for range 2 {
			if got := measure(t, s, c, 100); got != (layout.IntrinsicWidths{MinContent: 10, MaxContent: 10}) {
				t.Fatal(got)
			}
		}
	}
	if last := completeLayout(t, s, para, 10); fragmentText(last) != "X" {
		t.Fatal("measurement mutated within-offset carry")
	}
}
