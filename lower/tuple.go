package lower

import (
	"strconv"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Tuples and array destructuring (S2 plan D6, s2-node R15–R19).
//
// A tuple whose elements are of one type, `[number, number]`, is the array
// of them, in every respect. A tuple of differing types, `[string, number]`,
// is a value of a tuple shape (ir/tuple.go): an array literal filling its
// slot makes one, `t[0]` by a literal index reads it, `t.length` is its
// length, and it prints and serialises as the array Node has. Nothing
// writes one: an element's write, and every array method, is refused.
// `as const` freezes nothing in Node (R16), and here types an array literal
// as the tuple its elements are.
//
// An array pattern, `[a, b = d, , ...rest]`, reads its source by position,
// in order: an array's elements as `xs[i]` reads them, undefined past the
// end where TypeScript types the name so and a panic there otherwise (M4
// D8), and a tuple's by its fields. A default applies to undefined only,
// and a rest element is the array from its position on.

// tupleType maps a tuple type onto the IR: the array of its elements' type
// where they share one, and a tuple shape otherwise.
func (l *lowerer) tupleType(t *checker.Type) ir.Type {
	for _, f := range t.TargetTupleType().ElementFlags() {
		if f&checker.ElementFlagsRequired == 0 {
			l.because("a tuple with an optional or a rest element is not supported yet")
			return ir.Invalid
		}
	}
	args := l.checker.GetTypeArguments(t)
	if len(args) == 0 {
		l.because("an empty tuple is not supported")
		return ir.Invalid
	}
	elems := make([]ir.Type, len(args))
	same := true
	for i, a := range args {
		elems[i] = l.typeFromType(a)
		if !storable(elems[i]) {
			if l.why == "" {
				l.explain("element " + strconv.Itoa(i) + " of the tuple has a type the backend cannot represent yet")
			} else {
				l.explain("element " + strconv.Itoa(i) + " of the tuple: " + l.why)
			}
			return ir.Invalid
		}
		same = same && elems[i].Equal(elems[0])
	}
	if same {
		return ir.ArrayOf(elems[0])
	}
	return ir.ObjectOf(l.p.shapes.InternTuple(elems))
}

// tupleLit lowers an array literal whose type is t, a tuple of differing
// types: each element into its position, evaluated in source order.
func (l *lowerer) tupleLit(n *ast.Node, t ir.Type) ir.Expr {
	shape := t.Shape
	elems := n.AsArrayLiteralExpression().Elements.Nodes
	for _, e := range elems {
		if e.Kind == ast.KindSpreadElement || e.Kind == ast.KindOmittedExpression {
			l.failf(e, "a spread or a hole in a tuple's literal is not supported yet")
			return nil
		}
	}
	if len(elems) != len(shape.Fields) {
		l.failf(n, "an array literal of %d element(s) can't be %s", len(elems), aType(t))
		return nil
	}
	out := &ir.ObjectLit{Typ: t, Span: l.span(n)}
	for i, e := range elems {
		field := shape.At(i)
		v := l.fitField(e, l.exprOf(e), shape.Fields[field].Type)
		if v == nil {
			return nil
		}
		out.Fields = append(out.Fields, ir.FieldInit{Field: field, Value: v, Span: l.span(e)})
	}
	return out
}

// tupleGet lowers `t[0]`, an element of a tuple of differing types, which
// only a literal index can read: any other would be a value of a union.
func (l *lowerer) tupleGet(n *ast.Node, access *ast.ElementAccessExpression) ir.Expr {
	if access.QuestionDotToken != nil && l.held[access.Expression] == nil {
		l.failf(n, "optional chaining reached an element read without its receiver held, a bug in lowering")
		return nil
	}
	shape := l.typeOf(access.Expression).Shape
	index := ast.SkipParentheses(access.ArgumentExpression)
	i, err := strconv.Atoi(index.Text())
	if index.Kind != ast.KindNumericLiteral || err != nil || i < 0 || i >= len(shape.Fields) {
		l.failf(access.ArgumentExpression, "an element of %s is read by a literal index, as in `t[0]`: its elements have different types", shape)
		return nil
	}
	recv := l.expr(access.Expression)
	if recv == nil {
		return nil
	}
	field := shape.At(i)
	get := &ir.FieldGet{Object: recv, Field: field, Typ: shape.Fields[field].Type, Span: l.elementCaret(l.span(n), n)}
	return narrowed(get, l.typeOf(n), l.span(n))
}

// tupleMember lowers `t.length` of a tuple of differing types, and refuses
// its other members: ok reports whether n was a member of one.
func (l *lowerer) tupleMember(n *ast.Node) (ir.Expr, bool) {
	access := n.AsPropertyAccessExpression()
	t := l.typeOf(access.Expression)
	if !t.IsTuple() {
		return nil, false
	}
	name := access.Name().Text()
	if name != "length" {
		l.failf(n, "%s of %s is not supported yet: its elements have different types, so it has only its length and its elements by a literal index", name, t)
		return nil, true
	}
	if access.Expression.Kind != ast.KindIdentifier {
		l.failf(n, "the length of a tuple is supported only on a name yet")
		return nil, true
	}
	return &ir.NumberLit{Value: float64(len(t.Shape.Fields)), Span: l.span(n)}, true
}

// holdsTuple reports whether a value of type t is, or holds, a tuple of
// differing types.
func holdsTuple(t ir.Type, seen map[*ir.Shape]bool) bool {
	switch t.Kind {
	case ir.KindArray, ir.KindMaybe, ir.KindDict:
		return t.Elem != nil && holdsTuple(*t.Elem, seen)
	case ir.KindObject:
		if t.Shape == nil || seen[t.Shape] {
			return false
		}
		if t.Shape.Tuple {
			return true
		}
		if seen == nil {
			seen = map[*ir.Shape]bool{}
		}
		seen[t.Shape] = true
		for _, f := range t.Shape.Fields {
			if holdsTuple(f.Type, seen) {
				return true
			}
		}
	}
	return false
}

// bindArray declares each name of an array binding pattern, reading it from
// source, an array or a tuple that reads the same each time. It returns nil
// once it has refused something.
func (l *lowerer) bindArray(pattern *ast.Node, source ir.Expr, mutable bool) []ir.Stmt {
	t := source.ExprType()
	if t.Kind != ir.KindArray && !t.IsTuple() {
		l.failf(pattern, "array destructuring of %s is not supported yet; only of an array or a tuple", aType(t))
		return nil
	}
	out := []ir.Stmt{}
	for i, e := range pattern.AsBindingPattern().Elements.Nodes {
		if e.Kind == ast.KindOmittedExpression || e.Name() == nil {
			continue // a hole, `[a, , c]`
		}
		el := e.AsBindingElement()
		name := el.Name()
		var value ir.Expr
		if el.DotDotDotToken != nil {
			if value = l.restOf(e, source, i); value == nil {
				return nil
			}
		} else {
			use := ir.Invalid
			if name.Kind == ast.KindIdentifier {
				use = l.typeOf(name)
			}
			if value = l.elementAt(e, source, i, use, el.Initializer != nil); value == nil {
				return nil
			}
			if k := value.ExprType().Kind; el.Initializer != nil && (k == ir.KindMaybe || k == ir.KindUnknown) {
				// `[a = d]`: d where the element is undefined. The element
				// is read once, into a binding the default reads again.
				if want := l.typeOf(e); k == ir.KindMaybe && want.Kind != ir.KindInvalid && !bare(want).Equal(*value.ExprType().Elem) {
					// `const [a, b = 4] = [o]`: TypeScript types b by its
					// default alone, past the end of the literal's tuple.
					l.failf(e, "a default of another type than the array's elements, for a position past its literal's end, is not supported yet")
					return nil
				}
				held := &ir.VarDecl{Name: l.tempName("element"), Type: value.ExprType(), Init: value, Span: l.span(e)}
				out = append(out, held)
				read := &ir.Ident{Name: held.Name, Stable: true, Typ: held.Type, Span: held.Span}
				if value = l.defaulted(read, el.Initializer, l.typeOf(e)); value == nil {
					return nil
				}
			}
		}
		if name.Kind == ast.KindIdentifier {
			out = append(out, &ir.VarDecl{Name: name.Text(), Type: value.ExprType(), Init: value, Mutable: mutable, Span: l.span(e)})
			continue
		}
		// A nested pattern reads its value once per name: hold it.
		held := &ir.VarDecl{Name: l.tempName("destructured"), Type: value.ExprType(), Init: value, Span: l.span(e)}
		nested := l.bindPattern(name, &ir.Ident{Name: held.Name, Stable: true, Typ: held.Type, Span: held.Span}, mutable)
		if nested == nil {
			return nil
		}
		out = append(append(out, held), nested...)
	}
	return out
}

// elementAt reads position i of source for at, a pattern's element or an
// assignment's target, whose own type is use. An array's element may be
// undefined where maybe says a default follows, where use admits it, and
// where the array holds undefined itself.
func (l *lowerer) elementAt(at *ast.Node, source ir.Expr, i int, use ir.Type, maybe bool) ir.Expr {
	t := source.ExprType()
	if t.IsTuple() {
		if i >= len(t.Shape.Fields) {
			l.invalidf(at, "%s has no element %d", t, i)
			return nil
		}
		field := t.Shape.At(i)
		return &ir.FieldGet{Object: source, Field: field, Typ: t.Shape.Fields[field].Type, Span: l.span(at)}
	}
	elem := *t.Elem
	index := &ir.NumberLit{Value: float64(i), Span: l.span(at)}
	if !maybe && elem.Kind != ir.KindMaybe && elem.Kind != ir.KindUnknown && !use.Equal(ir.MaybeOf(elem)) {
		return &ir.IndexGet{Array: source, Index: index, Typ: elem, Span: l.span(at)}
	}
	return &ir.IndexGet{Array: source, Index: index, Typ: ir.OrUndefined(elem), OrUndefined: true, Span: l.span(at)}
}

// restOf is `...rest` at position i of a pattern over source: a new array
// of the elements from i on, which only an array has.
func (l *lowerer) restOf(e *ast.Node, source ir.Expr, i int) ir.Expr {
	t := source.ExprType()
	switch {
	case t.IsTuple():
		l.failf(e, "a rest element over %s is not supported yet: its elements have different types", t)
		return nil
	case e.AsBindingElement().Initializer != nil:
		l.invalidf(e, "a rest element with a default")
		return nil
	}
	from := &ir.NumberLit{Value: float64(i), Span: l.span(e)}
	return &ir.ArrayOp{Method: ir.ArraySlice, Array: source, Args: []ir.Expr{from}, Typ: t, Span: l.span(e)}
}

// destructuringAssign lowers `[a, b] = value;`, and reports whether bin was
// an assignment to an array pattern. The value is built whole, then its
// elements are assigned left to right, so `[a, b] = [b, a]` swaps (R19).
func (l *lowerer) destructuringAssign(stmt *ast.Node, bin *ast.BinaryExpression) ([]ir.Stmt, bool) {
	left := ast.SkipParentheses(bin.Left)
	if left.Kind != ast.KindArrayLiteralExpression {
		return nil, false
	}
	value := l.exprOf(bin.Right)
	if value == nil {
		return nil, true
	}
	t := value.ExprType()
	if t.Kind != ir.KindArray && !t.IsTuple() {
		l.failf(bin.Right, "array destructuring of %s is not supported yet; only of an array or a tuple", aType(t))
		return nil, true
	}
	held := &ir.VarDecl{Name: l.tempName("destructured"), Type: t, Init: value, Span: l.span(stmt)}
	source := &ir.Ident{Name: held.Name, Stable: true, Typ: t, Span: held.Span}
	if stmt.Parent != nil && stmt.Parent.Kind == ast.KindSourceFile {
		source.Module = string(l.file.FileName())
	}
	out := []ir.Stmt{held}
	for i, e := range left.AsArrayLiteralExpression().Elements.Nodes {
		switch e.Kind {
		case ast.KindOmittedExpression:
			continue
		case ast.KindIdentifier:
		case ast.KindSpreadElement:
			l.failf(e, "a rest element in a destructuring assignment is not supported yet")
			return nil, true
		case ast.KindBinaryExpression:
			l.failf(e, "a default in a destructuring assignment is not supported yet")
			return nil, true
		default:
			l.failf(e, "a destructuring assignment to anything but a variable is not supported yet")
			return nil, true
		}
		want := l.typeOf(e)
		v := l.fitField(e, l.elementAt(e, source, i, want, false), want)
		if v == nil {
			return nil, true
		}
		name, module := l.ref(e)
		out = append(out, &ir.Assign{Name: name, Module: module, Value: v, Span: l.span(e)})
	}
	return out, true
}

// entriesOf lowers `Object.entries(d)` as a value, and `Object.fromEntries`
// of an array of such pairs (R15, R7).
func (l *lowerer) entriesOf(n *ast.Node, name string, arg *ast.Node) ir.Expr {
	if name == "entries" {
		d := l.expr(arg)
		if d == nil {
			return nil
		}
		t := d.ExprType()
		if t.Kind != ir.KindDict {
			l.failf(arg, "Object.entries of %s is not supported yet; only of a dictionary", aType(t))
			return nil
		}
		return &ir.Entries{Dict: d, Typ: ir.ArrayOf(l.p.shapes.PairOf(*t.Elem)), Span: l.span(n)}
	}
	pairs := l.exprOf(arg)
	if pairs == nil {
		return nil
	}
	t := pairs.ExprType()
	if t.Kind == ir.KindArray && t.Elem != nil {
		// By its first overload, of pairs: the other takes any arrays, and
		// gives an any.
		if elem, ok := ir.PairElem(*t.Elem); ok && l.typeOf(n).Kind == ir.KindDict {
			return &ir.FromEntries{Pairs: pairs, Typ: ir.DictOf(elem), Span: l.span(n)}
		}
	}
	l.failf(arg, "Object.fromEntries of %s is not supported yet; only of an array of pairs of a string key and a value", aType(t))
	return nil
}

// tupleReadonly is deepReadonly for t, a tuple type: what could be changed
// through a value of it. A tuple of one element type is an array, which an
// element's write changes unless the tuple is readonly; one of differing
// types is held to the same, though nothing writes it yet.
func (l *lowerer) tupleReadonly(t *checker.Type, seen map[*checker.Type]bool) string {
	if !t.TargetTupleType().IsReadonly() {
		text := l.checker.TypeToString(t)
		return withArticle(text) + " is mutable; write `readonly " + text + "`"
	}
	for _, elem := range l.checker.GetTypeArguments(t) {
		if why := l.deepReadonly(elem, seen); why != "" {
			return why
		}
	}
	return ""
}

// tupleFlow is readonlyFlow where src, dst or both are tuple types, which
// the IR holds as one kind: a readonly one into a mutable slot, and each
// element into the slot's at its position, or into an array's element.
func (l *lowerer) tupleFlow(src, dst *checker.Type, seen map[[2]*checker.Type]bool) string {
	c := l.checker
	readonly := func(t *checker.Type) bool {
		if checker.IsTupleType(t) {
			return t.TargetTupleType().IsReadonly()
		}
		return l.isReadonlyArray(t)
	}
	if readonly(src) && !readonly(dst) {
		return c.TypeToString(src) + " is readonly, and " + c.TypeToString(dst) + " is not"
	}
	elems := func(t *checker.Type, n int) []*checker.Type {
		if checker.IsTupleType(t) {
			return c.GetTypeArguments(t)
		}
		out := make([]*checker.Type, n)
		for i := range out {
			out[i] = c.GetElementTypeOfArrayType(t)
		}
		return out
	}
	n := max(len(elems(src, 0)), len(elems(dst, 0)))
	ss, ds := elems(src, n), elems(dst, n)
	for i := 0; i < len(ss) && i < len(ds); i++ {
		if why := l.readonlyFlow(ss[i], ds[i], seen); why != "" {
			return why
		}
	}
	return ""
}

// bare is t without its maybe.
func bare(t ir.Type) ir.Type {
	if t.Kind == ir.KindMaybe && t.Elem != nil {
		return *t.Elem
	}
	return t
}
