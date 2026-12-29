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

type sequenceChildTrial struct {
	fixture
	panel, child compose.Content
	args         []compose.Content
}

func newSequenceChildTrial(t *testing.T) sequenceChildTrial {
	t.Helper()
	var panel, section content.SourceRef
	doc, err := content.Load(strings.NewReader(`<body style="hyphens:none"><article><div>R</div>`+keepSection+`</article></body>`),
		content.LoadOptions{ResolveStructure: func(src content.SourceInfo) (content.Structure, bool, error) {
			switch src.Name {
			case "article":
				panel = src.Source
			case "section":
				section = src.Source
			}
			return content.Structure{}, false, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	b := &cellBackend{}
	p, session, err := content.PrepareWithPrefixes(doc, b, content.ParagraphPrefix{
		Document: doc.SourceID(), Parent: panel, Host: section, Text: labelRequest("Title"),
	})
	if err != nil {
		t.Fatal(err)
	}
	f := preparedFixture(t, p, session, b)
	c := childContent(t, f.whole, 0)
	w := childContent(t, c, 1)
	return sequenceChildTrial{f, c, w, sequenceInputs(t, w)}
}

func (x sequenceChildTrial) execution(t *testing.T, work uint64, callback compose.ProducerFunc) (*compose.Execution, compose.Producer) {
	t.Helper()
	return sequenceExecution(t, compose.ExecutionConfig{Services: []*compose.LayoutService{x.service}, MaxWork: work}, x.args, callback)
}

func keepChildOpening(r compose.ProduceRequest, s sequenceBuilder) (compose.Content, error) {
	h, err := s.Prefix()
	if err != nil {
		return compose.Content{}, err
	}
	return s.Keep(h, r.Inputs[0])
}

func childOpening(r compose.ProduceRequest) (compose.Content, error) {
	s := r.Services.(sequenceBuilder)
	open, err := keepChildOpening(r, s)
	if err != nil {
		return compose.Content{}, err
	}
	return s.Sequence(open, r.Inputs[1], r.Inputs[2])
}

func childOpeningAndTail(r compose.ProduceRequest) (compose.Content, error) {
	s := r.Services.(sequenceBuilder)
	open, err := keepChildOpening(r, s)
	if err != nil {
		return compose.Content{}, err
	}
	tail, err := s.Keep(r.Inputs[1:]...)
	if err != nil {
		return compose.Content{}, err
	}
	return s.Sequence(open, tail)
}

func TestSequenceChildInspection(t *testing.T) {
	x := newSequenceChildTrial(t)
	var issued []compose.Content
	var group compose.Content
	e, p := x.execution(t, 4, func(r compose.ProduceRequest) (compose.Content, error) {
		out, err := childOpening(r)
		if err == nil {
			group = out
			issued = sequenceInputs(t, group)
		}
		return out, err
	})
	w, err := e.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil || !w.Valid() || w == x.child || w == group || w.Empty() || w.Producer() != p.Capability() {
		t.Fatal("expected a fresh produced child", err)
	}
	raw, _ := x.child.Info()
	info, _ := w.Info()
	h, _ := x.prepared.Prefix(raw.Root)
	if raw != info || len(issued) != 4 || !slices.Equal(issued[1:], x.args) {
		t.Fatal("the output lost its root, preparation or exact arguments")
	}
	checkSequenceCannotExecute(t, x.fixture, e, x.args, group)
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	checkItems := func() {
		t.Helper()
		items, err := w.Items()
		original, rawErr := x.child.Items()
		if err != nil || rawErr != nil || len(items) != 4 || len(original) != 3 {
			t.Fatal("expected H plus three original paragraphs", err, rawErr)
		}
		for j, item := range items {
			src, _ := issued[j].Info()
			got, ok := item.Info()
			if !ok || got != (compose.ItemInfo{Box: src.Root, Ordinal: j, Kind: compose.BlockItem}) ||
				j == 0 && got.Box != h.Root() || childContent(t, w, j) != issued[j] {
				t.Fatalf("lost issued item %d", j)
			}
		}
		clear(items)
	}
	checkItems()
	if x.backend.calls != 0 {
		t.Fatal("production or inspection fitted a paragraph")
	}
	if got := fragmentText(completeLayout(t, x.service, issued[0], 50)); got != "Title" {
		t.Fatal("heading did not lay out independently", got)
	}
	if err := errors.Join(x.service.Close(), x.session.Close()); err != nil {
		t.Fatal(err)
	}
	checkItems()
}

func TestSequenceChildPrograms(t *testing.T) {
	x := newSequenceChildTrial(t)
	// Give the second production a keep over the remaining two paragraphs.
	// All three programs share W's source and preparation.
	first, p := x.execution(t, 4, childOpening)
	second, q := x.execution(t, 5, childOpeningAndTail)
	a, err := first.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil {
		t.Fatal(err)
	}
	b, err := second.ProduceSequenceChild(t.Context(), x.child, q)
	if err != nil || a == b || a.Producer() == b.Producer() {
		t.Fatal("lost the independent declarations", err)
	}
	if err := errors.Join(first.Close(), second.Close()); err != nil {
		t.Fatal(err)
	}

	// Start with an intrinsic cache miss. The long title sets both bounds.
	service, err := compose.NewLayoutService(x.prepared, x.session, &intrinsicCells{cellBackend: x.backend})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	for _, c := range []compose.Content{x.child, b, a} {
		want := float32(50)
		if c == x.child {
			want = 20
		}
		if w := measure(t, service, c, 100); w != (layout.IntrinsicWidths{MinContent: want, MaxContent: want}) {
			t.Fatalf("wrong program measured: %+v, want %g", w, want)
		}
	}
	raw, left, right := fill(t, service, x.child, 10, 30), fill(t, service, a, 10, 80), fill(t, service, b, 10, 80)
	if fragmentText(raw) != "ABC" || fragmentText(left) != "TitleABC" || fragmentText(right) != "TitleAB" {
		t.Fatalf("wrong cuts: %q, %q, %q", fragmentText(raw), fragmentText(left), fragmentText(right))
	}
	for _, tc := range []struct {
		selection compose.Selection
		start     int
		continued bool
		want      string
	}{
		{left, 2, true, "DEF"}, {raw, 1, true, "DEF"}, {right, 2, false, "CDEF"},
	} {
		rest := tc.selection.Rest()
		items, err := rest.Items()
		if err != nil || len(items) != 2 {
			t.Fatalf("expected P2 and P3: %v", err)
		}
		for i, item := range items {
			src, _ := x.args[i+1].Info()
			info, ok := item.Info()
			if !ok || info != (compose.ItemInfo{Box: src.Root, Kind: compose.BlockItem, Ordinal: tc.start + i, Continued: i == 0 && tc.continued}) {
				t.Fatalf("wrong suffix item %d: %+v", i, info)
			}
			part := childContent(t, rest, i)
			if got, err := x.service.Layout(t.Context(), part, compose.LayoutRequest{Width: 40}); got.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
				t.Fatal("projected child lost its service qualification", err)
			}
			want := "EF"
			if i == 0 {
				want = strings.TrimSuffix(tc.want, "EF")
			}
			if got := fragmentText(completeLayout(t, service, part, 20)); got != want {
				t.Fatalf("projected part %q, want %q", got, want)
			}
		}
		if w := measure(t, service, rest, 100); w.MaxContent != 20 {
			t.Fatalf("suffix repeated the title: %+v", w)
		}
		done := completeLayout(t, service, rest, 20)
		if got := fragmentText(done); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
		if items, err := done.Rest().Items(); err != nil || len(items) != 0 {
			t.Fatal("exhausted content has items", err)
		}
	}
	if got := fragmentText(completeLayout(t, service, a, 100)); got != "TitleABCDEF" {
		t.Fatal("branching consumed the original child", got)
	}
	if got := fragmentText(completeLayout(t, service, x.child, 100)); got != "ABCDEF" {
		t.Fatal("raw child acquired the title", got)
	}
}

// Ordinary production can return the exact items of an admitted child.
// Matching a root alone would also admit another call's title or paragraph.
func TestSequenceChildIssuedItems(t *testing.T) {
	x := newSequenceChildTrial(t)
	e, p := x.execution(t, 4, childOpening)
	w, err := e.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		item compose.Content
		want string
	}{
		{childContent(t, w, 0), "Title"},
		{childContent(t, w, 1), "AB"},
		{childContent(t, other, 0), ""},
		{childContent(t, x.child, 0), ""},
	} {
		cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{x.service}}
		pass, decl := sequenceExecution(t, cfg, []compose.Content{w}, func(compose.ProduceRequest) (compose.Content, error) {
			return tc.item, nil
		})
		out, err := pass.Produce(t.Context(), decl)
		if tc.want == "" {
			if out.Valid() || !errors.Is(err, compose.ErrUnadmittedContent) {
				t.Fatal("substituted an item from another extraction", err)
			}
			continue
		}
		if err != nil || fragmentText(completeLayout(t, x.service, out, 100)) != tc.want {
			t.Fatalf("could not use the issued %q: %v", tc.want, err)
		}
	}
}

// Cross the public native boundary without rebuilding the input from its root.
func exportPreparedInput(t *testing.T, service *compose.LayoutService, c compose.Content) (content.PreparedInput, error) {
	t.Helper()
	cfg := compose.ExecutionConfig{Services: []*compose.LayoutService{service}}
	e, p := sequenceExecution(t, cfg, []compose.Content{c}, func(r compose.ProduceRequest) (compose.Content, error) {
		return r.Inputs[0], nil
	})
	return e.ProduceContent(t.Context(), p.Capability())
}

func TestSequenceChildNativeInput(t *testing.T) {
	x := newSequenceChildTrial(t)
	e, p := x.execution(t, 4, childOpening)
	w, err := e.ProduceSequenceChild(t.Context(), x.child, p)
	if err != nil {
		t.Fatal(err)
	}
	rest := fill(t, x.service, w, 10, 80).Rest()
	other, err := compose.NewLayoutService(x.prepared, x.session, x.backend)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if input, err := exportPreparedInput(t, other, rest); input.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("foreign service exported the checkpoint", err)
	}
	for _, tc := range []struct {
		c    compose.Content
		want string
	}{{w, "TitleABCDEF"}, {rest, "DEF"}} {
		input, err := exportPreparedInput(t, x.service, tc.c)
		if err != nil || !input.Valid() || input.Continuation().Valid() != (tc.c == rest) {
			t.Fatal("incorrect native checkpoint", err)
		}
		fitter, err := content.NewFitterForInput(input, x.session)
		if err != nil {
			t.Fatal(err)
		}
		req := content.FitRequest{Width: 100, Complete: true, Continuation: input.Continuation()}
		all, err := content.Fit(t.Context(), x.prepared, x.session, fitter, req, x.backend)
		if err != nil || len(all) != 1 || !all[0].Complete() {
			t.Fatal("expected a complete native selection", err)
		}
		var got strings.Builder
		for _, part := range all[0].Fragment().Paragraphs() {
			got.Write(part.Output.(*cellPayload).text)
		}
		if got.String() != tc.want {
			t.Fatalf("native input gave %q, want %q", got.String(), tc.want)
		}
	}
}
