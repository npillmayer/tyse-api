package compose

import (
	"context"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// IntrinsicRequest supplies a definite containing width in CSS pixels for source
// dimension resolution. It must be finite and nonnegative; zero is definite.
// Width is neither an assigned content width nor a paragraph line measure.
type IntrinsicRequest struct{ Width float32 }

// Intrinsic measures the material available in whole or continued block and
// paragraph Content, without consuming it or binding independent input to this
// service. Blocks retain source widths and horizontal edges, excluding root
// margins. Paragraphs expose natural inline widths without their owner's box.
// Results are finite CSS pixels with 0 <= MinContent <= MaxContent, not physical
// fit guarantees. Unresolved percentage dependencies and unsupported policies
// return errors. Exhausted input returns zero widths after all checks.
//
// Use [Execution.Intrinsic] for a bound container. Lifecycle and service
// ownership rules match [LayoutService.Layout] and [LayoutService.Fill].
// Cancellation or failure returns zero widths and leaves all input reusable.
func (s *LayoutService) Intrinsic(ctx context.Context, input Content, request IntrinsicRequest) (layout.IntrinsicWidths, error) {
	return s.intrinsicBound(ctx, input, request, nil)
}

// Measurement uses the same reservation permit as fitting. Check the
// request and the owning session before returning zero for exhaustion,
// without advancing the checkpoint or binding an independent input.
func (s *LayoutService) intrinsicBound(ctx context.Context, input Content, request IntrinsicRequest, permit *executionIdentity) (layout.IntrinsicWidths, error) {
	info, _ := input.Info()
	fail := func(err error) (layout.IntrinsicWidths, error) {
		return layout.IntrinsicWidths{}, failure("intrinsic", info.Root, err)
	}
	st, err := s.begin(permit)
	if err != nil {
		return fail(err)
	}
	defer st.end()
	if input.Valid() && input.data.block.Valid() {
		if err := st.checkPreparations(); err != nil {
			return fail(err)
		}
		if ctx == nil || !finiteNonnegative(request.Width) {
			return fail(ErrInvalidRequest)
		}
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if input.Empty() {
			return layout.IntrinsicWidths{}, nil
		}
		return content.MeasureBlock(ctx, input.data.block, request.Width, nil)
	}
	prepared, session, err := st.checkPreparedRequest(ctx, input, finiteNonnegative(request.Width))
	if err != nil {
		return fail(err)
	}
	if input.Empty() {
		return layout.IntrinsicWidths{}, nil
	}
	fitter, err := st.fitter(input, prepared, session)
	if err != nil {
		return fail(err)
	}
	out, err := fitter.MeasureIntrinsic(ctx, prepared, session, content.IntrinsicRequest{Width: request.Width, Continuation: input.data.continuation}, st.backend)
	if err != nil {
		return fail(err)
	}
	return out, nil
}
