package ir

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Unions of objects (S2 plan D7). A value of a union is one of its
// members, an object of that member's shape: it is the same value held
// either way, so narrowing copies nothing and `===` stays an identity test.
//
// The IR holds a literal type as its base type, so `{ kind: "a"; n: number }`
// and `{ kind: "b"; n: number }` are one shape. A union's members are
// therefore its distinct shapes, and a union all of whose members share a
// shape is no union at all, only that shape. What tells the members of a
// tagged union apart in data is the tag's value: Cases says which shape each
// value is, for a checked cast (Decode).

// Union is a union of two or more shapes. Unions are interned (Shapes), so
// one union is one *Union in the program, and == on it is structural.
type Union struct {
	// ID numbers the union among the program's, in the order they were met.
	ID int
	// Members are the union's shapes, each once, by ID.
	Members []*Shape
	// Tag names the property whose value says which member an object is,
	// or is "" for a union with none. Cases are its values.
	Tag   string
	Cases []UnionCase
	// Names are the type aliases that declare the union, for messages.
	Names []string
}

// UnionCase is one value of a union's tag: a string, a float64 or a bool,
// and the member an object with that value is.
type UnionCase struct {
	Value any
	Shape *Shape
}

// UnionOf is the type of a value of u.
func UnionOf(u *Union) Type { return Type{Kind: KindUnion, Union: u} }

// InternUnion returns the one union of these shapes, told apart by tag's
// values in cases (none, for a union with no tag), adding it if it is new.
// members holds two or more distinct shapes, in any order.
func (s *Shapes) InternUnion(name string, members []*Shape, tag string, cases []UnionCase) *Union {
	sorted := slices.Clone(members)
	slices.SortFunc(sorted, func(a, b *Shape) int { return a.ID - b.ID })
	sorted = slices.Compact(sorted)
	var key strings.Builder
	key.WriteString("union")
	for _, m := range sorted {
		key.WriteString("#" + strconv.Itoa(m.ID))
	}
	key.WriteString(";" + strconv.Quote(tag))
	cases = slices.Clone(cases)
	slices.SortStableFunc(cases, func(a, b UnionCase) int { return strings.Compare(caseKey(a.Value), caseKey(b.Value)) })
	for _, c := range cases {
		key.WriteString(";" + caseKey(c.Value) + "#" + strconv.Itoa(c.Shape.ID))
	}
	if s.unions == nil {
		s.unions = map[string]*Union{}
	}
	u, ok := s.unions[key.String()]
	if !ok {
		u = &Union{ID: s.unionCount, Members: sorted, Tag: tag, Cases: cases}
		s.unions[key.String()] = u
		s.unionCount++
	}
	if name != "" && !slices.Contains(u.Names, name) {
		u.Names = append(u.Names, name)
	}
	return u
}

// ReserveUnion returns a union with no members yet, for a union of objects
// that refers to itself: a member's field can hold it before the members
// are all known. AdoptUnion makes it the union it turned out to be.
func (s *Shapes) ReserveUnion(name string) *Union {
	u := &Union{ID: s.unionCount}
	s.unionCount++
	if name != "" {
		u.Names = []string{name}
	}
	return u
}

// AdoptUnion gives reserved the members, tag and cases of as, the union
// interned for the same type once its members were known, and makes
// reserved the one union of them from here on: as is used no more.
func (s *Shapes) AdoptUnion(reserved, as *Union) {
	reserved.Members, reserved.Tag, reserved.Cases = as.Members, as.Tag, as.Cases
	for key, u := range s.unions {
		if u == as {
			s.unions[key] = reserved
		}
	}
}

// caseKey spells a tag's value as its literal: `"a"`, `1`, `true`.
func caseKey(v any) string {
	switch v := v.(type) {
	case string:
		return strconv.Quote(v)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return fmt.Sprint(v)
}

// Has reports whether s is one of u's members.
func (u *Union) Has(s *Shape) bool { return slices.Contains(u.Members, s) }

// Holds reports whether every value of t, an object or a union, is a value
// of u: t is one of u's members, or a union of some of them.
func (u *Union) Holds(t Type) bool {
	switch t.Kind {
	case KindObject:
		return t.Shape != nil && u.Has(t.Shape)
	case KindUnion:
		for _, m := range t.Union.Members {
			if !u.Has(m) {
				return false
			}
		}
		return true
	}
	return false
}

// Field is the type of the property name, when every member has it with
// one type: what a read through the union gives without narrowing.
func (u *Union) Field(name string) (Type, bool) {
	t := Invalid
	for i, m := range u.Members {
		at := m.Index(name)
		if at < 0 || i > 0 && !m.Fields[at].Type.Equal(t) {
			return Invalid, false
		}
		t = m.Fields[at].Type
	}
	return t, true
}

// String names the union by the first alias that named it, or spells it as
// TypeScript would: `Circle | Square`.
func (u *Union) String() string {
	if u == nil {
		return "invalid | invalid"
	}
	if len(u.Names) > 0 {
		return u.Names[0]
	}
	parts := make([]string, len(u.Members))
	for i, m := range u.Members {
		parts[i] = m.String()
	}
	return strings.Join(parts, " | ")
}

// Widen is a value of a member, or of a union of some members, held as
// the union Typ: the same object, as a value that may be another member.
// A maybe of one is widened to a maybe of the union, Typ, as it is.
type Widen struct {
	Value Expr
	Typ   Type
	Span  Span
}

// Narrow is a value of a union held as what TypeScript's checker narrowed
// it to, Typ: one member's shape, or a union of fewer members. It is the
// same object. The checker has proved it is one, so nothing is tested
// where Typ is a union; a member's is asserted, which fails only where the
// data wasn't what its type said. With Cast, the program's own `as` said
// so and no one proved it, so it is tested either way. A maybe of the union is narrowed to a
// maybe, Typ, its null and undefined kept.
type Narrow struct {
	Value Expr
	Typ   Type
	// Cast is the type the program's own `v as T` named, for a narrowing
	// the checker hasn't proved: it is tested, and throws a TypeError
	// saying so where the value is another member (S2 plan D11).
	Cast string
	Span Span
}

// UnionGet is `u.name` read through a union every member of which has the
// property, with the one type Typ (Union.Field).
type UnionGet struct {
	Object Expr
	Name   string
	Typ    Type
	Span   Span
}

// UnionHas is `"name" in u`: whether the member u is declares the property
// (s2-node R28). For a member that declares it optional, it is whether the
// object has it.
type UnionHas struct {
	Object Expr
	Name   string
	Span   Span
}

func (*Widen) isExpr()             {}
func (*Narrow) isExpr()            {}
func (*UnionGet) isExpr()          {}
func (*UnionHas) isExpr()          {}
func (e *Widen) ExprType() Type    { return e.Typ }
func (e *Narrow) ExprType() Type   { return e.Typ }
func (e *UnionGet) ExprType() Type { return e.Typ }
func (*UnionHas) ExprType() Type   { return Boolean }
func (e *Widen) ExprSpan() Span    { return e.Span }
func (e *Narrow) ExprSpan() Span   { return e.Span }
func (e *UnionGet) ExprSpan() Span { return e.Span }
func (e *UnionHas) ExprSpan() Span { return e.Span }

// inMaybes is what two maybes hold, or the two types themselves: a maybe
// is widened and narrowed as what it holds is, its null and undefined kept.
func inMaybes(from, to Type) (Type, Type) {
	if from.Kind == KindMaybe && to.Kind == KindMaybe && from.Elem != nil && to.Elem != nil {
		return *from.Elem, *to.Elem
	}
	return from, to
}

// checkUnion checks a Widen, a Narrow, a UnionGet or a UnionHas.
func checkUnion(x Expr) error {
	switch x := x.(type) {
	case *Widen:
		from, to := inMaybes(x.Value.ExprType(), x.Typ)
		if to.Kind != KindUnion || !to.Union.Holds(from) {
			return fmt.Errorf("%s widened to %s", article(x.Value.ExprType().String()), article(x.Typ.String()))
		}
	case *Narrow:
		from, to := inMaybes(x.Value.ExprType(), x.Typ)
		if from.Kind != KindUnion || !from.Union.Holds(to) {
			return fmt.Errorf("%s narrowed to %s", article(x.Value.ExprType().String()), article(x.Typ.String()))
		}
	case *UnionGet:
		from := x.Object.ExprType()
		if from.Kind != KindUnion {
			return fmt.Errorf("a property of %s read as a union's", article(from.String()))
		}
		if t, ok := from.Union.Field(x.Name); !ok || !t.Equal(x.Typ) {
			return fmt.Errorf("%s of %s read as %s", x.Name, article(from.String()), article(x.Typ.String()))
		}
	case *UnionHas:
		if from := x.Object.ExprType(); from.Kind != KindUnion {
			return fmt.Errorf("`in` over %s as over a union", article(from.String()))
		}
	}
	return nil
}
