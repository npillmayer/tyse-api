package integration_test

import (
	"math"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/tyse-api/compose"
)

func TestLabelledFormatterInputs(t *testing.T) {
	f, declaration := (labelledMaterial{"Requires", 700, labelledDescription}).declare(t)
	q := layout.ContainerRequest{Width: 360}
	for _, tc := range []struct {
		items []compose.Content
		gap   float32
		cause error
	}{
		{f.args[:1], 12, compose.ErrInvalidContent},
		{[]compose.Content{f.args[0], f.args[1], f.args[0]}, 12, compose.ErrInvalidContent},
		{f.args, -1, compose.ErrInvalidRequest},
		{f.args, float32(math.NaN()), compose.ErrInvalidRequest},
		{f.args, float32(math.Inf(1)), compose.ErrInvalidRequest},
	} {
		pair, err := arrange(declaration.host, "labelled", LabelledBlock{Gap: tc.gap}, tc.items...)
		if err != nil {
			t.Fatal(err)
		}
		e := f.open(t, pair)
		before := f.counts()
		bounds, err := e.Intrinsic(t.Context(), pair.binding.Container, q)
		if bounds != (layout.IntrinsicWidths{}) {
			t.Fatal("invalid request returned widths", bounds)
		}
		checkColumnFailure(t, pair, err, tc.cause)
		box, err := e.Compose(t.Context(), pair.binding.Container, q)
		if box.Valid() {
			t.Fatal("invalid request returned a box")
		}
		checkColumnFailure(t, pair, err, tc.cause)
		f.checkCalls(t, "invalid labelled request", before)
	}

	e := f.open(t, declaration)
	zero := layout.ContainerRequest{Width: 0}
	before := f.counts()
	bounds, err := e.Intrinsic(t.Context(), declaration.binding.Container, zero)
	if err != nil || bounds != (layout.IntrinsicWidths{MinContent: 112.12890625, MaxContent: 681.982421875}) {
		t.Fatalf("zero containing width: %+v, %v", bounds, err)
	}
	before.measures += 2
	f.checkCalls(t, "zero containing width", before)
	box, err := e.Compose(t.Context(), declaration.binding.Container, zero)
	if box.Valid() {
		t.Fatal("zero layout width returned a box")
	}
	checkColumnFailure(t, declaration, err, compose.ErrInvalidRequest)
	f.checkCalls(t, "zero layout width", before)

	// A Go caller can supply a fractional gap. Crossing 256 px here
	// rounds the description origin up, widening the packed row by one
	// float32 step even though the three unrounded widths sum to 400.
	declaration.binding.Callback = LabelledBlock{Gap: math.Nextafter32(200, 201)}
	e = f.open(t, declaration)
	box, err = e.Compose(t.Context(), declaration.binding.Container, layout.ContainerRequest{Width: 400})
	if box.Valid() {
		t.Fatal("published a silently widened row")
	}
	checkColumnFailure(t, declaration, err, compose.ErrInvalidExtensionOutput)
}

func TestLabelledFormatterChildErrors(t *testing.T) {
	f, pair := (labelledMaterial{"Requires", 700, labelledDescription}).declare(t)
	checkPairChildErrors(t, f, pair, "labelled child", true)
}
