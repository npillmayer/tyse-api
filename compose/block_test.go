package compose_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

func TestFixedContentUsesServiceLifecycleAndPreservesGeometry(t *testing.T) {
	backend := &cellBackend{}
	doc, err := content.Load(strings.NewReader("<body>AB</body>"), content.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p, session, err := content.Prepare(doc, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	service, err := compose.NewLayoutService(p, session, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	box, _ := compose.EmptyBox(20, 10)
	input, err := compose.NewBoxContent(box, compose.BlockOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []float32{20, 40} {
		s, err := service.Fill(t.Context(), input, compose.FillRequest{Width: width, Height: 10, Policy: compose.MostProgress})
		if err != nil || !s.Progress() {
			t.Fatal(err)
		}
		children := s.Box().Children()
		if len(children) != 1 || len(children[0].Box.Children()) != 1 || children[0].Box.Children()[0].Box != box {
			t.Fatal("fixed interior replaced or resized")
		}
		next, err := service.Fill(t.Context(), s.Rest(), compose.FillRequest{Width: width, Height: 10, Policy: compose.MostProgress})
		if err != nil || next.Progress() || !next.Rest().Empty() {
			t.Fatal("exhaustion", err)
		}
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := service.Fill(t.Context(), input, compose.FillRequest{Width: 20, Height: 10, Policy: compose.MostProgress}); !errors.Is(err, content.ErrClosedSession) || s.Valid() {
		t.Fatal("bypassed service lifecycle", err)
	}
	if _, err := service.Intrinsic(t.Context(), input, compose.IntrinsicRequest{Width: 20}); !errors.Is(err, content.ErrClosedSession) {
		t.Fatal(err)
	}
}
