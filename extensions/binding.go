package extensions

import (
	"context"
	"errors"
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// Bindings supplies the interiors and optional formatter execution for one
// prepared document. Keep it open through the last trial. Copies share the
// execution. Serialize its use, including Close.
type Bindings struct {
	Interiors  []content.PreparedInterior // Document hosts in source order.
	formatting *compose.Execution
	sources    map[layout.Capability]content.SourceRef
}

// Containers returns the executor to pass to pagination or directly to the
// document fitter. It returns a nil interface when there are no formatters.
func (b Bindings) Containers() layout.ContainerExecutor {
	if b.formatting == nil {
		return nil
	}
	return b.formatting
}

// Close releases the formatter execution. Call it before closing the
// caller's preparation session. Closing empty or closed bindings is safe.
func (b Bindings) Close() error { return b.formatting.Close() }

// Bind checks all declared inputs against one preparation, runs each Go
// producer once and constructs a formatter for each formatter host. Use
// the same document and prefixes as in [Declarations.Prefixes]. The fitter
// is required only for producers. The caller retains the session.
//
// A failure returns zero bindings. Calling Bind again starts a fresh batch,
// including any producers that already ran. Layout retries on the returned
// bindings reuse the checked results.
func (d Declarations) Bind(ctx context.Context, snapshot *content.PreparedSnapshot, session *content.PreparationSession, fitter content.GroupFitter) (Bindings, error) {
	if ctx == nil {
		return Bindings{}, errors.New("extensions: missing binding context")
	}
	if err := ctx.Err(); err != nil {
		return Bindings{}, err
	}
	if err := session.Check(snapshot); err != nil {
		return Bindings{}, err
	}
	calls, err := d.extract(ctx, snapshot)
	if err != nil {
		return Bindings{}, err
	}
	hosts, err := stageCalls(ctx, snapshot, session, fitter, calls)
	if err != nil {
		return Bindings{}, err
	}
	plan, err := stageBindings(ctx, hosts)
	if err != nil {
		return Bindings{}, err
	}
	return plan.open(ctx)
}

// The capability connects the interior, callback and diagnostic source.
// Callback registration order is independent of document order.
type bindingPlan struct {
	interiors  []content.PreparedInterior
	formatters []compose.FormatterBinding
	sources    map[layout.Capability]content.SourceRef
}

func stageBindings(ctx context.Context, hosts []stagedCall) (bindingPlan, error) {
	var plan bindingPlan
	var pending []*call
	for _, staged := range hosts {
		if err := ctx.Err(); err != nil {
			return bindingPlan{}, err
		}
		c := staged.decl
		if c.def.Producer != nil {
			plan.interiors = append(plan.interiors, staged.interior)
			continue
		}
		container, err := compose.NewContainer(c.def.Name, staged.items...)
		if err != nil {
			return bindingPlan{}, c.bindingError(err)
		}
		interior, err := container.BindInterior(staged.host)
		if err != nil {
			return bindingPlan{}, c.bindingError(err)
		}
		plan.interiors = append(plan.interiors, interior)
		plan.formatters = append(plan.formatters, compose.FormatterBinding{Container: container})
		pending = append(pending, c)
	}

	// No constructor runs until all the native interiors have been admitted.
	if len(pending) > 0 {
		plan.sources = make(map[layout.Capability]content.SourceRef, len(pending))
	}
	for i, c := range pending {
		if err := ctx.Err(); err != nil {
			return bindingPlan{}, err
		}
		f := &plan.formatters[i]
		f.Callback = c.def.Formatter.NewFormatter(c.slots)
		if nilCallback(f.Callback) {
			return bindingPlan{}, c.bindingError(fmt.Errorf("nil formatter: %w", layout.ErrInvalidCapability))
		}
		plan.sources[f.Container.Capability()] = c.host
	}
	return plan, nil
}

func (p bindingPlan) open(ctx context.Context) (Bindings, error) {
	if err := ctx.Err(); err != nil {
		return Bindings{}, err
	}
	b := Bindings{Interiors: p.interiors, sources: p.sources}
	if len(p.formatters) > 0 {
		// The fitter already reserves the session. Each formatter invocation
		// borrows the parent's services without reserving it again.
		exec, err := compose.NewExecution(compose.ExecutionConfig{Formatters: p.formatters})
		if err != nil {
			return Bindings{}, fmt.Errorf("extensions: open formatter execution: %w", err)
		}
		b.formatting = exec
	}
	return b, nil
}
