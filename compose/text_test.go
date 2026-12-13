package compose_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/w3c-dom/style/textstyle"
)

type textPreparer struct {
	backend              *cellBackend
	prepared, preflights int
	before               func() error
}

type releasePreparer struct {
	released []string
	cause    error
}
type releaseHandle struct {
	owner *releasePreparer
	name  string
}

func (*releasePreparer) Preflight([]content.GroupInput) error { return nil }
func (p *releasePreparer) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	return content.GroupPreparation{Group: g.Group, Owner: g.Owner, Handle: &releaseHandle{p, g.Generated.Name}}, nil
}
func (h *releaseHandle) Release() error {
	h.owner.released = append(h.owner.released, h.name)
	return h.owner.cause
}

func TestTextServiceOwnsOnlyItsPreparations(t *testing.T) {
	p := &releasePreparer{cause: errors.New("release failed")}
	b := &cellBackend{}
	var nilPreparer *releasePreparer
	var nilFitter *cellBackend
	for _, args := range []struct {
		p content.Preparer
		f content.GroupFitter
	}{{nil, b}, {nilPreparer, b}, {p, nil}, {p, nilFitter}} {
		if s, err := compose.NewTextService(args.p, args.f); s != nil || !errors.Is(err, content.ErrInvalidPreparation) {
			t.Fatal("nil service dependency", s, err)
		}
	}
	s, err := compose.NewTextService(p, b)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := s.PrepareText(nil, labelRequest("bad context")); c.Valid() || !errors.Is(err, compose.ErrInvalidRequest) {
		t.Fatal(c, err)
	}
	for _, name := range []string{"first", "second"} {
		r := labelRequest("label")
		r.Origin.Name = name
		if _, err := s.PrepareText(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	copy := *s
	if err := copy.Close(); !errors.Is(err, p.cause) || !reflect.DeepEqual(p.released, []string{"second", "first"}) {
		t.Fatal("cleanup order/causes", p.released, err)
	}
	if err := s.Close(); !errors.Is(err, p.cause) || len(p.released) != 2 {
		t.Fatal("idempotent cleanup", err)
	}
	if c, err := s.PrepareText(t.Context(), labelRequest("closed")); c.Valid() || !errors.Is(err, compose.ErrClosedService) {
		t.Fatal(c, err)
	}
}

func (p *textPreparer) Preflight(g []content.GroupInput) error {
	p.preflights++
	if p.before != nil {
		return p.before()
	}
	return p.backend.Preflight(g)
}
func (p *textPreparer) PrepareGroup(g content.GroupInput) (content.GroupPreparation, error) {
	p.prepared++
	return p.backend.PrepareGroup(g)
}
func labelRequest(text string) compose.TextRequest {
	s := textstyle.Initial()
	s.Hyphens = "none"
	return compose.TextRequest{Text: text, Style: s, Origin: compose.GeneratedOrigin{Name: "label"}}
}

func TestTextServiceReuseRemaindersAndClosure(t *testing.T) {
	b := &cellBackend{}
	p := &textPreparer{backend: b}
	s, err := compose.NewTextService(p, b)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.PrepareText(t.Context(), labelRequest("ABCDE"))
	if err != nil {
		t.Fatal(err)
	}
	if items, err := c.Items(); err != nil || len(items) != 0 || c.Empty() {
		t.Fatal("not a prepared paragraph leaf")
	}
	if _, err := s.Intrinsic(t.Context(), c, compose.IntrinsicRequest{Width: 30}); err != nil {
		t.Fatal(err)
	}
	wide := completeLayout(t, s, c, 50)
	narrow := completeLayout(t, s, c, 20)
	wi, _ := wide.Box().Info()
	ni, _ := narrow.Box().Info()
	if wi.Height != 10 || ni.Height != 30 || p.prepared != 1 || p.preflights != 1 || fragmentText(wide) != "ABCDE" {
		t.Fatal("preparation repeated or changed", wi, ni, p.prepared)
	}
	first := fill(t, s, c, 20, 10)
	last := completeLayout(t, s, first.Rest(), 30)
	if fragmentText(first) != "AB" || fragmentText(last) != "CDE" {
		t.Fatal("exact text remainder")
	}
	if _, err := compose.VBox(first.Box(), last.Box()); err != nil {
		t.Fatal(err)
	}
	second, err := s.PrepareText(t.Context(), labelRequest("ABCDE"))
	if err != nil {
		t.Fatal(err)
	}
	other := completeLayout(t, s, second, 50)
	if _, err := compose.HBox(wide.Box(), other.Box()); err != nil {
		t.Fatal("independent generated identities", err)
	}
	if _, err := compose.HBox(wide.Box(), narrow.Box()); !errors.Is(err, content.ErrOverlappingContent) {
		t.Fatal("overlapping trials", err)
	}
	empty, err := s.PrepareText(t.Context(), labelRequest(""))
	if err != nil {
		t.Fatal(err)
	}
	zero := completeLayout(t, s, empty, 0)
	if !zero.Progress() || !zero.Box().Valid() {
		t.Fatal("empty paragraph lost")
	}
	if err := s.Close(); err != nil || b.releases != 3 {
		t.Fatal("owned text cleanup", err, b.releases)
	}
	if err := s.Close(); err != nil || b.releases != 3 {
		t.Fatal("repeated release", err)
	}
	if _, err := s.Layout(t.Context(), c, compose.LayoutRequest{Width: 50}); !errors.Is(err, compose.ErrClosedService) {
		t.Fatal("closed execution", err)
	}
	if fragmentText(wide) != "ABCDE" {
		t.Fatal("frozen output lost")
	}
}

func TestTextServiceCancellationFailureAndIsolation(t *testing.T) {
	b := &cellBackend{}
	p := &textPreparer{backend: b}
	s, err := compose.NewTextService(p, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	good, err := s.PrepareText(t.Context(), labelRequest("AB"))
	if err != nil {
		t.Fatal(err)
	}
	cause := errors.New("preflight failed")
	p.before = func() error { return cause }
	if c, e := s.PrepareText(t.Context(), labelRequest("CD")); c.Valid() || !errors.Is(e, cause) {
		t.Fatal("failed preparation published", c, e)
	}
	p.before = func() error {
		if !errors.Is(s.Close(), compose.ErrServiceBusy) {
			t.Fatal("reentrant close")
		}
		return nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	before := p.prepared
	if c, e := s.PrepareText(ctx, labelRequest("EF")); c.Valid() || !errors.Is(e, context.Canceled) || p.prepared != before {
		t.Fatal("canceled preparation", c, e)
	}
	p.before = func() error {
		if !errors.Is(s.Close(), compose.ErrServiceBusy) {
			t.Fatal("reentrant close")
		}
		cancel()
		return nil
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	if c, e := s.PrepareText(ctx, labelRequest("GH")); c.Valid() || !errors.Is(e, context.Canceled) || b.releases != 1 {
		t.Fatal("late cancellation leaked", c, e, b.releases)
	}
	p.before = nil
	if got := completeLayout(t, s, good, 20); fragmentText(got) != "AB" {
		t.Fatal("failed request damaged prior input")
	}
	foreign, _ := compose.NewTextService(p, b)
	defer foreign.Close()
	if _, e := foreign.Layout(t.Context(), good, compose.LayoutRequest{Width: 20}); !errors.Is(e, compose.ErrInvalidContent) {
		t.Fatal("foreign content admitted", e)
	}
}
