package ir

import (
	"strings"
	"testing"
)

// TestCallValueIsChecked: a call of a function value takes its function's
// arguments and has its result; one of a function that may be none needs
// the name its TypeError gives it.
func TestCallValueIsChecked(t *testing.T) {
	t.Parallel()
	ft := FuncType([]Type{Number}, String)
	f := &Ident{Name: "f", Typ: ft}
	m := &Ident{Name: "m", Typ: MaybeOf(ft)}
	check := func(c *CallValue) error {
		return (&Program{Modules: []*Module{{Name: "t", Main: []Stmt{expr(c)}}}}).Validate()
	}
	for _, c := range []*CallValue{
		{Fn: f, Args: []Expr{n(1)}, Typ: String},
		{Fn: m, Args: []Expr{n(1)}, Callee: "o.m", Typ: String},
	} {
		if err := check(c); err != nil {
			t.Errorf("a well-formed call of a %s: %v", c.Fn.ExprType(), err)
		}
	}
	for want, c := range map[string]*CallValue{
		"with no name for it":  {Fn: m, Args: []Expr{n(1)}, Typ: String},
		"a call of a number":   {Fn: n(1), Typ: Number},
		"with 0 arguments":     {Fn: f, Typ: String},
		"argument 0 of a call": {Fn: f, Args: []Expr{&StringLit{Value: "x"}}, Typ: String},
		"typed number":         {Fn: f, Args: []Expr{n(1)}, Typ: Number},
	} {
		if err := check(c); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error containing %q, got %v", want, err)
		}
	}
	var seen []Expr
	Inspect(&Module{Main: []Stmt{expr(&CallValue{Fn: f, Args: []Expr{n(1)}, Typ: String})}}, func(node any) {
		if e, ok := node.(Expr); ok {
			seen = append(seen, e)
		}
	})
	if len(seen) != 3 || seen[1] != Expr(f) {
		t.Errorf("Inspect met %d expressions, want the call, its function, then its argument", len(seen))
	}
}

// TestSpreadIsChecked: a literal with a spread sets what its object can
// hold, copies each property of a source in order, holds its source under
// a name no program has, and sets every required property however its
// spreads go.
func TestSpreadIsChecked(t *testing.T) {
	t.Parallel()
	var shapes Shapes
	pt := shapes.Intern("P", []Field{{Name: "x", Type: Number}, {Name: "y", Type: Number}})
	opt := shapes.Intern("O", []Field{{Name: "x", Type: MaybeOf(Number), Optional: true}})
	p3 := shapes.Intern("P3", []Field{{Name: "x", Type: Number}, {Name: "y", Type: Number}, {Name: "z", Type: MaybeOf(Number), Optional: true}})
	dict := DictOf(Number)
	held := func(name string, t Type) Expr { return &Ident{Name: name, Stable: true, Typ: t} }
	spreadOf := func(src Expr, name string, to ...int) SpreadStep {
		st := src.ExprType()
		object := held(name, st)
		if st.Kind == KindMaybe {
			st = *st.Elem
			object = &Unwrap{Value: object, Typ: st}
		}
		step := SpreadStep{Source: src, Name: name, Object: object}
		for i, to := range to {
			step.Copies = append(step.Copies, FieldCopy{From: i, To: to, Value: &FieldGet{Object: held(name, st), Field: i, Typ: st.Shape.Fields[i].Type}})
		}
		return step
	}
	p := &Ident{Name: "p", Typ: ObjectOf(pt)}
	o := &Ident{Name: "o", Typ: ObjectOf(opt)}
	d := &Ident{Name: "d", Typ: dict}
	b := &BoolLit{Value: true}
	set := func(field int, v Expr) SpreadStep { return SpreadStep{Field: field, Value: v} }
	key := func(k string, v Expr) SpreadStep { return SpreadStep{Key: &StringLit{Value: k}, Value: v} }
	unwrapX := func(step SpreadStep) SpreadStep {
		step.Copies[0].Value = &Unwrap{Value: step.Copies[0].Value, Typ: Number}
		return step
	}
	check := func(s *Spread) error {
		return (&Program{Modules: []*Module{{Name: "t", Main: []Stmt{expr(s)}}}, Shapes: shapes.All()}).Validate()
	}
	for name, s := range map[string]*Spread{
		"a spread and a property":  {Typ: ObjectOf(p3), Steps: []SpreadStep{spreadOf(p, "ts held1", 0, 1), set(2, &Wrap{Value: n(1), Typ: MaybeOf(Number)})}},
		"properties then a spread": {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, n(1)), set(1, n(2)), unwrapX(spreadOf(o, "ts held1", 0))}},
		"both branches set y":      {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, n(1)), {Test: b, Then: []SpreadStep{set(1, n(1))}, Else: []SpreadStep{set(1, n(2))}}}},
		"a dictionary":             {Typ: dict, Steps: []SpreadStep{key("a", n(1)), spreadOf(d, "ts held1"), spreadOf(p, "ts held2", 0, 0), {Test: b, Then: []SpreadStep{key("k", n(1))}}}},
		"a maybe of an object":     {Typ: ObjectOf(p3), Steps: []SpreadStep{spreadOf(p, "ts held1", 0, 1), spreadOf(&Ident{Name: "m", Typ: MaybeOf(ObjectOf(pt))}, "ts held2", 0, 1)}},
	} {
		if err := check(s); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for want, s := range map[string]*Spread{
		"a spread literal typed number":           {Typ: Number},
		"may leave y unset":                       {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, n(1))}},
		"may leave x unset":                       {Typ: ObjectOf(pt), Steps: []SpreadStep{set(1, n(1)), unwrapX(spreadOf(o, "ts held1", 0))}},
		"a name a program could declare too":      {Typ: ObjectOf(p3), Steps: []SpreadStep{spreadOf(p, "held", 0, 1)}},
		"copying 1 of its 2 properties":           {Typ: ObjectOf(p3), Steps: []SpreadStep{spreadOf(p, "ts held1", 0)}},
		"sets field 5 of 2":                       {Typ: ObjectOf(pt), Steps: []SpreadStep{set(5, n(1))}},
		"to a property's value of another type":   {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, &StringLit{Value: "s"})}},
		"copies x into a number":                  {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, n(1)), set(1, n(1)), spreadOf(o, "ts held1", 0)}},
		"with a key where it takes none":          {Typ: ObjectOf(pt), Steps: []SpreadStep{key("x", n(1))}},
		"a spread of a { [key: string]: number }": {Typ: ObjectOf(pt), Steps: []SpreadStep{spreadOf(d, "ts held1")}},
		"a spread of a number":                    {Typ: dict, Steps: []SpreadStep{{Source: n(1), Name: "ts held1", Object: n(1)}}},
		"read as another type":                    {Typ: dict, Steps: []SpreadStep{{Source: p, Name: "ts held1", Object: d}}},
		"a conditional spread tested by a number": {Typ: dict, Steps: []SpreadStep{{Test: n(1)}}},
		"of other than properties":                {Typ: dict, Steps: []SpreadStep{{Test: b, Then: []SpreadStep{spreadOf(d, "ts held1")}}}},
		"may leave y unset ":                      {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, n(1)), {Test: b, Then: []SpreadStep{set(1, n(1))}}}},
		"may leave y unset  ":                     {Typ: ObjectOf(pt), Steps: []SpreadStep{set(0, n(1)), spreadOf(&Ident{Name: "m", Typ: MaybeOf(ObjectOf(pt))}, "ts held1", 0, 1)}},
	} {
		if err := check(s); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want an error containing %q, got %v", strings.TrimSpace(want), err)
		}
	}
	// Operands are in the order the literal evaluates them.
	full := &Spread{Typ: dict, Steps: []SpreadStep{key("a", n(1)), spreadOf(p, "ts held1", 0, 0), {Test: b, Then: []SpreadStep{key("k", n(2))}, Else: []SpreadStep{key("e", n(3))}}}}
	if got := len(full.Operands()); got != 10 {
		t.Errorf("%d operands, want 10: a key and a value, a source and two copies, a test and two keys and values", got)
	}
	if ops := full.Operands(); ops[2] != Expr(p) || ops[5] != Expr(b) {
		t.Errorf("operands are out of the literal's order")
	}
}

// TestVoidCondHasNoElse: a conditional with no value may have no else, as
// an optional call of a function returning nothing has; one with a value
// may not.
func TestVoidCondHasNoElse(t *testing.T) {
	t.Parallel()
	call := &CallValue{Fn: &Ident{Name: "f", Typ: FuncType(nil, Void)}, Typ: Void}
	check := func(c *Cond) error {
		return (&Program{Modules: []*Module{{Name: "t", Main: []Stmt{expr(c)}}}}).Validate()
	}
	if err := check(&Cond{Test: &BoolLit{Value: true}, Then: call, Typ: Void}); err != nil {
		t.Errorf("a void conditional with no else: %v", err)
	}
	if err := check(&Cond{Test: &BoolLit{Value: true}, Then: n(1), Typ: Number}); err == nil {
		t.Errorf("a number's conditional with no else passed")
	}
}

// TestJSONLeavesFunctionsOut: JSON.stringify takes an object or an array
// holding a function, which it leaves out or writes as null, but not a
// function alone, or a promise anywhere; an unknown takes neither.
func TestJSONLeavesFunctionsOut(t *testing.T) {
	t.Parallel()
	var shapes Shapes
	ft := FuncType(nil, Number)
	holder := ObjectOf(shapes.Intern("", []Field{{Name: "a", Type: Number}, {Name: "f", Type: ft}, {Name: "g", Type: MaybeOf(ft), Optional: true}}))
	for _, ok := range []Type{holder, ArrayOf(ft), DictOf(ft), ArrayOf(holder), DictOf(MaybeOf(ft))} {
		if what := JSONUnserializable(ok); what != "" {
			t.Errorf("JSON of a %s: it holds %s", ok, what)
		}
		if Unserializable(ok, nil) != "a function" {
			t.Errorf("a %s as data holds %q, want a function", ok, Unserializable(ok, nil))
		}
	}
	for _, bad := range []Type{ft, MaybeOf(ft), ArrayOf(ArrayOf(PromiseOf(Number)))} {
		if JSONUnserializable(bad) == "" {
			t.Errorf("JSON of a %s passed", bad)
		}
	}
}
