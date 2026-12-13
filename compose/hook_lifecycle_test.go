package compose_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestHookNestedProducerRollbackAndCleanupCauses(t *testing.T) {
	cleanup := errors.New("cleanup failed")
	p := &releasePreparer{cause: cleanup}
	s, err := compose.NewTextService(p, &cellBackend{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	inner, _ := compose.NewProducer("inner", nil, nil)
	outer, _ := compose.NewProducer("outer", nil, nil)
	cause := errors.New("outer failed")
	first := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		request := labelRequest("A")
		request.Origin.Name = "inner"
		return r.Services.PrepareText(request)
	})
	second := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		if _, err := r.Services.Produce(inner); err != nil {
			return compose.Content{}, err
		}
		request := labelRequest("B")
		request.Origin.Name = "outer"
		result, err := r.Services.PrepareText(request)
		if err != nil {
			return compose.Content{}, err
		}
		return result, cause
	})
	e, err := compose.NewExecution(compose.ExecutionConfig{TextService: s, Producers: []compose.ProducerBinding{{inner, first}, {outer, second}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	result, err := e.Produce(t.Context(), outer)
	if result.Valid() || !errors.Is(err, cause) || !errors.Is(err, cleanup) || !reflect.DeepEqual(p.released, []string{"outer", "inner"}) {
		t.Fatal("transaction/cleanup", result, err, p.released)
	}
	if err := s.Close(); err != nil || len(p.released) != 2 {
		t.Fatal("rolled-back handle retained", err, p.released)
	}
}

func TestHookProducerCancellationAndExpiredNestedServices(t *testing.T) {
	s, b, _ := hookInputs(t)
	inner, _ := compose.NewProducer("inner", nil, nil)
	outer, _ := compose.NewProducer("outer", nil, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var saved compose.PreparationServices
	first := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		saved = r.Services
		return r.Services.PrepareText(labelRequest("prepared"))
	})
	second := compose.ProducerFunc(func(r compose.ProduceRequest) (compose.Content, error) {
		c, err := r.Services.Produce(inner)
		if err != nil {
			return c, err
		}
		if err := saved.Check(); !errors.Is(err, compose.ErrExpiredInvocation) {
			t.Fatal("nested service remained live", err)
		}
		cancel()
		return c, nil
	})
	e, err := compose.NewExecution(compose.ExecutionConfig{TextService: s, Producers: []compose.ProducerBinding{{inner, first}, {outer, second}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if c, err := e.Produce(ctx, outer); c.Valid() || !errors.Is(err, context.Canceled) || b.releases != 1 {
		t.Fatal("canceled producer leaked preparation", c, err, b.releases)
	}
}

func TestHookNestedFormatterCoverageAndSharedLimits(t *testing.T) {
	s, _, inputs := hookInputs(t, "AB", "")
	child, _ := compose.NewContainer("child", inputs...)
	parent, _ := compose.NewContainer("parent", inputs...)
	inner := compose.FormatterFunc(twoColumns)
	outer := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		box, err := r.Services.Compose(child, layout.ContainerRequest{Width: r.ContentWidth})
		if err != nil {
			return box, err
		}
		gap, _ := compose.VSpace(2)
		return compose.VBox(gap, box)
	})
	for _, limit := range []uint64{0, 2} {
		e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{parent, outer}, {child, inner}}, MaxWork: limit})
		if err != nil {
			t.Fatal(err)
		}
		box, err := e.Compose(t.Context(), parent, layout.ContainerRequest{Width: 90})
		e.Close()
		if limit == 0 {
			if err != nil || !box.Valid() {
				t.Fatal("nested complete coverage", err)
			}
		} else if box.Valid() || !errors.Is(err, layout.ErrWorkLimit) {
			t.Fatal("nested budget reset", box, err)
		}
	}
}

func TestHookRejectsBusyPreparationAndStaleServices(t *testing.T) {
	b := &cellBackend{}
	doc, err := content.Load(strings.NewReader(`<body>AB</body>`), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, session, err := content.Prepare(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	s, err := compose.NewLayoutService(p, session, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := compose.NewContent(p, doc.Residual().Root)
	if err != nil {
		t.Fatal(err)
	}
	container, _ := compose.NewContainer("borrowed", c)
	calls := 0
	f := compose.FormatterFunc(func(r compose.ComposeRequest) (compose.Box, error) {
		calls++
		return r.Services.Layout(r.Items[0], compose.LayoutRequest{Width: 30})
	})
	e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}, Formatters: []compose.FormatterBinding{{container, f}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	g := p.Groups()[0]
	err = session.WithGroup(p, g.Group, g.Owner, func(content.GroupHandle) error {
		box, err := e.Compose(t.Context(), container, layout.ContainerRequest{Width: 30})
		if box.Valid() || !errors.Is(err, content.ErrSessionBusy) || calls != 0 {
			t.Fatal("borrowed preparation re-entered", box, err, calls)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Compose(t.Context(), container, layout.ContainerRequest{Width: 30}); err != nil {
		t.Fatal(err)
	}
	session.Close()
	if box, err := e.Compose(t.Context(), container, layout.ContainerRequest{Width: 30}); box.Valid() || !errors.Is(err, content.ErrClosedSession) {
		t.Fatal("stale session", box, err)
	}
}

func TestHookBindingValidation(t *testing.T) {
	s, _, inputs := hookInputs(t, "A")
	c, _ := compose.NewContainer("container", inputs...)
	p, _ := compose.NewProducer("producer", inputs, nil)
	var nilFormatter compose.FormatterFunc
	var nilProducer compose.ProducerFunc
	configs := []compose.ExecutionConfig{
		{Services: []*compose.LayoutService{nil}},
		{Formatters: []compose.FormatterBinding{{c, nilFormatter}}},
		{Producers: []compose.ProducerBinding{{p, nilProducer}}},
		{Formatters: []compose.FormatterBinding{{c, compose.FormatterFunc(twoColumns)}, {c, compose.FormatterFunc(twoColumns)}}},
	}
	for _, config := range configs {
		if e, err := compose.NewExecution(config); e != nil || err == nil {
			t.Fatal("invalid binding", e, err)
		}
	}
	f := compose.FormatterFunc(twoColumns)
	e, err := compose.NewExecution(compose.ExecutionConfig{Formatters: []compose.FormatterBinding{{c, f}}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if box, err := e.Compose(t.Context(), c, layout.ContainerRequest{Width: 30}); box.Valid() || !errors.Is(err, compose.ErrInvalidContent) {
		t.Fatal("unbound content resource", box, err)
	}
	s.Close()
	if e, err := compose.NewExecution(compose.ExecutionConfig{Services: []*compose.LayoutService{s}}); e != nil || !errors.Is(err, compose.ErrClosedService) {
		t.Fatal(e, err)
	}
}
