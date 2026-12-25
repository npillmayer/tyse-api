package compose

import (
	"fmt"

	"github.com/npillmayer/css-box-layout/layout"
	"github.com/npillmayer/pagelayout/content"
)

// Each invocation issues a fresh, nonzero-sized token. Retaining a declaration
// keeps its leaves and the token alive without retaining the invocation.
type sequenceIdentity struct{ marker byte }

type sequenceScope struct {
	i      *invocation
	id     *sequenceIdentity
	prefix Content
}

func (i *invocation) produceInterior(host Content, b ProducerBinding) (content.PreparedInterior, error) {
	if err := i.checkInteriorInputs(host); err != nil {
		return content.PreparedInterior{}, err
	}
	scope := &sequenceScope{i: i, id: &sequenceIdentity{}}
	// Issue a new handle even when the same producer runs again on this
	// host. The prefix has no extraction ordinal among the authored inputs.
	if h, ok := host.data.prepared.Prefix(host.data.root); ok {
		prefix, err := NewContent(&host.data.prepared, h.Root())
		if err != nil {
			return content.PreparedInterior{}, err
		}
		scope.prefix = prefix
		// A saved service must release the preparation along with i.inputs.
		defer func() { scope.prefix = Content{} }()
	}
	out, err := i.callProducer(b, scope)
	if err != nil {
		return content.PreparedInterior{}, err
	}
	return scope.bind(host, out)
}

// Check the extraction against the whole host before exposing any inputs.
// The engine checks the supported source and paragraph shapes at binding.
func (i *invocation) checkInteriorInputs(host Content) error {
	if !host.Valid() || host.Empty() || !host.data.root.Valid() || host.data.service != nil ||
		host.data.continuation.Valid() || host.data.prepared.Document() == nil {
		return ErrInvalidContent
	}
	if _, err := i.run.service(host); err != nil {
		return err
	}
	children, err := host.data.prepared.Children(host.data.root, content.FitContinuation{})
	if err != nil {
		return err
	}
	if len(i.inputs) == 0 {
		return fmt.Errorf("%w: expected at least one host child", ErrUnadmittedContent)
	}
	if len(i.inputs) != len(children) {
		return fmt.Errorf("%w: got %d inputs for %d host children", ErrUnadmittedContent, len(i.inputs), len(children))
	}
	for j, c := range i.inputs {
		d := c.data
		if d.scope == nil || d.scope.parent != host.data || d.scope.ordinal != children[j].Ordinal ||
			d.root != children[j].Box || d.prepared.ID() != host.data.prepared.ID() ||
			d.service != nil || d.continuation.Valid() || d.empty {
			return fmt.Errorf("%w: expected whole host child %d", ErrUnadmittedContent, j)
		}
	}
	return nil
}

func (s *sequenceScope) leafCount() int {
	n := len(s.i.inputs)
	if s.prefix.Valid() {
		n++
	}
	return n
}

// Compare the issued handles, even for another extraction of the same root.
// Only authored blocks index the input list by their extraction ordinal.
func (s *sequenceScope) issued(c Content) bool {
	if !c.Valid() {
		return false
	}
	if c == s.prefix {
		return true
	}
	if c.data.scope == nil {
		return false
	}
	j := c.data.scope.ordinal
	return j >= 0 && j < len(s.i.inputs) && s.i.inputs[j] == c
}

func (s *sequenceScope) Check() error { return s.i.check() }

// Prefix returns the same prepared block throughout this call.
func (s *sequenceScope) Prefix() (Content, error) {
	if !s.prefix.Valid() {
		return s.unsupported()
	}
	if err := s.i.check(); err != nil {
		return Content{}, err
	}
	return s.prefix, nil
}

// Sequence concatenates blocks and groups, preserving each group's keeps.
func (s *sequenceScope) Sequence(parts ...Content) (Content, error) {
	return s.build(parts, false)
}

// Keep protects the whole sequence, including any nested groups.
func (s *sequenceScope) Keep(parts ...Content) (Content, error) {
	return s.build(parts, true)
}

// Only declarations from this invocation expand into leaves. Each issued
// block stays whole and may appear once per construction. That bounds the
// number of leaves and disjoint keeps by the number of issued blocks.
func (s *sequenceScope) build(parts []Content, keepTogether bool) (Content, error) {
	done, err := s.i.begin()
	if err != nil {
		return Content{}, err
	}
	defer done()
	fail := func(err error) (Content, error) { return Content{}, s.i.run.fail(err) }
	limit := s.leafCount()
	if len(parts) == 0 || len(parts) > limit {
		return fail(fmt.Errorf("%w: expected 1 to %d sequence members", ErrInvalidExtensionOutput, limit))
	}
	leaves := make([]Content, 0, len(parts))
	var keeps []layout.ParagraphKeep
	seen := make(map[Content]bool, len(parts))
	for _, part := range parts {
		group := []Content{part}
		var nested []layout.ParagraphKeep
		if part.Valid() && part.data.sequence != nil {
			if part.data.sequence != s.id {
				return fail(ErrUnadmittedContent)
			}
			group, nested = part.data.logical, part.data.keeps
		}
		offset := len(leaves)
		for _, leaf := range group {
			if !s.issued(leaf) {
				return fail(ErrUnadmittedContent)
			}
			if seen[leaf] {
				if leaf == s.prefix {
					return fail(fmt.Errorf("%w: repeated prefix", ErrInvalidExtensionOutput))
				}
				return fail(fmt.Errorf("%w: repeated child %d", ErrInvalidExtensionOutput, leaf.data.scope.ordinal))
			}
			seen[leaf] = true
			leaves = append(leaves, leaf)
		}
		if !keepTogether {
			// Shift copies by the preceding leaf count. Adjacent ranges
			// retain the break between them.
			for _, k := range nested {
				keeps = append(keeps, layout.ParagraphKeep{Start: offset + k.Start, End: offset + k.End})
			}
		}
	}
	if keepTogether {
		keeps = []layout.ParagraphKeep{{Start: 0, End: len(leaves)}}
	}
	return Content{&contentData{
		sequence: s.id, logical: leaves, keeps: keeps, producer: s.i.key, prepared: leaves[0].data.prepared,
	}}, nil
}

func (s *sequenceScope) bind(host, out Content) (content.PreparedInterior, error) {
	if !out.Valid() || out.data.sequence != s.id {
		if s.issued(out) {
			return content.PreparedInterior{}, fmt.Errorf("%w: expected a sequence", ErrInvalidExtensionOutput)
		}
		return content.PreparedInterior{}, ErrUnadmittedContent
	}
	leaves := out.data.logical
	if n := s.leafCount(); len(leaves) != n {
		return content.PreparedInterior{}, fmt.Errorf("%w: sequence covers %d of %d blocks",
			ErrInvalidExtensionOutput, len(leaves), n)
	}
	authored := leaves
	if s.prefix.Valid() {
		keeps := out.data.keeps
		if leaves[0] != s.prefix || len(keeps) == 0 || keeps[0].Start != 0 || keeps[0].End < 2 {
			return content.PreparedInterior{}, fmt.Errorf("%w: expected prefix kept with first child", ErrInvalidExtensionOutput)
		}
		authored = leaves[1:]
	}
	for j, leaf := range authored {
		if leaf != s.i.inputs[j] {
			return content.PreparedInterior{}, fmt.Errorf("%w: expected original child %d", ErrInvalidExtensionOutput, j)
		}
	}
	root, err := host.preparedInput()
	if err != nil {
		return content.PreparedInterior{}, err
	}
	children := make([]content.PreparedInput, len(leaves))
	for j, leaf := range leaves {
		children[j], err = leaf.preparedInput()
		if err != nil {
			return content.PreparedInterior{}, err
		}
	}
	return content.BindSequenceWithKeeps(root, out.data.keeps, children...)
}

// Keep the input list fixed for the duration of this call, even when the
// execution also has a text service or other registered producers.
func (s *sequenceScope) unsupported() (Content, error) {
	if err := s.i.check(); err != nil {
		return Content{}, err
	}
	return Content{}, s.i.run.fail(layout.ErrUnsupportedCapability)
}

func (s *sequenceScope) PrepareText(TextRequest) (Content, error)         { return s.unsupported() }
func (s *sequenceScope) PrepareGroup(content.GroupInput) (Content, error) { return s.unsupported() }
func (s *sequenceScope) Produce(Producer) (Content, error)                { return s.unsupported() }
