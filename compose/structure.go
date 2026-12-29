package compose

import (
	"slices"

	"github.com/npillmayer/pagelayout/content"
)

// Paragraph declares unprepared text and its spacing for [content.NewStructure].
// SpaceBefore is the finite, nonnegative top margin in CSS pixels.
type Paragraph = content.StructuredParagraph

// Paragraphs groups paragraphs in reading order with ordinary paragraph breaks.
// It copies the supplied slice. [content.NewStructure] validates the group.
func Paragraphs(paragraphs ...Paragraph) content.ParagraphGroup {
	return content.ParagraphGroup{Paragraphs: slices.Clone(paragraphs)}
}

// KeepTogether groups paragraphs that must fit in the same frame. Lines may
// wrap within each paragraph. Use a separate call for each independent keep.
// It copies the supplied slice. [content.NewStructure] validates the group.
func KeepTogether(paragraphs ...Paragraph) content.ParagraphGroup {
	group := Paragraphs(paragraphs...)
	group.KeepTogether = true
	return group
}
