package compose

import (
	"errors"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
)

func TestHookExpiredServicesDropInvocationReferences(t *testing.T) {
	item, err := EmptyBox(20, 10)
	if err != nil {
		t.Fatal(err)
	}
	input, err := NewBoxContent(item, BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewContainer("single", input)
	if err != nil {
		t.Fatal(err)
	}
	var saved *layoutScope
	var copied *invocation
	f := FormatterFunc(func(r ComposeRequest) (Box, error) {
		saved = r.Services.(*layoutScope)
		copied = saved.i
		if len(copied.inputs) != 1 || copied.inputs[0] != input {
			t.Fatal("missing callback input")
		}
		return saved.Layout(r.Items[0], LayoutRequest{Width: r.ContentWidth})
	})
	e, err := NewExecution(ExecutionConfig{Formatters: []FormatterBinding{{c, f}}})
	if err != nil {
		t.Fatal(err)
	}
	box, err := e.Compose(t.Context(), c, layout.ContainerRequest{Width: 20})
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
