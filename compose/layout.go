package compose

import (
	"context"
	"math"

	"github.com/npillmayer/pagelayout/content"
)

// FillPolicy selects one alternative after complete enumeration.
type FillPolicy uint8

const (
	// MostProgress selects the furthest logical endpoint. Equal endpoints keep
	// stable enumeration order without merging their exact checkpoints.
	MostProgress FillPolicy = iota + 1
)

// FillRequest supplies finite, nonnegative receiving dimensions in CSS pixels
// and an explicit policy. MaxSteps limits structural fitting work per call;
// zero imposes no core work cap. Backends must cooperate with context/yield.
// Width is the containing width: source widths and margins remain authoritative.
type FillRequest struct {
	Width, Height float32
	Policy        FillPolicy
	MaxSteps      uint64
}

// Fill selects a fitting prefix and its exact remainder without changing input.
// Whole content requires the same preparation; service-produced remainders,
// including exhausted values, require their originating service. Width may change
// between calls. No fit returns a valid nonprogressing selection with unchanged
// rest. Exhausted input does likewise after all request/lifecycle checks.
//
// Complete enumeration is required: errors, interruption, cancellation and work
// limits return an invalid selection, never a provisional best. Inputs and earlier
// selections remain reusable. This operation does not choose or publish a page.
func (s *LayoutService) Fill(ctx context.Context, input Content, request FillRequest) (Selection, error) {
	return s.executeBound(ctx, input, request, false, nil)
}

// LayoutRequest supplies a finite nonnegative containing width in CSS pixels.
// Source CSS determines used block widths and margins; for detached paragraphs
// Width is the line measure. MaxSteps zero imposes no structural work cap.
type LayoutRequest struct {
	Width    float32
	MaxSteps uint64
}

// Layout completes exactly the material available in input, including a continued
// block or paragraph. It returns frozen output and an exhausted remainder without
// changing input or its parent. There is no height cut. Source widths and margins
// are honored, and finite overflow is retained in the output geometry; completion
// does not certify physical fit. Empty input returns an unchanged, nonprogressing
// selection after all checks. Lifecycle, qualification and transactional failure
// rules are the same as Fill: errors never publish partial output.
func (s *LayoutService) Layout(ctx context.Context, input Content, request LayoutRequest) (Selection, error) {
	return s.executeBound(ctx, input, FillRequest{Width: request.Width, Policy: MostProgress, MaxSteps: request.MaxSteps}, true, nil)
}

func (s *LayoutService) executeBound(ctx context.Context, input Content, request FillRequest, complete bool, permit *executionIdentity) (Selection, error) {
	op := "fill"
	if complete {
		op = "layout"
	}
	info, _ := input.Info()
	fail := func(err error) (Selection, error) { return Selection{}, failure(op, info.Root, err) }
	st, err := s.begin(permit)
	if err != nil {
		return fail(err)
	}
	defer st.end()
	if input.Valid() && input.data.block.Valid() {
		if err := st.checkPreparations(); err != nil {
			return fail(err)
		}
		return selectBlock(ctx, input, request, complete, nil)
	}
	prepared, session := st.preparation(input)
	if prepared == nil {
		return fail(ErrInvalidContent)
	}
	if ctx == nil || request.Policy != MostProgress || !finiteNonnegative(request.Width) || !finiteNonnegative(request.Height) {
		return fail(ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := session.Check(prepared); err != nil {
		return fail(err)
	}
	unchanged := Selection{&selectionData{input: input, rest: input}}
	if input.Empty() {
		return unchanged, nil
	}
	fitter, err := st.fitter(input, prepared, session)
	if err != nil {
		return fail(err)
	}
	choices, err := content.Fit(ctx, prepared, session, fitter, content.FitRequest{
		Width: request.Width, Height: request.Height, Complete: complete,
		Continuation: input.data.continuation, MaxSteps: request.MaxSteps,
	}, st.backend)
	if err != nil {
		return fail(err)
	}
	best, err := mostProgress(choices)
	if err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if complete && (best < 0 || !choices[best].Complete()) {
		return fail(content.ErrPreparationProtocol)
	}
	if best < 0 {
		return unchanged, nil
	}
	selection, err := st.freezeSelection(ctx, input, fitter, choices[best])
	if err != nil {
		return fail(err)
	}
	return selection, nil
}

// mostProgress compares logical endpoints only to rank choices. Equal
// endpoints can carry distinct checkpoints, so keep the first choice intact.
// A negative index means no alternative made progress.
func mostProgress(choices []content.FitAlternative) (int, error) {
	best := -1
	for i, choice := range choices {
		if !choice.Progress() {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		order, ok := choice.End().Compare(choices[best].End())
		if !ok {
			return -1, content.ErrPreparationProtocol
		}
		if order > 0 {
			best = i
		}
	}
	return best, nil
}

// freezeSelection pairs the checked box with the exact service-bound suffix.
// A completed input still needs its service identity for later validation.
func (st *layoutServiceState) freezeSelection(ctx context.Context, input Content, fitter *content.Fitter, choice content.FitAlternative) (Selection, error) {
	if choice.Fragment() == nil || !choice.Complete() && !fitter.Owns(choice.Continuation()) {
		return Selection{}, content.ErrPreparationProtocol
	}
	rest := *input.data
	// The exact checkpoint carries the sequence program from here on.
	// Project remaining items from it, even for an untouched later child.
	if rest.checked != nil {
		rest.checked, rest.logical = nil, nil
	}
	rest.service, rest.empty, rest.continuation = st.id, choice.Complete(), content.FitContinuation{}
	if !rest.empty {
		rest.continuation = choice.Continuation()
	}
	box, err := choice.Box()
	if err != nil {
		return Selection{}, err
	}
	if err := content.ValidateBox(box); err != nil {
		return Selection{}, err
	}
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	return Selection{&selectionData{input: input, rest: Content{&rest}, box: box, progress: true}}, nil
}

func finiteNonnegative(v float32) bool {
	return v >= 0 && !math.IsInf(float64(v), 0) && !math.IsNaN(float64(v))
}
