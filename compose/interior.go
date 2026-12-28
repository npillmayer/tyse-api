package compose

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// BindInterior assigns c to an authored host below the residual main root.
// Hosts may share ordinary ancestors. Their bound subtrees must be disjoint.
//
// Construct c from all direct blocks extracted through [Item.Content] from
// this exact host, in order. A slot may use the whole result of
// [Execution.ProduceSequenceChild] for that child. Use the result whenever
// the child has a prepared heading. A remainder cannot fill the slot.
//
// Supply the host binding to [content.NewFitterWithInteriors] and register
// the same c on the [Execution] passed to the fitter. The original host
// retains its CSS edges and source identity.
//
// Binding needs no live service and invokes no formatter. The supported
// block shapes are those of [content.BindArrangement]. During a request the
// formatter can measure and lay out only its exact items, using the parent's
// reservation. Omit the document's service from [ExecutionConfig.Services].
func (c Container) BindInterior(host Content) (content.PreparedInterior, error) {
	fail := func(err error) (content.PreparedInterior, error) {
		info, _ := host.Info()
		return content.PreparedInterior{}, failure("bind interior", info.Root,
			&layout.ExtensionError{Capability: c.Capability(), Op: "bind", Err: err})
	}
	if !c.Valid() {
		return fail(layout.ErrInvalidCapability)
	}
	children, err := arrangementInputs(host, c.data.items)
	if err != nil {
		return fail(err)
	}
	root, err := host.preparedInput()
	if err != nil {
		return fail(err)
	}
	in, err := content.BindArrangement(root, c.Capability(), children...)
	if err != nil {
		return fail(err)
	}
	return in, nil
}

// Binding and dispatch share both the extraction check and conversion.
// Use Content.preparedInput through preparedInputs to preserve the exact
// sequence identity, even for two productions of the same source child.
func arrangementInputs(host Content, inputs []Content) ([]content.PreparedInput, error) {
	if err := checkInteriorInputs(host, inputs); err != nil {
		return nil, err
	}
	return preparedInputs(inputs)
}

// Check the extraction against the whole host before exposing any inputs.
// The engine checks the supported source and subtree shapes at binding.
func checkInteriorInputs(host Content, inputs []Content) error {
	if !host.Valid() || host.Empty() || !host.data.root.Valid() || host.data.checked != nil || host.data.service != nil ||
		host.data.continuation.Valid() || host.data.prepared.Document() == nil {
		return ErrInvalidContent
	}
	children, err := host.data.prepared.Children(host.data.root, content.FitContinuation{})
	if err != nil {
		return err
	}
	if len(inputs) == 0 {
		return fmt.Errorf("%w: expected at least one host child", ErrUnadmittedContent)
	}
	if len(inputs) != len(children) {
		return fmt.Errorf("%w: got %d inputs for %d host children", ErrUnadmittedContent, len(inputs), len(children))
	}
	for j, c := range inputs {
		d := c.data
		if d == nil || d.scope == nil || d.scope.parent != host.data || d.scope.ordinal != children[j].Ordinal ||
			d.root != children[j].Box || d.prepared.ID() != host.data.prepared.ID() ||
			d.service != nil || d.continuation.Valid() || d.empty {
			return fmt.Errorf("%w: expected whole host child %d", ErrUnadmittedContent, j)
		}
	}
	return nil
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

// Convert only native prepared scopes. A custom block has no prepared
// document root of its own.
func preparedInputs(items []Content) ([]content.PreparedInput, error) {
	inputs := make([]content.PreparedInput, len(items))
	for j, item := range items {
		if item.data.block.Valid() {
			return nil, layout.ErrUnsupportedCapability
		}
		in, err := item.preparedInput()
		if err != nil {
			return nil, err
		}
		inputs[j] = in
	}
	return inputs, nil
}
