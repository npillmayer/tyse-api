package compose

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Item is an immutable inspection handle to an immediate layout item still
// available in a Content value. It retains that exact parent value, including
// any private remainder checkpoint, but no execution service. The zero value
// is invalid. Inspection does not extract material or advance its parent.
type Item struct {
	parent *contentData
	info   ItemInfo
}

// ItemKind distinguishes block items from prepared paragraph groups.
// The zero value is invalid.
type ItemKind uint8

const (
	// BlockItem is a block, including a custom entry or an anonymous wrapper.
	BlockItem ItemKind = iota + 1
	// ParagraphItem is one normalized inline group. Its spans, text and inline
	// atomics are part of paragraph layout, not separate items in this view.
	ParagraphItem
)

// ItemInfo describes original source identity and remaining availability.
// Box.Info describes the whole source box when present. A custom child
// can have a zero Box. Use [Item.Content] to obtain the exact material.
type ItemInfo struct {
	Box       content.Box
	Ordinal   int // zero-based child index in the original container or declared sequence
	Kind      ItemKind
	Continued bool // this item's own material or opening edges have been consumed
}

// Items returns a fresh slice of immutable handles in normalized structural
// order. Blocks expose immediate blocks or a paragraph group. Consumed children
// are omitted; surviving children retain their original ordinals. A continued
// descendant keeps its enclosing immediate item in the list without flattening.
// An untouched child of a continued parent has Continued false.
// A callback group and a whole [Execution.ProduceSequenceChild] result
// expose the declared blocks, starting at ordinal zero with the prepared
// prefix when present. Keeps introduce no extra items. A remainder uses
// the fitted sequence's ordinals and exact checkpoint.
// A responsive custom entry exposes its declared items. Fixed entries
// and fixed remainders have no logical children to extract.
//
// Invalid content returns an error. Exhausted content returns no items
// and no error. Empty-looking children remain until their obligations are consumed.
// Inspection performs no backend work and remains usable after service/session
// closure. A detached paragraph is a leaf, including when nonempty.
func (c Content) Items() ([]Item, error) {
	if !c.Valid() {
		return nil, failure("items", content.Box{}, ErrInvalidContent)
	}
	if c.Empty() {
		return nil, nil
	}
	if c.data.block.Valid() || c.data.sequence != nil || c.data.checked != nil {
		var items []Item
		for j, child := range c.data.logical {
			kind := BlockItem
			if info, ok := child.data.root.Info(); ok && info.Kind == layout.BoxAnonymousInline {
				kind = ParagraphItem
			}
			items = append(items, Item{parent: c.data, info: ItemInfo{Box: child.data.root, Ordinal: j, Kind: kind}})
		}
		return items, nil
	}
	children, err := c.data.prepared.Children(c.data.root, c.data.continuation)
	if err != nil {
		return nil, failure("items", c.data.root, err)
	}
	var out []Item
	for _, child := range children {
		box, ok := child.Box.Info()
		if !ok {
			return nil, failure("items", c.data.root, content.ErrPreparationProtocol)
		}
		kind := BlockItem
		if box.Kind == layout.BoxAnonymousInline {
			kind = ParagraphItem
		}
		out = append(out, Item{parent: c.data, info: ItemInfo{
			Box: child.Box, Ordinal: child.Ordinal, Kind: kind, Continued: child.Continued,
		}})
	}
	return out, nil
}

// Valid reports whether this handle identifies an available item in its retained
// parent Content. It does not depend on execution resources remaining open.
func (i Item) Valid() bool { return i.parent != nil }

// Info returns copied inspection data, including after execution closes. Invalid
// items return a zero ItemInfo and false. Different parent remainders can expose
// the same source Box and ordinal; these fields are not a remainder identity.
func (i Item) Info() (ItemInfo, bool) {
	if !i.Valid() {
		return ItemInfo{}, false
	}
	return i.info, true
}

// Content returns exactly the available material of an item as a bounded
// Content value. It preserves any exact continuation, stops at this child's end,
// and retains its parent association without advancing the parent. A subsequent
// Fill lays out the child in its own receiver, excluding ancestor decoration.
// Paragraphs retain their original source group/owner and exact checkpoint, use
// the offered width as their line measure, and expose no Items of their own.
//
// A whole sequence item returns the exact handle used to declare it.
// Items of a suffix project their own checkpoints. Construction performs
// no layout and needs no live execution. A child of a service-bound parent
// retains that qualification, even when untouched. Copies and remainders
// share this extraction's scope. Another extraction is a separate trial.
// Invalid items return ErrInvalidContent. Failures return invalid Content.
func (i Item) Content() (Content, error) {
	if !i.Valid() {
		return Content{}, failure("item content", content.Box{}, ErrInvalidContent)
	}
	// Whole sequences preserve the issued handles used in coverage checks.
	// After a split, the parent's continuation determines where each
	// surviving child starts, even if its source and ordinal are unchanged.
	if i.parent.sequence != nil || i.parent.checked != nil {
		return i.parent.logical[i.info.Ordinal], nil
	}
	if i.parent.block.Valid() {
		c := *i.parent.logical[i.info.Ordinal].data
		c.scope = &contentScope{parent: i.parent, ordinal: i.info.Ordinal}
		return Content{&c}, nil
	}
	var from content.FitContinuation
	var err error
	switch i.info.Kind {
	case BlockItem:
		from, err = i.parent.prepared.BlockChild(i.parent.root, i.parent.continuation, i.info.Box)
	case ParagraphItem:
		from, err = i.parent.prepared.ParagraphChild(i.parent.root, i.parent.continuation, i.info.Box)
	default:
		return Content{}, failure("item content", i.info.Box, ErrInvalidContent)
	}
	if err != nil {
		return Content{}, failure("item content", i.info.Box, err)
	}
	return Content{&contentData{
		prepared: i.parent.prepared, root: i.info.Box, service: i.parent.service, producer: i.parent.producer,
		continuation: from, scope: &contentScope{parent: i.parent, ordinal: i.info.Ordinal},
	}}, nil
}
