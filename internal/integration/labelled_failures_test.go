package integration_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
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

// Fail one original paragraph through the real scoped service. The other
// paragraph and all earlier phases use the ordinary typography adapter.
type labelledFailureFitter struct {
	content.GroupFitter
	group                 content.Box
	measureErr, layoutErr error
}

func (b labelledFailureFitter) MeasureGroup(ctx context.Context, h content.GroupHandle, q content.InlineMeasureRequest) (layout.IntrinsicWidths, error) {
	if q.Group == b.group && b.measureErr != nil {
		return layout.IntrinsicWidths{}, b.measureErr
	}
	return b.GroupFitter.MeasureGroup(ctx, h, q)
}

func (b labelledFailureFitter) FitGroup(ctx context.Context, h content.GroupHandle, q content.GroupFitRequest, yield func(layout.ParagraphAlternative) bool) (layout.FitEnumeration, error) {
	if q.Group == b.group && b.layoutErr != nil {
		return layout.FitFailed, b.layoutErr
	}
	return b.GroupFitter.FitGroup(ctx, h, q, yield)
}

func TestLabelledFormatterChildErrors(t *testing.T) {
	f, pair := (labelledMaterial{"Requires", 700, labelledDescription}).declare(t)
	e := f.open(t, pair)
	container := pair.binding.Container
	q := layout.ContainerRequest{Width: 360}
	cause := errors.New("interrupted typography")
	backend := f.fitter.GroupFitter
	for i, child := range f.groups {
		check := func(op string, err error) {
			t.Helper()
			checkColumnFailure(t, pair, err, cause)
			if !strings.Contains(err.Error(), fmt.Sprintf("%s labelled child %d", op, i)) {
				t.Fatalf("missing operation or child slot: %v", err)
			}
		}
		f.fitter.GroupFitter = labelledFailureFitter{GroupFitter: backend, group: child.Group, measureErr: cause}
		bounds, err := e.Intrinsic(t.Context(), container, q)
		if bounds != (layout.IntrinsicWidths{}) {
			t.Fatal("failed measurement returned widths", bounds)
		}
		check("measure", err)
		box, err := e.Compose(t.Context(), container, q)
		if box.Valid() {
			t.Fatal("failed measurement published a box")
		}
		check("measure", err)

		f.fitter.GroupFitter = labelledFailureFitter{GroupFitter: backend, group: child.Group, layoutErr: cause}
		box, err = e.Compose(t.Context(), container, q)
		if box.Valid() {
			t.Fatal("failed layout published a box")
		}
		check("lay out", err)
	}
	f.fitter.GroupFitter = backend
	if box, err := e.Compose(t.Context(), container, q); err != nil || !box.Valid() {
		t.Fatalf("retry with original arguments: %v", err)
	}
}
