package compose

import (
	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Box is a finished, immutable layout.Box. Reuse it for composition or painting.
// Check the fitting result separately before placing it in a finite receiver.
type Box = layout.Box

// BoxInfo describes allocation, baseline and retained bounds in CSS pixels.
type BoxInfo = layout.BoxInfo

// OptionalBaseline gives a baseline offset from the top of a box when present.
type OptionalBaseline = layout.OptionalBaseline

// Placement locates a child in parent-local CSS pixels.
type Placement = layout.Placement

// CompositionSpec defines the allocation and ordered children for [Compose].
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

// EmptyBox makes a source-less ordinary spacer allocation.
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

// WithVerticalBreaks declares shallow cuts between immediate non-spacer children.
// Nesting remains keep-together intent; native coverage is checked on admission.
func WithVerticalBreaks(box Box) (Box, error) {
	b, err := layout.WithVerticalBreaks(box)
	return checkedBox("vertical breaks", b, err)
}
