package integration_test

import (
	"reflect"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	prep "github.com/npillmayer/pagelayout/preparation/typography"
	"github.com/npillmayer/typography/glyphing/paragraph"
	"github.com/npillmayer/typography/render"
	"github.com/npillmayer/tyse-api/compose"
)

func TestRealFontExtensionChildren(t *testing.T) {
	for _, tc := range []struct {
		name, policy, body string
		width, height      float32
		nextWidth          float32
		paragraph          bool
	}{
		// Gentium's normal line height is about 29.30px; an atomic line is
		// about 36.62px. These receivers admit exactly one such line.
		{"block manual carry", "manual", "co&shy;operate", 30, 30, 120, false},
		{"block accepted atomic", "none", `<span style="display:inline-block;width:50%">One</span> <span style="display:inline-block;width:50%">Two</span>`, 100, 40, 80, false},
		{"paragraph manual carry", "manual", "co&shy;operate", 30, 30, 120, true},
		{"paragraph accepted atomic", "none", `<span style="display:inline-block;width:50%">One</span> <span style="display:inline-block;width:50%">Two</span>`, 100, 40, 80, true},
	} {
		for _, complete := range []bool{false, true} {
			name := tc.name + "/fill"
			if complete {
				name = tc.name + "/layout"
			}
			t.Run(name, func(t *testing.T) {
				backend, calls := boxPreparation(t)
				doc := load(t, `<body style="font-size:20px;hyphens:`+tc.policy+`"><section>`+tc.body+`</section><p>TAIL</p></body>`)
				src := prepareSource(t, doc, backend, prep.FittingAdapter())
				first, err := src.service.Fill(t.Context(), src.whole, compose.FillRequest{Width: tc.width, Height: tc.height, Policy: compose.MostProgress})
				if err != nil || !first.Progress() || first.Rest().Empty() {
					t.Fatal("real-font prefix", first.Progress(), first.Rest().Empty(), err)
				}
				before := extensionGeometry(extensionFragment(first))
				prefix := inspectSelection(t, first)
				firstGroup, _ := prefix.Group(prefix.Groups()[0])
				if tc.policy == "manual" {
					checkDiscretionaryBreak(t, firstGroup.Coverage)
				}
				counts := calls.counts()
				child := continuedChild(t, first.Rest(), tc.paragraph)
				if calls.counts() != counts {
					t.Fatal("extraction invoked preparation/shaping")
				}
				var last compose.Selection
				if complete {
					last, err = src.service.Layout(t.Context(), child, compose.LayoutRequest{Width: tc.nextWidth})
				} else {
					last, err = src.service.Fill(t.Context(), child, compose.FillRequest{Width: tc.nextWidth, Height: 300, Policy: compose.MostProgress})
				}
				if err != nil || !last.Progress() || !last.Rest().Empty() {
					t.Fatal("child completion", last, err)
				}
				frozen := inspectSelection(t, last)
				suffixGroup, _ := frozen.Group(frozen.Groups()[0])
				if tc.paragraph {
					checkParagraphRoot(t, extensionFragment(last), suffixGroup)
				}
				geometry := extensionGeometry(extensionFragment(last))
				if from, to := suffixGroup.Info.From, firstGroup.Info.To; from.Offset != to.Offset || from.NextKnot != to.NextKnot {
					t.Fatal("child lost exact paragraph carry")
				}
				if tc.policy == "none" {
					firstAtomic, secondAtomic := firstGroup.Input.Atomics[0], firstGroup.Input.Atomics[1]
					if before[firstAtomic.SourceIdentity()].Content.W != 50 || geometry[secondAtomic.SourceIdentity()].Content.W != 40 {
						t.Fatal("atomic geometry did not preserve old/new receiving widths")
					}
					if _, ok := geometry[firstAtomic.SourceIdentity()]; ok {
						t.Fatal("consumed atomic was republished")
					}
				}
				if _, ok := geometry[doc.Residual().Root.SourceIdentity()]; ok {
					t.Fatal("child has parent geometry")
				}
				// Independently resume the original parent fitter. Its first groups
				// provide a source-coverage and rendering reference for this child;
				// the following TAIL group must be absent from the child result.
				native, err := content.NewFitter(src.prepared, src.session, doc.Residual().Root)
				if err != nil {
					t.Fatal(err)
				}
				nativeFirst := fitted(t, src.prepared, src.session, native, fitRequest(tc.width, tc.height, content.FitContinuation{}))[0]
				nativeLast := fitted(t, src.prepared, src.session, native, fitRequest(tc.nextWidth, 300, nativeFirst.Continuation()))[0].Fragment()
				proofs := realFragmentProofs(t, frozen)
				checkParentResumption(t, frozen, nativeLast, proofs)
				if !reflect.DeepEqual(before, extensionGeometry(extensionFragment(first))) {
					t.Fatal("old parent fragment changed")
				}
				if err := src.service.Close(); err != nil {
					t.Fatal(err)
				}
				if err := src.session.Close(); err != nil {
					t.Fatal(err)
				}
				calls.sealed = true
				if !reflect.DeepEqual(proofs, realFragmentProofs(t, frozen)) {
					t.Fatal("frozen child rendering changed after closure")
				}
			})
		}
	}
}

func checkParagraphRoot(t *testing.T, fragment *content.FitFragment, group prep.FragmentGroup) {
	t.Helper()
	if fragment.Root() != group.Input.Group || len(fragment.Containers()) != 0 {
		t.Fatal("paragraph root/container output")
	}
	if _, ok := extensionGeometry(fragment)[group.Input.Owner.SourceIdentity()]; ok {
		t.Fatal("paragraph published source owner geometry")
	}
	if selected := fragment.SelectedRoot(); !selected.Valid() || selected.Box() != group.Input.Group {
		t.Fatal("paragraph selected root")
	}
}

func checkDiscretionaryBreak(t *testing.T, coverage []prep.FragmentSource) {
	t.Helper()
	for _, c := range coverage {
		if c.Coverage.Kind == paragraph.ReplacementCoverage {
			return
		}
	}
	t.Fatal("fixture did not select a discretionary break")
}

func continuedChild(t *testing.T, rest compose.Content, paragraph bool) compose.Content {
	t.Helper()
	items, err := rest.Items()
	if err != nil || len(items) != 2 {
		t.Fatal("parent remainder", items, err)
	}
	item, _ := items[0].Info()
	if !item.Continued {
		t.Fatal("fixture did not leave a continued block")
	}
	child, err := items[0].Content()
	if err != nil {
		t.Fatal(err)
	}
	if paragraph {
		paragraphs, err := child.Items()
		if err != nil || len(paragraphs) != 1 {
			t.Fatal("paragraph item", err)
		}
		child, err = paragraphs[0].Content()
		if err != nil {
			t.Fatal(err)
		}
		if leaves, err := child.Items(); err != nil || len(leaves) != 0 {
			t.Fatal("paragraph leaf", err)
		}
	}

	return child
}

func checkParentResumption(t *testing.T, frozen, nativeLast *prep.Fragment, proofs []*render.ParagraphProof) {
	t.Helper()
	if len(nativeLast.Groups()) != len(frozen.Groups())+1 {
		t.Fatal("child boundary did not exclude following paragraph")
	}
	referenceProofs := realFragmentProofs(t, nativeLast)
	for i, id := range frozen.Groups() {
		got, _ := frozen.Group(id)
		want, _ := nativeLast.Group(nativeLast.Groups()[i])
		if got.Input.Group.SourceIdentity() != want.Input.Group.SourceIdentity() || !sameExtensionCoverage(got.Coverage, want.Coverage) || !reflect.DeepEqual(got.Info, want.Info) || !reflect.DeepEqual(proofs[i], referenceProofs[i]) {
			t.Fatal("scoped carry differs from native parent resumption", i)
		}
	}

}

func TestRealFontExtensionWholeLayoutOverflowAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		paragraph  bool
	}{
		{"block overflow", "UnbreakableWord", false},
		{"paragraph overflow", "UnbreakableWord", true},
		{"empty block", "", false},
		{"empty paragraph", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, calls := boxPreparation(t)
			doc := load(t, `<body style="font-size:20px;hyphens:none"><p style="width:1px">`+tc.text+`</p></body>`)
			src := prepareSource(t, doc, backend, prep.FittingAdapter())
			input := src.whole
			depth := 1
			if tc.paragraph {
				depth = 2
			}
			for range depth {
				items, err := input.Items()
				if err != nil || len(items) != 1 {
					t.Fatal("items", err)
				}
				input, err = items[0].Content()
				if err != nil {
					t.Fatal(err)
				}
			}
			got, err := src.service.Layout(t.Context(), input, compose.LayoutRequest{Width: 1})
			if err != nil || !got.Progress() || !got.Rest().Empty() {
				t.Fatal("whole layout", got, err)
			}
			frozen := inspectSelection(t, got)
			if len(frozen.Groups()) != 1 {
				t.Fatal("frozen paragraph", frozen.Groups())
			}
			group, _ := frozen.Group(frozen.Groups()[0])
			if group.Info.Status != paragraph.FitComplete || group.Info.From.Offset != 0 {
				t.Fatal("not a whole paragraph", group.Info)
			}
			if tc.text != "" {
				if !group.Info.Overfull || extensionFragment(got).Extent().W <= 1 {
					t.Fatal("overflow missing", group.Info, extensionFragment(got).Extent())
				}
				finite, err := src.service.Fill(t.Context(), input, compose.FillRequest{Width: 1, Height: 1000, Policy: compose.MostProgress})
				if err != nil || finite.Progress() {
					t.Fatal("overflow accepted by Fill", err)
				}
			} else if extensionFragment(got).Extent().H != 0 {
				t.Fatal("empty paragraph has height")
			}
			proofs := realFragmentProofs(t, frozen)
			src.service.Close()
			src.session.Close()
			calls.sealed = true
			if !reflect.DeepEqual(proofs, realFragmentProofs(t, frozen)) {
				t.Fatal("frozen rendering changed")
			}
		})
	}
}
