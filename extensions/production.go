package extensions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
)

// A staged call is a document host. A producer has a completed interior.
// A formatter has a host and an ordered copy of its inputs, with any
// nested producers replaced by their checked sequences.
type stagedCall struct {
	decl     *call
	interior content.PreparedInterior
	host     compose.Content
	items    []compose.Content
}

// stageCalls registers each producer separately and preserves the original
// batch indices until every substitution into a formatter has succeeded.
func stageCalls(ctx context.Context, prepared *content.PreparedSnapshot, session *content.PreparationSession,
	fitter content.GroupFitter, calls []callArguments) (staged []stagedCall, err error) {
	var cfg compose.ExecutionConfig
	var producers []int
	staged = make([]stagedCall, len(calls))
	for i := range calls {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a := &calls[i]
		if a.decl.def.Formatter != nil {
			staged[i] = stagedCall{decl: a.decl, host: a.host, items: slices.Clone(a.inputs)}
			continue
		}
		binding, err := a.producerBinding()
		if err != nil {
			return nil, a.productionError(err)
		}
		if a.parent < 0 {
			staged[i].decl = a.decl
		}
		producers = append(producers, i)
		cfg.Producers = append(cfg.Producers, binding)
	}
	if len(producers) == 0 {
		return staged, nil
	}

	service, err := compose.NewLayoutService(prepared, session, fitter)
	if err != nil {
		return nil, fmt.Errorf("extensions: open producer service: %w", err)
	}
	cfg.Services = []*compose.LayoutService{service}
	exec, err := compose.NewExecution(cfg)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("extensions: open producer execution: %w", err), service.Close())
	}
	defer func() {
		// Release the execution's references first. The document session
		// belongs to the caller and must remain usable for page search.
		err = errors.Join(err, exec.Close(), service.Close())
		if err != nil {
			staged = nil
		}
	}()

	for j, i := range producers {
		a := &calls[i]
		descriptor := cfg.Producers[j].Producer
		if a.parent < 0 {
			staged[i].interior, err = exec.ProduceInterior(ctx, a.host, descriptor)
		} else {
			staged[a.parent].items[a.ordinal], err = exec.ProduceSequenceChild(ctx, a.host, descriptor)
		}
		if err != nil {
			return nil, a.productionError(err)
		}
	}
	// Only document hosts get separate bindings.
	return slices.DeleteFunc(staged, func(s stagedCall) bool { return s.decl == nil }), nil
}

// A descriptor owns one occurrence's inputs and capability.
func (a *callArguments) producerBinding() (compose.ProducerBinding, error) {
	p, err := compose.NewProducer(a.decl.def.Name, a.inputs, nil)
	if err != nil {
		return compose.ProducerBinding{}, err
	}
	return compose.ProducerBinding{Producer: p, Callback: a.decl.def.Producer}, nil
}

func (a *callArguments) productionError(err error) error {
	if a.parent >= 0 {
		return a.decl.failure("produce", a.ordinal, fmt.Errorf("parent %s: %w", a.decl.parent.Path, err))
	}
	return a.decl.failure("produce", -1, err)
}
