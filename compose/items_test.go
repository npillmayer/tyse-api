package compose_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

type itemWant struct {
	id        string
	ordinal   int
	kind      compose.ItemKind
	continued bool
}

func inspectItems(t *testing.T, doc *content.Document, c compose.Content, want ...itemWant) []compose.Item {
	t.Helper()
	items, err := c.Items()
	if err != nil {
		t.Fatal(err)
	}
	var got []itemWant
	for _, item := range items {
		info, ok := item.Info()
		if !ok || !item.Valid() || !info.Box.Valid() {
			t.Fatal("invalid item", info)
		}
		box, _ := info.Box.Info()
		source, _ := doc.NodeSource(box.Source.NodeID)
		id := ""
		for _, attr := range source.Attributes {
			if attr.Key == "id" {
				id = attr.Val
			}
		}
		got = append(got, itemWant{id, info.Ordinal, info.Kind, info.Continued})
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("items = %+v, want %+v", got, want)
	}
	return items
}

func TestItemsFollowExactParentRemainder(t *testing.T) {
	f := newFixture(t, `<p id="a" style="margin:0">A</p><section id="b"><p style="margin:0">BC</p><p style="margin:0">D</p></section><p id="c" style="margin:0">E</p>`)
	wholeWant := []itemWant{{"a", 0, compose.BlockItem, false}, {"b", 1, compose.BlockItem, false}, {"c", 2, compose.BlockItem, false}}
	original := inspectItems(t, f.doc, f.whole, wholeWant...)
	for _, tc := range []struct {
		name   string
		height float32
		want   []itemWant
	}{
		{"no fit", 0, wholeWant},
		{"before middle child", 10, []itemWant{{"b", 1, compose.BlockItem, false}, {"c", 2, compose.BlockItem, false}}},
		{"inside middle child's paragraph", 20, []itemWant{{"b", 1, compose.BlockItem, true}, {"c", 2, compose.BlockItem, false}}},
		{"between middle child's descendants", 30, []itemWant{{"b", 1, compose.BlockItem, true}, {"c", 2, compose.BlockItem, false}}},
		{"after middle child", 40, []itemWant{{"c", 2, compose.BlockItem, false}}},
		{"exhausted", 50, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selection := fill(t, f.service, f.whole, 10, tc.height)
			calls := f.backend.calls
			inspectItems(t, f.doc, selection.Rest(), tc.want...)
			if f.backend.calls != calls {
				t.Fatal("inspection executed fitting")
			}
			inspectItems(t, f.doc, f.whole, wholeWant...)
		})
	}
	// Retained descriptors still refer to the availability of their original
	// parent. Inspecting/filling a newer remainder cannot retarget them.
	for _, item := range original {
		info, _ := item.Info()
		if info.Continued {
			t.Fatal("later filling changed an earlier item")
		}
	}
	first := fill(t, f.service, f.whole, 10, 20)
	second := fill(t, f.service, first.Rest(), 20, 10)
	inspectItems(t, f.doc, first.Rest(), itemWant{"b", 1, compose.BlockItem, true}, itemWant{"c", 2, compose.BlockItem, false})
	inspectItems(t, f.doc, second.Rest(), itemWant{"b", 1, compose.BlockItem, true}, itemWant{"c", 2, compose.BlockItem, false})
	finished := fill(t, f.service, second.Rest(), 10, 20)
	if !finished.Rest().Empty() {
		t.Fatal("inspection disturbed exact resumption")
	}
}

func TestItemsUseNormalizedBlocksAndParagraphGroups(t *testing.T) {
	f := newFixture(t, `before <em>inline</em><p id="block">middle</p>after <span>inline</span>`)
	items := inspectItems(t, f.doc, f.whole,
		itemWant{"", 0, compose.BlockItem, false},
		itemWant{"block", 1, compose.BlockItem, false},
		itemWant{"", 2, compose.BlockItem, false})
	for _, index := range []int{0, 2} {
		info, _ := items[index].Info()
		box, _ := info.Box.Info()
		if box.Kind != layout.BoxAnonymousBlock {
			t.Fatal("anonymous wrapper lost", box)
		}
	}
	inline := newFixture(t, `A<em>B</em><span style="display:inline-block">atomic</span>C`)
	group := inspectItems(t, inline.doc, inline.whole, itemWant{"", 0, compose.ParagraphItem, false})
	info, _ := group[0].Info()
	box, _ := info.Box.Info()
	if box.Kind != layout.BoxAnonymousInline || len(inline.prepared.Groups()) < 2 {
		t.Fatal("paragraph inspection flattened or omitted its atomic interior")
	}
	if f.backend.calls != 0 || inline.backend.calls != 0 {
		t.Fatal("source inspection performed layout")
	}
}

func TestItemsParagraphRemainderAndPendingEmptyChild(t *testing.T) {
	paragraph := newFixture(t, "ABC")
	inspectItems(t, paragraph.doc, paragraph.whole, itemWant{"", 0, compose.ParagraphItem, false})
	prefix := fill(t, paragraph.service, paragraph.whole, 10, 10)
	inspectItems(t, paragraph.doc, prefix.Rest(), itemWant{"", 0, compose.ParagraphItem, true})
	inspectItems(t, paragraph.doc, fill(t, paragraph.service, prefix.Rest(), 20, 10).Rest())

	f := newFixture(t, `<p id="a" style="margin:0">A</p><p id="empty" style="margin:0;border-top:1px solid black"></p><p id="c" style="margin:0">C</p>`)
	pending := fill(t, f.service, f.whole, 10, 10)
	inspectItems(t, f.doc, pending.Rest(), itemWant{"empty", 1, compose.BlockItem, false}, itemWant{"c", 2, compose.BlockItem, false})
	consumed := fill(t, f.service, pending.Rest(), 10, 1)
	if !consumed.Progress() || fragmentText(consumed) != "" {
		t.Fatal("empty child must consume its decoration")
	}
	inspectItems(t, f.doc, consumed.Rest(), itemWant{"c", 2, compose.BlockItem, false})

	zero := newFixture(t, `<p id="empty"></p><p id="next">X</p>`)
	inspectItems(t, zero.doc, zero.whole, itemWant{"empty", 0, compose.BlockItem, false}, itemWant{"next", 1, compose.BlockItem, false})
	zeroPrefix := fill(t, zero.service, zero.whole, 10, 0)
	if !zeroPrefix.Progress() || selectedFragment(zeroPrefix).Extent().H != 0 {
		t.Fatal("empty group should progress at zero height")
	}
	inspectItems(t, zero.doc, zeroPrefix.Rest(), itemWant{"next", 1, compose.BlockItem, false})
}

// A legal zero-height prefix advances Step while Offset stays zero. Inspection
// must use exact structural/paragraph facts, not visible text or byte offsets.
type stepFitter struct{ *cellBackend }

func (b stepFitter) FitGroup(_ context.Context, h content.GroupHandle, r content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.calls++
	if r.From == (layout.ParagraphPosition{}) {
		if !yield(layout.ParagraphAlternative{
			End: layout.ParagraphPosition{Step: 1}, Checkpoint: &cellPayload{serial: 7}, Output: &cellPayload{},
		}) {
			return layout.FitStopped, nil
		}
	} else if cp, ok := r.Checkpoint.(*cellPayload); !ok || r.From != (layout.ParagraphPosition{Step: 1}) || cp.serial != 7 {
		return layout.FitFailed, content.ErrPreparationProtocol
	}
	text := h.(*cellHandle).input.Text
	if !yield(layout.ParagraphAlternative{
		End: layout.ParagraphPosition{Offset: uint64(len(text))}, Complete: true,
		Extent: layout.InlineExtent{W: 10, H: 10}, Output: &cellPayload{text: []byte(text)},
	}) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}

func TestItemsRecognizeWithinOffsetProgress(t *testing.T) {
	for _, tc := range []struct {
		name string
		html string
		want itemWant
	}{
		{"paragraph", "X", itemWant{"", 0, compose.ParagraphItem, true}},
		{"nested block", `<section id="b"><p>X</p></section>`, itemWant{"b", 0, compose.BlockItem, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.html)
			service, err := compose.NewLayoutService(f.prepared, f.session, stepFitter{f.backend})
			if err != nil {
				t.Fatal(err)
			}
			defer service.Close()
			prefix := fill(t, service, f.whole, 10, 0)
			if !prefix.Progress() || prefix.Rest().Empty() {
				t.Fatal("within-offset step did not produce a remainder")
			}
			inspectItems(t, f.doc, prefix.Rest(), tc.want)
			last := fill(t, service, prefix.Rest(), 10, 10)
			if !last.Rest().Empty() || fragmentText(last) != "X" {
				t.Fatal("inspection disturbed within-offset carry")
			}
		})
	}
}

func TestItemsAreCopiedAndIndependentOfExecutionLifetime(t *testing.T) {
	f := newFixture(t, `<p id="a">AB</p><p id="b">C</p>`)
	first := fill(t, f.service, f.whole, 10, 10)
	want := []itemWant{{"a", 0, compose.BlockItem, true}, {"b", 1, compose.BlockItem, false}}
	items := inspectItems(t, f.doc, first.Rest(), want...)
	retained := items[0]
	original, _ := retained.Info()
	info := original
	info.Ordinal, info.Continued, info.Box = 999, false, content.Box{}
	items[0] = compose.Item{}
	again := inspectItems(t, f.doc, first.Rest(), want...)
	if copied, _ := retained.Info(); copied != original || !reflect.DeepEqual(again[0], retained) {
		t.Fatal("copied inspection or repeated parent association changed")
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}
	calls := f.backend.calls
	inspectItems(t, f.doc, first.Rest(), want...)
	inspectItems(t, f.doc, f.whole, itemWant{"a", 0, compose.BlockItem, false}, itemWant{"b", 1, compose.BlockItem, false})
	if copied, ok := retained.Info(); !ok || !retained.Valid() || copied != original || f.backend.calls != calls {
		t.Fatal("inspection depends on live execution")
	}
	var zero compose.Content
	if items, err := zero.Items(); items != nil || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("invalid content inspection", items, err)
	}
	var item compose.Item
	if info, ok := item.Info(); ok || item.Valid() || info != (compose.ItemInfo{}) {
		t.Fatal("invalid item inspection", info)
	}
}
