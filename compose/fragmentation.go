package compose

import (
	"context"
	"errors"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Fragmenter enumerates the declared legal cuts in finished geometry. It receives
// no preparation/layout services. Use layout.EnumerateSplits or SplitCuts/SplitAt;
// the engine checks ownership, fit and exhaustive coverage of the declaration.
type Fragmenter interface {
	Enumerate(context.Context, layout.SplitRequest, func(layout.SplitAlternative) bool) (layout.FitEnumeration, error)
}

// FragmenterFunc adapts a function to [Fragmenter].
type FragmenterFunc func(context.Context, layout.SplitRequest, func(layout.SplitAlternative) bool) (layout.FitEnumeration, error)

// Enumerate calls f with the split request and its stopping callback.
func (f FragmenterFunc) Enumerate(ctx context.Context, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
	return f(ctx, q, y)
}

// FragmenterBinding assigns the enumerator for a box's declared capability.
type FragmenterBinding struct {
	Capability layout.Capability
	Callback   Fragmenter
}

// TableBreakSpec names a fragmenter and groups consecutive body rows for splitting.
type TableBreakSpec = content.TableBreakSpec

// NewTableContent explicitly admits a completed native table for repeated-header
// fragmentation. It preserves native source identity, original paint and fixed
// column/cell geometry. Groups declares semantic row grouping; table/body wrappers
// are not implicit keep-together groups. Supply a per-run FragmenterBinding.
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
	err = errors.Join(err, r.err, ctx.Err())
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

func (h hookContainers) EnumerateFragments(ctx context.Context, key layout.Capability, q layout.SplitRequest, y func(layout.SplitAlternative) bool) (layout.FitEnumeration, error) {
	return h.run.fragment(ctx, key, q, y)
}

var _ layout.FragmenterExecutor = (*Execution)(nil)
