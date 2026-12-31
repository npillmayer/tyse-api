// Package signature assigns names to positions in an ordered list of inputs.
// Declare the roles once with [New], then call [Spec.Bind] for each occurrence.
// Use [Slots.Range] to select arguments from the current callback's inputs.
// Neither the signature nor the mapping holds any of the inputs.
package signature

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// Role declares a name and how many consecutive inputs it consumes.
// Use [One], [Optional], [OneOrMore] or [ZeroOrMore] to create one.
type Role struct {
	name string
	kind cardinality
}

type cardinality uint8

const (
	one cardinality = iota
	optional
	oneOrMore
	zeroOrMore
)

// One declares a role that consumes exactly one input.
func One(name string) Role { return Role{name, one} }

// Optional declares a final role that consumes zero or one input.
func Optional(name string) Role { return Role{name, optional} }

// OneOrMore declares a final role that consumes all remaining inputs,
// requiring at least one.
func OneOrMore(name string) Role { return Role{name, oneOrMore} }

// ZeroOrMore declares a final role that consumes all remaining inputs,
// allowing an empty range.
func ZeroOrMore(name string) Role { return Role{name, zeroOrMore} }

// Spec is an immutable sequence of roles. Its zero value is invalid.
type Spec struct {
	roles []Role
	index map[string]int
}

var roleName = regexp.MustCompile("^[a-z][a-z0-9_]*$")

// New validates and copies a nonempty list of roles. Names must be unique
// and match [a-z][a-z0-9_]*. Only the last role may be optional or repeated.
func New(roles ...Role) (Spec, error) {
	if len(roles) == 0 {
		return Spec{}, errors.New("signature: expected at least one role")
	}
	index := make(map[string]int, len(roles))
	for i, role := range roles {
		if !roleName.MatchString(role.name) {
			return Spec{}, fmt.Errorf("signature: invalid role name %q at position %d", role.name, i)
		}
		if _, exists := index[role.name]; exists {
			return Spec{}, fmt.Errorf("signature: duplicate role %q", role.name)
		}
		if role.kind != one && i != len(roles)-1 {
			return Spec{}, fmt.Errorf("signature: optional or repeated role %q must come last", role.name)
		}
		index[role.name] = i
	}
	return Spec{roles: slices.Clone(roles), index: index}, nil
}

// ArityError identifies the first missing or surplus input in [Spec.Bind].
type ArityError struct {
	Slot int    // Zero-based position of the missing or surplus input.
	Role string // Name of the missing role, empty for a surplus input.
}

func (e *ArityError) Error() string {
	if e.Role != "" {
		return fmt.Sprintf("signature: missing input for role %q at slot %d", e.Role, e.Slot)
	}
	return fmt.Sprintf("signature: surplus input at slot %d", e.Slot)
}

// Bind assigns count inputs to the roles in declaration order. A nonnegative
// count that does not fit the signature returns an [*ArityError].
// A sole Optional or ZeroOrMore role accepts zero inputs. The caller can
// impose stricter requirements on the occurrence.
func (s Spec) Bind(count int) (Slots, error) {
	n := len(s.roles)
	if n == 0 {
		return Slots{}, errors.New("signature: uninitialized spec")
	}
	if count < 0 {
		return Slots{}, fmt.Errorf("signature: negative input count %d", count)
	}
	last := s.roles[n-1].kind
	minimum := n
	if last == optional || last == zeroOrMore {
		minimum--
	}
	if count < minimum {
		return Slots{}, &ArityError{Slot: count, Role: s.roles[count].name}
	}
	if count > n && (last == one || last == optional) {
		return Slots{}, &ArityError{Slot: n}
	}
	return Slots{spec: s, count: count}, nil
}

// Slots is an immutable mapping for one input count. Its zero value has
// count zero and no declared roles.
type Slots struct {
	spec  Spec
	count int
}

// Matches reports whether Bind produced these slots from the same ordered
// role names and cardinalities as spec. Independently constructed equivalent
// signatures match. A zero Slots or Spec never matches.
func (s Slots) Matches(spec Spec) bool {
	return len(s.spec.roles) != 0 && slices.Equal(s.spec.roles, spec.roles)
}

// Count returns the number of inputs bound to all roles together.
func (s Slots) Count() int { return s.count }

// Range returns the zero-based bounds for inputs[start:end]. An absent
// optional role or empty repeated role has start == end and ok == true.
// An unknown name returns 0, 0, false.
func (s Slots) Range(name string) (start, end int, ok bool) {
	i, ok := s.spec.index[name]
	if !ok {
		return 0, 0, false
	}
	// Every preceding role takes one slot, so the role index is also
	// its start. Only the end of the last role varies across occurrences.
	if i == len(s.spec.index)-1 {
		return i, s.count, true
	}
	return i, i + 1, true
}
