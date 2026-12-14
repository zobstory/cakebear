package ir

import (
	"slices"
	"strconv"
	"strings"
)

// Mixed unions (S2 plan, step 6b). A union whose members are of different
// kinds, `string | number`, `string | Author`, `string | string[]`, is held
// as an unknown holds a value (errors.go): a Go `any` with the value in the
// one form its JavaScript value has. So a member flows in by a Box, and
// out by an Unbox once TypeScript has narrowed it, by `typeof`,
// `Array.isArray`, truthiness or a test against a literal, as it narrows an
// unknown. A mixed union's type is KindUnknown with Mixed set: every rule
// for an unknown holds for it, and it knows its members besides, which a
// checked cast decodes by and a message names.

// Mixed is a mixed union's members. Mixed unions are interned (Shapes), so
// one is one *Mixed in the program.
type Mixed struct {
	// ID numbers the union among the program's mixed unions.
	ID int
	// Members are the types a value may be, each once: a primitive, an
	// object's shape, an array or a dictionary. A union of objects among
	// them is its shapes, one member each.
	Members []Type
	// Undefined and Null say whether the value may be either.
	Undefined, Null bool
	// Name is the alias of a union that holds itself, which is how it is
	// spelled: its members can't be, one of them holding it again.
	Name string
}

// MixedOf is the type of a value of m.
func MixedOf(m *Mixed) Type { return Type{Kind: KindUnknown, Mixed: m} }

// typeKey spells t for interning: two types have one key exactly when a
// value of one is a value of the other.
func typeKey(t Type) string {
	switch t.Kind {
	case KindObject:
		if t.Shape == nil {
			return "object?"
		}
		return "#" + strconv.Itoa(t.Shape.ID)
	case KindUnion:
		return "union#" + strconv.Itoa(t.Union.ID)
	case KindUnknown:
		if t.Mixed != nil {
			return "mixed#" + strconv.Itoa(t.Mixed.ID)
		}
	case KindArray, KindMaybe, KindDict, KindPromise:
		if t.Elem != nil {
			return strconv.Itoa(int(t.Kind)) + "<" + typeKey(*t.Elem) + ">"
		}
	}
	return t.String()
}

// InternMixed returns the one mixed union of these members, which may also
// be undefined or null as said, adding it if it is new.
func (s *Shapes) InternMixed(members []Type, undefined, null bool) *Mixed {
	keyed := map[string]Type{}
	for _, m := range members {
		keyed[typeKey(m)] = m
	}
	keys := make([]string, 0, len(keyed))
	for k := range keyed {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	key := strings.Join(keys, "|") + ";" + strconv.FormatBool(undefined) + strconv.FormatBool(null)
	if s.mixed == nil {
		s.mixed = map[string]*Mixed{}
	}
	m, ok := s.mixed[key]
	if !ok {
		m = &Mixed{ID: s.mixedCount, Undefined: undefined, Null: null}
		s.mixedCount++
		for _, k := range keys {
			m.Members = append(m.Members, keyed[k])
		}
		s.mixed[key] = m
	}
	return m
}

// Has reports whether t is one of m's members.
func (m *Mixed) Has(t Type) bool {
	return slices.ContainsFunc(m.Members, func(o Type) bool { return o.Kind == t.Kind && o.Mixed == t.Mixed && o.Equal(t) })
}

// Holds reports whether every value of t is a value of m: t is a member, a
// maybe of one where m may be empty, a union of objects all of which are
// members, or a mixed union of some of m's members.
func (m *Mixed) Holds(t Type) bool {
	switch {
	case t == Undefined:
		return m.Undefined
	case t == Null:
		return m.Null
	case t.Kind == KindMaybe:
		return t.Elem != nil && (m.Undefined || m.Null) && m.Holds(*t.Elem)
	case t.Kind == KindUnion:
		return !slices.ContainsFunc(t.Union.Members, func(s *Shape) bool { return !m.Has(ObjectOf(s)) })
	case t.Kind == KindUnknown && t.Mixed != nil:
		o := t.Mixed
		return (m.Undefined || !o.Undefined) && (m.Null || !o.Null) &&
			!slices.ContainsFunc(o.Members, func(member Type) bool { return !m.Has(member) })
	}
	return m.Has(t)
}

// Objects are m's members that are objects, arrays or dictionaries: what
// `typeof v === "object"` leaves, null aside.
func (m *Mixed) Objects() []Type {
	var out []Type
	for _, t := range m.Members {
		if t.Kind == KindObject || t.Kind == KindArray || t.Kind == KindDict {
			out = append(out, t)
		}
	}
	return out
}

// String spells the union as TypeScript would, `number | string | null`,
// by its members and not an alias: a literal type is held as its base
// type, so `number | "auto"` and `string | number` are one union. One that
// holds itself is its alias.
func (m *Mixed) String() string {
	if m.Name != "" {
		return m.Name
	}
	parts := make([]string, 0, len(m.Members)+2)
	for _, t := range m.Members {
		parts = append(parts, t.String())
	}
	if m.Null {
		parts = append(parts, "null")
	}
	if m.Undefined {
		parts = append(parts, "undefined")
	}
	return strings.Join(parts, " | ")
}

// ReserveMixed returns a mixed union with no members yet, for one a member
// of which holds it again, as `author: string | Author` does where an
// Author's posts hold their author: a field can be of it before its
// members are all known. AdoptMixed makes it the union it turned out to be.
func (s *Shapes) ReserveMixed(name string) *Mixed {
	m := &Mixed{ID: s.mixedCount, Name: name}
	s.mixedCount++
	return m
}

// AdoptMixed gives reserved the members of as, the union interned for the
// same type once its members were known, and makes reserved the one union
// of them from here on: as is used no more.
func (s *Shapes) AdoptMixed(reserved, as *Mixed) {
	reserved.Members, reserved.Undefined, reserved.Null = as.Members, as.Undefined, as.Null
	for key, m := range s.mixed {
		if m == as {
			s.mixed[key] = reserved
		}
	}
}

// decodable says why a checked cast can't decode a value into m, or "": a
// member it can't decode, or two that a value doesn't tell apart, both
// arrays or both objects, since a cast decides by what the value is.
func (m *Mixed) decodable(seen map[any]bool) string {
	arrays, objects := 0, 0
	for _, t := range m.Members {
		if why := decodable(t, seen); why != "" {
			return why
		}
		switch t.Kind {
		case KindArray:
			arrays++
		case KindObject, KindDict:
			objects++
		}
	}
	switch {
	case arrays > 1:
		return "a union of more than one array, which a value doesn't tell apart"
	case objects > 1:
		return "a union of more than one object, which a value doesn't tell apart"
	}
	return ""
}
