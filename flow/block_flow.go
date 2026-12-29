package flow

import (
	"context"
	"errors"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/css-box-layout/registers"
	"github.com/npillmayer/pagelayout/content"
)

// ErrBlockFlowSelection reports an invalid or repeated entry, invalid
// flow or selection, a version mismatch, a nil context or visitor, or a
// request for complete layout. Other fitting errors retain their causes.
var ErrBlockFlowSelection = errors.New("invalid or foreign block-flow selection")

// BlockFlow holds an immutable version of a queue of custom blocks.
// Copies share that version. The zero value is invalid. Use [NewBlockFlow]
// even for an empty queue.
type BlockFlow struct{ data *blockFlowData }

// Each new version gets a distinct address. Equal queue contents cannot
// establish that a selection was made against this particular trial input.
type blockFlowData struct {
	queue registers.Register[content.Block]
}

// NewBlockFlow takes a snapshot of queue without invoking layout. Every
// entry must be valid and have a distinct source identity. A new call
// creates a fresh version even when passed the same register.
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

// Register returns this version's queue, including any partial first block.
// An invalid flow returns the zero register. Use [BlockFlow.Valid] to
// distinguish it from a valid empty flow.
func (s BlockFlow) Register() registers.Register[content.Block] {
	if !s.Valid() {
		return registers.Register[content.Block]{}
	}
	return s.data.queue
}

// BlockFlowSelection associates a trial's output and remaining queue
// with one input version. The zero value is invalid. Keep the selection
// to accept the trial later. Its box alone retains no queue or services.
type BlockFlowSelection struct {
	from, to *blockFlowData
	output   layout.Box
	count    int
	progress bool
}

// Valid reports whether the selection has an input version. This includes
// a successful [FillBlockFlow] call in which nothing fit.
func (s BlockFlowSelection) Valid() bool { return s.from != nil }

// Box returns frozen output, or a zero box when the trial made no progress.
func (s BlockFlowSelection) Box() layout.Box { return s.output }

// Count reports fully consumed entries. Use [BlockFlowSelection.Progress]
// to detect a partial first entry.
func (s BlockFlowSelection) Count() int { return s.count }

// Progress includes partial entries and completed entries of zero height.
func (s BlockFlowSelection) Progress() bool { return s.progress }

// Accept returns the remaining queue for the exact version used in the trial.
// Repeating the call with that version returns the same result. A trial
// without progress returns the original version. Any progress, including
// consuming a zero-height entry, creates a new version. Using a different
// version or an invalid selection returns [ErrBlockFlowSelection].
func (s BlockFlowSelection) Accept(from BlockFlow) (BlockFlow, error) {
	if !s.Valid() || !from.Valid() || s.from != from.data {
		return BlockFlow{}, ErrBlockFlowSelection
	}
	return BlockFlow{s.to}, nil
}

// FillBlockFlow selects the fitting prefix with the most logical progress.
// Supply a finite rectangle in CSS pixels and leave req.Complete false.
// Supply executor for responsive blocks and req.Fragments for blocks that
// declare a custom fragmenter. Both are borrowed for this call.
//
// A successful trial leaves from unchanged. If nothing fits, the selection
// is valid with no progress. On error or interruption the selection is
// invalid. A partial final entry leaves its fixed remainder at the front
// of the queue returned by [BlockFlowSelection.Accept].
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

// EnumerateBlockFlow calls yield synchronously for each fitting prefix
// of from, using the same request and services as [FillBlockFlow].
// Return false to stop with [layout.FitStopped]. Only [layout.FitExhausted]
// indicates a complete search. Cancellation and work limits are failures.
// Check the status and error before relying on an exhaustive comparison.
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
		// Count removes only whole entries. A split can change the head
		// even when Count is zero. Compare handles because the suffix
		// shares the original block's source identity.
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
