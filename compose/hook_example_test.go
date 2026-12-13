package compose_test

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func ExampleExecution() {
	ctx := context.Background()
	backend := &cellBackend{} // Example-only fixed-cell preparation/fitting backend.
	textService, err := compose.NewTextService(backend, backend)
	if err != nil {
		panic(err)
	}
	defer textService.Close()
	producer, err := compose.NewProducer("label", nil, map[string]string{"text": "AB"})
	if err != nil {
		panic(err)
	}
	generation, err := compose.NewExecution(compose.ExecutionConfig{
		TextService: textService,
		Producers: []compose.ProducerBinding{{Producer: producer, Callback: compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
			return r.Services.PrepareText(labelRequest(r.Parameters["text"]))
		})}},
	})
	if err != nil {
		panic(err)
	}
	defer generation.Close()
	label, err := generation.Produce(ctx, producer)
	if err != nil {
		panic(err)
	}
	container, err := compose.NewContainer("panel", label)
	if err != nil {
		panic(err)
	}
	execution, err := compose.NewExecution(compose.ExecutionConfig{
		Services: []*compose.LayoutService{textService},
		Formatters: []compose.FormatterBinding{{Container: container, Callback: compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
			return r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
		})}},
	})
	if err != nil {
		panic(err)
	}
	defer execution.Close()
	box, err := execution.Compose(ctx, container, layout.ContainerRequest{Width: 20})
	if err != nil {
		panic(err)
	}
	info, _ := box.Info()
	fmt.Println(info.Width, info.Height)
	// Output: 20 10
}
