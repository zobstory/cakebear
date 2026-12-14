package lower

import (
	"slices"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/internal/jsnum"
	"github.com/zobstory/cakebear/ir"
)

// Unions of objects (S2 plan D7). A union of object types is an ir.Union
// of their shapes; a value of it is one member's object, held as it is.
// A member, or a union of fewer members, going into the union's slot is
// widened (into), and a read of a binding or a property the checker has
// narrowed is narrowed as it narrowed it (narrowed, maybe.go): by a tag's
// literal with `===`, `!==` or `switch`, by `"k" in u`, or by a boolean
// tag's truthiness. Lowering takes the checker's word for all of them, so
// it has no rule of its own for which test narrows what.
//
// The IR holds a literal type as its base type, so members that differ
// only in a tag's literal, `{ kind: "a"; n: number } | { kind: "b"; n:
// number }`, are one shape, and a union of them is that shape alone: the
// tag is a string compared as any other.

// objectUnion is the type of a union whose members are the object types
// members, of the shapes given, one for each: the one shape if they are all
// the same, else the union of them.
func (l *lowerer) objectUnion(name string, members []*checker.Type, shapes []*ir.Shape) ir.Type {
	distinct := slices.Clone(shapes)
	slices.SortFunc(distinct, func(a, b *ir.Shape) int { return a.ID - b.ID })
	distinct = slices.Compact(distinct)
	if len(distinct) == 1 {
		return ir.ObjectOf(distinct[0])
	}
	tag, cases := l.tagOf(members, shapes)
	return ir.UnionOf(l.p.shapes.InternUnion(name, distinct, tag, cases))
}

// tagOf finds a union's tag: the first property that every member
// requires, with literal types, no literal of which is in two members of
// different shapes. Its cases say which shape each literal means, which is
// what a checked cast decodes by (cast.go). A union with none has the tag
// "".
func (l *lowerer) tagOf(members []*checker.Type, shapes []*ir.Shape) (string, []ir.UnionCase) {
	c := l.checker
next:
	for _, prop := range c.GetPropertiesOfType(members[0]) {
		var cases []ir.UnionCase
		for i, m := range members {
			p := c.GetPropertyOfType(m, prop.Name())
			if p == nil || p.Flags()&ast.SymbolFlagsOptional != 0 {
				continue next
			}
			values, ok := literalValues(c.GetTypeOfSymbol(p))
			if !ok {
				continue next
			}
			for _, v := range values {
				at := slices.IndexFunc(cases, func(c ir.UnionCase) bool { return c.Value == v })
				switch {
				case at < 0:
					cases = append(cases, ir.UnionCase{Value: v, Shape: shapes[i]})
				case cases[at].Shape != shapes[i]:
					continue next
				}
			}
		}
		return prop.Name(), cases
	}
	return "", nil
}

// literalValues are the values of t, a string, number or boolean literal
// type or a union of them, and ok is false for any other type.
func literalValues(t *checker.Type) ([]any, bool) {
	if t.Flags()&checker.TypeFlagsUnion != 0 {
		var all []any
		for _, m := range t.Types() {
			vs, ok := literalValues(m)
			if !ok {
				return nil, false
			}
			all = append(all, vs...)
		}
		return all, len(all) > 0
	}
	if t.Flags()&(checker.TypeFlagsStringLiteral|checker.TypeFlagsNumberLiteral|checker.TypeFlagsBooleanLiteral) == 0 {
		return nil, false
	}
	switch v := t.AsLiteralType().Value().(type) {
	case string:
		return []any{v}, true
	case jsnum.Number:
		return []any{float64(v)}, true
	case bool:
		return []any{v}, true
	}
	return nil, false
}

// storedUnion is the union the binding n names is declared as, when it is
// one: a use's own type is what the checks before it narrowed it to.
func (l *lowerer) storedUnion(n *ast.Node) (ir.Type, bool) {
	sym := l.p.resolve(l.valueSymbol(n))
	if sym == nil {
		return ir.Invalid, false
	}
	if t := l.typeFromType(l.checker.GetTypeOfSymbol(sym)); t.Kind == ir.KindUnion {
		return t, true
	}
	return ir.Invalid, false
}

// narrowedRead is narrowed for a read of the binding n names. One the
// checker has narrowed to never, every member ruled out, is refused: it
// has no type to be a value of.
func (l *lowerer) narrowedRead(n *ast.Node, read ir.Expr, use ir.Type) ir.Expr {
	if elemOfMaybe(read.ExprType()).Kind == ir.KindUnion && l.checker.GetTypeAtLocation(n).Flags()&checker.TypeFlagsNever != 0 {
		l.failf(n, "%s is narrowed to never here, every member of %s ruled out, and a value of no type is not supported yet: throw an Error in its place", n.Text(), elemOfMaybe(read.ExprType()))
		return nil
	}
	return narrowed(read, use, l.span(n))
}

// narrowedUnion is a read of a union, or of a maybe of one, as the checker
// narrowed its use: to a member, or to a union of fewer. ok is false when
// read is neither, or use is nothing it holds.
func narrowedUnion(read ir.Expr, use ir.Type, span ir.Span) (ir.Expr, bool) {
	t := read.ExprType()
	switch {
	case t.Kind == ir.KindUnion && !use.Equal(t) && t.Union.Holds(use):
		return &ir.Narrow{Value: read, Typ: use, Span: span}, true
	case t.Kind != ir.KindMaybe || t.Elem.Kind != ir.KindUnion || use.Equal(*t.Elem):
		return nil, false // the whole union is the maybe's own read, which a test sees under (tested)
	case t.Elem.Union.Holds(use):
		return &ir.Narrow{Value: &ir.Unwrap{Value: read, Typ: *t.Elem, Span: span}, Typ: use, Span: span}, true
	case use.Kind == ir.KindMaybe && !use.Equal(t) && t.Elem.Union.Holds(*use.Elem):
		return &ir.Narrow{Value: read, Typ: use, Span: span}, true
	}
	return nil, false
}

// widenedInto is v as a value of t, a union or a maybe of one, when v is a
// member of it or a union of some of its members, or a maybe of one going
// into a maybe's slot, and v otherwise.
func widenedInto(v ir.Expr, t ir.Type) ir.Expr {
	u := elemOfMaybe(t)
	if u.Kind != ir.KindUnion {
		return v
	}
	switch vt := v.ExprType(); {
	case !vt.Equal(u) && u.Union.Holds(vt):
		return &ir.Widen{Value: v, Typ: u, Span: v.ExprSpan()}
	case vt.Kind == ir.KindMaybe && t.Kind == ir.KindMaybe && !vt.Equal(t) && u.Union.Holds(*vt.Elem):
		return &ir.Widen{Value: v, Typ: t, Span: v.ExprSpan()}
	}
	return v
}

// unionGet lowers `u.p` for a u of the union t: a property every member
// has, with one type. Any other needs u narrowed to a member first, as
// TypeScript needs it for a property not every member has.
func (l *lowerer) unionGet(n *ast.Node, t ir.Type) ir.Expr {
	access := n.AsPropertyAccessExpression()
	name := access.Name().Text()
	ft, ok := t.Union.Field(name)
	if !ok {
		l.failf(n, "property %s isn't of one type in every member of %s: reading it from a union is not supported yet, so narrow the value to one member first", name, t)
		return nil
	}
	if access.QuestionDotToken != nil && l.held[access.Expression] == nil {
		l.failf(n, "optional chaining reached a field read without its receiver held, a bug in lowering")
		return nil
	}
	recv := l.expr(access.Expression)
	if recv == nil {
		return nil
	}
	if !recv.ExprType().Equal(t) {
		l.failf(n, "a property of %s read as one of %s, a bug in lowering", aType(recv.ExprType()), aType(t))
		return nil
	}
	get := &ir.UnionGet{Object: recv, Name: name, Typ: ft, Span: l.caretAt(l.span(n), access.Name())}
	return narrowed(get, l.typeOf(n), l.span(n))
}

// unionHas lowers `"k" in u` for a u of a union: whether the member it is
// has the property (s2-node R28). TypeScript narrows u by it to the members
// that declare k.
func (l *lowerer) unionHas(n *ast.Node, key string, obj ir.Expr) ir.Expr {
	u := obj.ExprType().Union
	if !slices.ContainsFunc(u.Members, func(m *ir.Shape) bool { return m.Index(key) >= 0 }) {
		l.failf(n, "in with %q, which isn't a property of any member of %s, is not supported yet", key, u)
		return nil
	}
	return &ir.UnionHas{Object: obj, Name: key, Span: l.caretAfter(l.span(n), n.AsBinaryExpression().Left)}
}

// memberFor picks the member of the union slot that the object literal n
// is: the one shape among the members TypeScript lets it be assigned to.
// A literal is fresh, so the checker lets it be only a member that
// declares every property it writes.
// The literal's own type is not asked for its shape, since it leaves out
// what the member makes optional.
func (l *lowerer) memberFor(n *ast.Node, ct *checker.Type, slot ir.Type) ir.Type {
	own := l.checker.GetTypeAtLocation(n)
	found := ir.Invalid
	for _, m := range ct.Types() {
		if m.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0 || !l.checker.IsTypeAssignableTo(own, m) {
			continue
		}
		mt := l.typeFromType(m)
		switch {
		case mt.Kind != ir.KindObject || !slot.Union.Has(mt.Shape):
		case found == ir.Invalid:
			found = mt
		case !found.Equal(mt):
			l.failf(n, "this literal could be more than one member of %s (%s, %s), which is not supported yet: give it a property that tells them apart, or a type of its own", slot, found, mt)
			return ir.Invalid
		}
	}
	if found == ir.Invalid {
		l.failf(n, "this object literal is no one member of %s that cakebear can tell, which is not supported yet", slot)
	}
	return found
}

// objectMembers are the members of t, a union, that are neither null nor
// undefined, and t alone when it is no union.
func objectMembers(t *checker.Type) []*checker.Type {
	if t.Flags()&checker.TypeFlagsUnion == 0 {
		return []*checker.Type{t}
	}
	return slices.DeleteFunc(slices.Clone(t.Types()), func(m *checker.Type) bool {
		return m.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0
	})
}

// unionFlow is readonlyFlow where src or dst is a union of objects, or an
// object that may be null or undefined: each member of src is held to each
// member of dst that is of its shape, the one it may be the same object
// as. ok is false when neither is one. Before S2's step 4 an object going
// into a slot that may be undefined was held to nothing, so a readonly one
// could be written through it.
func (l *lowerer) unionFlow(src, dst *checker.Type, seen map[[2]*checker.Type]bool) (why string, ok bool) {
	sms, dms := objectMembers(src), objectMembers(dst)
	if len(sms) == 0 || len(dms) == 0 || len(sms) == 1 && len(dms) == 1 && sms[0] == src && dms[0] == dst {
		return "", false
	}
	if k := elemOfMaybe(l.typeFromType(src)).Kind; k != ir.KindUnion && k != ir.KindObject {
		return "", false
	}
	if k := elemOfMaybe(l.typeFromType(dst)).Kind; k != ir.KindUnion && k != ir.KindObject {
		return "", false
	}
	for _, s := range sms {
		st := l.typeFromType(s)
		for _, d := range dms {
			if !st.Equal(l.typeFromType(d)) {
				continue
			}
			if why := l.readonlyFlow(s, d, seen); why != "" {
				return why, true
			}
		}
	}
	return "", true
}

// unionAgain is the type of t, a union being mapped, where it comes round
// again inside one of its own members. A union of object types is reserved
// (ir.Shapes.ReserveUnion), for the member's field to hold, and defined
// once its members are known (unionDefined). Any other has no end to map.
func (l *lowerer) unionAgain(t *checker.Type) ir.Type {
	objects, empty := 0, false
	for _, m := range t.Types() {
		switch {
		case m.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0:
			empty = true
		case l.isObjectType(m) && !l.checker.IsArrayType(m) && !checker.IsTupleType(m):
			objects++
		default:
			objects = -len(t.Types())
		}
	}
	if objects < 2 {
		l.because("a union that refers to itself, " + l.checker.TypeToString(t) + ", is not supported yet")
		return ir.Invalid
	}
	if l.p.unions[t] == nil {
		l.p.unions[t] = l.p.shapes.ReserveUnion(typeName(t))
	}
	if u := ir.UnionOf(l.p.unions[t]); !empty {
		return u
	} else {
		return ir.MaybeOf(u)
	}
}

// unionDefined is the type of t, a union that referred to itself and was
// reserved, now that it has been mapped to typ: the reserved union, given
// typ's members. When typ is no union, what was classified meanwhile may
// hold the reserved one, which now never gets members: it is forgotten, to
// be classified again knowing t fails, as objectType does for a shape.
func (l *lowerer) unionDefined(t *checker.Type, reserved *ir.Union, typ ir.Type, logged int) ir.Type {
	if u := elemOfMaybe(typ); u.Kind == ir.KindUnion {
		l.p.shapes.AdoptUnion(reserved, u.Union)
		if typ.Kind == ir.KindMaybe {
			return ir.MaybeOf(ir.UnionOf(reserved))
		}
		return ir.UnionOf(reserved)
	}
	for _, o := range l.p.objectLog[logged:] {
		delete(l.p.objects, o)
	}
	l.p.objectLog = l.p.objectLog[:logged]
	if typ != ir.Invalid {
		l.why = ""
		l.because("a union that refers to itself, " + l.checker.TypeToString(t) + ", whose members are all one shape is not supported yet")
	}
	return ir.Invalid
}

// settledRejection reports whether t is the library's PromiseRejectedResult,
// a member of what Promise.allSettled gives. Its `reason` is typed any,
// which cakebear holds as the unknown it is: whatever was thrown.
func settledRejection(t *checker.Type) bool {
	sym := t.Symbol()
	return sym != nil && sym.Name() == "PromiseRejectedResult" && onlyInBundledLib(sym, "")
}

// allSettled lowers `Promise.allSettled(ps)` over an array of promises of
// one type (S2 plan D7; s1-node R34): a promise of an array of results in
// ps's order, each `{ status: "fulfilled", value }` or `{ status:
// "rejected", reason }`, the union the library declares, which the program
// narrows by status. The two functions it passes the runtime make them.
func (l *lowerer) allSettled(n, arg *ast.Node, span ir.Span) ir.Expr {
	var ps ir.Expr
	if lt := l.checker.GetTypeAtLocation(arg); arg.Kind == ast.KindArrayLiteralExpression &&
		(checker.IsTupleType(lt) || l.typeFromTypeQuiet(lt) == ir.Invalid) {
		ps = l.promiseArray(n, arg, "allSettled")
	} else {
		ps = l.exprOf(arg)
	}
	if ps == nil {
		return nil
	}
	pt := ps.ExprType()
	if pt.Kind != ir.KindArray || pt.Elem.Kind != ir.KindPromise {
		l.failf(arg, "Promise.allSettled takes an array of promises here, not %s", aType(pt))
		return nil
	}
	value := *pt.Elem.Elem
	t := l.typeOf(n)
	if t.Kind != ir.KindPromise || t.Elem.Kind != ir.KindArray || t.Elem.Elem.Kind != ir.KindUnion {
		l.failf(n, "Promise.allSettled's results have a type the backend cannot represent yet%s", l.reason())
		return nil
	}
	result := *t.Elem.Elem
	member := func(status, field string, of ir.Type) ir.Expr {
		for _, m := range result.Union.Members {
			si, fi := m.Index("status"), m.Index(field)
			if si < 0 || fi < 0 || !m.Fields[fi].Type.Equal(of) {
				continue
			}
			param := ir.Param{Name: "ts settled", Type: of, Span: span}
			made := &ir.ObjectLit{Typ: ir.ObjectOf(m), Span: span, Fields: []ir.FieldInit{
				{Field: si, Value: &ir.StringLit{Value: status, Span: span}, Span: span},
				{Field: fi, Value: &ir.Ident{Name: param.Name, Stable: true, Typ: of, Span: span}, Span: span},
			}}
			return &ir.FuncLit{Params: []ir.Param{param}, Result: result, Typ: ir.FuncType([]ir.Type{of}, result), Span: span,
				Body: []ir.Stmt{&ir.Return{Value: &ir.Widen{Value: made, Typ: result, Span: span}, Span: span}}}
		}
		return nil
	}
	fulfilled, rejected := member("fulfilled", "value", value), member("rejected", "reason", ir.Unknown)
	if fulfilled == nil || rejected == nil {
		l.failf(n, "Promise.allSettled's results, %s, are not the library's, which is not supported yet", result)
		return nil
	}
	return &ir.HostCall{Op: ir.HostPromiseAllSettled, Args: []ir.Expr{ps, fulfilled, rejected}, Typ: t, Span: span}
}
