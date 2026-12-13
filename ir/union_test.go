package ir

import (
	"strings"
	"testing"
)

// TestUnionsAreInterned: one union per set of members and cases, in any
// order; a member's fields decide what it reads without narrowing; and a
// reserved union adopts the one its members turned out to make.
func TestUnionsAreInterned(t *testing.T) {
	t.Parallel()
	var s Shapes
	circle := s.Intern("Circle", []Field{{Name: "kind", Type: String}, {Name: "r", Type: Number}})
	square := s.Intern("Square", []Field{{Name: "kind", Type: String}, {Name: "side", Type: Number}})
	rect := s.Intern("Rect", []Field{{Name: "kind", Type: Number}, {Name: "w", Type: Number}})
	cases := []UnionCase{{Value: "circle", Shape: circle}, {Value: "square", Shape: square}}
	u := s.InternUnion("Shape", []*Shape{square, circle}, "kind", cases)
	again := s.InternUnion("Fig", []*Shape{circle, square, circle}, "kind", []UnionCase{cases[1], cases[0]})
	if u != again || len(u.Members) != 2 || u.Members[0] != circle {
		t.Errorf("the same members and cases made two unions, or kept a member twice: %v, %v", u.Members, again.Members)
	}
	if u.String() != "Shape" || UnionOf(u).String() != "Shape" || ArrayOf(UnionOf(u)).String() != "Shape[]" {
		t.Errorf("the union is named %q, and its array %q", u, ArrayOf(UnionOf(u)))
	}
	if untagged := s.InternUnion("", []*Shape{circle, square}, "", nil); untagged == u || untagged.String() != "Circle | Square" {
		t.Errorf("a union with no tag is %q, the tagged one's %v", untagged, untagged == u)
	}
	wide := s.InternUnion("", []*Shape{circle, square, rect}, "", nil)
	if !wide.Holds(UnionOf(u)) || u.Holds(UnionOf(wide)) || !u.Holds(ObjectOf(circle)) || u.Holds(ObjectOf(rect)) || u.Holds(Number) {
		t.Errorf("Holds is wrong for a member, a sub-union or a wider one")
	}
	if got, ok := u.Field("kind"); !ok || !got.Equal(String) {
		t.Errorf("kind of Circle | Square is %v, %v, want a string", got, ok)
	}
	if _, ok := u.Field("r"); ok {
		t.Errorf("r reads through a union one member of which lacks it")
	}
	if _, ok := wide.Field("kind"); ok {
		t.Errorf("kind reads through a union whose members give it two types")
	}
	if !UnionOf(u).Equal(UnionOf(again)) || UnionOf(u).Equal(UnionOf(wide)) || UnionOf(u).Equal(ObjectOf(circle)) {
		t.Errorf("union types compare by their union")
	}
	reserved := s.ReserveUnion("Tree")
	made := s.InternUnion("", []*Shape{circle, rect}, "", nil)
	s.AdoptUnion(reserved, made)
	if got := s.InternUnion("", []*Shape{rect, circle}, "", nil); got != reserved || len(reserved.Members) != 2 {
		t.Errorf("after adoption the members intern to %p, want the reserved union %p of 2 members", got, reserved)
	}
}

// TestValidateChecksUnions: a Widen goes from a member or a sub-union to
// the union, a Narrow back, both through maybes too, and a read through a
// union is of a property every member has with that type.
func TestValidateChecksUnions(t *testing.T) {
	t.Parallel()
	var s Shapes
	a := s.Intern("A", []Field{{Name: "k", Type: String}, {Name: "n", Type: Number}})
	b := s.Intern("B", []Field{{Name: "k", Type: String}, {Name: "s", Type: String}})
	c := s.Intern("C", []Field{{Name: "k", Type: String}})
	ab := UnionOf(s.InternUnion("AB", []*Shape{a, b}, "", nil))
	abc := UnionOf(s.InternUnion("ABC", []*Shape{a, b, c}, "", nil))
	id := func(name string, t Type) Expr { return &Ident{Name: name, Typ: t} }
	prog := func(e Expr) *Program {
		return &Program{Modules: []*Module{{Name: "t", Main: []Stmt{expr(e)}}}, Shapes: s.All()}
	}
	for _, tt := range []struct {
		name string
		e    Expr
		want string
	}{
		{"a widen of no member", &Widen{Value: id("c", ObjectOf(c)), Typ: ab}, "a C widened to an AB"},
		{"a widen of a wider union", &Widen{Value: id("abc", abc), Typ: ab}, "an ABC widened to an AB"},
		{"a widen to an object", &Widen{Value: id("a", ObjectOf(a)), Typ: ObjectOf(a)}, "an A widened to an A"},
		{"a narrow to no member", &Narrow{Value: id("ab", ab), Typ: ObjectOf(c)}, "an AB narrowed to a C"},
		{"a narrow to a wider union", &Narrow{Value: id("ab", ab), Typ: abc}, "an AB narrowed to an ABC"},
		{"a narrow of an object", &Narrow{Value: id("a", ObjectOf(a)), Typ: ObjectOf(a)}, "an A narrowed to an A"},
		{"a maybe narrowed to a bare member", &Narrow{Value: id("mab", MaybeOf(ab)), Typ: ObjectOf(a)}, "narrowed to an A"},
		{"a read of a property one member lacks", &UnionGet{Object: id("ab", ab), Name: "n", Typ: Number}, "n of an AB read as a number"},
		{"a read as the wrong type", &UnionGet{Object: id("ab", ab), Name: "k", Typ: Number}, "k of an AB read as a number"},
		{"a read through an object", &UnionGet{Object: id("a", ObjectOf(a)), Name: "k", Typ: String}, "a property of an A read as a union's"},
		{"in over an object", &UnionHas{Object: id("a", ObjectOf(a)), Name: "k"}, "`in` over an A as over a union"},
		{"a cast to no member", &Narrow{Value: id("ab", ab), Typ: ObjectOf(c), Cast: "C"}, "an AB narrowed to a C"},
		{"a cast of a maybe to a bare union", &Narrow{Value: id("mabc", MaybeOf(abc)), Typ: ab, Cast: "AB"}, "narrowed to an AB"},
		// Inspect must look inside each node.
		{"a bad node widened", &Widen{Value: &Narrow{Value: id("a", ObjectOf(a)), Typ: ObjectOf(a)}, Typ: ab}, "an A narrowed to an A"},
		{"a bad node read", &UnionGet{Object: &Widen{Value: id("c", ObjectOf(c)), Typ: ab}, Name: "k", Typ: String}, "a C widened to an AB"},
		{"a bad node tested", &UnionHas{Object: &Widen{Value: id("c", ObjectOf(c)), Typ: ab}, Name: "k"}, "a C widened to an AB"},
		{"a bad node narrowed", &Narrow{Value: &Widen{Value: id("c", ObjectOf(c)), Typ: ab}, Typ: ObjectOf(a)}, "a C widened to an AB"},
	} {
		if err := prog(tt.e).Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: Validate = %v, want an error containing %q", tt.name, err, tt.want)
		}
	}
	for _, e := range []Expr{
		&Widen{Value: id("a", ObjectOf(a)), Typ: ab},
		&Widen{Value: id("ab", ab), Typ: abc},
		&Widen{Value: id("ma", MaybeOf(ObjectOf(a))), Typ: MaybeOf(ab)},
		&Narrow{Value: id("ab", ab), Typ: ObjectOf(a)},
		&Narrow{Value: id("abc", abc), Typ: ab},
		&Narrow{Value: id("mab", MaybeOf(ab)), Typ: MaybeOf(ObjectOf(a))},
		&Narrow{Value: id("abc", abc), Typ: ab, Cast: "AB"},
		&Narrow{Value: id("mab", MaybeOf(ab)), Typ: MaybeOf(ObjectOf(a)), Cast: "A | undefined"},
		&UnionGet{Object: id("abc", abc), Name: "k", Typ: String},
		&UnionHas{Object: id("ab", ab), Name: "s"},
	} {
		if err := prog(e).Validate(); err != nil {
			t.Errorf("%T: Validate = %v, want none", e, err)
		}
	}
}
