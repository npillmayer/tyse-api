package compose

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestHookExpiredServicesDropInvocationReferences(t *testing.T) {
	c, _ := NewContainer("empty")
	var saved *layoutScope
	var copied *invocation
	f := FormatterFunc(func(r ComposeRequest) (Box, error) {
		saved = r.Services.(*layoutScope)
		copied = saved.i
		return HBox()
	})
	e, err := NewExecution(ExecutionConfig{Formatters: []FormatterBinding{{c, f}}})
	if err != nil {
		t.Fatal(err)
	}
	box, err := e.Compose(t.Context(), c, layout.ContainerRequest{})
	if err != nil || !box.Valid() {
		t.Fatal(box, err)
	}
	if copied.run != nil || copied.inputs != nil {
		t.Fatal("expired service retains execution or input")
	}
	if err := saved.Check(); !errors.Is(err, ErrExpiredInvocation) {
		t.Fatal(err)
	}
	e.Close()
	if e.state.services != nil || e.state.text != nil || e.state.producers != nil || e.state.formatters != nil {
		t.Fatal("closed executor retains bindings")
	}
}
