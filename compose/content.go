package compose

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Content is an immutable handle to prepared material still available. The zero
// value is invalid. Copies do not advance when another copy is filled.
// A producer's sequence declaration is inspectable but has no layout root.
// [Execution.ProduceSequenceChild] returns a separate, executable value
// rooted at the original child, with the sequence and its keeps attached.
// Handle equality is not a semantic comparison of remaining material.
type Content struct{ data *contentData }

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

// ContentInfo identifies the original prepared material. Different suffixes
// have the same source information. A callback group reports its common
// preparation with both Root and Block invalid. A checked child retains its
// original Root. All fields are independent value handles.
type ContentInfo struct {
	Block       content.Block // valid only for explicitly admitted custom content
	Root        content.Box
	Preparation content.PreparationID
}

// NewContent returns the whole covered normal-flow block subtree. It checks
// coverage and root kind without backend work or a live session. More detailed
// execution-profile checks occur on Layout or Fill. Empty text does not imply exhaustion.
// Reobtaining a root creates whole material, never reconstructs a remainder.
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

// Selection preserves the exact input, frozen output and remaining material
// association. Its zero value is invalid; only a service can publish selections.
type Selection struct{ data *selectionData }

type selectionData struct {
	input, rest Content
	box         layout.Box
	progress    bool
}

// Valid reports whether this is a successful selection, including no fit.
func (s Selection) Valid() bool { return s.data != nil }

// Box returns the shared immutable finished value. Invalid selections, no fit
// and exhausted input return an invalid Box. Retain the Box alone when resumption
// is no longer needed: Selection also retains its exact input/rest association.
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
