package compose_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func completeLayout(t testing.TB, s *compose.LayoutService, c compose.Content, width float32) compose.Selection {
	t.Helper()
	got, err := s.Layout(context.Background(), c, compose.LayoutRequest{Width: width})
	if err != nil || !got.Valid() || !got.Progress() || !got.Rest().Empty() || selectedFragment(got) == nil {
		t.Fatalf("Layout(%g): valid=%v progress=%v empty=%v error=%v", width, got.Valid(), got.Progress(), got.Rest().Empty(), err)
	}
	return got
}

func TestLayoutWholeAndContinuedScopes(t *testing.T) {
	f := newFixture(t, `<section style="width:20px;margin:2px;padding:3px;border:1px solid black">ABCDEFGH</section><p>TAIL</p>`)
	f.backend.ties = true
	first := fill(t, f.service, f.whole, 40, 16)
	if fragmentText(first) != "AB" {
		t.Fatal("fixture did not cut decorated block")
	}
	proof := selectedFragment(first).Paragraphs()[0].Output.(*cellPayload)
	oldGeometry := sourceGeometry(selectedFragment(first))
	wholeBlock := childContent(t, f.whole, 0)
	continuedBlock := childContent(t, first.Rest(), 0)
	wholeParagraph := childContent(t, wholeBlock, 0)
	continuedParagraph := childContent(t, continuedBlock, 0)
	blockInfo, _ := wholeBlock.Info()
	for _, tc := range []struct {
		name                 string
		input                compose.Content
		text                 string
		continued, paragraph bool
	}{
		{"whole parent", f.whole, "ABCDEFGHTAIL", false, false},
		{"continued parent", first.Rest(), "CDEFGHTAIL", true, false},
		{"whole block", wholeBlock, "ABCDEFGH", false, false},
		{"continued block", continuedBlock, "CDEFGH", true, false},
		{"whole paragraph", wholeParagraph, "ABCDEFGH", false, true},
		{"continued paragraph", continuedParagraph, "CDEFGH", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.backend.before = func(r content.GroupFitRequest) error {
				if !r.Complete || r.Height != 0 {
					t.Fatal("completion used a finite-height request", r)
				}
				return nil
			}
			got := completeLayout(t, f.service, tc.input, 40)
			if fragmentText(got) != tc.text {
				t.Fatal("scope or input changed", fragmentText(got))
			}
			if tc.continued {
				seen := f.backend.seen[len(f.backend.seen)-1]
				if seen.serial != proof.serial || seen.variant != proof.variant || seen.end != proof.end {
					t.Fatal("exact equal-position checkpoint lost", seen, proof)
				}
			}
			if tc.paragraph {
				if len(selectedFragment(got).Containers()) != 0 || len(sourceGeometry(selectedFragment(got))) != 0 || selectedFragment(got).Paragraphs()[0].Extent.H != 20 {
					t.Fatal("paragraph inherited owner geometry or width")
				}
			} else {
				edges := sourceUsed(selectedFragment(got))[blockInfo.Root.SourceIdentity()]
				if edges.ContentWidth != 20 || edges.Padding.Left != 3 || edges.Border.Bottom != 1 || edges.Padding.Bottom != 3 {
					t.Fatal("source width or final edges lost", edges)
				}
				if tc.continued && (edges.Padding.Top != 0 || edges.Border.Top != 0 || edges.Margin.Top != 0) {
					t.Fatal("consumed opening edges replayed", edges)
				}
			}
			calls := f.backend.calls
			empty, err := f.service.Layout(t.Context(), got.Rest(), compose.LayoutRequest{Width: 0})
			if err != nil || !empty.Valid() || empty.Progress() || selectedFragment(empty) != nil || empty.Rest() != got.Rest() || calls != f.backend.calls {
				t.Fatal("exhausted input performed work", err)
			}
			if got := completeLayout(t, f.service, tc.input, 40); fragmentText(got) != tc.text {
				t.Fatal("input not reusable")
			}
			f.backend.before = nil
		})
	}
	if !reflect.DeepEqual(oldGeometry, sourceGeometry(selectedFragment(first))) {
		t.Fatal("earlier geometry changed")
	}
	if got := fill(t, f.service, first.Rest(), 40, 10); fragmentText(got) != "CD" {
		t.Fatal("Layout advanced parent remainder")
	}
}

func TestLayoutHonorsContainingWidth(t *testing.T) {
	for _, tc := range []struct {
		name, css string
		used, x   float32
		fits      bool
	}{
		{"auto with edges", "margin:0 10px;padding:0 5px", 70, 10, true},
		{"percentage", "width:50%", 50, 0, true},
		{"authored overflow", "width:300px", 300, 0, false},
		{"percentage overflow", "width:150%", 150, 0, false},
		{"negative margin", "width:100px;margin-left:-5px", 100, -5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, `<p style="`+tc.css+`">ABCDE</p>`)
			block := childContent(t, f.whole, 0)
			info, _ := block.Info()
			got := completeLayout(t, f.service, block, 100)
			geometry := sourceGeometry(selectedFragment(got))[info.Root.SourceIdentity()]
			if geometry.Content.W != tc.used || geometry.Frame.X != tc.x || fragmentText(got) != "ABCDE" {
				t.Fatal("authored sizing reinterpreted", geometry)
			}
			finite := fill(t, f.service, block, 100, 100)
			if finite.Progress() != tc.fits {
				t.Fatal("Fill physical fit changed", finite.Progress())
			}
			if tc.fits && !reflect.DeepEqual(sourceGeometry(selectedFragment(got)), sourceGeometry(selectedFragment(finite))) {
				t.Fatal("Layout and Fill resolve differently")
			}
		})
	}
}

func TestLayoutFailuresPublishNothingAndPreserveInput(t *testing.T) {
	f := newFixture(t, "ABCDEFGH")
	first := fill(t, f.service, f.whole, 20, 10)
	input := first.Rest()
	req := compose.LayoutRequest{Width: 30}
	check := func(ctx context.Context, c compose.Content, r compose.LayoutRequest, want error) {
		t.Helper()
		got, err := f.service.Layout(ctx, c, r)
		if !errors.Is(err, want) || got.Valid() || selectedFragment(got) != nil || got.Rest().Valid() {
			t.Fatal("partial output or wrong error", got, err, want)
		}
		var detail *compose.Error
		if !errors.As(err, &detail) || detail.Op != "layout" {
			t.Fatal("missing operation context", err)
		}
	}
	boom := errors.New("late backend failure")
	for _, tc := range []struct {
		status    layout.FitEnumeration
		err, want error
	}{
		{layout.FitFailed, boom, boom}, {layout.FitStopped, nil, content.ErrFitInterrupted},
	} {
		f.backend.after = func() (layout.FitEnumeration, error) { return tc.status, tc.err }
		check(t.Context(), input, req, tc.want)
	}
	f.backend.after = nil
	check(t.Context(), input, compose.LayoutRequest{Width: 30, MaxSteps: 1}, layout.ErrFitLimit)
	// A provider unable to complete must not return a successful partial result.
	check(t.Context(), input, compose.LayoutRequest{Width: 0}, layout.ErrFitProtocol)
	ctx, cancel := context.WithCancel(t.Context())
	f.backend.after = func() (layout.FitEnumeration, error) { cancel(); return layout.FitExhausted, nil }
	check(ctx, input, req, context.Canceled)
	f.backend.after = nil
	got := completeLayout(t, f.service, input, 30)
	if fragmentText(got) != "CDEFGH" {
		t.Fatal("failure consumed input")
	}
	for _, c := range []compose.Content{input, got.Rest()} {
		for _, width := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
			check(t.Context(), c, compose.LayoutRequest{Width: width}, compose.ErrInvalidRequest)
		}
		check(nil, c, req, compose.ErrInvalidRequest)
	}
	check(t.Context(), compose.Content{}, req, compose.ErrInvalidContent)
	other, err := compose.NewLayoutService(f.prepared, f.session, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []compose.Content{input, got.Rest()} {
		foreign, err := other.Layout(t.Context(), c, req)
		if !errors.Is(err, compose.ErrInvalidContent) || foreign.Valid() {
			t.Fatal("foreign remainder accepted", err)
		}
	}
	other.Close()
	f.service.Close()
	check(t.Context(), input, req, compose.ErrClosedService)
	f.session.Close()
	if fragmentText(got) != "CDEFGH" {
		t.Fatal("frozen output changed after closure")
	}
}

func TestLayoutEmptyParagraphMakesProgress(t *testing.T) {
	f := newFixture(t, "<p></p>")
	paragraph := childContent(t, childContent(t, f.whole, 0), 0)
	got := completeLayout(t, f.service, paragraph, 0)
	if selectedFragment(got).Extent().H != 0 {
		t.Fatal("empty paragraph has height")
	}
}
