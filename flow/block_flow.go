package flow

import (
	"context"
	"errors"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
)

// ErrBlockFlowSelection indicates invalid entries, a malformed request or
// a selection applied to a different flow version.
var ErrBlockFlowSelection = errors.New("invalid or foreign block-flow selection")

// BlockFlow is a persistent FIFO of explicitly admitted entries.
// It is the bounded custom-flow bridge, independent of source-document spans,
// ownership activation, page search and dynamic template constraints.
type BlockFlow struct{ data *blockFlowData }
type blockFlowData struct {
	queue registers.Register[content.Block]
}

// NewBlockFlow snapshots a persistent register version without invoking layout.
// Register storage remains generic; admission and fitting policy live here.
func NewBlockFlow(queue registers.Register[content.Block]) (BlockFlow, error) {
	seen := map[layout.BoxSourceRef]bool{}
	for b, rest, ok := queue.Take(); ok; b, rest, ok = rest.Take() {
		if !b.Valid() || seen[b.SourceIdentity()] {
			return BlockFlow{}, ErrBlockFlowSelection
		}
		seen[b.SourceIdentity()] = true
	}
	return BlockFlow{&blockFlowData{queue}}, nil
}

// Valid reports whether s is an initialized flow, including a drained one.
func (s BlockFlow) Valid() bool { return s.data != nil }

// Register returns the persistent FIFO for this version, including any partial head.
func (s BlockFlow) Register() registers.Register[content.Block] {
	if !s.Valid() {
		return registers.Register[content.Block]{}
	}
	return s.data.queue
}

// BlockFlowSelection associates frozen output with precisely one input version.
// Inspection or rejection does not advance it. The Box alone retains no queue,
// formatter, preparation service or resumption authority.
type BlockFlowSelection struct {
	from, to *blockFlowData
	output   layout.Box
	count    int
	progress bool
}

// Valid reports whether the trial completed, including a no-fit result.
func (s BlockFlowSelection) Valid() bool { return s.from != nil }

// Box returns frozen output, or a zero box when the trial made no progress.
func (s BlockFlowSelection) Box() layout.Box { return s.output }

// Count reports fully consumed entries; use Progress to include partial entries.
func (s BlockFlowSelection) Count() int { return s.count }

// Progress includes partial entries and completed entries of zero height.
func (s BlockFlowSelection) Progress() bool { return s.progress }

// Accept returns the selected suffix only for the exact input version. Applying
// it to the advanced state fails, including for zero-height consumed entries.
// As with other persistent values, accepting against the original version again
// returns the same suffix; no mutable global commit or one-use ticket is implied.
func (s BlockFlowSelection) Accept(from BlockFlow) (BlockFlow, error) {
	if !s.Valid() || !from.Valid() || s.from != from.data {
		return BlockFlow{}, ErrBlockFlowSelection
	}
	return BlockFlow{s.to}, nil
}

// FillBlockFlow selects most logical progress only after exhaustive enumeration.
// A partial final entry remains at the queue head as its exact fixed remainder.
// Errors and interruption publish no selection. Trials never mutate the input.
func FillBlockFlow(ctx context.Context, from BlockFlow, req content.BlockRequest, executor layout.ContainerExecutor) (BlockFlowSelection, error) {
	if ctx == nil || !from.Valid() || req.Complete {
		return BlockFlowSelection{}, ErrBlockFlowSelection
	}
	inputs := blockFlowInputs(from)
	selected, err := content.FitBlocks(ctx, inputs, req, executor)
	if err != nil {
		return BlockFlowSelection{}, err
	}
	return blockFlowSelection(from, selected), nil
}

// EnumerateBlockFlow exposes the same legal alternatives as direct block fitting.
// Each selection is qualified to from; only Accept advances the caller's state.
func EnumerateBlockFlow(ctx context.Context, from BlockFlow, req content.BlockRequest, executor layout.ContainerExecutor, yield func(BlockFlowSelection) bool) (layout.FitEnumeration, error) {
	if ctx == nil || !from.Valid() || req.Complete || yield == nil {
		return layout.FitFailed, ErrBlockFlowSelection
	}
	return content.EnumerateBlocks(ctx, blockFlowInputs(from), req, executor, func(a content.BlockSelection) bool { return yield(blockFlowSelection(from, a)) })
}

func blockFlowInputs(from BlockFlow) []content.Block {
	var inputs []content.Block
	for b, rest, ok := from.data.queue.Take(); ok; b, rest, ok = rest.Take() {
		inputs = append(inputs, b)
	}
	return inputs
}

func blockFlowSelection(from BlockFlow, selected content.BlockSelection) BlockFlowSelection {
	to := from.data
	if selected.Progress() {
		queue := from.data.queue
		for i := 0; i < selected.Count(); i++ {
			_, queue, _ = queue.Take()
		}
		rest := selected.Rest()
		if len(rest) > 0 {
			head, _ := queue.First()
			if head != rest[0] {
				_, queue, _ = queue.Take()
				queue = queue.Prepend(rest[0])
			}
		}
		to = &blockFlowData{queue}
	}
	return BlockFlowSelection{from: from.data, to: to, output: selected.Box(), count: selected.Count(), progress: selected.Progress()}
}
