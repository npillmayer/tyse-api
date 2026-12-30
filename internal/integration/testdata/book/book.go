// Package book shows two policies for an author's three-paragraph section.
package book

import (
	"fmt"
	"strconv"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

type section struct {
	source content.SourceInfo
	host   compose.Content
	blocks []compose.Content
}

// Each sample has one section in the body. Extract all the children
// through the same host handle that will receive the binding.
func readSection(p *content.PreparedSnapshot) (section, error) {
	doc := p.Document()
	body, err := p.Children(doc.Residual().Root, content.FitContinuation{})
	if err != nil {
		return section{}, err
	}
	if len(body) != 1 {
		return section{}, fmt.Errorf("expected a single section")
	}
	box := body[0].Box
	info, _ := box.Info()
	src, ok := doc.NodeSource(info.Source.NodeID)
	if !ok || src.Name != "section" {
		return section{}, fmt.Errorf("%s: expected a section", info.Source.Path)
	}
	host, err := compose.NewContent(p, box)
	if err != nil {
		return section{}, err
	}
	items, err := host.Items()
	if err != nil {
		return section{}, err
	}
	if len(items) != 3 {
		return section{}, fmt.Errorf("%s: expected three paragraphs", src.Source.Path)
	}
	s := section{source: src, host: host}
	for _, item := range items {
		child, _ := item.Info()
		box, _ := child.Box.Info()
		node, ok := doc.NodeSource(box.Source.NodeID)
		if !ok || child.Kind != compose.BlockItem || node.Parent != src.Source.NodeID || node.Name != "p" {
			return section{}, fmt.Errorf("%s: expected a direct paragraph", src.Source.Path)
		}
		block, err := item.Content()
		if err != nil {
			return section{}, err
		}
		s.blocks = append(s.blocks, block)
	}
	return s, nil
}

// The author defines data-inset in whole CSS pixels, on the left only.
type insetStack float32

func (s section) inset() (insetStack, error) {
	for _, a := range s.source.Attributes {
		if a.Namespace == "" && a.Key == "data-inset" {
			n, err := strconv.ParseUint(a.Val, 10, 16)
			if err != nil {
				return 0, fmt.Errorf("%s: data-inset %q must be whole pixels: %w", s.source.Source.Path, a.Val, err)
			}
			return insetStack(n), nil
		}
	}
	return 0, fmt.Errorf("%s: missing data-inset", s.source.Source.Path)
}

// The widest child determines each intrinsic bound. Reserve the inset once.
func (inset insetStack) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	inner := max(0, r.Width-float32(inset))
	var w layout.IntrinsicWidths
	for _, block := range r.Items {
		child, err := r.Services.Intrinsic(block, compose.IntrinsicRequest{Width: inner})
		if err != nil {
			return layout.IntrinsicWidths{}, err
		}
		w.MinContent = max(w.MinContent, child.MinContent)
		w.MaxContent = max(w.MaxContent, child.MaxContent)
	}
	w.MinContent += float32(inset)
	w.MaxContent += float32(inset)
	return w, nil
}

// Each offer gets a fresh stack. The allocation includes the left inset.
func (inset insetStack) Compose(r compose.ComposeRequest) (compose.Box, error) {
	x := float32(inset)
	if x >= r.ContentWidth {
		return compose.Box{}, fmt.Errorf("inset %g leaves no space at width %g", x, r.ContentWidth)
	}
	stack := compose.CompositionSpec{Width: r.ContentWidth}
	for _, block := range r.Items {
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
