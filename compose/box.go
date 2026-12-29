package compose

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Box is a finished, immutable [layout.Box]. Its zero value is invalid.
// Copies share geometry and retained content for composition or painting.
// Check the fitting result separately before placing it in a finite receiver.
type Box = layout.Box

// BoxInfo describes allocation, baseline and retained bounds in CSS pixels.
// Descendants can extend beyond the allocated width and height.
type BoxInfo = layout.BoxInfo

// OptionalBaseline gives an offset from the top of the allocation. If
// Present, Y must lie between zero and the box height, inclusive.
// The zero value leaves the baseline unspecified.
type OptionalBaseline = layout.OptionalBaseline

// Placement locates a child's origin in parent-local CSS pixels. Signed
// offsets and overlap are allowed. Slice order determines traversal.
type Placement = layout.Placement

// CompositionSpec defines the allocation and ordered children for [Compose].
// Use finite, nonnegative dimensions and finite offsets. Children keep
// their existing sizes even if they extend outside the allocation.
type CompositionSpec = layout.CompositionSpec

// BoxError reports invalid geometry and the affected child when available.
type BoxError = layout.BoxError

// ErrInvalidBox identifies invalid box construction or retention.
var ErrInvalidBox = layout.ErrInvalidBox

// ErrOverlappingContent identifies duplicate logical source coverage.
var ErrOverlappingContent = content.ErrOverlappingContent

func checkedBox(op string, box Box, err error) (Box, error) {
	if err == nil {
		err = content.ValidateBox(box)
	}
	if err != nil {
		return Box{}, failure(op, content.Box{}, err)
	}
	return box, nil
}

// Compose assembles a complete Box and checks native logical coverage, including
// descendants assembled with lower-level core functions. It consumes no Content.
func Compose(spec CompositionSpec) (Box, error) {
	b, err := layout.Compose(spec)
	return checkedBox("compose", b, err)
}

// EmptyBox makes a spacer with finite, nonnegative dimensions in CSS pixels.
func EmptyBox(width, height float32) (Box, error) { return layout.EmptyBox(width, height) }

// HSpace returns a zero-height horizontal spacer of the given width in CSS pixels.
func HSpace(width float32) (Box, error) { return layout.HSpace(width) }

// VSpace returns a zero-width vertical spacer of the given height in CSS pixels.
func VSpace(height float32) (Box, error) { return layout.VSpace(height) }

// HBox packs fixed allocations with top alignment and rejects duplicate native
// coverage. Existing source margins are already part of each child's allocation.
func HBox(boxes ...Box) (Box, error) {
	b, err := layout.HBox(boxes...)
	return checkedBox("hbox", b, err)
}

// VBox packs fixed allocations with left alignment, preserving nested groups.
// It applies no CSS margin collapse and rejects duplicate native coverage.
func VBox(boxes ...Box) (Box, error) {
	b, err := layout.VBox(boxes...)
	return checkedBox("vbox", b, err)
}

// WithVerticalBreaks declares cuts between adjacent non-spacer children
// of an undecorated vertical assembly without a baseline. Each immediate
// child stays intact. The fitter handles these cuts without a callback.
func WithVerticalBreaks(box Box) (Box, error) {
	b, err := layout.WithVerticalBreaks(box)
	return checkedBox("vertical breaks", b, err)
}
