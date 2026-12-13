// Package flow fits a queue of custom blocks into a finite space.
// The caller chooses the receiving rectangles and which trials to accept.
// Each queue is independent of document pagination and page templates.
//
// Build a register of content.Block entries in reading order and pass it to
// [NewBlockFlow]. Use [FillBlockFlow] for the most logical progress, or
// [EnumerateBlockFlow] to compare all fitting prefixes. Dimensions are CSS pixels.
//
// Check [BlockFlowSelection.Progress] before placing [BlockFlowSelection.Box].
// A partial block can make progress without completing an entry. Call
// [BlockFlowSelection.Accept] with the exact input version to obtain the next
// queue, including any fixed remainder at its head. Other trials can reuse the
// original version.
package flow
