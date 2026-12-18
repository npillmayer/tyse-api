package compose_test

import (
	"context"
	"fmt"
	"slices"
	"strings"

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

// Keep the heading with the first paragraph. Compare the same warning
// with and without a separate keep on each remaining paragraph.
func ExampleKeepTogether() {
	ctx := context.Background()
	backend := warningTypography(ctx)
	const story = `<style>
body { margin:0; color:#25364b; font-size:20px; hyphens:none }
p { margin:0; color:#315958 }
section { padding:16px; border:1px solid #bc812c; background-color:#fff1cf; color:#623508 }
</style><body><p>Before updating the catalogue, check the following.</p><section
data-tyse-structure="backup"></section><p>Continue when the copy is complete.</p></body>`

	// Each page has one main frame. Use a narrower frame on page two.
	const pages = `<style>
.sheet { width:520px; height:520px }
.frame { position:fixed; flow-from:main; left:0; top:0; width:460px }
</style><body>
<template id="p1" data-type="page"><div class="sheet"><div class="frame" style="height:150px"></div></div></template>
<template id="p2" data-type="page"><div class="sheet"><div class="frame" style="width:254px;height:171px"></div></div></template>
<template id="p3" data-type="page"><div class="sheet"><div class="frame" style="height:190px"></div></div></template>
</body>`
	catalog, err := template.Load(strings.NewReader(pages), template.LoadOptions{})
	if err != nil {
		panic(err)
	}

	for _, policy := range []string{"whole paragraphs", "flowing body"} {
		doc, err := content.Load(strings.NewReader(story), content.LoadOptions{
			ResolveStructure: func(src content.SourceInfo) (content.Structure, bool, error) {
				for _, a := range src.Attributes {
					if src.Name == "section" && a.Key == "data-tyse-structure" && a.Val == "backup" {
						s, err := backupWarning(src, policy == "whole paragraphs")
						return s, true, err
					}
				}
				return content.Structure{}, false, nil
			},
		})
		if err != nil {
			panic(err)
		}
		selected := paginateWarning(ctx, doc, catalog, backend)
		// Preparation has closed. Keep the borrowed faces live for replay.
		lines := warningLines(ctx, selected)
		if !slices.Equal(lines, warningLines(ctx, selected)) {
			panic("replay changed line counts")
		}
		fmt.Println(policy, lines)
	}
	// Output:
	// whole paragraphs [4 3 3]
	// flowing body [4 5 2]
}

func backupWarning(src content.SourceInfo, whole bool) (content.Structure, error) {
	paragraph := func(name, text string) compose.Paragraph {
		return compose.Paragraph{
			Text: compose.TextRequest{Text: text, Style: src.TextStyle,
				Origin: compose.GeneratedOrigin{Name: name}},
			SpaceBefore: 4,
		}
	}
	heading := paragraph("heading", "Keep a backup")
	heading.Text.Style.Weight = 700
	heading.SpaceBefore = 0
	p1 := paragraph("first", "Save a copy of the original catalogue before you replace it.")
	p2 := paragraph("second", "Verify that the backup can be opened and contains all expected entries.")
	p3 := paragraph("third", "Store the backup separately until the installation has completed successfully.")
	opening := compose.KeepTogether(heading, p1)
	if whole {
		return content.NewStructure(opening, compose.KeepTogether(p2), compose.KeepTogether(p3))
	}
	return content.NewStructure(opening, compose.Paragraphs(p2, p3))
}

func paginateWarning(ctx context.Context, doc *content.Document, catalog *template.Catalog, backend content.Preparer) *pagelayout.Sequence {
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		panic(err)
	}
	prepared, session, err := content.Prepare(doc, backend)
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			panic(err)
		}
	}()
	run, err := pagelayout.NewPagination(pagelayout.PaginationConfig{
		Plan: plan, Catalog: catalog, Prepared: prepared, Session: session, Fitter: prep.FittingAdapter(),
		Eligible: func(state pagelayout.State, page *template.Template) (bool, error) {
			return page.ID() == fmt.Sprint("p", state.Info().NextPage), nil
		},
	})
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
