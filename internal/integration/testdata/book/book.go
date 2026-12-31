// Package book shows two policies for an author's three-paragraph section.
package book

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/extensions"
	"github.com/npillmayer/tyse-api/signature"
)

// The book treats sections with data-inset as stacks and bare sections
// as chapter openings. Leave both in the document for normal preparation.
func loadBook(ctx context.Context, input io.Reader) (*pagelayout.SpanPlan, extensions.Declarations, error) {
	var seen extensions.Observations
	doc, err := content.Load(input, content.LoadOptions{
		SourceName: "book.html",
		ResolveBox: func(src content.SourceInfo) (layout.Box, bool, error) {
			if src.Name == "section" && src.Classification == content.SourceResidual {
				seen.Hosts = append(seen.Hosts, src.Source)
			}
			return layout.Box{}, false, nil
		},
	})
	if err != nil {
		return nil, extensions.Declarations{}, err
	}
	plan, err := pagelayout.Plan(doc)
	if err != nil {
		return nil, extensions.Declarations{}, err
	}

	spec, err := signature.New(signature.OneOrMore("paragraphs"))
	if err != nil {
		return nil, extensions.Declarations{}, err
	}
	seen.Document = doc.SourceID()
	calls, err := seen.Declare(ctx, doc, func(src content.SourceInfo) (extensions.Definition, error) {
		def := extensions.Definition{Name: "chapter", Producer: compose.ProducerFunc(keepOpening)}
		if value, ok := insetAttribute(src); ok {
			def = extensions.Definition{Name: "inset"}
			left, err := parseInset(value)
			if err != nil {
				def.Attribute = "data-inset"
				return def, err
			}
			def.Formatter = insetFactory{spec, left}
		}

		// This book expects three direct paragraphs. The service checks
		// their prepared block identities and order after normalization.
		count := 0
		for _, id := range src.Children {
			child, _ := doc.NodeSource(id)
			if child.Kind != src.Kind || child.Classification != content.SourceResidual {
				continue
			}
			if child.Name != "p" {
				return def, fmt.Errorf("expected a direct paragraph at %s", child.Source.Path)
			}
			count++
		}
		if count != 3 {
			return def, fmt.Errorf("expected three paragraphs, got %d", count)
		}
		return def, nil
	})
	if err != nil {
		return nil, extensions.Declarations{}, err
	}
	return plan, calls, nil
}

func insetAttribute(src content.SourceInfo) (string, bool) {
	for _, a := range src.Attributes {
		if a.Namespace == "" && a.Key == "data-inset" {
			return a.Val, true
		}
	}
	return "", false
}

// The author defines data-inset in whole CSS pixels, on the left only.
func parseInset(value string) (float32, error) {
	n, err := strconv.ParseUint(value, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("data-inset %q must be whole pixels: %w", value, err)
	}
	return float32(n), nil
}

type insetFactory struct {
	spec signature.Spec
	left float32
}

func (f insetFactory) Signature() signature.Spec { return f.spec }

func (f insetFactory) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	start, end, ok := slots.Range("paragraphs")
	if !ok {
		return nil
	}
	return insetStack{left: f.left, start: start, end: end}
}

// Keep only the range for this occurrence. Each request supplies its own items.
type insetStack struct {
	left       float32
	start, end int
}

// The widest child determines each intrinsic bound. Reserve the inset once.
func (inset insetStack) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	inner := max(0, r.Width-inset.left)
	var w layout.IntrinsicWidths
	for _, block := range r.Items[inset.start:inset.end] {
		child, err := r.Services.Intrinsic(block, compose.IntrinsicRequest{Width: inner})
		if err != nil {
			return layout.IntrinsicWidths{}, err
		}
		w.MinContent = max(w.MinContent, child.MinContent)
		w.MaxContent = max(w.MaxContent, child.MaxContent)
	}
	w.MinContent += inset.left
	w.MaxContent += inset.left
	return w, nil
}

// Each offer gets a fresh stack. The allocation includes the left inset.
func (inset insetStack) Compose(r compose.ComposeRequest) (compose.Box, error) {
	x := inset.left
	if x >= r.ContentWidth {
		return compose.Box{}, fmt.Errorf("inset %g leaves no space at width %g", x, r.ContentWidth)
	}
	stack := compose.CompositionSpec{Width: r.ContentWidth}
	for _, block := range r.Items[inset.start:inset.end] {
		box, err := r.Services.Layout(block, compose.LayoutRequest{Width: r.ContentWidth - x})
		if err != nil {
			return compose.Box{}, err
		}
		stack.Children = append(stack.Children, compose.Placement{Box: box, X: x, Y: stack.Height})
		info, _ := box.Info()
		stack.Height += info.Height
	}
	return compose.Compose(stack)
}

// A separate policy for a chapter opening. Only the first two authored
// paragraphs must travel together. The third can move to the next frame.
func keepOpening(r compose.ProduceRequest) (compose.Content, error) {
	s, ok := r.Services.(interface {
		Keep(...compose.Content) (compose.Content, error)
		Sequence(...compose.Content) (compose.Content, error)
	})
	if !ok || len(r.Inputs) != 3 {
		return compose.Content{}, fmt.Errorf("expected three paragraphs and sequence services")
	}
	pair, err := s.Keep(r.Inputs[0], r.Inputs[1])
	if err != nil {
		return compose.Content{}, err
	}
	return s.Sequence(pair, r.Inputs[2])
}
