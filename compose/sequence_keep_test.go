package compose_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

const keepSection = `<section><p>A<strong>B</strong></p><p>CD</p><p>EF</p></section>`

// Each block occupies two lines at the trial width. The prefixes show both
// the cuts between blocks and the line breaks inside a single block.
func TestKeepGrouping(t *testing.T) {
	flat := []string{"ABCDEF", "ABCDE", "ABCD", "ABC", "AB", "A"}
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"plain subgroups", flat},
		{"opening pair", []string{"ABCDEF", "ABCDE", "ABCD"}},
		{"sequence inside keep", []string{"ABCDEF"}},
		{"shifted pair", []string{"ABCDEF", "AB", "A"}},
		{"after two leaves", []string{"ABCDEF", "ABCD", "ABC", "AB", "A"}},
		{"adjacent singletons", []string{"ABCDEF", "ABCDE", "ABCD", "AB"}},
		{"shifted adjacent keeps", []string{"ABCDEF", "ABCD", "AB", "A"}},
		{"enclosing keep", []string{"ABCDEF"}},
		{"reused subgroup", []string{"ABCDEF", "AB", "A"}},
		{"extracted leaves", flat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, keepSection)
			host := childContent(t, f.whole, 0)
			args := sequenceInputs(t, host)
			callback := func(r compose.ProduceRequest) (compose.Content, error) {
				defer clear(r.Inputs)
				s := r.Services.(sequenceBuilder)
				a, b, c := r.Inputs[0], r.Inputs[1], r.Inputs[2]
				must := func(group compose.Content, err error) compose.Content {
					t.Helper()
					if err != nil || !group.Valid() {
						t.Fatalf("building subgroup: %v", err)
					}
					return group
				}
				switch tc.name {
				case "plain subgroups":
					return s.Sequence(must(s.Sequence(a, b)), must(s.Sequence(c)))
				case "opening pair":
					return s.Sequence(must(s.Keep(a, b)), c)
				case "sequence inside keep":
					return s.Keep(must(s.Sequence(a, b)), c)
				case "shifted pair":
					return s.Sequence(a, must(s.Keep(b, c)))
				case "after two leaves":
					return s.Sequence(must(s.Sequence(a, b)), must(s.Keep(c)))
				case "adjacent singletons":
					return s.Sequence(must(s.Keep(a)), must(s.Keep(b)), c)
				case "shifted adjacent keeps":
					bc := must(s.Sequence(must(s.Keep(b)), must(s.Keep(c))))
					return s.Sequence(a, bc)
				case "enclosing keep":
					return s.Keep(must(s.Keep(a)), must(s.Keep(b, c)))
				case "reused subgroup":
					bc := must(s.Keep(b, c))
					// Shifting bc twice must start from the same original range.
					must(s.Sequence(a, bc))
					group := must(s.Sequence(a, bc))
					// An enclosing keep must leave group intact as well.
					must(s.Keep(group))
					return s.Sequence(group)
				case "extracted leaves":
					leaves := sequenceInputs(t, must(s.Keep(a, b, c)))
					if !slices.Equal(leaves, args) {
						t.Fatal("extracting kept items changed their issued handles")
					}
					return s.Sequence(leaves...)
				default:
					t.Fatal("missing grouping")
					return compose.Content{}, nil
				}
			}
			cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
			e, p := sequenceExecution(t, cfg, args, callback)
			bound, err := e.ProduceInterior(t.Context(), host, p)
			if err != nil || !bound.Valid() || f.backend.calls != 0 {
				t.Fatalf("binding valid=%t, fits=%d: %v", bound.Valid(), f.backend.calls, err)
			}
			if err := errors.Join(e.Close(), f.service.Close()); err != nil {
				t.Fatal(err)
			}
			checkKeepFits(t, f, bound, f.prepared.Groups(), tc.want)
		})
	}
}

func TestSequencePrefixKeeps(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"opening", []string{"HHABCDEF", "HHABCDE", "HHABCD", "HHABC", "HHAB"}},
		{"shifted pair", []string{"HHABCDEF", "HHAB"}},
		{"enclosing keep", []string{"HHABCDEF"}},
		{"four leaves", []string{"HHABCDEF"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, host, args := prefixFixture(t)
			cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}}
			e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
				s := r.Services.(sequenceBuilder)
				a, b, c := r.Inputs[0], r.Inputs[1], r.Inputs[2]
				h, err := s.Prefix()
				if err != nil {
					return compose.Content{}, err
				}
				if tc.name == "four leaves" {
					return s.Keep(h, a, b, c)
				}
				opening, err := s.Keep(h, a)
				if err != nil {
					return compose.Content{}, err
				}
				switch tc.name {
				case "shifted pair":
					// The second keep starts at leaf 2, after H and P1.
					last, err := s.Keep(b, c)
					if err != nil {
						return compose.Content{}, err
					}
					return s.Sequence(opening, last)
				case "enclosing keep":
					return s.Keep(opening, b, c)
				default:
					return s.Sequence(opening, b, c)
				}
			})
			bound, err := e.ProduceInterior(t.Context(), host, p)
			if err != nil || !bound.Valid() || f.backend.calls != 0 {
				t.Fatalf("binding valid=%t, fits=%d: %v", bound.Valid(), f.backend.calls, err)
			}
			if err := errors.Join(e.Close(), f.service.Close()); err != nil {
				t.Fatal(err)
			}
			// Preparation appends the heading. The bound fitter sees it first.
			groups := f.prepared.Groups()
			checkKeepFits(t, f, bound, slices.Concat(groups[3:], groups[:3]), tc.want)
		})
	}
}

func checkKeepFits(t *testing.T, f fixture, bound content.PreparedInterior, groups []content.GroupInfo, want []string) {
	t.Helper()
	fitter, err := content.NewFitterWithInteriors(f.prepared, f.session, f.doc.Residual().Root, bound)
	if err != nil {
		t.Fatal(err)
	}
	// Both representations of each structural cut must agree with the
	// independently expected prefixes, including the two ends of the host.
	full := want[0]
	if len(groups)*2 != len(full) {
		t.Fatalf("expected one two-letter paragraph per group, got %d for %q", len(groups), full)
	}
	for j, g := range groups {
		for _, box := range []content.Box{g.Owner, g.Group} {
			for _, edge := range []layout.BoundaryEdge{layout.BoundaryBefore, layout.BoundaryAfter} {
				end := 2 * j
				if edge == layout.BoundaryAfter {
					end += 2
				}
				_, err := fitter.Boundary(box, edge)
				allowed := end == 0 || slices.Contains(want, full[:end])
				if allowed && err != nil || !allowed && !errors.Is(err, layout.ErrUnsupportedFit) {
					t.Fatalf("paragraph %d edge %v: expected allowed=%t, got %v", j, edge, allowed, err)
				}
			}
		}
	}
	req := content.FitRequest{Width: 10, Height: float32(len(full) * 10)}
	choices, err := content.Fit(t.Context(), f.prepared, f.session, fitter, req, f.backend)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, choice := range choices {
		var text strings.Builder
		for _, part := range choice.Fragment().Paragraphs() {
			text.Write(part.Output.(*cellPayload).text)
		}
		got = append(got, text.String())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got prefixes %q, want %q", got, want)
	}
}

func TestKeepEmptyParagraphAndWork(t *testing.T) {
	f := newFixture(t, sequenceSection)
	host := childContent(t, f.whole, 0)
	args := sequenceInputs(t, host)
	callback := func(r compose.ProduceRequest) (compose.Content, error) {
		s := r.Services.(sequenceBuilder)
		last, err := s.Keep(r.Inputs[1:]...)
		if err != nil {
			return compose.Content{}, err
		}
		return s.Sequence(r.Inputs[0], last)
	}
	// Exactly three charges: producer entry, Keep and Sequence.
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}, MaxWork: 2}
	e, p := sequenceExecution(t, cfg, args, callback)
	checkSequenceFailure(t, e, host, p, layout.ErrWorkLimit)
	cfg.MaxWork = 3
	e, p = sequenceExecution(t, cfg, args, callback)
	in, err := e.ProduceInterior(t.Context(), host, p)
	if err != nil || !in.Valid() || f.backend.calls != 0 {
		t.Fatalf("expected a binding with three units of work and no fitting: %v", err)
	}
	fitter, err := content.NewFitterWithInteriors(f.prepared, f.session, f.doc.Residual().Root, in)
	if err != nil {
		t.Fatal(err)
	}
	groups := f.prepared.Groups()
	if len(groups) != 3 {
		t.Fatalf("expected three paragraphs including the empty one, got %d", len(groups))
	}
	if _, err := fitter.Boundary(groups[2].Owner, layout.BoundaryBefore); !errors.Is(err, layout.ErrUnsupportedFit) {
		t.Fatalf("the empty third paragraph must stay with the second: %v", err)
	}
	choices, err := content.Fit(t.Context(), f.prepared, f.session, fitter, content.FitRequest{Width: 10, Height: 40}, f.backend)
	if err != nil || len(choices) != 3 || !choices[0].Complete() {
		t.Fatalf("expected all three paragraphs or a prefix of the first: %d choices, %v", len(choices), err)
	}
	parts := choices[0].Fragment().Paragraphs()
	if len(parts) != 3 || parts[2].Group != groups[2].Group || !parts[2].Complete || parts[2].To.Offset != 0 {
		t.Fatal("missing empty paragraph at the end of the keep")
	}
	for _, prefix := range choices[1:] {
		if len(prefix.Fragment().Paragraphs()) != 1 {
			t.Fatal("a shorter prefix entered the kept pair")
		}
	}
}
