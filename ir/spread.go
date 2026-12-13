package ir

import (
	"errors"
	"fmt"
	"strings"
)

// Spread is an object literal with a spread of a value in it, `{ a, ...p,
// b }` (S2 plan D10, D18): an object, or a dictionary, built a step at a
// time, in the order the literal writes them, which is the order JavaScript
// evaluates them in. A key's place among the object's is where it was first
// set, and its value the last one set (R13, R33).
//
// Which key a spread sets is the business of the object spread, not its
// type: an object has its keys in the order its own literal wrote them, and
// has an optional property or not. So a spread copies at run time, in its
// source's order, the properties its source has.
type Spread struct {
	Steps []SpreadStep
	Typ   Type // an object's, not a tuple's, or a dictionary's
	Span  Span
}

// SpreadStep is one entry of the literal. With no Source it is a property:
// Value, set as the object's Field, or under Key in a dictionary.
//
// With a Source it is a spread of it: an object, a dictionary, or a maybe
// of either, which spreads nothing when it is null or undefined (R36). The
// source is held in a local, Name, lowering's own as a Let's is, and Object
// reads it from there as the object or the dictionary it is. A dictionary
// is copied whole, into a dictionary. An object is copied by Copies, one
// for each property its shape has.
//
// With a Test it is a conditional spread of literals, `...(c && { k: v })`
// or `...(c ? { … } : { … })` (M5 plan D7): Then's steps where the test
// holds and Else's where it doesn't, each a property.
type SpreadStep struct {
	Field int
	Key   Expr
	Value Expr

	Test       Expr
	Then, Else []SpreadStep

	Source Expr
	Name   string
	Object Expr
	Copies []FieldCopy
	Span   Span
}

// FieldCopy copies one property of a spread's source, where the source has
// it: Value is the property, read from the step's local, as the type of the
// object's field To, or of a dictionary's values, which takes it under the
// property's own name.
type FieldCopy struct {
	From  int
	To    int
	Value Expr
}

func (*Spread) isExpr()          {}
func (e *Spread) ExprType() Type { return e.Typ }
func (e *Spread) ExprSpan() Span { return e.Span }

// Operands are the expressions evaluating x evaluates, in order.
func (x *Spread) Operands() []Expr { return stepOperands(x.Steps, nil) }

func stepOperands(steps []SpreadStep, out []Expr) []Expr {
	for _, s := range steps {
		switch {
		case s.Test != nil:
			out = stepOperands(s.Else, stepOperands(s.Then, append(out, s.Test)))
		case s.Source == nil:
			if s.Key != nil {
				out = append(out, s.Key)
			}
			out = append(out, s.Value)
		default:
			out = append(out, s.Source)
			for _, c := range s.Copies {
				out = append(out, c.Value)
			}
		}
	}
	return out
}

// checkSpread checks that each step sets what the object can hold, and
// that an object's required properties are each set by a step that always
// sets one.
func checkSpread(x *Spread) error {
	dict := x.Typ.Kind == KindDict
	if !dict && (x.Typ.Kind != KindObject || x.Typ.Shape == nil || x.Typ.IsTuple()) {
		return fmt.Errorf("a spread literal typed %s", x.Typ)
	}
	var set []bool
	if !dict {
		set = make([]bool, len(x.Typ.Shape.Fields))
	}
	for _, s := range x.Steps {
		if err := checkSpreadStep(x.Typ, s, set); err != nil {
			return err
		}
	}
	for i, ok := range set {
		if f := x.Typ.Shape.Fields[i]; !ok && !f.Optional {
			return fmt.Errorf("a %s spread literal may leave %s unset", x.Typ, f.Name)
		}
	}
	return nil
}

// spreadSlot is the type of the value a step gives t under field: an object's
// field's, or a dictionary's element's.
func spreadSlot(t Type, field int) (Type, error) {
	if t.Kind == KindDict {
		return dictElem(t)
	}
	if field < 0 || field >= len(t.Shape.Fields) {
		return Invalid, fmt.Errorf("a %s spread literal sets field %d of %d", t, field, len(t.Shape.Fields))
	}
	return t.Shape.Fields[field].Type, nil
}

func checkSpreadStep(t Type, s SpreadStep, set []bool) error {
	dict := t.Kind == KindDict
	if s.Test != nil {
		return checkSpreadBranches(t, s, set)
	}
	if s.Source == nil {
		slot, err := spreadSlot(t, s.Field)
		switch {
		case err != nil:
			return err
		case s.Value == nil || !s.Value.ExprType().Equal(slot):
			return fmt.Errorf("a %s spread literal sets a %s to a property's value of another type", t, slot)
		case dict != (s.Key != nil):
			return fmt.Errorf("a %s spread literal with a key where it takes none, or none where it takes one", t)
		case dict && s.Key.ExprType() != String:
			return fmt.Errorf("a %s spread literal with a %s for a key", t, s.Key.ExprType())
		}
		if !dict {
			set[s.Field] = true
		}
		return nil
	}
	if !strings.Contains(s.Name, " ") {
		return fmt.Errorf("a spread held as %q, a name a program could declare too", s.Name)
	}
	st := s.Source.ExprType()
	maybe := st.Kind == KindMaybe && st.Elem != nil
	if maybe {
		st = *st.Elem
	}
	if s.Object == nil || !s.Object.ExprType().Equal(st) {
		return fmt.Errorf("a spread of a %s read as another type", st)
	}
	switch {
	case st.Kind == KindDict:
		if !dict || !st.Equal(t) {
			return fmt.Errorf("a spread of a %s into a %s", st, t)
		}
		if len(s.Copies) != 0 {
			return errors.New("a spread of a dictionary copied by its fields")
		}
		return nil
	case st.Kind != KindObject || st.Shape == nil || st.IsTuple():
		return fmt.Errorf("a spread of a %s", st)
	}
	if len(s.Copies) != len(st.Shape.Fields) {
		return fmt.Errorf("a spread of a %s copying %d of its %d properties", st, len(s.Copies), len(st.Shape.Fields))
	}
	for i, c := range s.Copies {
		if c.From != i {
			return fmt.Errorf("a spread of a %s copying its properties out of order", st)
		}
		slot, err := spreadSlot(t, c.To)
		if err != nil {
			return err
		}
		if c.Value == nil || !c.Value.ExprType().Equal(slot) {
			return fmt.Errorf("a spread of a %s copies %s into a %s", st, st.Shape.Fields[i].Name, slot)
		}
		if !dict && !maybe && !st.Shape.Fields[i].Optional {
			set[c.To] = true
		}
	}
	return nil
}

// checkSpreadBranches checks a conditional step, which sets for certain
// what both its branches set.
func checkSpreadBranches(t Type, s SpreadStep, set []bool) error {
	if s.Test.ExprType() != Boolean {
		return fmt.Errorf("a conditional spread tested by a %s", s.Test.ExprType())
	}
	then, els := make([]bool, len(set)), make([]bool, len(set))
	for _, b := range []struct {
		steps []SpreadStep
		set   []bool
	}{{s.Then, then}, {s.Else, els}} {
		for _, in := range b.steps {
			if in.Test != nil || in.Source != nil {
				return errors.New("a conditional spread of other than properties")
			}
			if err := checkSpreadStep(t, in, b.set); err != nil {
				return err
			}
		}
	}
	for i := range set {
		set[i] = set[i] || then[i] && els[i]
	}
	return nil
}
