// Package flow fits a queue of custom blocks into rectangles chosen by
// the caller. For an HTML document whose frames and page breaks are chosen
// by the paginator, bind the blocks in document flow instead.
//
// Build a register of [content.Block] entries in reading order and pass
// it to [NewBlockFlow]. Each entry needs its own source identity. The
// compose package supplies entries through Content.FlowBlock.
//
// For each rectangle, call [FillBlockFlow] with its width and height in
// CSS pixels. To compare all fitting prefixes, use [EnumerateBlockFlow].
// Trials leave the original queue available for another width or height.
//
// Check [BlockFlowSelection.Progress] before placing [BlockFlowSelection.Box].
// A partial first block makes progress even when [BlockFlowSelection.Count]
// is zero. Call [BlockFlowSelection.Accept] with the original queue version
// to obtain the next one. Its first entry holds any fixed remainder.
package flow
