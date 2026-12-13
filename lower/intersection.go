package lower

import (
	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Intersections and casts between held types (S2 plan D8, D11).
//
// An intersection of the program's own object types is one object (s2-node
// R33): the shape with the properties the checker gives the whole, so
// `Named & Aged` and an interface declaring both are one shape. A brand,
// `string & { readonly __brand: "UserId" }`, is its primitive (R37): the
// property is the checker's alone, and nothing has it at run time.
// cakebear's own extension types are brands too, taken before this
// (types.BrandOf), since theirs choose a Go type.

// intersectionType maps an intersection onto the type that holds it, or
// returns ir.Invalid with l.why saying what about it isn't held.
func (l *lowerer) intersectionType(t *checker.Type) ir.Type {
	const primitive = checker.TypeFlagsNumberLike | checker.TypeFlagsStringLike | checker.TypeFlagsBooleanLike
	var branded *checker.Type
	for _, m := range t.Types() {
		switch {
		case m.Flags()&primitive != 0:
			branded = m
		case m.Flags()&checker.TypeFlagsObject == 0:
			l.because("an intersection with " + l.checker.TypeToString(m) + " is not supported yet; only of object types, or of a primitive and the object types that brand it")
			return ir.Invalid
		}
	}
	if branded != nil {
		return l.typeFromType(branded)
	}
	for _, m := range t.Types() {
		if mt := l.typeFromType(m); mt.Kind != ir.KindObject || mt.IsTuple() {
			if mt != ir.Invalid {
				l.because("an intersection with " + aType(mt) + " is not supported yet; only of object types")
			}
			return ir.Invalid
		}
	}
	return l.objectType(t)
}

// brandProperty refuses a read of a brand's own property, `id.__brand`, and
// reports whether n was one: the checker has it, and no value does.
func (l *lowerer) brandProperty(n *ast.Node) bool {
	access := n.AsPropertyAccessExpression()
	if t := l.checker.GetTypeAtLocation(access.Expression); !t.IsIntersection() || !ir.IsPrimitive(l.typeFromType(t)) {
		return false
	}
	if onlyInBundledLib(l.checker.GetSymbolAtLocation(access.Name()), "") {
		return false
	}
	l.failf(access.Name(), "%s is a brand's property, which only TypeScript sees: the value is its primitive, and has no such property when the program runs", access.Name().Text())
	return true
}

// castHeld lowers `v as T` between two types cakebear holds (D11), n the
// cast and target T. Node erases every cast (R38), and so is one erased
// here wherever the value can't be anything but a T: it is one already,
// under another name; it is a member of the union T; or T only adds null
// or undefined. One that drops null or undefined is `v!`, checked as that
// is (M5 D4). One from a union to a member, or to fewer members, is
// checked: a TypeError where the value is another member, where Node
// carries on with it (an accepted difference, as S1's cast of an unknown
// is). A cast between differing shapes stays refused: an object has
// exactly the fields of its type.
func (l *lowerer) castHeld(n *ast.Node, v ir.Expr, target ir.Type) ir.Expr {
	inner := n.Expression()
	src, dst := l.checker.GetTypeAtLocation(inner), l.checker.GetTypeAtLocation(n)
	// A cast is a flow like any other: no mutable name for what is frozen.
	// It is the one flow TypeScript lets drop an array's readonly.
	if why := l.readonlyFlow(src, dst, nil); why != "" {
		l.failReadonlyFlow(n, src, dst, why)
		return nil
	}
	from := v.ExprType()
	if from.Equal(target) {
		return v // `"a" as Mode`, `a as SameShape`: the value is the type already
	}
	span := l.span(n)
	if from.Kind == ir.KindMaybe && target.Kind != ir.KindMaybe {
		v = &ir.Unwrap{Value: v, Typ: *from.Elem, Asserted: true, Span: span}
		if from = *from.Elem; from.Equal(target) {
			return v
		}
	}
	if w := into(v, target); w.ExprType().Equal(target) {
		return w
	}
	if u, to := elemOfMaybe(from), elemOfMaybe(target); u.Kind == ir.KindUnion && !u.Equal(to) && u.Union.Holds(to) {
		if from.Kind != ir.KindMaybe {
			// `u as Member | undefined`: checked as the member, then held as the maybe.
			return into(&ir.Narrow{Value: v, Typ: to, Cast: l.checker.TypeToString(dst), Span: span}, target)
		}
		return &ir.Narrow{Value: v, Typ: target, Cast: l.checker.TypeToString(dst), Span: span}
	}
	l.failf(n, "a cast from %s to %s is not supported yet: cakebear erases a cast only where the value is that type already, and checks one from an unknown or from a union to its member; between differing types the value would have to change", aType(v.ExprType()), aType(target))
	return nil
}
