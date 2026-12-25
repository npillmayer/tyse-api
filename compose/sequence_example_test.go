package compose_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Keep the first two paragraphs of an existing section together. The
// example backend uses 10px cells, so "Verify" wraps at a width of 50px.
func ExampleExecution_ProduceInterior() {
	ctx := context.Background()
	const source = `<style>body,p{margin:0;hyphens:none}</style><body>
		<section><p>Save</p><p>Verify</p><p>Store</p></section></body>`
	doc, err := content.Load(strings.NewReader(source), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	backend := new(cellBackend)
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()

	// This document has one body child. Extract its paragraph blocks once.
	root := doc.Residual().Root
	children, err := prepared.Children(root, content.FitContinuation{})
	if err != nil {
		panic(err)
	}
	host, err := compose.NewContent(prepared, children[0].Box)
	if err != nil {
		panic(err)
	}
	items, err := host.Items()
	if err != nil {
		panic(err)
	}
	args := make([]compose.Content, len(items))
	for i, item := range items {
		args[i], err = item.Content()
		if err != nil {
			panic(err)
		}
	}
	producer, err := compose.NewProducer("admonition", args, nil)
	if err != nil {
		panic(err)
	}
	callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		s, ok := r.Services.(interface {
			Sequence(...compose.Content) (compose.Content, error)
			Keep(...compose.Content) (compose.Content, error)
		})
		if !ok || len(r.Inputs) != 3 {
			return compose.Content{}, errors.New("expected three warning paragraphs and keep support")
		}
		opening, err := s.Keep(r.Inputs[0], r.Inputs[1])
		if err != nil {
			return compose.Content{}, err
		}
		return s.Sequence(opening, r.Inputs[2])
	})
	service, err := compose.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	execution, err := compose.NewExecution(compose.ExecutionConfig{
		Services:  []*compose.LayoutService{service},
		Producers: []compose.ProducerBinding{{Producer: producer, Callback: callback}},
	})
	if err != nil {
		panic(errors.Join(err, service.Close()))
	}
	interior, err := execution.ProduceInterior(ctx, host, producer)
	if err := errors.Join(err, execution.Close(), service.Close()); err != nil {
		panic(err)
	}

	// Only the document session is still needed. Try each height from
	// the beginning and count the paragraphs in every offered prefix.
	fitter, err := content.NewFitterWithInteriors(prepared, session, root, interior)
	if err != nil {
		panic(err)
	}
	for _, height := range []float32{20, 30, 40} {
		req := content.FitRequest{Width: 50, Height: height}
		choices, err := content.Fit(ctx, prepared, session, fitter, req, backend)
		if err != nil {
			panic(err)
		}
		var counts []int
		for _, choice := range choices {
			counts = append(counts, len(choice.Fragment().Paragraphs()))
		}
		slices.Sort(counts)
		fmt.Printf("%gpx: %v\n", height, counts)
	}
	// Output:
	// 20px: []
	// 30px: [2]
	// 40px: [2 3]
}
