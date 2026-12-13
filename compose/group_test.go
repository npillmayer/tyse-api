package compose_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestTextServicePrepareGroupExactParagraph(t *testing.T) {
	f := newFixture(t, `<p>before</p><p style="width:10px;padding:4px">AB<b>CD</b><span style="color:red">EF</span></p><p>after</p>`)
	g, ok := f.prepared.Input(f.prepared.Groups()[1].Group)
	if !ok || len(g.Styles) < 2 || len(g.Paint) < 2 {
		t.Fatal("expected a mixed paragraph")
	}
	if c, err := f.service.PrepareGroup(t.Context(), g); c.Valid() || !errors.Is(err, compose.ErrInvalidRequest) {
		t.Fatal("document service prepared new input", err)
	}
	if err := f.session.Close(); err != nil {
		t.Fatal(err)
	}
	b := &cellBackend{ties: true}
	p := &textPreparer{backend: b}
	s, err := compose.NewTextService(p, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.PrepareGroup(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	info, ok := c.Info()
	if !ok || c.Empty() || info.Root != g.Group || !info.Preparation.Valid() || info.Preparation == f.prepared.ID() {
		t.Fatal("wrong paragraph or preparation", info)
	}
	if items, err := c.Items(); err != nil || len(items) != 0 {
		t.Fatal("expected a paragraph leaf", items, err)
	}
	widths, err := s.Intrinsic(t.Context(), c, compose.IntrinsicRequest{Width: 60})
	if err != nil || widths != (layout.IntrinsicWidths{MinContent: 10, MaxContent: 100}) {
		t.Fatal("owner changed paragraph measurements", widths, err)
	}
	first := fill(t, s, c, 20, 10)
	if !first.Progress() || first.Rest().Empty() || fragmentText(first) != "AB" {
		t.Fatal("paragraph did not use the receiving width")
	}
	proof := selectedFragment(first).Paragraphs()[0].Output.(*cellPayload)
	whole := completeLayout(t, s, c, 60)
	if fragmentText(whole) != "ABCDEF" || len(selectedFragment(whole).Containers()) != 0 {
		t.Fatal("selected owner decoration or sibling content")
	}
	last := completeLayout(t, s, first.Rest(), 40)
	if fragmentText(last) != "CDEF" || len(b.seen) != 1 || b.seen[0].serial != proof.serial ||
		b.seen[0].variant != proof.variant || p.preflights != 1 || p.prepared != 1 {
		t.Fatal("lost the exact checkpoint or repeated preparation")
	}
	again, err := s.PrepareGroup(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := again.Info()
	if other.Preparation == info.Preparation || other.Root != info.Root {
		t.Fatal("preparation and source identities were conflated")
	}
	if _, err := compose.HBox(whole.Box(), completeLayout(t, s, again, 60).Box()); !errors.Is(err, content.ErrOverlappingContent) {
		t.Fatal("repeat preparation bypassed logical coverage", err)
	}
	foreign, _, _ := hookInputs(t)
	for _, trial := range []compose.Content{c, first.Rest()} {
		if got, err := foreign.Layout(t.Context(), trial, compose.LayoutRequest{Width: 60}); got.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
			t.Fatal("foreign service accepted paragraph", err)
		}
	}
	if err := s.Close(); err != nil || b.releases != 2 {
		t.Fatal("preparation release", b.releases, err)
	}
	if box, err := compose.VBox(first.Box(), last.Box()); !box.Valid() || err != nil {
		t.Fatal("failed to compose frozen fragments", err)
	}
	if c, err := s.PrepareGroup(t.Context(), g); c.Valid() || !errors.Is(err, compose.ErrClosedService) {
		t.Fatal("closed service prepared a group", err)
	}
}

func TestTextServicePrepareGroupFailure(t *testing.T) {
	f := newFixture(t, `<p>AB</p>`)
	g, _ := f.prepared.Input(f.prepared.Groups()[0].Group)
	b := &cellBackend{}
	p := &textPreparer{backend: b}
	s, err := compose.NewTextService(p, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	invalid := g
	invalid.Text = "CD"
	c, err := s.PrepareGroup(t.Context(), invalid)
	var detail *compose.Error
	var cause *content.PreparationError
	if c.Valid() || !errors.Is(err, content.ErrInvalidPreparation) || !errors.As(err, &detail) ||
		detail.Root != g.Group || !errors.As(err, &cause) || cause.Source != g.Source || p.preflights != 0 {
		t.Fatal("edited group reached preparation or lost source", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := s.PrepareGroup(ctx, g); got.Valid() || !errors.Is(err, context.Canceled) || p.preflights != 0 {
		t.Fatal("canceled request reached preparation", err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	p.before = func() error {
		if got, err := s.PrepareText(t.Context(), labelRequest("nested")); got.Valid() || !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("reentrant preparation", err)
		}
		cancel()
		return nil
	}
	if got, err := s.PrepareGroup(ctx, g); got.Valid() || !errors.Is(err, context.Canceled) || b.releases != 1 {
		t.Fatal("late cancellation leaked a preparation", err, b.releases)
	}
	p.before = nil
	// A cell can be prepared, but its owner cannot grant a detached paragraph.
	table := newFixture(t, `<table style="border-spacing:0"><thead><tr><th style="vertical-align:top">H</th></tr></thead></table>`)
	cell, _ := table.prepared.Input(table.prepared.Groups()[0].Group)
	if got, err := s.PrepareGroup(t.Context(), cell); got.Valid() || !errors.Is(err, compose.ErrInvalidContent) || b.releases != 2 {
		t.Fatal("unavailable paragraph escaped or leaked a handle", err, b.releases)
	}
	if err := s.Close(); err != nil || b.releases != 2 {
		t.Fatal("failed preparations were registered", err, b.releases)
	}
}

func TestProducerPrepareGroupScopeAndRollback(t *testing.T) {
	f := newFixture(t, `<p>AB<b>CD</b></p>`)
	g, _ := f.prepared.Input(f.prepared.Groups()[0].Group)
	s, b, _ := hookInputs(t)
	producer, err := compose.NewProducer("paragraph", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var saved compose.PreparationServices
	var latest compose.Content
	var after func(compose.ProduceRequest)
	callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		saved = r.Services
		if c, err := s.PrepareGroup(r.Context, g); c.Valid() || !errors.Is(err, compose.ErrServiceBusy) {
			t.Fatal("public service bypassed reservation", err)
		}
		c, err := r.Services.PrepareGroup(g)
		if err != nil {
			return compose.Content{}, err
		}
		latest = c
		if after != nil {
			after(r)
		}
		return c, nil
	})
	// One unit enters the callback and one prepares the paragraph.
	e, err := compose.NewExecution(compose.ExecutionConfig{TextService: s, MaxWork: 2,
		Producers: []compose.ProducerBinding{{Producer: producer, Callback: callback}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	good, err := e.Produce(t.Context(), producer)
	if err != nil || good.Producer() != producer.Capability() {
		t.Fatal("producer output", err)
	}
	if c, err := saved.PrepareGroup(g); c.Valid() || !errors.Is(err, compose.ErrExpiredInvocation) {
		t.Fatal("saved preparation scope still usable", err)
	}
	first := fill(t, s, good, 20, 10)
	after = func(r compose.ProduceRequest) {
		// A scoped failure aborts publication even when the callback ignores it.
		_, _ = r.Services.PrepareGroup(g)
	}
	if c, err := e.Produce(t.Context(), producer); c.Valid() || !errors.Is(err, layout.ErrWorkLimit) || b.releases != 1 {
		t.Fatal("over-budget group or rollback", err, b.releases)
	}
	if got, err := s.Layout(t.Context(), latest, compose.LayoutRequest{Width: 40}); got.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("rolled-back content remained executable", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	after = func(compose.ProduceRequest) { cancel() }
	if c, err := e.Produce(ctx, producer); c.Valid() || !errors.Is(err, context.Canceled) || b.releases != 2 {
		t.Fatal("canceled producer retained a group", err, b.releases)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	last := completeLayout(t, s, first.Rest(), 30)
	if fragmentText(first) != "AB" || fragmentText(last) != "CD" || last.Rest().Producer() != producer.Capability() {
		t.Fatal("rollback damaged earlier output for the same source")
	}
	if err := s.Close(); err != nil || b.releases != 3 {
		t.Fatal("wrong successful preparation lifetime", err, b.releases)
	}
}

func TestProducerPrepareGroupMixedCleanup(t *testing.T) {
	input, source, err := content.PrepareText(labelRequest("A"), &cellBackend{})
	if err != nil {
		t.Fatal(err)
	}
	g, _ := input.Input(input.Groups()[0].Group)
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	p := &releasePreparer{cause: errors.New("release failed")}
	s, err := compose.NewTextService(p, &cellBackend{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	producer, _ := compose.NewProducer("mixed", nil, nil)
	cause := errors.New("producer failed")
	callback := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		if _, err := r.Services.PrepareGroup(g); err != nil {
			return compose.Content{}, err
		}
		q := labelRequest("B")
		q.Origin.Name = "second"
		c, err := r.Services.PrepareText(q)
		if err != nil {
			return compose.Content{}, err
		}
		return c, cause
	})
	config := compose.ExecutionConfig{Producers: []compose.ProducerBinding{{Producer: producer, Callback: callback}}}
	for _, service := range []*compose.LayoutService{nil, s} {
		config.TextService = service
		e, err := compose.NewExecution(config)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.Produce(t.Context(), producer)
		e.Close()
		if service == nil {
			if got.Valid() || !errors.Is(err, layout.ErrUnsupportedCapability) || len(p.released) != 0 {
				t.Fatal("unconfigured producer prepared a group", err)
			}
		} else if got.Valid() || !errors.Is(err, cause) || !errors.Is(err, p.cause) ||
			!slices.Equal(p.released, []string{"second", g.Generated.Name}) {
			t.Fatal("lost rollback order or cleanup cause", err, p.released)
		}
	}
	if err := s.Close(); err != nil || len(p.released) != 2 {
		t.Fatal("service retained rolled-back preparations", err)
	}
}
