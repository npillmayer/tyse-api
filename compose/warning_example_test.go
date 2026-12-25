package compose_test

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/khipu/dimen"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/pagelayout/paint"
	paintty "github.com/npillmayer/pagelayout/paint/typography"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/typography/glyphing"
	glyphot "github.com/npillmayer/typography/glyphing/adapter/opentype"
	"github.com/npillmayer/typography/render"
	renderot "github.com/npillmayer/typography/render/adapter/opentype"
	"github.com/npillmayer/tyse-api/compose"
)

// Extract the original paragraph blocks once from this exact host.
// A separately prepared heading never enters the producer's input list.
func warningProducer(host compose.Content, parameters map[string]string) compose.Producer {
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
	producer, err := compose.NewProducer("admonition", args, parameters)
	if err != nil {
		panic(err)
	}
	return producer
}

// Both real-font examples use one main frame per page and one span.
// Only the page number determines which template is eligible.
func selectWarningPages(ctx context.Context, cfg pagelayout.PaginationConfig) *pagelayout.Sequence {
	cfg.Eligible = func(state pagelayout.State, page *template.Template) (bool, error) {
		return page.ID() == fmt.Sprint("p", state.Info().NextPage), nil
	}
	run, err := pagelayout.NewPagination(cfg)
	if err != nil {
		panic(err)
	}
	result, err := run.Paginate(ctx, run.InitialState())
	if err != nil {
		panic(err)
	}
	if !result.Complete() || len(result.Spans()) != 1 {
		panic("expected a complete story in one span")
	}
	return result.Spans()[0].Selected()
}

// Count lines during glyph replay. This story has no inline objects, so
// each selected paragraph fragment produces one complete glyph range.
func warningLines(ctx context.Context, seq *pagelayout.Sequence) []int {
	orderer := renderot.New()
	skipDecorations := paint.Decorations{
		Page:  func(template.PageInfo) error { return nil },
		Frame: func(template.FrameInfo) error { return nil },
		Box:   func(content.FitContainer, layout.Rect) error { return nil },
	}
	var counts []int
	_, err := seq.Shipout(ctx, func(page *pagelayout.Page) error {
		lines := 0
		err := paintty.WalkPage(ctx, page, orderer, skipDecorations,
			func(r *render.FragmentResult, _ render.IndexRange, _, _ float64) error {
				lines += r.LineCount()
				return nil
			})
		counts = append(counts, lines)
		return err
	})
	if err != nil {
		panic(err)
	}
	return counts
}

// The example uses Gentium Plus from the sibling checkouts. Applications
// can supply their own font selection and shaping services.
func warningTypography(ctx context.Context) *prep.Backend {
	fonts := glyphot.Services{}
	regular, err := fonts.Load(ctx, "../../opentype/testdata/fonts/GentiumPlus-R.ttf", nil)
	if err != nil {
		panic(err)
	}
	bold, err := fonts.Load(ctx, "../../tytui/demo/testdata/tables/fonts/GentiumPlus-Bold.ttf", nil)
	if err != nil {
		panic(err)
	}
	mapper, err := glyphing.NewStyleMapper(glyphing.SelectedFonts{
		Default: regular.Resource.ID(), Size: 15 * dimen.BP, Faces: []glyphing.FaceEntry{regular, bold},
		Rules: []glyphing.SelectedRule{{Weight: 700, ResourceID: bold.Resource.ID()}},
	}, fonts)
	if err != nil {
		panic(err)
	}
	backend, err := prep.New(prep.Config{Resolver: mapper, NewShaper: func() (contracts.StreamingShaper, error) {
		return glyphot.NewStream(32)
	}})
	if err != nil {
		panic(err)
	}
	return backend
}
