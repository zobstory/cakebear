package ir

import (
	"fmt"
	"strconv"
	"strings"
)

// Tuples (S2 plan D6). A tuple whose elements are of one type is the array
// of them: lowering never makes a shape for it. A tuple of differing types,
// `[string, number]`, is an object of a tuple shape: one field per position,
// named by the position, so its struct, its reads, its copy and its decoder
// are an object's. What differs is what it is at run time, an array: it
// prints and serialises as one, and has a length (backend, runtime).

// InternTuple returns the tuple shape of elems, one per position.
func (s *Shapes) InternTuple(elems []Type) *Shape {
	fields := make([]Field, len(elems))
	for i, t := range elems {
		fields[i] = Field{Name: strconv.Itoa(i), Type: t}
	}
	sorted := sortedFields(fields)
	key := "tuple;" + shapeKey(sorted)
	if sh, ok := s.byKey[key]; ok {
		return sh
	}
	sh := s.add("")
	sh.Fields, sh.Tuple = sorted, true
	s.byKey[key] = sh
	return sh
}

// At is the index in Fields of a tuple shape's element at position i. The
// fields are sorted by name, so position 10 comes before position 2.
func (s *Shape) At(i int) int { return s.Index(strconv.Itoa(i)) }

// Positions is a tuple shape's field indices, in the order of its positions.
func (s *Shape) Positions() []int {
	out := make([]int, len(s.Fields))
	for i := range out {
		out[i] = s.At(i)
	}
	return out
}

// IsTuple reports whether t is a tuple of differing types.
func (t Type) IsTuple() bool { return t.Kind == KindObject && t.Shape != nil && t.Shape.Tuple }

// tupleString spells a tuple shape as TypeScript does: `[string, number]`.
func (s *Shape) tupleString() string {
	parts := make([]string, len(s.Fields))
	for i, f := range s.Positions() {
		parts[i] = s.Fields[f].Type.String()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Entries is `Object.entries(d)` of a dictionary: a new array of its
// entries as V8 lists them, each a fresh pair of the key and the value
// (s2-node R15). Typ is the array's: its element is the pair's type, an
// array of strings for a dictionary of strings and a tuple otherwise.
type Entries struct {
	Dict Expr
	Typ  Type
	Span Span
}

// FromEntries is `Object.fromEntries(pairs)`: a new dictionary with a key
// for each pair, defined in the pairs' order, so a later pair's value
// replaces an earlier one's in its place, and `__proto__` is a key like any
// other (R7). Pairs is an array of pairs as Entries makes them.
type FromEntries struct {
	Pairs Expr
	Typ   Type
	Span  Span
}

func (*Entries) isExpr()              {}
func (*FromEntries) isExpr()          {}
func (e *Entries) ExprType() Type     { return e.Typ }
func (e *FromEntries) ExprType() Type { return e.Typ }
func (e *Entries) ExprSpan() Span     { return e.Span }
func (e *FromEntries) ExprSpan() Span { return e.Span }

// PairOf is the type of a dictionary of elem's entry, `[string, elem]`:
// held as an array where elem is a string, and as a tuple otherwise.
func (s *Shapes) PairOf(elem Type) Type {
	if elem == String {
		return ArrayOf(String)
	}
	return ObjectOf(s.InternTuple([]Type{String, elem}))
}

// PairElem is the value type of pair, an entry's type, or false.
func PairElem(pair Type) (Type, bool) {
	switch {
	case pair.Kind == KindArray && pair.Elem != nil && *pair.Elem == String:
		return String, true
	case pair.IsTuple() && len(pair.Shape.Fields) == 2 && pair.Shape.Fields[0].Type == String:
		return pair.Shape.Fields[1].Type, true
	}
	return Invalid, false
}

// checkEntries checks an Entries or a FromEntries, by its dictionary's
// type and its pairs' array's.
func checkEntries(dict, pairs Type) error {
	if dict.Kind != KindDict || dict.Elem == nil || pairs.Kind != KindArray || pairs.Elem == nil {
		return fmt.Errorf("the entries of a %s as a %s", dict, pairs)
	}
	if elem, ok := PairElem(*pairs.Elem); !ok || !elem.Equal(*dict.Elem) {
		return fmt.Errorf("the entries of a %s as a %s", dict, pairs)
	}
	return nil
}
