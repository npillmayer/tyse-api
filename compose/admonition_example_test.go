package compose_test

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/pagelayout/template"
	"github.com/npillmayer/tyse-api/compose"
)

// Keep a generated title with the first authored paragraph. The same
// binding serves two searches with different widths on the last page.
func ExampleExecution_ProduceInterior_heading() {
	ctx := context.Background()
	doc, heading := loadAdmonition()
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		panic(err)
	}
	// The title is known before shaping. Prepare all six paragraphs together.
	prepared, session, err := content.PrepareWithPrefixes(doc, warningTypography(ctx), heading)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	hostBox := admonitionHost(prepared, heading.Host)
	host, err := compose.NewContent(prepared, hostBox)
	if err != nil {
		panic(err)
	}
	producer := warningProducer(host, map[string]string{"title": heading.Text.Text})
	callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		s, ok := r.Services.(interface {
			Prefix() (compose.Content, error)
			Keep(...compose.Content) (compose.Content, error)
			Sequence(...compose.Content) (compose.Content, error)
		})
		if !ok || len(r.Inputs) == 0 {
			return compose.Content{}, errors.New("expected sequence services and at least one warning paragraph")
		}
		h, err := s.Prefix()
		if err != nil {
			return compose.Content{}, err
		}
		opening, err := s.Keep(h, r.Inputs[0])
		if err != nil {
			return compose.Content{}, err
		}
		r.Inputs[0] = opening // The request owns its input slice.
		return s.Sequence(r.Inputs...)
	})

	fitter := prep.FittingAdapter()
	service, err := compose.NewLayoutService(prepared, session, fitter)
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

	// Search needs the document session. Only the binding goes into Interiors.
	var selections []*pagelayout.Sequence
	for _, width := range []int{272, 412} {
		selected := selectWarningPages(ctx, pagelayout.PaginationConfig{
			Plan: plan, Catalog: admonitionPages(width), Prepared: prepared,
			Session: session, Fitter: fitter, Interiors: []content.PreparedInterior{interior},
		})
		selections = append(selections, selected)
	}
	if err := session.Close(); err != nil {
		panic(err)
	}

	// Inspect the decoded title and replay the selected pages after closure.
	prefix, ok := prepared.Prefix(hostBox)
	if !ok {
		panic("missing prepared heading")
	}
	title, ok := prepared.GeneratedText(prefix.Root())
	if !ok {
		panic("missing generated source")
	}
	fmt.Println(title)
	for _, selected := range selections {
		fmt.Println(warningLines(ctx, selected), selected.Loss().Info().Units)
	}
	// Output:
	// Warning
	// [1 5 7] 3456391
	// [1 5 4] 3456391
}

func loadAdmonition() (*content.Document, content.ParagraphPrefix) {
	const story = `<style>
body { margin:0; color:#25364b; font-size:20px; hyphens:none }
body > p { color:#315958 }
p { margin:0 }
section.warning { padding:16px; border:1px solid #bc812c; background-color:#fff1cf; color:#623508 }
strong { font-weight:700; color:#503060 }
</style><body>
<p>Before updating the catalogue, check the following.</p>
<section class="warning" data-tyse="admonition" data-title="Warning">
    <p>Save a copy of <strong>catalogue.db</strong> before replacing it.</p>
    <p>Verify that the backup can be opened and contains all expected entries. Check the first and last entries against the original catalogue before you install the update.</p>
    <p>Store the backup on a separate device.</p>
</section>
<p>Continue when the copy is complete.</p></body>`
	var heading content.ParagraphPrefix
	doc, err := content.Load(strings.NewReader(story), content.LoadOptions{
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			var name, title string
			for _, a := range src.Attributes {
				if a.Namespace == "" && a.Key == "data-tyse" {
					name = a.Val
				}
				if a.Namespace == "" && a.Key == "data-title" {
					title = a.Val
				}
			}
			if name == "admonition" {
				if heading.Host.NodeID != 0 || !src.HasTextStyle || strings.TrimSpace(title) == "" {
					return layout.Box{}, false, fmt.Errorf("%s: expected one styled warning with a title", src.Source.Path)
				}
				style := src.TextStyle
				style.Weight = 700
				heading.Host = src.Source
				heading.Text = content.TextRequest{
					Text: title, Style: style, Origin: content.GeneratedOrigin{Name: "admonition.title"},
				}
			}
			// Observe the marker and leave the original paragraphs in the document.
			return layout.Box{}, false, nil
		},
	})
	if err != nil {
		panic(err)
	}
	heading.Document = doc.SourceID()
	return doc, heading
}

func admonitionHost(p *content.PreparedSnapshot, source content.SourceRef) content.Box {
	children, err := p.Children(p.Document().Residual().Root, content.FitContinuation{})
	if err != nil {
		panic(err)
	}
	for _, child := range children {
		if info, ok := child.Box.Info(); ok && info.Source == source {
			return child.Box
		}
	}
	panic("missing section in the main flow")
}

func admonitionPages(lastWidth int) *template.Catalog {
	const pages = `<style>
.sheet { width:520px; height:520px }
.frame { position:fixed; flow-from:main; left:0; top:0; width:412px }
</style><body>
<template id="p1" data-type="page"><div class="sheet"><div class="frame" style="height:90px"></div></div></template>
<template id="p2" data-type="page"><div class="sheet"><div class="frame" style="height:170px"></div></div></template>
<template id="p3" data-type="page"><div class="sheet"><div class="frame" style="width:%dpx;height:260px"></div></div></template>
</body>`
	catalog, err := template.Load(strings.NewReader(fmt.Sprintf(pages, lastWidth)), template.LoadOptions{})
	if err != nil {
		panic(err)
	}
	return catalog
}
