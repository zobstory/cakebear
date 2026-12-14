package lower

import (
	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/ir"
)

// A spread of a value into an object literal (S2 plan D10, D18): `{ ...p,
// y: 5 }`. The literal builds its object a step at a time, as JavaScript
// does (ir.Spread): which keys a spread sets, and in what order, is its
// source's own business at run time, since an object keeps the order its
// literal wrote its keys in and has an optional property or not.
//
// What lowering settles is that the object can hold what a spread may give
// it. Every property of the source's type must be one of the literal's,
// with a type its value converts to: an object has exactly its type's
// properties in cakebear, where TypeScript lets a spread bring more. A
// dictionary takes a spread of one like it, or of an object whose
// properties are all values of its.

// conditionalForm takes apart p, a spread, when it is a conditional spread
// of literals: `...(c && { … })` or `...(c ? { … } : { … })`. els is nil
// for the first.
func conditionalForm(p *ast.Node) (test, then, els *ast.Node, ok bool) {
	e := ast.SkipParentheses(p.AsSpreadAssignment().Expression)
	switch {
	case e.Kind == ast.KindBinaryExpression && e.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken:
		test, then = e.AsBinaryExpression().Left, ast.SkipParentheses(e.AsBinaryExpression().Right)
	case e.Kind == ast.KindConditionalExpression:
		c := e.AsConditionalExpression()
		test, then, els = c.Condition, ast.SkipParentheses(c.WhenTrue), ast.SkipParentheses(c.WhenFalse)
	}
	literal := func(n *ast.Node) bool { return n == nil || n.Kind == ast.KindObjectLiteralExpression }
	return test, then, els, test != nil && literal(then) && literal(els)
}

// spreadSource reports whether n is the value a literal spreads, or what
// that value is chosen from: a branch of a conditional, an operand of `??`
// or `||`, or any of them in parentheses or under `!`.
func spreadSource(n *ast.Node) bool {
	for p := n.Parent; p != nil; n, p = p, p.Parent {
		switch p.Kind {
		case ast.KindSpreadAssignment:
			return p.Parent != nil && p.Parent.Kind == ast.KindObjectLiteralExpression
		case ast.KindParenthesizedExpression, ast.KindNonNullExpression:
		case ast.KindConditionalExpression:
			if p.AsConditionalExpression().Condition == n {
				return false
			}
		case ast.KindBinaryExpression:
			if op := p.AsBinaryExpression().OperatorToken.Kind; op != ast.KindQuestionQuestionToken && op != ast.KindBarBarToken {
				return false
			}
		default:
			return false
		}
	}
	return false
}

// spreadsValue reports whether props, a literal's, have a spread of a
// value among them, as opposed to a conditional spread of literals.
func spreadsValue(props []*ast.Node) bool {
	for _, p := range props {
		if p.Kind != ast.KindSpreadAssignment {
			continue
		}
		if _, _, _, ok := conditionalForm(p); !ok {
			return true
		}
	}
	return false
}

// spreadObject lowers n, a literal of type t, an object's or a
// dictionary's, with a spread of a value among props.
func (l *lowerer) spreadObject(n *ast.Node, t ir.Type, props []*ast.Node) ir.Expr {
	out := &ir.Spread{Typ: t, Span: l.span(n)}
	for _, p := range props {
		var step ir.SpreadStep
		var ok bool
		switch {
		case p.Kind != ast.KindSpreadAssignment:
			step, ok = l.spreadProperty(p, t)
		default:
			if _, _, _, conditional := conditionalForm(p); conditional {
				step, ok = l.spreadConditional(p, t)
			} else {
				step, ok = l.spreadSource(p, t)
			}
		}
		if !ok {
			return nil
		}
		out.Steps = append(out.Steps, step)
	}
	if t.Kind != ir.KindObject {
		return out
	}
	set := make([]bool, len(t.Shape.Fields))
	settle(out.Steps, set)
	for i, f := range t.Shape.Fields {
		if !set[i] && !f.Optional {
			// TypeScript knows more than a type says of what a spread
			// sets: that a test always holds, or which keys a value read
			// through a narrowing has.
			l.failf(n, "a literal whose spreads may leave out %s, a required property of %s, is not supported yet: write %s in the literal itself", f.Name, t.Shape, f.Name)
			return nil
		}
	}
	return out
}

// settle marks in set the fields steps set however they go, as ir's check
// of a Spread counts them: a property's, a field both branches of a
// conditional spread set, and a required property of a source that is
// neither null nor undefined.
func settle(steps []ir.SpreadStep, set []bool) {
	for _, s := range steps {
		switch {
		case s.Test != nil:
			then, els := make([]bool, len(set)), make([]bool, len(set))
			settle(s.Then, then)
			settle(s.Else, els)
			for i := range set {
				set[i] = set[i] || then[i] && els[i]
			}
		case s.Source == nil:
			set[s.Field] = true
		case s.Source.ExprType().Kind != ir.KindMaybe:
			for _, c := range s.Copies {
				if !s.Object.ExprType().Shape.Fields[c.From].Optional {
					set[c.To] = true
				}
			}
		}
	}
}

// spreadProperty lowers p, a property of a literal of type t, as a step.
func (l *lowerer) spreadProperty(p *ast.Node, t ir.Type) (ir.SpreadStep, bool) {
	if t.Kind == ir.KindDict {
		key, value, ok := l.dictEntry(p, t) // dict.go
		return ir.SpreadStep{Key: key, Value: value, Span: l.span(p)}, ok
	}
	f, ok := l.literalField(p, t.Shape)
	if !ok {
		return ir.SpreadStep{}, false
	}
	return l.fieldStep(p, f, t.Shape)
}

// fieldStep is f, a property a literal of shape sets, as a step.
func (l *lowerer) fieldStep(p *ast.Node, f ir.FieldInit, shape *ir.Shape) (ir.SpreadStep, bool) {
	slot := shape.Fields[f.Field]
	if f.Value = into(f.Value, slot.Type); !f.Value.ExprType().Equal(slot.Type) {
		l.failf(p, "%s can't be %s's property %s in a literal with a spread yet", aType(f.Value.ExprType()), shape, slot.Name)
		return ir.SpreadStep{}, false
	}
	return ir.SpreadStep{Field: f.Field, Value: f.Value, Span: f.Span}, true
}

// spreadConditional lowers p, a conditional spread of literals in a
// literal of type t with a spread of a value too: a step choosing between
// the properties of its two literals.
func (l *lowerer) spreadConditional(p *ast.Node, t ir.Type) (ir.SpreadStep, bool) {
	step := ir.SpreadStep{Span: l.span(p)}
	if t.Kind == ir.KindObject {
		item, ok := l.conditionalSpread(p, t.Shape) // spread.go
		if !ok {
			return step, false
		}
		step.Test = item.test
		for _, b := range []struct {
			fields []ir.FieldInit
			steps  *[]ir.SpreadStep
		}{{item.then, &step.Then}, {item.els, &step.Else}} {
			for _, f := range b.fields {
				s, ok := l.fieldStep(p, f, t.Shape)
				if !ok {
					return step, false
				}
				*b.steps = append(*b.steps, s)
			}
		}
		return step, true
	}
	test, then, els, _ := conditionalForm(p)
	if step.Test = l.truthy(test); step.Test == nil {
		return step, false
	}
	for _, b := range []struct {
		literal *ast.Node
		steps   *[]ir.SpreadStep
	}{{then, &step.Then}, {els, &step.Else}} {
		if b.literal == nil {
			continue
		}
		for _, q := range b.literal.AsObjectLiteralExpression().Properties.Nodes {
			if q.Kind == ast.KindSpreadAssignment {
				l.failf(q, "a spread inside a spread literal is not supported yet")
				return step, false
			}
			key, value, ok := l.dictEntry(q, t)
			if !ok {
				return step, false
			}
			*b.steps = append(*b.steps, ir.SpreadStep{Key: key, Value: value, Span: l.span(q)})
		}
	}
	return step, true
}

// spreadSource lowers p, `...v`, in a literal of type t: v held, and each
// property its type has copied into the literal's of that name.
func (l *lowerer) spreadSource(p *ast.Node, t ir.Type) (ir.SpreadStep, bool) {
	e := ast.SkipParentheses(p.AsSpreadAssignment().Expression)
	if in := e; in.Kind == ast.KindBinaryExpression && in.AsBinaryExpression().OperatorToken.Kind == ast.KindAmpersandAmpersandToken {
		// `c && v` is false where c is: nothing an object's type holds.
		l.failf(p, "a spread of `c && v` is not supported yet, but for a literal v: write ...(c ? v : undefined), which spreads nothing where c doesn't hold")
		return ir.SpreadStep{}, false
	}
	// exprOf: the slot the checker gives v is the literal's, which v
	// fills a property at a time, not whole.
	src := l.exprOf(e)
	if src == nil {
		return ir.SpreadStep{}, false
	}
	step := ir.SpreadStep{Source: src, Name: l.tempName("held"), Span: l.span(p)}
	st := elemOfMaybe(src.ExprType())
	object := func() ir.Expr {
		var v ir.Expr = &ir.Ident{Name: step.Name, Stable: true, Typ: src.ExprType(), Span: l.span(e)}
		if src.ExprType().Kind == ir.KindMaybe {
			v = &ir.Unwrap{Value: v, Typ: st, Span: l.span(e)} // read where it isn't empty
		}
		return v
	}
	step.Object = object()
	switch {
	case st.Kind == ir.KindDict:
		if !st.Equal(t) {
			l.failf(p, "a spread of %s into %s is not supported yet: a dictionary spreads into one of the same type", aType(st), aType(t))
			return step, false
		}
		return step, true
	case st.Kind == ir.KindUnion:
		l.failf(p, "a spread of %s is not supported yet: narrow it to one member first", aType(st))
		return step, false
	case st.Kind != ir.KindObject || st.Shape == nil || st.IsTuple():
		l.failf(p, "a spread of %s into an object literal is not supported yet: only an object or a dictionary spreads into one", aType(st))
		return step, false
	}
	for i, f := range st.Shape.Fields {
		to := 0
		var slot ir.Type
		switch {
		case t.Kind == ir.KindDict:
			slot = *t.Elem
		case t.Shape.Index(f.Name) >= 0:
			to = t.Shape.Index(f.Name)
			slot = t.Shape.Fields[to].Type
		default:
			l.failf(p, "a spread of %s into %s is not supported: it has a property the literal's type lacks, %s, and an object has exactly the properties of its type in cakebear, so list the properties to copy", aType(st), aType(t), f.Name)
			return step, false
		}
		value := l.copied(p, &ir.FieldGet{Object: object(), Field: i, Typ: f.Type, Span: l.span(e)}, slot)
		if value == nil {
			return step, false
		}
		step.Copies = append(step.Copies, ir.FieldCopy{From: i, To: to, Value: value})
	}
	return step, true
}

// copied is v, a property read from the source of the spread p, as a
// value of slot, or nil once it is refused.
//
// An optional property, copied where the literal's is required, is read as
// its value: TypeScript types `{ ...defaults, ...options }` by its
// defaults, though an option written `undefined` replaces one. Node carries
// on with the undefined; here that read stops the program, saying so, as
// any value used as the type TypeScript narrowed it to does (ir.Unwrap).
func (l *lowerer) copied(p *ast.Node, v *ir.FieldGet, slot ir.Type) ir.Expr {
	out := into(v, slot)
	if vt := v.Typ; vt.Kind == ir.KindMaybe && slot.Kind != ir.KindMaybe && slot.Kind != ir.KindUnknown {
		out = into(&ir.Unwrap{Value: v, Typ: *vt.Elem, Span: v.Span}, slot)
	}
	switch {
	case out.ExprType().Equal(slot):
		return out
	case slot.Kind == ir.KindUnknown:
		return l.boxInto(p, out, slot) // frozenflow.go
	}
	shape := v.Object.ExprType().Shape
	l.failf(p, "a spread of %s is not supported here yet: its property %s, %s, can't be %s", aType(ir.ObjectOf(shape)), shape.Fields[v.Field].Name, aType(v.Typ), aType(slot))
	return nil
}
