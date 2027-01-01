package extensions

import (
	"errors"
	"fmt"
	"slices"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/signature"
)

// AttributeError reports a malformed attribute of a successfully resolved
// definition. Return it alongside the definition's name and marker attribute
// to let Declare check nesting before reporting this error.
type AttributeError struct {
	Attribute string
	Err       error
}

func (e *AttributeError) Error() string { return e.Err.Error() }
func (e *AttributeError) Unwrap() error { return e.Err }

// CallError locates a failure at one source occurrence. Attribute is empty
// when unknown. Slot is zero-based, or -1 when no slot could be identified.
type CallError struct {
	Op, Name  string
	Source    content.SourceRef
	Attribute string
	Slot      int
	Err       error
}

func (e *CallError) Error() string {
	where := e.Source.Path
	if e.Source.Name != "" {
		where = e.Source.Name + ": " + where
	}
	if e.Attribute != "" {
		where += "@" + e.Attribute
	}
	if e.Name == "" {
		return fmt.Sprintf("%s: %s extension: %v", where, e.Op, e.Err)
	}
	return fmt.Sprintf("%s: %s extension %q: %v", where, e.Op, e.Name, e.Err)
}

// Unwrap preserves the complete underlying error, including cleanup failures.
func (e *CallError) Unwrap() error { return e.Err }

func (c *call) failure(op string, slot int, err error) error {
	if slot >= 0 {
		err = fmt.Errorf("slot %d: %w", slot, err)
	}
	return &CallError{Op: op, Name: c.def.Name, Source: c.host, Slot: slot, Err: err}
}

func (c *call) declarationError(err error) error {
	failure := &CallError{Op: "declare", Name: c.def.Name, Source: c.host, Attribute: c.def.Attribute, Slot: -1, Err: err}
	var arity *signature.ArityError
	if errors.As(err, &arity) {
		failure.Slot = arity.Slot
	}
	return failure
}

// PreparationError locates a generated prefix failure from this document's
// preparation pass. Unrelated errors pass through unchanged.
func (d Declarations) PreparationError(err error) error {
	var detail *content.PreparationError
	if !errors.As(err, &detail) || !detail.Generated.Valid() {
		return err
	}
	for i := range d.calls {
		c := &d.calls[i]
		if c.def.Prefix == nil || c.host != detail.Source || c.def.Prefix.Origin.Name != detail.Generated.Name {
			continue
		}
		failure := &CallError{Op: "prepare", Name: c.def.Name, Source: c.host, Slot: -1, Err: err}
		// Preflight can reject the host before a text group exists.
		if detail.Group.Valid() || detail.HasRange {
			failure.Attribute = c.def.PrefixAttribute
		}
		return failure
	}
	return err
}

func (c *call) bindingError(err error) error {
	var owner *content.PreparationError
	var child *content.InteriorChildError
	if errors.As(err, &owner) && owner.Source == c.host && errors.As(owner.Err, &child) {
		if i := child.Ordinal; i >= 0 && i < len(c.children) {
			return c.failure("bind", i, fmt.Errorf("%s: %w", c.children[i].Path, err))
		}
	}
	return c.failure("bind", -1, err)
}

// SetupError locates a forced break rejected inside an indivisible formatter
// during pagination setup. Unrelated errors pass through unchanged.
func (d Declarations) SetupError(doc *content.Document, err error) error {
	var detail *content.PreparationError
	if d.Empty() || doc.SourceID() != d.document || !errors.As(err, &detail) || !errors.Is(detail, layout.ErrUnsupportedFit) {
		return err
	}
	node, ok := doc.NodeSource(detail.Source.NodeID)
	if !ok || node.Source != detail.Source {
		return err
	}
	for ; ok && node.Parent != 0; node, ok = doc.NodeSource(node.Parent) {
		for i := range d.calls {
			c := &d.calls[i]
			if c.host.NodeID != node.Parent || c.def.Formatter == nil {
				continue
			}
			if slot := slices.Index(c.children, node.Source); slot >= 0 {
				return c.failure("validate", slot, fmt.Errorf("forced break inside indivisible block: %w", err))
			}
		}
	}
	return err
}

// TrialError locates a formatter failure by its capability. The resulting
// [CallError] identifies the host and the original child slot reported by
// [compose.TrialSlot], or -1 if unknown. Errors from other bindings and
// unrelated errors pass through unchanged.
func (b Bindings) TrialError(err error) error {
	var failure *layout.ExtensionError
	if errors.As(err, &failure) {
		if src, ok := b.sources[failure.Capability]; ok {
			slot, _ := compose.TrialSlot(failure)
			return &CallError{Op: failure.Op, Name: failure.Capability.Name(), Source: src, Slot: slot, Err: err}
		}
	}
	return err
}
