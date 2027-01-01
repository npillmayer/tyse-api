package extensions

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/signature"
)

const section = `<section data-call><p>A</p><p>B</p></section>`

func panel(children string) string { return `<div data-call>` + children + "</div>" }

// Each nonempty test paragraph occupies one ten-pixel line. The backend
// checks handle ownership and records any work before the first page trial.
type lines struct {
	groups                                   []content.Box
	released, preflights, measurements, fits int
	faultOwner                               content.Box
	fault                                    error
}

type line struct {
	backend *lines
	input   content.GroupInput
}

func (l *line) Release() error                        { l.backend.released++; return nil }
func (b *lines) Preflight([]content.GroupInput) error { b.preflights++; return nil }
func (b *lines) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	b.groups = append(b.groups, g.Group)
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &line{b, g}}, nil
}

func (b *lines) MeasureGroup(_ context.Context, h content.GroupHandle, q content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	b.measurements++
	if h.(*line).input.Group != q.Group {
		return layout.IntrinsicWidths{}, content.ErrInvalidPreparation
	}
	if b.fault != nil && q.Owner == b.faultOwner {
		return layout.IntrinsicWidths{}, b.fault
	}
	w := float32(len(h.(*line).input.Text))
	return layout.IntrinsicWidths{MinContent: w, MaxContent: w}, nil
}

type lineText string

func (s lineText) Clone() layout.FitPayload { return s }

func (b *lines) FitGroup(_ context.Context, h content.GroupHandle, q content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	b.fits++
	g := h.(*line).input
	if g.Group != q.Group || g.Owner != q.Owner {
		return layout.FitFailed, content.ErrInvalidPreparation
	}
	if b.fault != nil && q.Owner == b.faultOwner {
		return layout.FitFailed, b.fault
	}
	var height float32
	if g.Text != "" {
		height = 10
	}
	if !yield(layout.ParagraphAlternative{
		End: layout.ParagraphPosition{Offset: uint64(len(g.Text))}, Complete: true,
		Extent: layout.InlineExtent{W: float32(len(g.Text)), H: height}, Output: lineText(g.Text),
	}) {
		return layout.FitStopped, nil
	}
	return layout.FitExhausted, nil
}

type job struct {
	Declarations
	p       *content.PreparedSnapshot
	s       *content.PreparationSession
	backend *lines
	log     *callbacks
}

func prepareJob(t *testing.T, body string) job {
	t.Helper()
	doc, seen := observe(t, body)
	log := &callbacks{spec: factory(t, signature.OneOrMore("children")).spec}
	d, err := seen.Declare(t.Context(), doc, log.resolve)
	if err != nil {
		t.Fatal(err)
	}
	p, s, backend := prepareDocument(t, doc, d.Prefixes())
	return job{d, p, s, backend, log}
}

func prepareDocument(t *testing.T, doc *content.Document, prefixes []content.ParagraphPrefix) (*content.PreparedSnapshot, *content.PreparationSession, *lines) {
	t.Helper()
	b := new(lines)
	p, s, err := content.PrepareWithPrefixes(doc, b, prefixes...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
		groups := p.Groups()
		if b.preflights != 1 || len(b.groups) != len(groups) || b.released != len(groups) {
			t.Fatalf("preflight %d, prepared %d, released %d, want %d groups", b.preflights, len(b.groups), b.released, len(groups))
		}
		for i, g := range groups {
			if b.groups[i] != g.Group {
				t.Fatalf("prepared groups out of order at %d", i)
			}
		}
	})
	return p, s, b
}

func (j job) bind(t *testing.T) Bindings {
	t.Helper()
	b, err := j.Bind(t.Context(), j.p, j.s, j.backend)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	return b
}

func (j job) failed(t *testing.T, b Bindings, err error) {
	t.Helper()
	if err == nil || b.Interiors != nil || b.Containers() != nil || b.sources != nil || b.Close() != nil {
		t.Fatalf("expected no partial bindings: %+v, %v", b, err)
	}
	if err := j.s.Check(j.p); err != nil {
		t.Fatalf("failed binding lost the session: %v", err)
	}
}

// The same factory serves every panel. Keep construction order separate
// from the order in which the test registers the callbacks.
type callbacks struct {
	spec         signature.Spec
	events       []string
	produced     []content.SourceRef
	built        []*stacker
	production   compose.PreparationServices
	afterProduce func() error
	onBuild      func() compose.ContainerFormatter
}

func (l *callbacks) resolve(src content.SourceInfo) (Definition, error) {
	if src.Name == "div" {
		return Definition{Name: "panel", Formatter: l, DirectChild: "group"}, nil
	}
	name := "group"
	var heading *content.TextRequest
	switch src.Name {
	case "section":
		heading = prefix(src)
	case "article":
		name = "preface"
		heading = prefix(src)
		heading.Text = "Preface"
	}
	return Definition{Name: name, Prefix: heading, Producer: compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		l.events = append(l.events, "produce")
		l.produced = append(l.produced, src.Source)
		l.production = r.Services
		s := r.Services.(interface {
			Prefix() (compose.Content, error)
			Keep(...compose.Content) (compose.Content, error)
			Sequence(...compose.Content) (compose.Content, error)
		})
		if heading == nil {
			return s.Keep(r.Inputs...)
		}
		h, err := s.Prefix()
		if err != nil {
			return compose.Content{}, err
		}
		first, err := s.Keep(h, r.Inputs[0])
		if err != nil {
			return compose.Content{}, err
		}
		out, err := s.Sequence(append([]compose.Content{first}, r.Inputs[1:]...)...)
		if err == nil && l.afterProduce != nil {
			err = l.afterProduce()
		}
		return out, err
	})}, nil
}

func (l *callbacks) Signature() signature.Spec { return l.spec }

func (l *callbacks) NewFormatter(slots signature.Slots) compose.ContainerFormatter {
	l.events = append(l.events, "construct")
	if l.onBuild != nil {
		return l.onBuild()
	}
	f := &stacker{slots: slots}
	l.built = append(l.built, f)
	return f
}

type stacker struct {
	slots   signature.Slots
	offers  []float32
	items   []compose.Content
	measure compose.MeasurementServices
	layout  compose.LayoutServices
	fault   error
}

func (f *stacker) Intrinsic(r compose.MeasureRequest) (layout.IntrinsicWidths, error) {
	f.measure = r.Services
	f.items = slices.Clone(r.Items)
	var w layout.IntrinsicWidths
	for _, input := range r.Items {
		x, err := r.Services.Intrinsic(input, compose.IntrinsicRequest{Width: r.Width})
		if err != nil {
			return w, err
		}
		w.MinContent = max(w.MinContent, x.MinContent)
		w.MaxContent = max(w.MaxContent, x.MaxContent)
	}
	return w, nil
}

func (f *stacker) Compose(r compose.ComposeRequest) (compose.Box, error) {
	f.layout = r.Services
	f.offers = append(f.offers, r.ContentWidth)
	start, end, ok := f.slots.Range("children")
	if !ok || start != 0 || end != len(r.Items) || f.items != nil && !slices.Equal(f.items, r.Items) {
		return compose.Box{}, fmt.Errorf("wrong items for slots [%d,%d)", start, end)
	}
	f.items = slices.Clone(r.Items)
	var parts []compose.Box
	for _, item := range r.Items[start:end] {
		box, err := r.Services.Layout(item, compose.LayoutRequest{Width: r.ContentWidth})
		if err != nil {
			return compose.Box{}, err
		}
		parts = append(parts, box)
	}
	box, err := compose.VBox(parts...)
	if err != nil || f.fault == nil {
		return box, err
	}
	// Change only the coverage, leaving the dimensions and offsets intact.
	children := box.Children()
	switch f.fault {
	case content.ErrIncompleteComposition:
		children = children[:1]
	case content.ErrOverlappingContent:
		children[1].Box = children[0].Box
	default:
		return compose.Box{}, f.fault
	}
	info, _ := box.Info()
	return compose.Compose(compose.CompositionSpec{Width: info.Width, Height: info.Height, Children: children})
}
