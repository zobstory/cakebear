package backend

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/zobstory/cakebear/ir"
)

// Calls of a function value, and literals with a spread (S2 plan D9, D10).

// callValue emits a call of a function read where the call is, `o.f(x)`:
//
//	o.f(ts_domain, x)
//
// JavaScript reads the function before it evaluates the arguments. Go
// orders only the calls of an expression, so where an argument has a call
// that could replace o.f, the read is ordered as any field's is, through
// ts_read (order.go): `ts_read(o.f)(ts_domain, g())` calls the f that o
// had before g ran.
//
// A function that may be null or undefined is called through the runtime's
// Callee, which is itself a call, made before the arguments' and so reading
// the function first, and gives, for none, a function that throws Node's
// TypeError once the arguments have been evaluated, as Node throws it:
//
//	cakebearrt.Callee(h.Lookup(k), "h[k]", site)(ts_domain, x)
func (e *emitter) callValue(x *ir.CallValue) string {
	var fn string
	switch f := x.Fn.(type) {
	case *ir.FuncLit:
		fn = "(" + e.expr(f) + ")"
	default:
		fn = e.expr(x.Fn)
	}
	if x.Fn.ExprType().Kind == ir.KindMaybe {
		e.usesRuntime = true
		fn = fmt.Sprintf("%s.Callee(%s, %s, %s)", rtPkg, fn, strconv.Quote(x.Callee), e.siteArg(x.Span))
	}
	// The callee runs in the caller's domain, which goes first.
	args := []string{e.dom()}
	for _, a := range x.Args {
		args = append(args, e.expr(a))
	}
	return fn + "(" + strings.Join(args, ", ") + ")"
}

// spreadObject is the local a spread literal's function builds its object
// in, and spreadField the one its copy of an object's properties switches
// on. No program's name is either: mangle gives a ts_ name only to a
// keyword, a predeclared name or a name starting ts_ already.
const (
	spreadObject = "ts_object"
	spreadField  = "ts_field"
)

// spread emits a literal with a spread as a function literal, called where
// it stands, that builds the object a step at a time (ir.Spread):
//
//	func() *ts_shape1 {
//		ts_object := &ts_shape1{ts_layout: ts_layout0}
//		ts_object.ts_set2(1.0)                    // z: 1
//		var ts_x_ts_u20_held1 *ts_shape0 = p      // ...p
//		_ = ts_x_ts_u20_held1
//		for _, ts_field := range ts_x_ts_u20_held1.Layout().Fields() {
//			switch ts_field {
//			case 0:
//				ts_object.ts_set0(ts_x_ts_u20_held1.x)
//			case 1:
//				ts_object.ts_set1(ts_x_ts_u20_held1.y)
//			}
//		}
//		return ts_object
//	}()
//
// The object starts with no keys. Each step sets a field through its
// setter, which gives the object the key, last, if it hasn't it yet
// (emit_optional.go): so a key's place is where it was first set, and its
// value the last one set. A spread walks its source's own key table, so it
// copies the properties that object has, in that object's order, which no
// type says. The statements run in the literal's order, each an expression
// ordered on its own, as a conditional's are (emit_cond.go).
func (e *emitter) spread(x *ir.Spread) string {
	depth := e.depth
	body := e.capture(func() { e.spreadBody(x, depth+1) })
	e.depth = depth
	return fmt.Sprintf("func() %s {\n%s%s}()", e.typ(x.Typ, x.Span), body, strings.Repeat("\t", depth))
}

func (e *emitter) spreadBody(x *ir.Spread, depth int) {
	pad := strings.Repeat("\t", depth)
	e.depth = depth
	dict := x.Typ.Kind == ir.KindDict
	switch {
	case dict:
		e.usesRuntime = true
		fmt.Fprintf(&e.buf, "%s%s := %s.NewDict[%s](%d)\n", pad, spreadObject, rtPkg, e.typ(*x.Typ.Elem, x.Span), len(x.Steps))
	default:
		s := x.Typ.Shape
		e.noteShapes(x.Typ, x.Span)
		fmt.Fprintf(&e.buf, "%s%s := &%s{%s: %s}\n", pad, spreadObject, shapeName(s), layoutField, e.layout(s, nil))
	}
	e.spreadSteps(x.Typ, x.Steps, depth)
	fmt.Fprintf(&e.buf, "%sreturn %s\n", pad, spreadObject)
}

// spreadSteps emits steps, of a literal of type t, a statement or more
// each: a property's set, a spread's copy, or a conditional spread's if.
func (e *emitter) spreadSteps(t ir.Type, steps []ir.SpreadStep, depth int) {
	pad := strings.Repeat("\t", depth)
	for _, s := range steps {
		e.depth = depth
		switch {
		case s.Test != nil:
			fmt.Fprintf(&e.buf, "%sif %s {\n", pad, e.full(s.Test))
			e.spreadSteps(t, s.Then, depth+1)
			if len(s.Else) > 0 {
				fmt.Fprintf(&e.buf, "%s} else {\n", pad)
				e.spreadSteps(t, s.Else, depth+1)
			}
			fmt.Fprintf(&e.buf, "%s}\n", pad)
			e.depth = depth
		case s.Source == nil:
			fmt.Fprintf(&e.buf, "%s%s\n", pad, e.spreadSet(t, s.Field, s.Key, s.Value))
		default:
			e.spreadStep(t, s, depth)
		}
	}
}

// spreadSet emits the statement giving the object being built value: as
// its field, through the field's setter, or under key in a dictionary, as a
// literal's entry is set. A key is evaluated before its value, and a call
// in either orders the reads of both.
func (e *emitter) spreadSet(t ir.Type, field int, key, value ir.Expr) string {
	saved := e.order
	e.order = isCall(value) || innerCall(value) || key != nil && (isCall(key) || innerCall(key))
	defer func() { e.order = saved }()
	if t.Kind == ir.KindDict {
		return fmt.Sprintf("%s.With(%s, %s)", spreadObject, e.expr(key), e.expr(value))
	}
	e.useOptional(optionalOp{shape: t.Shape, field: field})
	return fmt.Sprintf("%s.%s(%s)", spreadObject, setterName(field), e.expr(value))
}

// spreadStep emits a spread of s's source into the object being built, of
// type t: the source held, and, unless it is null or undefined, copied.
func (e *emitter) spreadStep(t ir.Type, s ir.SpreadStep, depth int) {
	pad := strings.Repeat("\t", depth)
	st := s.Source.ExprType()
	name := mangle(s.Name)
	fmt.Fprintf(&e.buf, "%svar %s %s = %s\n%s_ = %[2]s\n", pad, name, e.typ(st, s.Span), e.full(s.Source), pad)
	defer e.hold(&ir.Let{Name: s.Name, Value: s.Source})()
	if st.Kind == ir.KindMaybe {
		fmt.Fprintf(&e.buf, "%sif !%s.IsEmpty() {\n", pad, name)
		defer fmt.Fprintf(&e.buf, "%s}\n", pad)
		pad += "\t"
		e.depth = depth + 1
		defer func() { e.depth = depth }()
	}
	object := e.full(s.Object)
	if s.Object.ExprType().Kind == ir.KindDict {
		fmt.Fprintf(&e.buf, "%s%s.Spread(%s)\n", pad, spreadObject, object)
		return
	}
	shape := s.Object.ExprType().Shape
	fmt.Fprintf(&e.buf, "%sfor _, %s := range %s.Layout().Fields() {\n%s\tswitch %[2]s {\n", pad, spreadField, object, pad)
	for _, c := range s.Copies {
		var key ir.Expr
		if t.Kind == ir.KindDict {
			key = &ir.StringLit{Value: shape.Fields[c.From].Name, Span: s.Span}
		}
		fmt.Fprintf(&e.buf, "%s\tcase %d:\n%s\t\t%s\n", pad, c.From, pad, e.spreadSet(t, c.To, key, c.Value))
	}
	fmt.Fprintf(&e.buf, "%s\t}\n%s}\n", pad, pad)
}
