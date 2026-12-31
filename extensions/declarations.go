// Package extensions declares and binds authored extension calls.
// The application selects hosts and interprets their markup. The service
// checks the source relationships and binds role names to input positions.
// Pass [Declarations.Prefixes] to [content.PrepareWithPrefixes] when
// preparing the document, then use [Declarations.Bind] to supply the
// resulting interiors and formatter execution to pagination.
package extensions

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
	"github.com/npillmayer/tyse-api/compose"
	"github.com/npillmayer/tyse-api/signature"
)

// FormatterFactory describes the inputs and constructs a formatter for one
// occurrence. Declaration calls only Signature. NewFormatter is for use after
// production, with the slot mapping checked for this occurrence.
type FormatterFactory interface {
	Signature() signature.Spec
	NewFormatter(signature.Slots) compose.ContainerFormatter
}

// Definition is the application's choice for one host. Supply exactly one
// of Producer and Formatter. Name must be nonblank UTF-8. The service
// copies Prefix and retains the producer or factory for later binding.
// DirectChild is checked against the actual nested occurrence.
type Definition struct {
	Name      string
	Attribute string // Optional source attribute for declaration diagnostics.

	Producer        compose.ContentProducer
	Prefix          *content.TextRequest // Optional generated paragraph for this producer.
	PrefixAttribute string               // Source of the prefix text, if any.

	Formatter   FormatterFactory
	DirectChild string // Producer name allowed in a direct slot. Empty forbids nesting.
}

// Observations identifies the elements selected by the application, in
// repaired source order. Record Hosts during loading and set Document to
// the resulting document's SourceID. Equal references can recur across loads.
type Observations struct {
	Document content.SourceID
	Hosts    []content.SourceRef
}

// Declarations contains a complete batch of checked calls for one document.
// The zero value is empty.
type Declarations struct {
	document content.SourceID
	calls    []call
}

type call struct {
	def      Definition
	host     content.SourceRef
	parent   content.SourceRef // Only a direct child producer has a parent call.
	wrapper  *sourceScope      // Ordinary ancestor chain for a document host.
	children []content.SourceRef
	slots    signature.Slots
}

// Declare checks each host before resolving the next one. The resolver
// receives a private copy of the source facts. On error it may still return
// Name and Attribute to locate the failure. A lookup error takes precedence
// over nesting. For a known name, return an [AttributeError] to report a
// parsing failure only after checking nesting. No partial declarations escape.
// An empty observation list needs no resolver. Only direct producer children
// explicitly permitted by their enclosing formatter can be nested.
func (o Observations) Declare(ctx context.Context, doc *content.Document, resolve func(content.SourceInfo) (Definition, error)) (Declarations, error) {
	if ctx == nil {
		return Declarations{}, errors.New("extensions: missing declaration context")
	}
	if err := ctx.Err(); err != nil {
		return Declarations{}, err
	}
	if !o.Document.Valid() || o.Document != doc.SourceID() {
		return Declarations{}, errors.New("extensions: observations require their original document")
	}
	d := Declarations{document: o.Document}
	if len(o.Hosts) == 0 {
		return d, nil
	}
	if resolve == nil {
		return Declarations{}, errors.New("extensions: missing definition resolver")
	}
	walk, err := newSourceWalk(doc)
	if err != nil {
		return Declarations{}, err
	}
	d.calls = make([]call, len(o.Hosts))
	seen := make(map[layout.NodeID]bool, len(o.Hosts))
	for i, ref := range slices.Clone(o.Hosts) {
		if err := ctx.Err(); err != nil {
			return Declarations{}, err
		}
		c := &d.calls[i]
		c.host = ref
		src, ok := doc.NodeSource(ref.NodeID)
		if !ok || src.Source != ref || !walk.mainElement(src) {
			return Declarations{}, c.declarationError(errors.New("expected a main-flow element of this document"))
		}
		if seen[ref.NodeID] {
			return Declarations{}, c.declarationError(errors.New("duplicate host"))
		}
		seen[ref.NodeID] = true
		// Retain the original child order even if the resolver edits its
		// copy. Only the resolver needs the copied attributes.
		input := src
		input.Children = slices.Clone(src.Children)
		def, resolveErr := resolve(input)
		c.def = def
		if err := c.declare(ctx, doc, src, walk, resolveErr); err != nil {
			return Declarations{}, c.declarationError(err)
		}
	}
	if err := ctx.Err(); err != nil {
		return Declarations{}, err
	}
	return d, nil
}

func (d Definition) validate() error {
	switch {
	case !validName(d.Name):
		return errors.New("expected a nonblank UTF-8 extension name")
	case (d.Producer == nil) == (d.Formatter == nil):
		return errors.New("expected exactly one producer or formatter")
	case d.Producer != nil:
		if nilCallback(d.Producer) {
			return errors.New("nil producer")
		}
		if d.DirectChild != "" {
			return errors.New("a producer cannot allow a direct child")
		}
	case nilCallback(d.Formatter):
		return errors.New("nil formatter factory")
	case d.Prefix != nil:
		return errors.New("only a producer can declare a prefix")
	case d.DirectChild != "" && (!validName(d.DirectChild) || d.DirectChild == d.Name):
		return fmt.Errorf("invalid direct child %q", d.DirectChild)
	}
	if d.PrefixAttribute != "" && d.Prefix == nil {
		return errors.New("prefix attribute without a prefix")
	}
	return nil
}

func validName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.ValidString(name)
}

// An interface containing a nil pointer or function is itself non-nil.
func nilCallback(callback any) bool {
	if callback == nil {
		return true
	}
	v := reflect.ValueOf(callback)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func (c *call) declare(ctx context.Context, doc *content.Document, host content.SourceInfo, walk *sourceWalk, resolveErr error) error {
	var attribute *AttributeError
	if resolveErr != nil {
		if !errors.As(resolveErr, &attribute) {
			return resolveErr
		}
	} else if err := c.def.validate(); err != nil {
		return err
	}
	if err := walk.visit(ctx, doc, host, c); err != nil {
		return err
	}
	if attribute != nil {
		c.def.Attribute = attribute.Attribute
		return resolveErr
	}
	if c.def.Prefix != nil {
		prefix := *c.def.Prefix
		c.def.Prefix = &prefix
	}
	// Preserve the original order for comparison with prepared items. Only
	// normalization can tell which runs of direct text introduce anonymous items.
	for _, id := range host.Children {
		if err := ctx.Err(); err != nil {
			return err
		}
		child, ok := doc.NodeSource(id)
		if !ok || child.Parent != host.Source.NodeID {
			return fmt.Errorf("invalid source child %d", id)
		}
		if child.Kind != host.Kind || child.Classification != content.SourceResidual {
			continue
		}
		if child.Tree != host.Tree || child.Channel != "main" || child.BranchRoot != host.BranchRoot {
			return fmt.Errorf("child %s outside main flow", child.Source.Path)
		}
		c.children = append(c.children, child.Source)
	}
	if c.def.Formatter != nil {
		slots, err := c.def.Formatter.Signature().Bind(len(c.children))
		if err != nil {
			return err
		}
		if slots.Count() == 0 {
			return errors.New("an authored arrangement requires at least one child")
		}
		c.slots = slots
	}
	return nil
}

// Empty reports whether there is any extension work for the document.
func (d Declarations) Empty() bool { return len(d.calls) == 0 }

// Prefixes returns fresh prefix requests for a single preparation pass.
// A producer's prefix is separate from all authored input positions.
func (d Declarations) Prefixes() []content.ParagraphPrefix {
	var prefixes []content.ParagraphPrefix
	for i := range d.calls {
		c := &d.calls[i]
		if c.def.Prefix != nil {
			prefixes = append(prefixes, content.ParagraphPrefix{
				Document: d.document, Host: c.host, Parent: c.parent, Text: *c.def.Prefix,
			})
		}
	}
	return prefixes
}
