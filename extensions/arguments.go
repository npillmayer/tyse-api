package extensions

import (
	"context"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// callArguments retains the whole host and its immediate, unmodified inputs.
// The parent indexes the enclosing formatter, or is -1 for any document host.
// The ordinal counts all normalized siblings in the immediate parent.
type callArguments struct {
	decl            *call
	host            compose.Content
	inputs          []compose.Content
	parent, ordinal int
}

// extract checks the entire batch before any producer can run. Only the
// residual root is constructed directly. Every other handle must come
// from its actual parent, even when two hosts have identical contents.
func (d Declarations) extract(ctx context.Context, prepared *content.PreparedSnapshot) ([]callArguments, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	doc := prepared.Document()
	if !d.document.Valid() || d.document != doc.SourceID() {
		return nil, fmt.Errorf("extensions: declarations and preparation must share a document: %w", content.ErrInvalidPreparation)
	}
	if d.Empty() {
		return nil, nil
	}

	batch := make([]callArguments, len(d.calls))
	bySource := make(map[content.SourceRef]int, len(d.calls))
	for i := range d.calls {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c := &d.calls[i]
		if err := c.def.validate(); err != nil {
			return nil, c.failure("extract", -1, err)
		}
		if _, exists := bySource[c.host]; exists {
			return nil, c.failure("extract", -1, fmt.Errorf("duplicate declaration"))
		}
		bySource[c.host] = i
		batch[i].decl = c
	}

	main := doc.Residual()
	body, err := compose.NewContent(prepared, main.Root)
	if err != nil {
		return nil, fmt.Errorf("extensions: residual root: %w", err)
	}
	// Keep indexes local to this extraction. A second preparation or
	// another extraction of the same host must issue fresh handles.
	walk := blockWalk{prepared: prepared, tree: main.Tree, body: body, indexes: make(map[*sourceScope]blockIndex)}

	// Source preorder places each parent before its nested calls. Give a
	// permitted child the exact handle in the parent's slot. Extracting
	// the item again would create a different scope.
	for i := range batch {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a := &batch[i]
		if a.decl.parent == (content.SourceRef{}) {
			a.host, a.ordinal, err = walk.child(ctx, a.decl.wrapper, a.decl.host)
			if err != nil {
				return nil, a.decl.failure("extract", -1, err)
			}
			a.parent = -1
		}
		if !a.host.Valid() {
			return nil, a.decl.failure("extract", -1, fmt.Errorf("missing normalized block under the declared parent"))
		}
		if err := a.extractInputs(ctx, prepared, main.Tree); err != nil {
			return nil, err
		}
		for slot, src := range a.decl.children {
			j, marked := bySource[src]
			if !marked {
				continue
			}
			child := &batch[j]
			if j <= i || child.host.Valid() || child.decl.parent != a.decl.host ||
				a.decl.def.Formatter == nil || child.decl.def.Producer == nil || a.decl.def.DirectChild != child.decl.def.Name {
				return nil, child.decl.failure("extract", slot, fmt.Errorf("unexpected or repeated match in %s", a.decl.host.Path))
			}
			child.host, child.parent, child.ordinal = a.inputs[slot], i, slot
		}
	}
	return batch, nil
}

// A blockWalk opens only the ordinary parents needed to reach document
// hosts. An index records normalized slots, including the positions taken
// by unrelated items, without extracting those items or their descendants.
type blockWalk struct {
	prepared *content.PreparedSnapshot
	tree     content.TreeID
	body     compose.Content
	indexes  map[*sourceScope]blockIndex // nil key denotes the residual root
}

type blockIndex map[content.SourceRef]blockSlot

type blockSlot struct {
	item      compose.Item
	ordinal   int
	ambiguous bool
}

func (w *blockWalk) child(ctx context.Context, parent *sourceScope, source content.SourceRef) (compose.Content, int, error) {
	if err := ctx.Err(); err != nil {
		return compose.Content{}, 0, err
	}
	index := w.indexes[parent]
	if index == nil {
		block := w.body
		if parent != nil {
			var err error
			block, _, err = w.child(ctx, parent.outer, parent.source)
			if err != nil {
				return compose.Content{}, 0, err
			}
		}
		items, err := block.Items()
		if err != nil {
			return compose.Content{}, 0, err
		}
		index, err = indexBlocks(ctx, items)
		if err != nil {
			return compose.Content{}, 0, err
		}
		w.indexes[parent] = index
	}
	slot, found := index[source]
	if !found {
		return compose.Content{}, 0, fmt.Errorf("missing normalized block for %s under its source parent: %w", source.Path, layout.ErrUnsupportedCapability)
	}
	if slot.ambiguous {
		return compose.Content{}, 0, fmt.Errorf("ambiguous normalized block for %s at slot %d: %w", source.Path, slot.ordinal, content.ErrInvalidPreparation)
	}
	block, err := wholeBlock(w.prepared, w.tree, slot.item, slot.ordinal, source)
	if err != nil {
		return compose.Content{}, 0, fmt.Errorf("slot %d for %s: %w", slot.ordinal, source.Path, err)
	}
	return block, slot.ordinal, nil
}

func indexBlocks(ctx context.Context, items []compose.Item) (blockIndex, error) {
	index := make(blockIndex)
	for ordinal, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		info, valid := item.Info()
		box, ok := info.Box.Info()
		if !valid || !ok {
			return nil, fmt.Errorf("invalid item at slot %d: %w", ordinal, content.ErrPreparationProtocol)
		}
		if box.Source.NodeID == 0 {
			continue
		}
		if slot, found := index[box.Source]; found {
			slot.ambiguous = true
			index[box.Source] = slot
		} else {
			index[box.Source] = blockSlot{item: item, ordinal: ordinal}
		}
	}
	return index, nil
}

func (a *callArguments) extractInputs(ctx context.Context, prepared *content.PreparedSnapshot, tree content.TreeID) error {
	c := a.decl
	if err := a.checkPrefix(prepared); err != nil {
		return c.failure("extract", -1, err)
	}
	items, err := a.host.Items()
	if err != nil {
		return c.failure("extract", -1, err)
	}
	sources := c.children
	if c.def.Formatter != nil && c.slots.Count() != len(sources) {
		return c.failure("extract", -1, fmt.Errorf("slot count disagrees with declaration: %w", content.ErrInvalidPreparation))
	}
	a.inputs = make([]compose.Content, len(items))
	for i, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i >= len(sources) {
			return c.failure("extract", i, fmt.Errorf("unexpected normalized item: %w", layout.ErrUnsupportedCapability))
		}
		a.inputs[i], err = wholeBlock(prepared, tree, item, i, sources[i])
		if err != nil {
			return c.failure("extract", i, err)
		}
	}
	if len(items) < len(sources) {
		return c.failure("extract", len(items), fmt.Errorf("missing normalized block for %s: %w", sources[len(items)].Path, layout.ErrUnsupportedCapability))
	}
	return nil
}

// A second preparation of the same document may have used different
// prefixes. Check the prepared request before invoking any callback.
func (a *callArguments) checkPrefix(p *content.PreparedSnapshot) error {
	host, _ := a.host.Info()
	prefix, found := p.Prefix(host.Root)
	want := a.decl.def.Prefix
	if found != (want != nil) {
		return fmt.Errorf("prefix presence disagrees with declaration: %w", content.ErrInvalidPreparation)
	}
	if !found {
		return nil
	}
	origin := want.Origin
	if origin.Template == (layout.BoxSourceRef{}) {
		origin.Template = host.Root.SourceIdentity()
	}
	info, ok := prefix.Root().Info()
	text, valid := p.GeneratedText(prefix.Root())
	if !ok || !valid || info.Generated != origin || info.TextStyle != want.Style || text != want.Text {
		return fmt.Errorf("prepared prefix differs from declaration: %w", content.ErrInvalidPreparation)
	}
	return nil
}

// Match the exact Source. An anonymous wrapper around direct text can
// inherit the host's Context without representing an authored block.
func wholeBlock(prepared *content.PreparedSnapshot, tree content.TreeID, item compose.Item, ordinal int, source content.SourceRef) (compose.Content, error) {
	info, ok := item.Info()
	if !ok || info.Continued || info.Ordinal != ordinal {
		return compose.Content{}, fmt.Errorf("expected a whole item at ordinal %d", ordinal)
	}
	box, ok := info.Box.Info()
	if !ok || info.Kind != compose.BlockItem || box.Kind != layout.BoxBlock || box.Source.NodeID == 0 {
		return compose.Content{}, fmt.Errorf("expected an authored block for %s, found inline or anonymous content: %w", source.Path, layout.ErrUnsupportedCapability)
	}
	if box.Tree != tree || box.Source != source {
		return compose.Content{}, fmt.Errorf("expected %s in tree %d, got %s in tree %d", source.Path, tree, box.Source.Path, box.Tree)
	}
	block, err := item.Content()
	if err != nil {
		return compose.Content{}, err
	}
	got, ok := block.Info()
	if !ok || block.Empty() || got.Root != info.Box || !prepared.Covers(got.Root) || got.Preparation != prepared.ID() {
		return compose.Content{}, fmt.Errorf("invalid block for %s: %w", source.Path, content.ErrInvalidPreparation)
	}
	return block, nil
}
