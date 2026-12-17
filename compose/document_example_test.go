package compose_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func ExampleContainer_DocumentBlock() {
	ctx := context.Background()
	backend := &cellBackend{} // Example backend with 10 px cells.
	text, err := compose.NewTextService(backend, backend)
	if err != nil {
		panic(err)
	}
	defer text.Close()
	paragraph, err := text.PrepareText(ctx, labelRequest("Backup"))
	if err != nil {
		panic(err)
	}
	warning, err := compose.NewContainer("backup", paragraph)
	if err != nil {
		panic(err)
	}

	const story = `<body><p>A</p><div style="padding:5px"></div><p>B</p></body>`
	doc, err := content.Load(strings.NewReader(story), content.LoadOptions{
		ResolveContainer: func(src content.SourceInfo) (content.ContainerDeclaration, bool, error) {
			if src.Name != "div" {
				return content.ContainerDeclaration{}, false, nil
			}
			declaration, err := warning.DocumentBlock()
			return declaration, true, err
		},
	})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	fitter, err := content.NewFitter(prepared, session, doc.Residual().Root)
	if err != nil {
		panic(err)
	}

	// Fit holds the document session. Register just the generated text service.
	format := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		return r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: r.ContentWidth})
	})
	execution, err := compose.NewExecution(compose.ExecutionConfig{
		Services:   []*compose.LayoutService{text},
		Formatters: []compose.FormatterBinding{{Container: warning, Callback: format}},
	})
	if err != nil {
		panic(err)
	}
	defer execution.Close()
	for _, width := range []float32{70, 40} {
		choices, err := content.Fit(ctx, prepared, session, fitter, content.FitRequest{
			Width: width, Complete: true, Containers: execution,
		}, backend)
		if err != nil {
			panic(err)
		}
		if len(choices) != 1 || !choices[0].Complete() || !choices[0].Progress() {
			panic("expected a complete document")
		}
		// The warning is the only direct child with a custom interior.
		var warningBox compose.Box
		for _, child := range choices[0].Fragment().SelectedRoot().Children() {
			if child.Interior().Valid() {
				warningBox = child.Interior()
				break
			}
		}
		info, ok := warningBox.Info()
		if !ok {
			panic("missing warning interior")
		}
		fmt.Println(info.Width, info.Height)
	}
	// Output:
	// 60 10
	// 30 20
}
