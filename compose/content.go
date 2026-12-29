package compose

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Content is an immutable handle to the available part of a prepared block,
// paragraph or custom entry. Its zero value is invalid. Filling one copy
// leaves every other copy available for another trial.
//
// A producer's sequence declaration is inspectable but has no layout root.
// [Execution.ProduceSequenceChild] returns a separate, executable value
// rooted at the original child, with the sequence and its keeps attached.
// Equal handles identify the same value. Separate extractions of the same
// source can have different handles.
type Content struct{ data *contentData }

// A custom entry has a block and no prepared root. A temporary sequence
// has a preparation and ordered leaves but no root or block. All other
// values have a prepared root, optionally with a checked child program.
// After progress, a prepared suffix carries the fitter's continuation in
// place of the checked program. A custom suffix lives in the block itself.
// Exhaustion is explicit because a whole input can contain no visible text.
type contentData struct {
	block    content.Block
	sequence *sequenceIdentity      // rootless group issued during a callback
	checked  *content.PreparedInput // whole child with its checked sequence
	logical  []Content              // custom block items or the flat leaves of a sequence
	keeps    []layout.ParagraphKeep // ranges over the leaves of a sequence
	producer layout.Capability
	prepared content.PreparedSnapshot
	root     content.Box
	empty    bool
	// An identity token, never a pointer back to mutable execution state.
	service      *serviceIdentity
	continuation content.FitContinuation
	scope        *contentScope
}

// Copies and remainders share an extraction scope. Its parent and original
// ordinal identify the child even when earlier siblings have been consumed.
type contentScope struct {
	parent  *contentData
	ordinal int
}

// ContentInfo identifies the source of a [Content] value. A temporary
// group reports only its common preparation. A checked child retains its
// original root. Use [Selection.Rest] to resume a trial.
type ContentInfo struct {
	Block       content.Block         // custom entry, including any fixed suffix
	Root        content.Box           // original prepared block or paragraph
	Preparation content.PreparationID // shared by all scopes of the same preparation
}

// NewContent returns the whole covered normal-flow block subtree. It checks
// coverage and root kind without backend work or a live session. Layout
// and fitting check the supported block structure. Calling NewContent
// again starts at the beginning, even for a root taken from a remainder.
func NewContent(prepared *content.PreparedSnapshot, root content.Box) (Content, error) {
	if !prepared.Covers(root) {
		return Content{}, failure("new content", root, fmt.Errorf("%w: root is not covered by preparation", ErrInvalidContent))
	}
	info, ok := root.Info()
	if !ok || !layout.IsBlockLevel(info.Kind) {
		return Content{}, failure("new content", root, fmt.Errorf("%w: normal-flow block root required", ErrInvalidContent))
	}
	// Copy the public wrapper so overwriting the caller's wrapper cannot change
	// this value. The backing preparation/source snapshot is immutable.
	return Content{&contentData{prepared: *prepared, root: root}}, nil
}

// Valid reports whether this value was constructed successfully. It does not
// promise that its execution resources remain available.
func (c Content) Valid() bool { return c.data != nil }

// The original root alone identifies neither a checked sequence nor a
// continuation. After a successful fill the checkpoint carries the program.
func (c Content) preparedInput() (content.PreparedInput, error) {
	d := c.data
	if d.checked != nil {
		return *d.checked, nil
	}
	return content.NewPreparedInput(&d.prepared, d.root, d.continuation)
}

// Info returns original source information, including after execution closes.
// A child, its checked sequence and a remainder can all have the same
// Root. Keep the Content itself for layout, binding or resumption.
func (c Content) Info() (ContentInfo, bool) {
	if !c.Valid() {
		return ContentInfo{}, false
	}
	return ContentInfo{Block: c.data.block, Root: c.data.root, Preparation: c.data.prepared.ID()}, true
}

// Producer returns the immutable capability that produced this value, when any.
// It retains no callback or execution owner and is not resumption authority.
func (c Content) Producer() layout.Capability {
	if !c.Valid() {
		return layout.Capability{}
	}
	return c.data.producer
}

// Empty reports a valid, exhausted value, not visually empty source material.
// It returns false for invalid values. Only execution establishes exhaustion.
func (c Content) Empty() bool { return c.Valid() && c.data.empty }

// Selection pairs the exact input of a layout or fitting trial with its
// finished [Box] and remaining [Content]. The zero value is invalid.
// Check [Selection.Progress] before placing the box.
type Selection struct{ data *selectionData }

type selectionData struct {
	input, rest Content
	box         layout.Box
	progress    bool
}

// Valid reports whether this is a successful selection, including no fit.
func (s Selection) Valid() bool { return s.data != nil }

// Box returns the shared immutable result. Invalid selections, no fit and
// exhausted input return an invalid box. Keep just the box for painting
// to release the selection's references to the input and remainder.
func (s Selection) Box() Box {
	if !s.Valid() {
		return Box{}
	}
	return s.data.box
}

// Rest returns the exact unconsumed Content, or invalid Content on an invalid
// selection. No fit returns the unchanged input. Complete consumption returns
// valid exhausted Content, for which Empty reports true.
func (s Selection) Rest() Content {
	if !s.Valid() {
		return Content{}
	}
	return s.data.rest
}

// Progress reports logical consumption, including completing zero-height
// material. It is false for invalid selections, no fit and exhausted input.
func (s Selection) Progress() bool { return s.Valid() && s.data.progress }
