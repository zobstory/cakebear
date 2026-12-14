package lower

import (
	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// The race rule over S2's values (S2 plan, step 7). A frozen const is safe
// to share because no mutable name for any part of it can be made
// (frozen.go). Two flows made one, each through a value held as an `any`:
// an unknown, cast back to a type that isn't readonly, and a mixed union,
// whose members readonlyFlow didn't pair. Both are closed here.

// anyReadonly reports whether a value of type t is readonly anywhere: a
// ReadonlyArray, a readonly tuple or dictionary, or an object with a
// readonly property, itself or in what it holds. Every part of a frozen
// const is, so a value that isn't can be no name for one.
func (l *lowerer) anyReadonly(t *checker.Type, seen map[*checker.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	if seen == nil {
		seen = map[*checker.Type]bool{}
	}
	seen[t] = true
	c := l.checker
	if t.Flags()&checker.TypeFlagsUnion != 0 {
		for _, m := range t.Types() {
			if l.anyReadonly(m, seen) {
				return true
			}
		}
		return false
	}
	if checker.IsTupleType(t) {
		if t.TargetTupleType().IsReadonly() {
			return true
		}
		for _, elem := range c.GetTypeArguments(t) {
			if l.anyReadonly(elem, seen) {
				return true
			}
		}
		return false
	}
	switch l.typeFromTypeQuiet(t).Kind {
	case ir.KindArray:
		return l.isReadonlyArray(t) || l.anyReadonly(c.GetElementTypeOfArrayType(t), seen)
	case ir.KindDict:
		info := c.GetIndexInfosOfType(t)[0]
		return info.IsReadonly() || l.anyReadonly(info.ValueType(), seen)
	case ir.KindObject:
		for _, prop := range c.GetPropertiesOfType(t) {
			if c.IsReadonlySymbol(prop) || l.anyReadonly(c.GetTypeOfSymbol(prop), seen) {
				return true
			}
		}
	}
	return false
}

// aliasable reports whether a value of type t is, or holds, something a
// second name could change: an object, an array, a dictionary, or a mixed
// union, which may be one, in whatever holds it.
func aliasable(t ir.Type) bool {
	switch {
	case t.Mixed != nil, t.Kind == ir.KindArray:
		return true
	case t.Kind == ir.KindMaybe, t.Kind == ir.KindPromise:
		return t.Elem != nil && aliasable(*t.Elem)
	}
	return holdsObject(t, nil)
}

// readonlyAsUnknown refuses, at n, the value v going into an unknown where
// it is readonly anywhere, and reports whether it did. An unknown is cast
// back by what the value is, to any type that fits it, a mutable one
// included: `(u as string[]).push(…)` would change a frozen const's array
// under the handlers reading it.
func (l *lowerer) readonlyAsUnknown(n *ast.Node, v ir.Expr) bool {
	if !aliasable(v.ExprType()) {
		return false
	}
	n = ast.SkipParentheses(n)
	if !l.anyReadonly(l.checker.GetTypeAtLocation(n), nil) {
		return false
	}
	l.failf(n, "%s as an unknown is not supported: it is readonly, and an unknown can be cast back to a type that isn't, "+
		"so something frozen could be changed through it. Give the slot the value's own type, or pass on a copy or the parts it needs",
		withArticle(l.checker.TypeToString(l.checker.GetTypeAtLocation(n))))
	return true
}

// box is v, the value of n, as a bare unknown holds it, whatever n's slot:
// nothing readonly, which a cast could make mutable again.
func (l *lowerer) box(n *ast.Node, v ir.Expr) ir.Expr {
	if v == nil || l.readonlyAsUnknown(n, v) {
		return nil // refused here, or where it was lowered
	}
	return l.boxValue(n, v)
}

// boxInto is v, the value of n, as slot holds it, an unknown or a mixed
// union. A mixed union's members have types, which readonlyFlow holds a
// readonly value to, so only an unknown's box is checked.
func (l *lowerer) boxInto(n *ast.Node, v ir.Expr, slot ir.Type) ir.Expr {
	if v == nil || slot.Mixed == nil {
		return l.box(n, v)
	}
	return l.boxValue(n, v)
}

// unknownFlow is readonlyFlow into an unknown, at any depth of a slot: an
// element of an unknown[], a function's result. What box refuses of a
// value itself, this refuses of one held in another.
func (l *lowerer) unknownFlow(src *checker.Type) string {
	if !l.anyReadonly(src, nil) {
		return ""
	}
	return l.checker.TypeToString(src) + " is readonly, and an unknown can be cast back to a type that isn't"
}

// mixedFlow is readonlyFlow where src or dst is a mixed union: each thing
// src may be is held to each thing dst may be that is of its type, the one
// it may be the same object as. ok is false when neither is one.
func (l *lowerer) mixedFlow(src, dst *checker.Type, seen map[[2]*checker.Type]bool) (why string, ok bool) {
	if l.typeFromTypeQuiet(src).Mixed == nil && l.typeFromTypeQuiet(dst).Mixed == nil {
		return "", false
	}
	for _, s := range constituents(src) {
		st := l.typeFromTypeQuiet(s)
		if !aliasable(st) {
			continue
		}
		for _, d := range constituents(dst) {
			if dt := l.typeFromTypeQuiet(d); dt.Kind != st.Kind || !st.Equal(dt) {
				continue
			}
			if why := l.readonlyFlow(s, d, seen); why != "" {
				return why, true
			}
		}
	}
	return "", true
}

// constituents are the types a value of t may be: a union's members, but
// null and undefined, or t itself.
func constituents(t *checker.Type) []*checker.Type {
	if t.Flags()&checker.TypeFlagsUnion == 0 {
		return []*checker.Type{t}
	}
	var out []*checker.Type
	for _, m := range t.Types() {
		if m.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) == 0 {
			out = append(out, m)
		}
	}
	return out
}

// freshFunc says why the function the initialiser n gives a frozen const
// is one the race rule can't see into, or returns "": it is written there,
// or it names a function declaration or a const bound to a literal, each
// of which the rule's summary covers (racetable.go).
func (l *lowerer) freshFunc(n *ast.Node) string {
	switch n.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return ""
	case ast.KindIdentifier:
		return l.freshFuncNamed(n, l.checker.GetSymbolAtLocation(n))
	}
	return "it holds a function from a " + describeKind(n.Kind) + ", which cakebear can't see into; write the function there, or name one declared with `function`"
}

// freshFuncNamed is freshFunc of the name n, whose symbol is sym.
func (l *lowerer) freshFuncNamed(n *ast.Node, sym *ast.Symbol) string {
	if sym = l.p.resolve(sym); sym != nil && seenInto(sym.ValueDeclaration()) {
		return ""
	}
	return "it holds the function `" + n.Text() + "`, which cakebear can't see into; declare it with `function`, or as a const bound to an arrow function"
}

// seenInto reports whether decl declares a function the race rule sees
// into: a function declaration, or a const bound to a function literal.
func seenInto(decl *ast.Node) bool {
	if decl == nil {
		return false
	}
	if decl.Kind == ast.KindFunctionDeclaration {
		return true
	}
	if decl.Kind != ast.KindVariableDeclaration || !isConstDecl(decl) {
		return false
	}
	init := decl.AsVariableDeclaration().Initializer
	return init != nil && (init.Kind == ast.KindArrowFunction || init.Kind == ast.KindFunctionExpression)
}
