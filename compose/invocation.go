package compose

import (
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
)

// An invocation owns one callback's list of admitted handles. The callback
// gets a copy, so edits to its request cannot substitute new inputs.
type invocation struct {
	run        *hookRun
	key        layout.Capability
	inputs     []Content
	busy       bool
	failedSlot int // -1 unless the first failure belongs to an admitted authored child
}

// Only recursive use is a cycle. Expiry removes the key so a later
// request in this run can try the same capability at a different width.
func (r *hookRun) enter(key layout.Capability, inputs []Content) (*invocation, error) {
	if r.active[key] {
		return nil, r.fail(layout.ErrExtensionCycle)
	}
	if err := layout.ChargeWork(r.ctx); err != nil {
		return nil, r.fail(err)
	}
	if err := r.admitInputs(key, inputs); err != nil {
		return nil, r.fail(err)
	}
	r.active[key] = true
	return &invocation{run: r, key: key, inputs: slices.Clone(inputs), failedSlot: -1}, nil
}

// An authored request has one source of child access. Check the original
// extraction and match its ordered native scopes, including each checked
// child sequence, before entering user code.
// No public service can substitute for the parent's borrowed view.
func (r *hookRun) admitInputs(key layout.Capability, inputs []Content) error {
	if r.children != nil {
		if len(r.active) != 0 {
			return layout.ErrUnsupportedCapability
		}
		if len(inputs) == 0 || inputs[0].data.scope == nil {
			return ErrUnadmittedContent
		}
		host := Content{inputs[0].data.scope.parent}
		args, err := arrangementInputs(host, inputs)
		if err != nil {
			return err
		}
		return r.children.Check(key, args...)
	}
	for _, c := range inputs {
		if c.Valid() && !c.Empty() && c.data.block.Valid() {
			k := c.data.block.Custom().Capability()
			if k.Valid() && !r.state.formatters[k].Container.Valid() {
				return layout.ErrInvalidCapability
			}
			continue
		}
		if _, err := r.service(c); err != nil {
			return err
		}
	}
	return nil
}

// A saved service must neither keep the run alive nor grant later access.
func (i *invocation) expire() {
	delete(i.run.active, i.key)
	i.run = nil
	i.inputs = nil
}

// Ordinary invocations can use extracted descendants. An authored host
// lends whole blocks only. Match the exact handle in the original slice,
// independently of changes the callback makes to its copy.
func (i *invocation) inputOrdinal(c Content) (int, bool) {
	if i.run.children != nil {
		return i.authoredOrdinal(c)
	}
	for d := c.data; d != nil; {
		for ordinal, input := range i.inputs {
			if d == input.data {
				return ordinal, true
			}
			// A checked sequence exposes its exact issued leaves. Their
			// original extraction paths do not pass through the new child.
			if input.data.checked != nil && slices.Contains(input.data.logical, Content{d}) {
				return ordinal, true
			}
		}
		if d.scope == nil {
			break
		}
		d = d.scope.parent
	}
	return 0, false
}

// Both sequence and arrangement declarations use extraction order.
// The ordinal locates a candidate. Only the exact issued handle matches.
func (i *invocation) authoredOrdinal(c Content) (int, bool) {
	if !c.Valid() || c.data.scope == nil {
		return 0, false
	}
	j := c.data.scope.ordinal
	return j, j >= 0 && j < len(i.inputs) && i.inputs[j] == c
}

// Record the admitted ordinal only if this operation caused the run's first
// failure. A reentrant call may already have failed while the child ran.
func (i *invocation) childResult(ordinal int, err error) error {
	if err != nil && i.run.children != nil && i.run.err == nil {
		i.failedSlot = ordinal
	}
	return i.run.fail(err)
}

// All scoped operations, even Check, charge the shared budget. A nested
// callback has its own guard and cannot reenter the caller's busy service.
func (i *invocation) begin() (func(), error) {
	if i == nil || i.run == nil {
		return nil, ErrExpiredInvocation
	}
	if i.busy {
		return nil, i.run.fail(ErrServiceBusy)
	}
	if i.run.err != nil {
		return nil, i.run.err
	}
	if err := layout.ChargeWork(i.run.ctx); err != nil {
		return nil, i.run.fail(err)
	}
	i.busy = true
	return func() { i.busy = false }, nil
}

func (i *invocation) check() error {
	done, err := i.begin()
	if err != nil {
		return err
	}
	done()
	return nil
}
