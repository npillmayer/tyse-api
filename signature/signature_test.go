package signature_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-api/signature"
)

func newSpec(t *testing.T, roles ...signature.Role) signature.Spec {
	t.Helper()
	spec, err := signature.New(roles...)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestInvalidDeclaration(t *testing.T) {
	first := signature.One("first")
	for _, tc := range []struct {
		name  string
		roles []signature.Role
	}{
		{"empty", nil},
		{"zero role", []signature.Role{{}}},
		{"duplicate", []signature.Role{first, signature.Optional("first")}},
		{"optional before one", []signature.Role{signature.Optional("note"), first}},
		{"optional before repeated", []signature.Role{signature.Optional("title"), signature.OneOrMore("body")}},
		{"repeated before one", []signature.Role{signature.OneOrMore("body"), first}},
		{"two repeated", []signature.Role{signature.ZeroOrMore("a"), signature.ZeroOrMore("b")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := signature.New(tc.roles...); err == nil {
				t.Fatal("accepted invalid declaration")
			}
		})
	}
}

func TestRoleNames(t *testing.T) {
	for _, name := range []string{"", " ", "_a", "1a", "A", "aB", "a-b", "a.b", "a b", "a\n", "é", "a\xff"} {
		if _, err := signature.New(signature.One(name)); err == nil {
			t.Errorf("accepted name %q", name)
		}
	}
	// Language-specific keyword checks belong to the script adapter.
	newSpec(t, signature.One("a"), signature.One("item_2"), signature.One("for"))
}

func TestRanges(t *testing.T) {
	first := signature.One("first")
	second := signature.One("second")
	for _, tc := range []struct {
		name  string
		roles []signature.Role
		count int
	}{
		{"one", []signature.Role{first}, 1},
		{"pair", []signature.Role{first, second}, 2},
		{"absent", []signature.Role{first, signature.Optional("second")}, 1},
		{"present", []signature.Role{first, signature.Optional("second")}, 2},
		{"one repeated", []signature.Role{signature.OneOrMore("first")}, 1},
		{"several repeated", []signature.Role{first, second, signature.OneOrMore("third")}, 6},
		{"empty tail", []signature.Role{first, second, signature.ZeroOrMore("third")}, 2},
		{"nonempty tail", []signature.Role{first, signature.ZeroOrMore("second")}, 5},
		{"optional alone", []signature.Role{signature.Optional("first")}, 0},
		{"zero or more alone", []signature.Role{signature.ZeroOrMore("first")}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slots, err := newSpec(t, tc.roles...).Bind(tc.count)
			if err != nil || slots.Count() != tc.count {
				t.Fatalf("got count %d, want %d: %v", slots.Count(), tc.count, err)
			}
			names := []string{"first", "second", "third"}
			next := 0
			for i := range tc.roles {
				name := names[i]
				start, end, ok := slots.Range(name)
				if !ok || start != next || end < start || end > tc.count {
					t.Fatalf("%s after %d slots: [%d,%d), found %t", name, next, start, end, ok)
				}
				if i < len(tc.roles)-1 && end-start != 1 {
					t.Fatalf("%s consumed %d slots, want 1", name, end-start)
				}
				next = end
			}
			if next != tc.count {
				t.Fatalf("covered %d of %d inputs", next, tc.count)
			}
			if start, end, ok := slots.Range("unknown"); ok || start != 0 || end != 0 {
				t.Fatalf("unknown role: [%d,%d), found %t", start, end, ok)
			}
		})
	}
}

func TestSlotsMatchSignature(t *testing.T) {
	body, note := signature.One("body"), signature.Optional("note")
	spec := newSpec(t, body, note)
	equivalent := newSpec(t, body, note)
	for _, count := range []int{1, 2} {
		slots, err := spec.Bind(count)
		if err != nil {
			t.Fatal(err)
		}
		if !slots.Matches(spec) || !slots.Matches(equivalent) {
			t.Errorf("Bind(%d) lost its signature", count)
		}
		for _, other := range []signature.Spec{
			{}, newSpec(t, body), newSpec(t, signature.One("title"), note),
			newSpec(t, body, signature.One("note")), newSpec(t, body, signature.ZeroOrMore("note")),
		} {
			if slots.Matches(other) {
				t.Errorf("Bind(%d) matched a different signature %+v", count, other)
			}
		}
	}
	var zero signature.Slots
	if zero.Matches(spec) || zero.Matches(signature.Spec{}) {
		t.Error("unbound slots matched a signature")
	}
	empty := newSpec(t, signature.Optional("body"))
	slots, err := empty.Bind(0)
	if err != nil || !slots.Matches(empty) {
		t.Errorf("empty binding must retain its signature: %v", err)
	}
}

func TestArityError(t *testing.T) {
	first := signature.One("first")
	pair := newSpec(t, first, signature.One("second"))
	optional := newSpec(t, first, signature.Optional("note"))
	list := newSpec(t, first, signature.OneOrMore("entries"))
	for _, tc := range []struct {
		spec  signature.Spec
		count int
		want  signature.ArityError
	}{
		{pair, 0, signature.ArityError{Slot: 0, Role: "first"}},
		{pair, 1, signature.ArityError{Slot: 1, Role: "second"}},
		{pair, 5, signature.ArityError{Slot: 2}},
		{optional, 0, signature.ArityError{Slot: 0, Role: "first"}},
		{optional, 3, signature.ArityError{Slot: 2}},
		{list, 1, signature.ArityError{Slot: 1, Role: "entries"}},
		{newSpec(t, first, signature.ZeroOrMore("entries")), 0, signature.ArityError{Slot: 0, Role: "first"}},
	} {
		slots, err := tc.spec.Bind(tc.count)
		var got *signature.ArityError
		if !errors.As(err, &got) || *got != tc.want {
			t.Errorf("Bind(%d): got %v, want %v", tc.count, err, &tc.want)
		} else if !strings.Contains(err.Error(), fmt.Sprintf("slot %d", tc.want.Slot)) {
			t.Errorf("missing position in diagnostic: %v", err)
		}
		if _, _, ok := slots.Range("first"); ok || slots.Count() != 0 {
			t.Errorf("Bind(%d) returned partial binding", tc.count)
		}
	}
}

func TestInvalidBind(t *testing.T) {
	var zero signature.Spec
	if _, err := zero.Bind(0); err == nil {
		t.Error("zero Spec accepted")
	}
	spec := newSpec(t, signature.ZeroOrMore("all"))
	if _, err := spec.Bind(-1); err == nil {
		t.Error("negative count accepted")
	}
}

func TestReuse(t *testing.T) {
	roles := []signature.Role{signature.One("heading"), signature.OneOrMore("entries")}
	spec := newSpec(t, roles...)
	roles[1] = signature.Optional("note")
	four, err := spec.Bind(4)
	if err != nil {
		t.Fatal(err)
	}
	checkEntries := func(t *testing.T, slots signature.Slots, end int) {
		t.Helper()
		if a, b, ok := slots.Range("entries"); !ok || a != 1 || b != end {
			t.Errorf("entries: got [%d,%d), found %t, want [1,%d)", a, b, ok, end)
		}
	}
	for _, count := range []int{2, 3, math.MaxInt} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			t.Parallel()
			slots, err := spec.Bind(count)
			if err != nil {
				t.Fatal(err)
			}
			checkEntries(t, slots, count)
			checkEntries(t, four, 4)
		})
	}
}
