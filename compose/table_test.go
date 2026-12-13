package compose_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func TestTableFragmenterDirectFlowAndDetachedOccurrences(t *testing.T) {
	f := newFixture(t, `<table style="border-spacing:0"><thead><tr><th style="vertical-align:top">H</th></tr></thead><tbody><tr><td style="vertical-align:top">A</td></tr><tr><td style="vertical-align:top">B</td></tr><tr><td style="vertical-align:top">C</td></tr><tr><td style="vertical-align:top">D</td></tr><tr><td style="vertical-align:top">E</td></tr></tbody></table>`)
	native := childContent(t, f.whole, 0)
	complete, err := f.service.Layout(t.Context(), native, compose.LayoutRequest{Width: 100})
	if err != nil {
		t.Fatal(err)
	}
	table, err := content.BoxTable(complete.Box())
	if err != nil {
		t.Fatal(err)
	}
	hi, _ := table.Header().Info()
	rows := table.Rows()
	ri, _ := rows[0].Info()
	cap, _ := layout.NewCapability("client table fragmenter")
	input, err := compose.NewTableContent(complete.Box(), compose.TableBreakSpec{Capability: cap})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	var callbackErr error
	callback := compose.FragmenterFunc(func(ctx context.Context, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
		calls++
		status, err := layout.EnumerateSplits(ctx, q, y)
		if callbackErr != nil {
			return layout.FitFailed, callbackErr
		}
		return status, err
	})
	ex, err := compose.NewExecution(compose.ExecutionConfig{Fragmenters: []compose.FragmenterBinding{{Capability: cap, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ex.Close()
	entry, _ := input.FlowBlock()
	state, err := flow.NewBlockFlow(registers.Register[content.Block]{}.Append(entry))
	if err != nil {
		t.Fatal(err)
	}
	f.service.Close()
	f.session.Close()
	before := f.backend.calls
	original := state
	var boxes []layout.Box
	var heights []float32
	for index, budget := range []float32{hi.Height + 3*ri.Height, hi.Height + ri.Height, hi.Height + ri.Height} {
		width := float32(100 + index*20)
		direct, err := ex.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: budget, Policy: compose.MostProgress})
		if err != nil || !direct.Progress() {
			t.Fatal("direct", index, err)
		}
		var alternatives []float32
		status, err := flow.EnumerateBlockFlow(t.Context(), state, content.BlockRequest{Width: width, Height: budget, Fragments: ex}, nil, func(a flow.BlockFlowSelection) bool {
			i, _ := a.Box().Info()
			alternatives = append(alternatives, i.Height)
			return true
		})
		if err != nil || status != layout.FitExhausted || len(alternatives) != []int{3, 1, 1}[index] {
			t.Fatal(alternatives, status, err)
		}
		choice, err := flow.FillBlockFlow(t.Context(), state, content.BlockRequest{Width: width, Height: budget, Fragments: ex}, nil)
		if err != nil || !choice.Progress() {
			t.Fatal(err)
		}
		di, _ := direct.Box().Info()
		fi, _ := choice.Box().Info()
		if di != fi {
			t.Fatal(di, fi)
		}
		heights = append(heights, di.Height)
		next, err := choice.Accept(state)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := choice.Accept(next); !errors.Is(err, flow.ErrBlockFlowSelection) {
			t.Fatal("stale acceptance", err)
		}
		boxes = append(boxes, direct.Box())
		input = direct.Rest()
		state = next
	}
	if !input.Empty() || state.Register().Len() != 0 || original.Register().Len() != 1 || f.backend.calls != before || calls == 0 {
		t.Fatal("consumption or layout replay")
	}
	combined, err := compose.VBox(boxes...)
	if err != nil {
		t.Fatal(err)
	}
	ex.Close()
	var text string
	var headerOccurrences []layout.BoxOccurrence
	err = paint.WalkBox(t.Context(), combined, 0, 0, paint.Decorations{Box: func(content.FitContainer, layout.Rect) error { return nil }}, func(p paint.Paragraph, _ func(content.Box) error) error {
		piece := string(p.Info.Output.(*cellPayload).text)
		text += piece
		if piece == "H" {
			headerOccurrences = append(headerOccurrences, p.Occurrence)
		}
		return nil
	})
	if err != nil || text != "HABCHDHE" || len(headerOccurrences) != 3 {
		t.Fatal(text, err)
	}
	for i := range headerOccurrences {
		for j := 0; j < i; j++ {
			if headerOccurrences[i].Equal(headerOccurrences[j]) {
				t.Fatal("header presentation identity reused")
			}
		}
	}
	if !reflect.DeepEqual(heights, []float32{hi.Height + 3*ri.Height, hi.Height + ri.Height, hi.Height + ri.Height}) {
		t.Fatal(heights)
	}
	// A callback error after offering valid choices cannot publish a facade best.
	fresh, err := compose.NewExecution(compose.ExecutionConfig{Fragmenters: []compose.FragmenterBinding{{Capability: cap, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	again, err := compose.NewTableContent(complete.Box(), compose.TableBreakSpec{Capability: cap})
	if err != nil {
		t.Fatal(err)
	}
	callbackErr = errors.New("late fragmenter failure")
	failed, err := fresh.Fill(t.Context(), again, compose.FillRequest{Width: 100, Height: hi.Height + 3*ri.Height, Policy: compose.MostProgress})
	if !errors.Is(err, callbackErr) || failed.Valid() {
		t.Fatal("provisional best", err)
	}
}
