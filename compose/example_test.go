package compose_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func ExampleLayoutService_PrepareGroup() {
	// The example backend lays out ASCII in ten-pixel cells.
	backend := &cellBackend{}
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">AB<b>CD</b>EF</body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	if err := session.Close(); err != nil {
		panic(err)
	}

	// The source snapshot keeps the mixed-style paragraph available.
	input, ok := prepared.Input(prepared.Groups()[0].Group)
	if !ok {
		panic("missing paragraph")
	}
	service, err := compose.NewTextService(backend, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	ctx := context.Background()
	paragraph, err := service.PrepareGroup(ctx, input)
	if err != nil {
		panic(err)
	}
	first, err := service.Fill(ctx, paragraph, compose.FillRequest{
		Width: 20, Height: 10, Policy: compose.MostProgress,
	})
	if err != nil {
		panic(err)
	}
	if !first.Progress() {
		return
	}
	last, err := service.Layout(ctx, first.Rest(), compose.LayoutRequest{Width: 40})
	if err != nil {
		panic(err)
	}
	fmt.Println(fragmentText(first), fragmentText(last))
	fmt.Println("exhausted:", last.Rest().Empty())
	// Output:
	// AB CDEF
	// exhausted: true
}

func ExampleLayoutService_Fill() {
	// The host supplies explicit preparation and fitting services. This example
	// uses the test's ASCII backend: ten-pixel cells in ten-pixel lines.
	backend := &cellBackend{}
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">ABCDEFG</body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	article, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		panic(err)
	}

	remaining := article
	for _, receiver := range []compose.FillRequest{
		{Width: 30, Height: 10, Policy: compose.MostProgress},
		{Width: 20, Height: 20, Policy: compose.MostProgress},
	} {
		selection, err := service.Fill(context.Background(), remaining, receiver)
		if err != nil {
			panic(err)
		}
		if !selection.Progress() {
			break // No fit: the caller chooses another receiver or stops.
		}
		fmt.Println(fragmentText(selection))
		remaining = selection.Rest()
		if remaining.Empty() {
			break
		}
	}
	fmt.Println("exhausted:", remaining.Empty())
	fmt.Println("original exhausted:", article.Empty())
	// Output:
	// ABC
	// DEFG
	// exhausted: true
	// original exhausted: false
}

func ExampleContent_Items() {
	// Host setup uses the same ten-pixel ASCII backend as the filling example.
	backend := &cellBackend{}
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none"><p>A</p><p>BCD</p><p>E</p></body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	whole, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		panic(err)
	}
	selection, err := service.Fill(context.Background(), whole, compose.FillRequest{
		Width: 10, Height: 20, Policy: compose.MostProgress,
	})
	if err != nil {
		panic(err)
	}
	items, err := selection.Rest().Items()
	if err != nil {
		panic(err)
	}
	for _, item := range items {
		info, _ := item.Info()
		fmt.Println("ordinal:", info.Ordinal, "continued:", info.Continued)
	}
	// A is consumed, BCD is continued, and E is untouched.

	// Output:
	// ordinal: 1 continued: true
	// ordinal: 2 continued: false
}

func ExampleItem_Content() {
	backend := &cellBackend{} // ten-pixel ASCII cells and lines
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none"><p>ABCD</p><p>E</p></body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	whole, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		panic(err)
	}
	first, err := service.Fill(context.Background(), whole, compose.FillRequest{Width: 10, Height: 10, Policy: compose.MostProgress})
	if err != nil {
		panic(err)
	}
	items, err := first.Rest().Items()
	if err != nil {
		panic(err)
	}
	child, err := items[0].Content()
	if err != nil {
		panic(err)
	}
	last, err := service.Fill(context.Background(), child, compose.FillRequest{Width: 100, Height: 100, Policy: compose.MostProgress})
	if err != nil {
		panic(err)
	}
	fmt.Println("child:", fragmentText(last), "exhausted:", last.Rest().Empty())
	paragraphItems, err := child.Items()
	if err != nil {
		panic(err)
	}
	paragraph, err := paragraphItems[0].Content()
	if err != nil {
		panic(err)
	}
	line, err := service.Fill(context.Background(), paragraph, compose.FillRequest{Width: 20, Height: 10, Policy: compose.MostProgress})
	if err != nil {
		panic(err)
	}
	fmt.Println("paragraph:", fragmentText(line), "exhausted:", line.Rest().Empty())
	parent, err := service.Fill(context.Background(), first.Rest(), compose.FillRequest{Width: 100, Height: 100, Policy: compose.MostProgress})
	if err != nil {
		panic(err)
	}
	fmt.Println("parent remainder:", fragmentText(parent))
	// Output:
	// child: BCD exhausted: true
	// paragraph: BC exhausted: false
	// parent remainder: BCDE
}

func ExampleLayoutService_Layout() {
	backend := &cellBackend{} // ten-pixel ASCII cells and lines
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">ABCDEFGHI</body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	whole, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		panic(err)
	}
	first, err := service.Fill(context.Background(), whole, compose.FillRequest{
		Width: 30, Height: 10, Policy: compose.MostProgress,
	})
	if err != nil {
		panic(err)
	}
	// Finish the exact suffix at another containing width, with no height cut.
	last, err := service.Layout(context.Background(), first.Rest(), compose.LayoutRequest{Width: 20})
	if err != nil {
		panic(err)
	}
	fmt.Println("prefix:", fragmentText(first))
	fmt.Println("suffix:", fragmentText(last))
	boxInfo, _ := last.Box().Info()
	fmt.Println("suffix height:", boxInfo.Height)
	fmt.Println("exhausted:", last.Rest().Empty())
	fmt.Println("input still available:", !first.Rest().Empty())
	// Output:
	// prefix: ABC
	// suffix: DEFGHI
	// suffix height: 30
	// exhausted: true
	// input still available: true
}

func ExampleLayoutService_Intrinsic() {
	backend := &intrinsicCells{cellBackend: &cellBackend{}} // test's ten-pixel ASCII advances
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">AAAA BBB CC</body>`), content.LoadOptions{})
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(prepared, session, backend)
	if err != nil {
		panic(err)
	}
	defer service.Close()
	whole, err := compose.NewContent(prepared, doc.Residual().Root)
	if err != nil {
		panic(err)
	}
	widths, err := service.Intrinsic(context.Background(), whole, compose.IntrinsicRequest{Width: 200})
	if err != nil {
		panic(err)
	}
	fmt.Println("whole:", widths.MinContent, widths.MaxContent)
	prefix, err := service.Fill(context.Background(), whole, compose.FillRequest{Width: 50, Height: 10, Policy: compose.MostProgress})
	if err != nil {
		panic(err)
	}
	widths, err = service.Intrinsic(context.Background(), prefix.Rest(), compose.IntrinsicRequest{Width: 200})
	if err != nil {
		panic(err)
	}
	fmt.Println("remaining:", widths.MinContent, widths.MaxContent)
	fmt.Println("still available:", !prefix.Rest().Empty())
	// Output:
	// whole: 40 110
	// remaining: 30 60
	// still available: true
}
