package compose

import (
	"context"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Fragmenter offers legal cuts in a finished box without preparation or
// layout services. The fitter checks ownership, fit and coverage of the
// declared cuts. [layout.EnumerateSplits] implements the standard traversal.
type Fragmenter interface {
	// Enumerate calls the visitor synchronously once per fitting cut of
	// the exact request box. For a complete request offer only the whole
	// box. Stop immediately on false and return [layout.FitStopped].
	// Return [layout.FitExhausted] only after offering all fitting cuts,
	// possibly none. On cancellation, a work limit or another failure,
	// return [layout.FitFailed] with the cause. Never retain the visitor.
	Enumerate(context.Context, layout.SplitRequest, func(layout.SplitAlternative) bool) (layout.FitEnumeration, error)
}

// FragmenterFunc adapts a function to [Fragmenter].
type FragmenterFunc func(context.Context, layout.SplitRequest, func(layout.SplitAlternative) bool) (layout.FitEnumeration, error)

// Enumerate calls f with the split request and its stopping callback.
func (f FragmenterFunc) Enumerate(ctx context.Context, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
	return f(ctx, q, y)
}

// FragmenterBinding pairs an enumerator with the exact capability used to
// declare the cuts. Built-in cuts from [WithVerticalBreaks] need no binding.
type FragmenterBinding struct {
	Capability layout.Capability
	Callback   Fragmenter
}

// TableBreakSpec identifies a fragmenter by capability. Groups lists
// positive counts of consecutive body rows covering the entire body.
// An empty list allows a break after each row.
type TableBreakSpec = content.TableBreakSpec

// NewTableContent admits a completed native table with a repeatable header.
// It preserves source identity, paint and fixed cell geometry. The row
// groups in spec determine the legal breaks. Supply a [FragmenterBinding]
// for spec.Capability when fitting the table or any of its remainders.
func NewTableContent(box Box, spec TableBreakSpec) (Content, error) {
	b, err := content.NewTableBlock(box, spec)
	if err != nil {
		return Content{}, err
	}
	return Content{&contentData{block: b}}, nil
}

func (r *hookRun) fragment(ctx context.Context, key layout.Capability, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (status layout.FitEnumeration, err error) {
	status = layout.FitFailed
	defer func() {
		if err != nil {
			err = r.fail(&layout.ExtensionError{Capability: key, Op: "fragment", Err: err})
		}
	}()
	b, ok := r.state.fragmenters[key]
	if !ok {
		return status, layout.ErrInvalidCapability
	}
	if ctx == nil || y == nil || !q.Box.Valid() || q.Box.Fragmentation().Capability() != key {
		return status, layout.ErrInvalidCapability
	}
	i, err := r.enter(key, nil)
	if err != nil {
		return status, err
	}
	defer i.expire()
	status, err = b.Callback.Enumerate(ctx, q, y)
	err = r.result(ctx, err)
	if err != nil {
		status = layout.FitFailed
	}
	return status, err
}

// EnumerateFragments invokes the fragmenter declared by the requested box.
// The key must match the box and a binding in this execution. Respect the
// returned enumeration status before treating the alternatives as complete.
func (e *Execution) EnumerateFragments(ctx context.Context, key layout.Capability, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
	status := layout.FitFailed
	err := e.invoke(ctx, func(r *hookRun) error {
		var err error
		status, err = r.fragment(r.ctx, key, q, y)
		return err
	})
	if err != nil {
		return layout.FitFailed, err
	}
	return status, nil
}

var _ layout.FragmenterExecutor = (*Execution)(nil)
