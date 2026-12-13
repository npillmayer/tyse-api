package flow_test

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/flow"
)

func ExampleBlockFlow() {
	var queue registers.Register[content.Block]
	for _, height := range []float32{20, 30, 40} {
		box, err := compose.EmptyBox(100, height)
		if err != nil {
			panic(err)
		}
		item, err := compose.NewBoxContent(box, compose.BlockOptions{})
		if err != nil {
			panic(err)
		}
		entry, err := item.FlowBlock()
		if err != nil {
			panic(err)
		}
		queue = queue.Append(entry)
	}
	original, err := flow.NewBlockFlow(queue)
	if err != nil {
		panic(err)
	}
	space := content.BlockRequest{Width: 100, Height: 50}
	trial, err := flow.FillBlockFlow(context.Background(), original, space, nil)
	if err != nil {
		panic(err)
	}
	if trial.Progress() {
		next, err := trial.Accept(original)
		if err != nil {
			panic(err)
		}
		fmt.Println("Placed", trial.Count())
		fmt.Println("Remaining", next.Register().Len())
		fmt.Println("Original", original.Register().Len())
	}
	// Output:
	// Placed 2
	// Remaining 1
	// Original 3
}
