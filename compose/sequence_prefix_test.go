package compose_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func prefixFixture(t *testing.T) (fixture, compose.Content, []compose.Content) {
	t.Helper()
	var section content.SourceRef
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none">`+keepSection+`</body>`), content.LoadOptions{
		ResolveStructure: func(src content.SourceInfo) (content.Structure, bool, error) {
			if src.Name == "section" {
				section = src.Source
			}
			return content.Structure{}, false, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	b := &cellBackend{}
	p, session, err := content.PrepareWithPrefixes(doc, b, content.ParagraphPrefix{
		Document: doc.SourceID(), Host: section, Text: labelRequest("HH"),
	})
	if err != nil {
		t.Fatal(err)
	}
	f := preparedFixture(t, p, session, b)
	host := childContent(t, f.whole, 0)
	return f, host, sequenceInputs(t, host)
}

func TestSequencePrefixInspection(t *testing.T) {
	f, host, args := prefixFixture(t)
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}, MaxWork: 5}
	var saved sequenceBuilder
	var heading, result compose.Content
	e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
		if len(r.Inputs) != 3 || !slices.Equal(r.Inputs, args) {
			t.Fatal("prefix changed the authored arguments")
		}
		saved = r.Services.(sequenceBuilder)
		var err error
		heading, err = saved.Prefix()
		if err != nil {
			t.Fatal(err)
		}
		if again, err := saved.Prefix(); err != nil || again != heading {
			t.Fatalf("second lookup changed the issued handle: %v", err)
		}
		opening, err := saved.Keep(heading, r.Inputs[0])
		if err != nil {
			return compose.Content{}, err
		}
		result, err = saved.Sequence(opening, r.Inputs[1], r.Inputs[2])
		return result, err
	})
	if in, err := e.ProduceInterior(t.Context(), host, p); err != nil || !in.Valid() {
		t.Fatalf("binding failed: %v", err)
	}
	if got, err := saved.Prefix(); got.Valid() || !errors.Is(err, compose.ErrExpiredInvocation) {
		t.Fatalf("saved lookup survived invocation: %v", err)
	}
	checkSequenceCannotExecute(t, f, e, args, result)
	if err := errors.Join(e.Close(), f.service.Close(), f.session.Close()); err != nil {
		t.Fatal(err)
	}
	hostInfo, _ := host.Info()
	h, ok := f.prepared.Prefix(hostInfo.Root)
	info, _ := heading.Info()
	if !ok || info.Root != h.Root() || info.Preparation != hostInfo.Preparation || result.Producer() != p.Capability() {
		t.Fatal("lost the original heading or producer")
	}
	items, err := result.Items()
	if err != nil || len(items) != 4 {
		t.Fatalf("expected H and three paragraphs, got %d items: %v", len(items), err)
	}
	for j, want := range append([]compose.Content{heading}, args...) {
		got, err := items[j].Content()
		item, ok := items[j].Info()
		block, _ := want.Info()
		if err != nil || got != want || !ok || item != (compose.ItemInfo{Box: block.Root, Kind: compose.BlockItem, Ordinal: j}) {
			t.Fatalf("item %d lost its issued block or ordinal: %+v, %v", j, item, err)
		}
	}
}

// A second lookup still charges work and observes cancellation, even
// after the producer has constructed a complete, publishable declaration.
func TestSequencePrefixWork(t *testing.T) {
	f, host, args := prefixFixture(t)
	for _, tc := range []struct {
		name           string
		work           uint64
		repeat, cancel bool
		want           error
	}{
		{"one short", 3, false, false, layout.ErrWorkLimit},
		{"exact", 4, false, false, nil},
		{"repeat", 4, true, false, layout.ErrWorkLimit},
		{"cancel", 5, true, true, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}, MaxWork: tc.work}
			e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
				s := r.Services.(sequenceBuilder)
				h, err := s.Prefix()
				if err != nil {
					t.Fatal(err)
				}
				opening, err := s.Keep(h, r.Inputs[0])
				if err != nil {
					t.Fatal(err)
				}
				result, err := s.Sequence(opening, r.Inputs[1], r.Inputs[2])
				if !tc.repeat {
					return result, err
				}
				if err != nil {
					t.Fatal(err)
				}
				if tc.cancel {
					cancel()
				}
				if bad, err := s.Prefix(); bad.Valid() || !errors.Is(err, tc.want) {
					t.Fatalf("repeat lookup should fail with %v: %v", tc.want, err)
				}
				return result, nil
			})
			in, err := e.ProduceInterior(ctx, host, p)
			if tc.want != nil {
				checkSequenceError(t, host, p, in, err, tc.want)
			} else if err != nil || !in.Valid() {
				t.Fatalf("expected a binding with four units of work: %v", err)
			}
		})
	}
}

func TestSequencePrefixAdmission(t *testing.T) {
	f, host, args := prefixFixture(t)
	text, _, supplied := hookInputs(t, "HH")
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{f.service}, TextService: text}
	var oldHeading, oldOpening, oldResult compose.Content
	var mode string
	e, p := sequenceExecution(t, cfg, args, func(r compose.ProduceRequest) (compose.Content, error) {
		s := r.Services.(sequenceBuilder)
		a, b, c := r.Inputs[0], r.Inputs[1], r.Inputs[2]
		if mode == "omitted prefix" {
			return s.Keep(a, b, c)
		}
		h, err := s.Prefix()
		if err != nil || h == oldHeading {
			t.Fatalf("expected a fresh heading: %v", err)
		}
		opening, err := s.Keep(h, a)
		if err != nil {
			t.Fatal(err)
		}
		switch mode {
		case "save":
			oldHeading, oldOpening = h, opening
			oldResult, err = s.Sequence(opening, b, c)
			return oldResult, err
		case "old prefix":
			return s.Keep(oldHeading, a, b, c)
		case "old opening":
			return s.Sequence(oldOpening, b, c)
		case "old result":
			return oldResult, nil
		case "rewrapped prefix":
			info, _ := h.Info()
			other, err := compose.NewContent(f.prepared, info.Root)
			if err != nil {
				t.Fatal(err)
			}
			return s.Keep(other, a, b, c)
		case "descendant":
			return s.Keep(childContent(t, h, 0), a, b, c)
		case "fresh extraction":
			return s.Keep(h, childContent(t, host, 0), b, c)
		case "supplied text":
			return s.Keep(supplied[0], a, b, c)
		case "misplaced":
			return s.Keep(a, h, b, c)
		case "unprotected":
			return s.Sequence(h, a, b, c)
		case "singleton":
			alone, err := s.Keep(h)
			if err != nil {
				t.Fatal(err)
			}
			return s.Sequence(alone, a, b, c)
		case "duplicate prefix":
			return s.Sequence(opening, h, b, c)
		case "duplicate child":
			return s.Keep(opening, a, b, c)
		case "missing child":
			return s.Sequence(opening, c)
		case "swapped children":
			return s.Sequence(opening, c, b)
		default:
			t.Fatalf("unknown producer mode %q", mode)
			return compose.Content{}, nil
		}
	})
	// Reuse the same host, producer and original arguments. Only the
	// invocation changes between obtaining the prefix and trying it again.
	mode = "save"
	if got, err := e.ProduceInterior(t.Context(), host, p); err != nil || !got.Valid() {
		t.Fatalf("initial binding failed: %v", err)
	}
	for _, mode = range []string{"old prefix", "old opening", "old result", "rewrapped prefix",
		"descendant", "fresh extraction", "supplied text"} {
		t.Run(mode, func(t *testing.T) { checkSequenceFailure(t, e, host, p, compose.ErrUnadmittedContent) })
	}
	for _, mode = range []string{"omitted prefix", "misplaced", "unprotected", "singleton",
		"duplicate prefix", "duplicate child", "missing child", "swapped children"} {
		t.Run(mode, func(t *testing.T) { checkSequenceFailure(t, e, host, p, compose.ErrInvalidExtensionOutput) })
	}
}
