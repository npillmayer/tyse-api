package extensions_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
)

type stack struct{ spec signature.Spec }

func (s stack) Signature() signature.Spec { return s.spec }

func (s stack) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	start, end, _ := slots.Range("entries")
	return compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		if len(r.Items) != slots.Count() {
			return compose.Box{}, compose.ErrInvalidContent
		}
		var boxes []compose.Box
		for _, item := range r.Items[start:end] {
			box, err := r.Services.Layout(item, compose.LayoutRequest{Width: r.ContentWidth})
			if err != nil {
				return compose.Box{}, err
			}
			boxes = append(boxes, box)
		}
		return compose.VBox(boxes...)
	})
}

// The application selects sections while loading HTML. The service checks
// their inputs before the application needs any fonts.
func ExampleObservations_Declare() {
	const html = `<body><section><p>A</p><p>B</p></section><section><p>C</p></section></body>`
	var seen extensions.Observations
	doc, err := content.Load(strings.NewReader(html), content.LoadOptions{
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			if src.Name == "section" {
				seen.Hosts = append(seen.Hosts, src.Source)
			}
			return layout.Box{}, false, nil
		},
	})
	if err != nil {
		panic(err)
	}
	seen.Document = doc.SourceID()
	spec, err := signature.New(signature.OneOrMore("entries"))
	if err != nil {
		panic(err)
	}
	def := extensions.Definition{Name: "stack", Formatter: stack{spec}}
	calls, err := seen.Declare(context.Background(), doc, func(content.SourceInfo) (extensions.Definition, error) {
		return def, nil
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("Sections:", len(seen.Hosts))
	fmt.Println("Has calls:", !calls.Empty())
	fmt.Println("Generated prefixes:", len(calls.Prefixes()))
	// Output:
	// Sections: 2
	// Has calls: true
	// Generated prefixes: 0
}
