package ir

import "testing"

// TestInternMixed: a mixed union is one per set of members, in any order
// and however often a member is named, with null and undefined telling
// two apart; and a shape holding one is no shape holding an unknown.
func TestInternMixed(t *testing.T) {
	t.Parallel()
	var s Shapes
	a := s.InternMixed([]Type{String, Number}, false, false)
	if b := s.InternMixed([]Type{Number, String, Number}, false, false); b != a {
		t.Errorf("number | string | number is another union than string | number")
	}
	if got := a.String(); got != "number | string" || len(a.Members) != 2 {
		t.Errorf("the union is %q of %d members, want number | string of 2", got, len(a.Members))
	}
	orNull := s.InternMixed([]Type{String, Number}, false, true)
	orUndefined := s.InternMixed([]Type{String, Number}, true, false)
	if orNull == a || orUndefined == a || orNull == orUndefined {
		t.Errorf("null and undefined don't tell unions of the same members apart")
	}
	if got := orNull.String() + "; " + s.InternMixed([]Type{Boolean}, true, true).String(); got != "number | string | null; boolean | null | undefined" {
		t.Errorf("the unions are spelled %q", got)
	}
	point := s.Intern("Point", []Field{{Name: "x", Type: Number}})
	other := s.Intern("Other", []Field{{Name: "y", Type: Number}})
	if s.InternMixed([]Type{String, ObjectOf(point)}, false, false) == s.InternMixed([]Type{String, ObjectOf(other)}, false, false) {
		t.Errorf("unions holding objects of two shapes are one union")
	}
	if s.InternMixed([]Type{String, ArrayOf(Number)}, false, false) == s.InternMixed([]Type{String, ArrayOf(String)}, false, false) {
		t.Errorf("unions holding arrays of two types are one union")
	}
	if s.InternMixed([]Type{String, ArrayOf(MixedOf(a))}, false, false) == s.InternMixed([]Type{String, ArrayOf(Unknown)}, false, false) {
		t.Errorf("an array of a mixed union is an array of unknowns to a union's key")
	}
	held := s.Intern("", []Field{{Name: "id", Type: MixedOf(a)}})
	if bare := s.Intern("", []Field{{Name: "id", Type: Unknown}}); bare == held {
		t.Errorf("a shape holding a mixed union is the shape holding an unknown")
	}
	if again := s.Intern("", []Field{{Name: "id", Type: MixedOf(a)}}); again != held {
		t.Errorf("a shape holding a mixed union isn't interned")
	}
	if !MixedOf(a).Equal(Unknown) || !Unknown.Equal(MixedOf(orNull)) || MixedOf(a) == Unknown {
		t.Errorf("a mixed union's type must be Equal to an unknown's, and not the bare unknown")
	}
	if got := ArrayOf(MixedOf(a)).String(); got != "(number | string)[]" {
		t.Errorf("an array of the union is spelled %q", got)
	}
}

// TestMixedHolds: what flows into a mixed union with no check: a member,
// null or undefined where it may be, a maybe of a member, a union of
// objects all of which are members, and a mixed union of some of its
// members that is empty only as it may be.
func TestMixedHolds(t *testing.T) {
	t.Parallel()
	var s Shapes
	a, b, c := s.Intern("A", []Field{{Name: "a", Type: Number}}), s.Intern("B", []Field{{Name: "b", Type: Number}}), s.Intern("C", []Field{{Name: "c", Type: Number}})
	m := s.InternMixed([]Type{String, Number, ObjectOf(a), ObjectOf(b), ArrayOf(String)}, false, true)
	ab, ac := UnionOf(s.InternUnion("", []*Shape{a, b}, "", nil)), UnionOf(s.InternUnion("", []*Shape{a, c}, "", nil))
	for _, tt := range []struct {
		name string
		t    Type
		want bool
	}{
		{"a member", String, true},
		{"an object member", ObjectOf(a), true},
		{"an array member", ArrayOf(String), true},
		{"no member", Boolean, false},
		{"an array of another type", ArrayOf(Number), false},
		{"an object of another shape", ObjectOf(c), false},
		{"null", Null, true},
		{"undefined", Undefined, false},
		{"a maybe of a member", MaybeOf(Number), true},
		{"a maybe of no member", MaybeOf(Boolean), false},
		{"a union of members", ab, true},
		{"a union with another", ac, false},
		{"a union of some", MixedOf(s.InternMixed([]Type{String, ObjectOf(a)}, false, false)), true},
		{"a union of some, or null", MixedOf(s.InternMixed([]Type{String, Number}, false, true)), true},
		{"a union of some, or undefined", MixedOf(s.InternMixed([]Type{String, Number}, true, false)), false},
		{"a union with another member", MixedOf(s.InternMixed([]Type{String, Boolean}, false, false)), false},
		{"an unknown", Unknown, false},
	} {
		if got := m.Holds(tt.t); got != tt.want {
			t.Errorf("%s: Holds(%s) = %v, want %v", tt.name, tt.t, got, tt.want)
		}
	}
	if objs := m.Objects(); len(objs) != 3 {
		t.Errorf("the union has %d members typeof calls an object, want its two objects and its array", len(objs))
	}
	if strict := s.InternMixed([]Type{String, Number}, false, false); strict.Holds(MaybeOf(String)) || strict.Holds(Null) {
		t.Errorf("a union that is never empty holds a maybe, or null")
	}
}

// TestMixedReserved: a union that holds itself is reserved, a field of it
// before its members are known, then given them; it is spelled by its
// alias, since its members hold it; and a cast into it is decodable, which
// asking of a type that holds itself once never ended.
func TestMixedReserved(t *testing.T) {
	t.Parallel()
	var s Shapes
	reserved := s.ReserveMixed("string | Author")
	author := s.Reserve("Author")
	post := s.Intern("Post", []Field{{Name: "author", Type: MixedOf(reserved)}})
	s.Define(author, []Field{{Name: "name", Type: String}, {Name: "posts", Type: ArrayOf(ObjectOf(post))}})
	s.AdoptMixed(reserved, s.InternMixed([]Type{String, ObjectOf(author)}, false, false))
	if len(reserved.Members) != 2 || !reserved.Holds(ObjectOf(author)) || !reserved.Holds(String) {
		t.Fatalf("the reserved union has members %v, want string and Author", reserved.Members)
	}
	if again := s.InternMixed([]Type{ObjectOf(author), String}, false, false); again != reserved {
		t.Errorf("the union interned after is another than the reserved one")
	}
	if got := MixedOf(reserved).String(); got != "string | Author" {
		t.Errorf("the union is spelled %q, want its alias", got)
	}
	if got := ObjectOf(author).String(); got != "Author" {
		t.Errorf("the shape is spelled %q", got)
	}
	for _, typ := range []Type{MixedOf(reserved), ObjectOf(author), ObjectOf(post), ArrayOf(ObjectOf(post))} {
		if why := Decodable(typ); why != "" {
			t.Errorf("a cast to %s isn't decodable: %s", typ, why)
		}
	}
}

// TestMixedDecodable: a checked cast decides a mixed union's member by
// what the value is, so two arrays, or two objects, among the members
// can't be cast into, and neither can a member that can't.
func TestMixedDecodable(t *testing.T) {
	t.Parallel()
	var s Shapes
	a, b := s.Intern("A", []Field{{Name: "a", Type: Number}}), s.Intern("B", []Field{{Name: "b", Type: Number}})
	for _, tt := range []struct {
		name    string
		members []Type
		want    string
	}{
		{"primitives", []Type{String, Number, Boolean}, ""},
		{"an object, an array and primitives", []Type{String, ObjectOf(a), ArrayOf(String)}, ""},
		{"a dictionary", []Type{Number, DictOf(Number)}, ""},
		{"two arrays", []Type{String, ArrayOf(String), ArrayOf(Number)}, "a union of more than one array, which a value doesn't tell apart"},
		{"two objects", []Type{String, ObjectOf(a), ObjectOf(b)}, "a union of more than one object, which a value doesn't tell apart"},
		{"an object and a dictionary", []Type{String, ObjectOf(a), DictOf(Number)}, "a union of more than one object, which a value doesn't tell apart"},
		{"an array of an extension type", []Type{String, ArrayOf(Int32)}, "an extension type such as i32, which a cast doesn't range-check yet"},
	} {
		if got := Decodable(MixedOf(s.InternMixed(tt.members, false, false))); got != tt.want {
			t.Errorf("%s: Decodable = %q, want %q", tt.name, got, tt.want)
		}
	}
	// Inside an array, a dictionary and a shape too.
	two := MixedOf(s.InternMixed([]Type{ArrayOf(String), ArrayOf(Number), Number}, false, false))
	for _, typ := range []Type{ArrayOf(two), DictOf(two), ObjectOf(s.Intern("H", []Field{{Name: "v", Type: two}}))} {
		if Decodable(typ) == "" {
			t.Errorf("a cast to %s is decodable, where it holds a union of two arrays", typ)
		}
	}
}

// TestShapesOfMixedUnionsDiffer: two shapes whose one property is of
// different mixed unions are two shapes, and of the same union, one.
func TestShapesOfMixedUnionsDiffer(t *testing.T) {
	t.Parallel()
	var s Shapes
	strNum := MixedOf(s.InternMixed([]Type{String, Number}, false, false))
	strBool := MixedOf(s.InternMixed([]Type{String, Boolean}, false, false))
	a := s.Intern("", []Field{{Name: "id", Type: strNum}})
	b := s.Intern("", []Field{{Name: "id", Type: strBool}})
	if a == b {
		t.Errorf("{ id: string | number } and { id: string | boolean } are one shape")
	}
	if again := s.Intern("", []Field{{Name: "id", Type: strNum}}); again != a {
		t.Errorf("{ id: string | number } interned twice is two shapes")
	}
}

// TestDecodableOfAShapeHoldingItself: asking whether a cast can decode a
// shape that holds itself ends. It overflowed the stack before step 6b.
func TestDecodableOfAShapeHoldingItself(t *testing.T) {
	t.Parallel()
	var s Shapes
	node := s.Reserve("Node")
	s.Define(node, []Field{{Name: "value", Type: Number}, {Name: "next", Type: MaybeOf(ObjectOf(node))}, {Name: "kids", Type: ArrayOf(ObjectOf(node))}})
	if why := Decodable(ObjectOf(node)); why != "" {
		t.Errorf("a cast to Node isn't decodable: %s", why)
	}
}
