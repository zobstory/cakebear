package ir

import "fmt"

// Dictionaries (S2 plan D2–D5): `Record<string, V>` and an index signature
// are a KindDict of V, an object whose keys the program chooses as it runs.
// A dictionary is a reference, as an object and an array are. Its keys are
// strings: lowering converts a number used as one, as JavaScript does.
//
// A read is always one that may be undefined (D3): a key the dictionary
// doesn't have is no bug, as an index past an array's end is. Where the
// checker types the read as V, lowering puts it under an Unwrap marked
// Missing, so the tests a program makes of it see the undefined.

// DictLit is a literal filling a dictionary's slot, `{ a: 1, [k]: 2 }`, or
// `{}`. Entries are in source order, the order they are evaluated in; the
// dictionary orders its keys as V8 does (D2). A key written twice keeps its
// first place and its last value.
type DictLit struct {
	Entries []DictEntry
	Typ     Type
	Span    Span
}

// DictEntry is one `key: value` of a literal. Key is a string.
type DictEntry struct {
	Key   Expr
	Value Expr
	Span  Span
}

// DictGet is `d[k]`, or `d.name`: the value at Key, or undefined where the
// dictionary has none. Typ is OrUndefined of the dictionary's element.
type DictGet struct {
	Dict Expr
	Key  Expr
	Typ  Type
	Span Span
}

// DictHas is `k in d`: whether d has Key, its own or one every object
// inherits (R28), the key evaluated first. Own makes it `Object.hasOwn(d,
// k)`: its own keys alone (R42), the dictionary evaluated first.
type DictHas struct {
	Dict Expr
	Key  Expr
	Own  bool
	Span Span
}

// ObjectList is `Object.keys(o)` of a dictionary or an object, or, with
// Values, `Object.values(d)` of a dictionary: a new array each time, in the
// order the object lists its keys (R14, R40). Typ is the array's.
type ObjectList struct {
	Object Expr
	Values bool
	Typ    Type
	Span   Span
}

// DictSet is `d[k] = v`, evaluated in that order.
type DictSet struct {
	Dict  Expr
	Key   Expr
	Value Expr
	Span  Span
}

// DictDelete is `delete d[k]`.
type DictDelete struct {
	Dict Expr
	Key  Expr
	Span Span
}

func (*DictLit) isExpr()             {}
func (*DictGet) isExpr()             {}
func (*DictHas) isExpr()             {}
func (*ObjectList) isExpr()          {}
func (e *ObjectList) ExprType() Type { return e.Typ }
func (e *ObjectList) ExprSpan() Span { return e.Span }
func (e *DictLit) ExprType() Type    { return e.Typ }
func (e *DictGet) ExprType() Type    { return e.Typ }
func (e *DictHas) ExprType() Type    { return Boolean }
func (e *DictLit) ExprSpan() Span    { return e.Span }
func (e *DictGet) ExprSpan() Span    { return e.Span }
func (e *DictHas) ExprSpan() Span    { return e.Span }
func (*DictSet) isStmt()             {}
func (*DictDelete) isStmt()          {}
func (s *DictSet) StmtSpan() Span    { return s.Span }
func (s *DictDelete) StmtSpan() Span { return s.Span }

// dictElem is the element type of t, a dictionary.
func dictElem(t Type) (Type, error) {
	if t.Kind != KindDict || t.Elem == nil {
		return Invalid, fmt.Errorf("a dictionary operation on a %s", t)
	}
	return *t.Elem, nil
}

// checkDictKey checks a read, a write or a test of dict at key, whose value
// is of type t, when it has one.
func checkDictKey(dict, key Expr, value *Type, orUndefined bool) error {
	elem, err := dictElem(dict.ExprType())
	if err == nil && orUndefined {
		elem = OrUndefined(elem)
	}
	switch {
	case err != nil:
		return err
	case key.ExprType() != String:
		return fmt.Errorf("a dictionary's key is a %s, not a string", key.ExprType())
	case value != nil && !value.Equal(elem):
		return fmt.Errorf("a value of a %s used as a %s", dict.ExprType(), *value)
	}
	return nil
}

func checkDictLit(x *DictLit) error {
	elem, err := dictElem(x.Typ)
	if err != nil {
		return err
	}
	for i, e := range x.Entries {
		switch {
		case e.Key.ExprType() != String:
			return fmt.Errorf("key %d of a %s literal is a %s, not a string", i, x.Typ, e.Key.ExprType())
		case !e.Value.ExprType().Equal(elem):
			return fmt.Errorf("value %d of a %s literal is a %s", i, x.Typ, e.Value.ExprType())
		}
	}
	return nil
}

// checkDictNode checks one of the dictionary nodes.
func checkDictNode(node any) error {
	switch n := node.(type) {
	case *DictLit:
		return checkDictLit(n)
	case *DictGet:
		return checkDictKey(n.Dict, n.Key, &n.Typ, true)
	case *DictHas:
		return checkDictKey(n.Dict, n.Key, nil, false)
	case *ObjectList:
		t := n.Object.ExprType()
		switch {
		case n.Values && (t.Kind != KindDict || !n.Typ.Equal(ArrayOf(*t.Elem))):
			return fmt.Errorf("the values of a %s listed as a %s", t, n.Typ)
		case !n.Values && (t.Kind != KindDict && t.Kind != KindObject || !n.Typ.Equal(ArrayOf(String))):
			return fmt.Errorf("the keys of a %s listed as a %s", t, n.Typ)
		}
		return nil
	case *DictSet:
		t := n.Value.ExprType()
		return checkDictKey(n.Dict, n.Key, &t, false)
	case *DictDelete:
		return checkDictKey(n.Dict, n.Key, nil, false)
	}
	return nil
}
