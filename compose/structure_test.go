package compose_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestStructureHelpers(t *testing.T) {
	h := compose.Paragraph{Text: labelRequest("Keep a backup")}
	h.Text.Style.Weight = 700
	p1 := compose.Paragraph{Text: labelRequest("Save a copy."), SpaceBefore: 4}
	p2 := compose.Paragraph{Text: labelRequest("Verify the copy."), SpaceBefore: 4}
	p3 := compose.Paragraph{Text: labelRequest("Store it separately."), SpaceBefore: 4}
	input := []compose.Paragraph{h, p1, p2, p3}
	opening := compose.KeepTogether(input[:2]...)
	body := compose.Paragraphs(input[2:]...)
	clear(input)
	if !opening.KeepTogether || body.KeepTogether ||
		!slices.Equal(opening.Paragraphs, []content.StructuredParagraph{h, p1}) ||
		!slices.Equal(body.Paragraphs, []content.StructuredParagraph{p2, p3}) {
		t.Fatal("helpers changed the supplied paragraphs or grouping")
	}
	for _, groups := range [][]content.ParagraphGroup{
		{opening, body},
		{opening, compose.KeepTogether(p2), compose.KeepTogether(p3)},
	} {
		if s, err := content.NewStructure(groups...); err != nil || !s.Valid() {
			t.Fatal("cannot declare the warning", err)
		}
	}
}

func TestStructureHelpersDelegateValidation(t *testing.T) {
	for _, tc := range []struct {
		group     content.ParagraphGroup
		paragraph int
	}{
		{compose.Paragraphs(), 0},
		{compose.KeepTogether(), 0},
		{compose.Paragraphs(compose.Paragraph{}), 1},
		{compose.KeepTogether(compose.Paragraph{}), 1},
	} {
		s, err := content.NewStructure(tc.group)
		var location *content.StructureError
		if s.Valid() || !errors.As(err, &location) || location.Group != 1 || location.Paragraph != tc.paragraph {
			t.Fatalf("unexpected validation result for %+v: %v", tc.group, err)
		}
	}
}
