package lower

import (
	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Casts (S1 plan D4): `e satisfies T` changes nothing; `e as unknown`
// boxes e; `u as T` of an unknown is the checked cast, a decoder made for
// T (backend/emit_decode.go), which throws a TypeError naming the path where
// u doesn't fit. Node erases every cast and carries on: an accepted
// difference. So does the `any` of JSON.parse or res.json() filling a slot
// of a data type, `const r: T = JSON.parse(s)` (decodeAny). A cast between
// two held types is castHeld's (intersection.go).

// cast lowers `e as T`, `<T>e` and `e satisfies T`.
func (l *lowerer) cast(n *ast.Node) ir.Expr {
	// Not held to a slot (fit): the checker gives a cast's operand the
	// cast's type for one, through parentheses too, and the cast is what
	// takes it there.
	v := l.exprOf(ast.SkipParentheses(n.Expression()))
	if v == nil {
		return nil
	}
	if n.Kind == ast.KindSatisfiesExpression {
		return v // a check of the checker's, and nothing at run time
	}
	target := l.typeOf(n)
	switch {
	case target == ir.Invalid:
		l.failf(n, "a cast to a type the backend cannot represent yet%s", l.reason())
		return nil
	case target.Kind == ir.KindUnknown && target.Mixed == nil:
		return l.box(n.Expression(), v)
	case target.Mixed != nil && target.Mixed.Holds(v.ExprType()):
		src, dst := l.checker.GetTypeAtLocation(n.Expression()), l.checker.GetTypeAtLocation(n)
		if why := l.readonlyFlow(src, dst, nil); why != "" {
			l.failReadonlyFlow(n, src, dst, why)
			return nil
		}
		return into(v, target) // a member, or a union of some: as it is
	case target.Mixed != nil && v.ExprType().Kind != ir.KindUnknown:
		l.failf(n, "a cast of %s to %s, which it is no member of, is not supported", aType(v.ExprType()), target)
		return nil
	case v.ExprType().Kind == ir.KindUnknown:
		if why := ir.Decodable(target); why != "" {
			l.failf(n, "a cast to %s, which holds %s, is not supported: cakebear checks a cast, and can't check that", l.checker.TypeToString(l.checker.GetTypeAtLocation(n)), why)
			return nil
		}
		return &ir.Decode{Value: v, Typ: target, Cast: l.checker.TypeToString(l.checker.GetTypeAtLocation(n)), Span: l.span(n)}
	}
	return l.castHeld(n, v, target) // intersection.go
}

// decodeAny is v, the unknown of an expression TypeScript types `any`
// (JSON.parse, res.json(), an element of an unknown narrowed to an array),
// decoded into the data type of the slot n fills, as a cast to it is; v as
// it is for any other value or slot.
func (l *lowerer) decodeAny(n *ast.Node, v ir.Expr) ir.Expr {
	if v.ExprType().Kind != ir.KindUnknown || l.checker.GetTypeAtLocation(n).Flags()&checker.TypeFlagsAny == 0 {
		return v
	}
	slot := l.slotType(n)
	if slot == ir.Invalid || slot.Kind == ir.KindUnknown && slot.Mixed == nil || ir.Decodable(slot) != "" {
		return v
	}
	return &ir.Decode{Value: v, Typ: slot, Cast: l.checker.TypeToString(l.contextualType(n)), Span: l.span(n)}
}

// jsonSlot reports whether n, whose own type is any, fills a slot it can
// be lowered into: an unknown's, or a data type's, which a checked cast
// decodes it into; or none, as a statement of its own, whose value is
// dropped. An await's operand takes its slot from the await.
func (l *lowerer) jsonSlot(n *ast.Node) bool {
	for p := n; ; p = p.Parent {
		if p.Parent != nil && p.Parent.Kind == ast.KindExpressionStatement {
			return true // JSON.parse(s) for its throw alone
		}
		if l.allElement(p) {
			return true // decoded as it is bound (promise.go)
		}
		if ct := l.contextualType(p); ct != nil {
			if ct.Flags()&checker.TypeFlagsUnknown != 0 {
				return true
			}
			t := l.slotOf(ct)
			return t != ir.Invalid && ir.Decodable(t) == ""
		}
		if p.Parent == nil || p.Parent.Kind != ast.KindAwaitExpression && p.Parent.Kind != ast.KindParenthesizedExpression {
			return false
		}
	}
}
