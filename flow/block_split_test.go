package flow_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func assembledFlow(t *testing.T, ex *compose.Execution, style *layout.ComputedStyle, heights ...float32) compose.Content {
	t.Helper()
	var children []layout.Box
	for _, h := range heights {
		c := flowContent(t, 10, h, compose.BlockOptions{})
		a, err := ex.Layout(t.Context(), c, compose.LayoutRequest{Width: 10})
		if err != nil {
			t.Fatal(err)
		}
		children = append(children, a.Box())
	}
	b, err := compose.VBox(children...)
	if err == nil {
		b, err = compose.WithVerticalBreaks(b)
	}
	if err != nil {
		t.Fatal(err)
	}
	c, err := compose.NewBoxContent(b, compose.BlockOptions{Style: style})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBlockSplittingDirectFlowAlternativesAndThreeRegions(t *testing.T) {
	ex, err := compose.NewExecution(compose.ExecutionConfig{})
	if err != nil {
		t.Fatal(err)
	}
	defer ex.Close()
	style := layout.DefaultComputedStyle()
	style.Padding.Top = layout.Length{Value: 2}
	style.Border.Bottom = layout.Length{Value: 3}
	c := assembledFlow(t, ex, &style, 20, 30, 40)
	input := flowState(t, c)
	checkSplitAlternatives(t, c, input)

	original := input
	var outputs []layout.Box
	for index, budget := range []float32{22, 30, 43} {
		// Width can increase; fixed children and their 10px width remain unchanged.
		width := float32(10 + index*10)
		selected, err := ex.Fill(t.Context(), c, compose.FillRequest{Width: width, Height: budget, Policy: compose.MostProgress})
		if err != nil || !selected.Progress() {
			t.Fatal(index, err)
		}
		trial, err := flow.FillBlockFlow(t.Context(), input, content.BlockRequest{Width: width, Height: budget}, nil)
		if err != nil || !trial.Progress() || (trial.Count() == 1) != (index == 2) {
			t.Fatal(index, trial.Count(), err)
		}
		di, _ := selected.Box().Info()
		fi, _ := trial.Box().Info()
		if di != fi {
			t.Fatal("direct/flow mismatch", di, fi)
		}
		next, err := trial.Accept(input)
		if err != nil {
			t.Fatal(err)
		}
		again, err := trial.Accept(input)
		if err != nil || again != next {
			t.Fatal("retry changed suffix", err)
		}
		if _, err := trial.Accept(next); !errors.Is(err, flow.ErrBlockFlowSelection) {
			t.Fatal("stale selection", err)
		}
		wrapper := selected.Box().Children()[0].Box
		fragment, err := content.BoxFragment(wrapper)
		if err != nil {
			t.Fatal(err)
		}
		edge := fragment.Containers()[0]
		if edge.First != (index == 0) || edge.Last != (index == 2) {
			t.Fatal("fragment edges", edge)
		}
		interior := wrapper.Children()[0].Box
		ii, _ := interior.Info()
		if ii.Width != 10 || len(interior.Children()) != 1 {
			t.Fatal("fixed geometry changed", ii)
		}
		if index < 2 {
			short, err := ex.Fill(t.Context(), selected.Rest(), compose.FillRequest{Width: 9, Height: 100, Policy: compose.MostProgress})
			if err != nil || short.Progress() || short.Rest() != selected.Rest() {
				t.Fatal("narrow remainder reflowed", err)
			}
		}
		outputs = append(outputs, selected.Box())
		input = next
		c = selected.Rest()
	}
	if !c.Empty() || input.Register().Len() != 0 || original.Register().Len() != 1 {
		t.Fatal("consumption")
	}
	// Distinct fragment claims can coexist; repeated intermediate claims cannot.
	combined, err := compose.VBox(outputs...)
	if err != nil {
		t.Fatal("disjoint source fragments", err)
	}
	if _, err := compose.VBox(outputs[1], outputs[1]); !errors.Is(err, content.ErrOverlappingContent) {
		t.Fatal("duplicated middle fragment", err)
	}
	if err := ex.Close(); err != nil {
		t.Fatal(err)
	}
	var got []content.FitContainer
	err = paint.WalkBox(t.Context(), combined, 0, 0, paint.Decorations{Box: func(c content.FitContainer, _ layout.Rect) error { got = append(got, c); return nil }}, func(paint.Paragraph, func(content.Box) error) error { t.Fatal("unexpected paragraph"); return nil })
	if err != nil || len(got) != 6 {
		t.Fatal("detached paint", len(got), err)
	}
}

// The queue must expose the same choices, in the same order, as the
// native block before any region accepts a prefix.
func checkSplitAlternatives(t *testing.T, c compose.Content, input flow.BlockFlow) {
	t.Helper()
	entry, err := c.FlowBlock()
	if err != nil {
		t.Fatal(err)
	}
	var direct, queued []float32
	req := content.BlockRequest{Width: 10, Height: 57}
	status, err := content.EnumerateBlocks(t.Context(), []content.Block{entry}, req, nil, func(a content.BlockSelection) bool {
		i, _ := a.Box().Info()
		direct = append(direct, i.Height)
		return true
	})
	if status != layout.FitExhausted || err != nil {
		t.Fatal(status, err)
	}
	status, err = flow.EnumerateBlockFlow(t.Context(), input, req, nil, func(a flow.BlockFlowSelection) bool {
		i, _ := a.Box().Info()
		queued = append(queued, i.Height)
		return true
	})
	if status != layout.FitExhausted || err != nil || !reflect.DeepEqual(queued, direct) || !reflect.DeepEqual(direct, []float32{52, 22}) {
		t.Fatal(queued, direct, status, err)
	}
}

func TestBlockSplittingZeroProgressNoFitAndInterruptedEnumeration(t *testing.T) {
	ex, _ := compose.NewExecution(compose.ExecutionConfig{})
	defer ex.Close()
	c := assembledFlow(t, ex, nil, 0, 30, 40)
	input := flowState(t, c)
	zero, err := ex.Fill(t.Context(), c, compose.FillRequest{Width: 10, Policy: compose.MostProgress})
	if err != nil || !zero.Progress() || zero.Rest().Empty() {
		t.Fatal("zero-height unit", err)
	}
	originalEntry, _ := c.FlowBlock()
	remainingEntry, _ := zero.Rest().FlowBlock()
	if _, err := flow.NewBlockFlow(registers.Register[content.Block]{}.Append(originalEntry).Append(remainingEntry)); !errors.Is(err, flow.ErrBlockFlowSelection) {
		t.Fatal("overlapping available entries admitted", err)
	}
	blocked, err := ex.Fill(t.Context(), zero.Rest(), compose.FillRequest{Width: 10, Height: 29, Policy: compose.MostProgress})
	if err != nil || blocked.Progress() || blocked.Rest() != zero.Rest() {
		t.Fatal("no-fit consumed", err)
	}
	status, err := flow.EnumerateBlockFlow(t.Context(), input, content.BlockRequest{Width: 10, Height: 70}, nil, func(flow.BlockFlowSelection) bool { return false })
	if status != layout.FitStopped || err != nil {
		t.Fatal(status, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	status, err = flow.EnumerateBlockFlow(ctx, input, content.BlockRequest{Width: 10, Height: 70}, nil, func(flow.BlockFlowSelection) bool { cancel(); return true })
	if status != layout.FitFailed || !errors.Is(err, context.Canceled) {
		t.Fatal(status, err)
	}
	// Find a cap which interrupts after at least one valid candidate. Selection
	// must not expose that provisional candidate as its final answer.
	found := false
	for limit := uint64(1); limit < 50; limit++ {
		visits := 0
		req := content.BlockRequest{Width: 10, Height: 70, MaxSteps: limit}
		status, err := flow.EnumerateBlockFlow(t.Context(), input, req, nil, func(flow.BlockFlowSelection) bool { visits++; return true })
		if status == layout.FitFailed && visits > 0 {
			if !errors.Is(err, layout.ErrWorkLimit) && !errors.Is(err, layout.ErrFitLimit) {
				t.Fatal(err)
			}
			best, e := flow.FillBlockFlow(t.Context(), input, req, nil)
			if e == nil || best.Valid() {
				t.Fatal("provisional flow best", e)
			}
			bestDirect, e := ex.Fill(t.Context(), c, compose.FillRequest{Width: 10, Height: 70, MaxSteps: limit, Policy: compose.MostProgress})
			if e == nil || bestDirect.Valid() {
				t.Fatal("provisional facade best", e)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("did not exercise interruption after yield")
	}
	for _, height := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		out, err := flow.FillBlockFlow(t.Context(), input, content.BlockRequest{Width: 10, Height: height}, nil)
		if err == nil || out.Valid() {
			t.Fatal("invalid dimensions", height)
		}
	}
}

func TestBlockSplitBudgetAfterPriorEntryAndClosingEdges(t *testing.T) {
	ex, _ := compose.NewExecution(compose.ExecutionConfig{})
	defer ex.Close()
	style := layout.DefaultComputedStyle()
	style.Padding.Top = layout.Length{Value: 2}
	style.Padding.Bottom = layout.Length{Value: 3}
	c := assembledFlow(t, ex, &style, 20, 30, 40)
	state := flowState(t, flowContent(t, 10, 5, compose.BlockOptions{}), c)
	for _, tc := range []struct {
		height float32
		want   float32
	}{{57, 57}, {56, 27}, {26, 5}, {99, 57}, {100, 100}} {
		sel, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: 10, Height: tc.height}, nil)
		if err != nil {
			t.Fatal(err)
		}
		i, _ := sel.Box().Info()
		if i.Height != tc.want {
			t.Fatal(tc, i)
		}
	}
}

func TestBlockFlowPartialHeadPreservesFollowingEntry(t *testing.T) {
	ex, err := compose.NewExecution(compose.ExecutionConfig{})
	if err != nil {
		t.Fatal(err)
	}
	defer ex.Close()
	prefix := flowContent(t, 10, 5, compose.BlockOptions{})
	stack := assembledFlow(t, ex, nil, 20, 30)
	tail := flowContent(t, 10, 10, compose.BlockOptions{})
	original := flowState(t, prefix, stack, tail)
	first, err := flow.FillBlockFlow(t.Context(), original, content.BlockRequest{Width: 10, Height: 25}, nil)
	if err != nil || !first.Progress() || first.Count() != 1 {
		t.Fatal("expected prefix and first part of stack", first, err)
	}
	// Even a new flow over the same register is a different input version.
	other, err := flow.NewBlockFlow(original.Register())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Accept(other); !errors.Is(err, flow.ErrBlockFlowSelection) {
		t.Fatal("accepted a different flow", err)
	}
	next, err := first.Accept(original)
	if err != nil || next.Register().Len() != 2 || original.Register().Len() != 3 {
		t.Fatal("wrong queue length after split", err)
	}
	second, err := flow.FillBlockFlow(t.Context(), next, content.BlockRequest{Width: 10, Height: 30}, nil)
	if err != nil || second.Count() != 1 {
		t.Fatal("expected the remaining part of the stack", second, err)
	}
	last, err := second.Accept(next)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := last.Register().First()
	want, err := tail.FlowBlock()
	if err != nil || !ok || last.Register().Len() != 1 || got != want {
		t.Fatal("following entry changed", err)
	}
}
