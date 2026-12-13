package backend

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/zobstory/cakebear/ir"
)

// Unions of objects (S2 plan D7). A value of a union is the runtime's
// Object, the interface every shape's struct implements, holding the
// pointer to one member's struct: widening converts and copies nothing,
// narrowing to a member is a type assertion, and what the runtime does
// with an Object (printing, JSON, a spawn's copy) it does with one of a
// union. `===` on two is Go's on two interfaces: the same struct.
//
// A property every member has is read by a function generated per union
// and property, a type switch over the members:
//
//	func ts_unionGet0(o cakebearrt.Object) string {
//		switch o := o.(type) {
//		case *ts_shape1:
//			return o.kind
//		…

// union emits a Widen, a Narrow, a UnionGet or a UnionHas.
func (e *emitter) union(x ir.Expr) string {
	switch x := x.(type) {
	case *ir.Widen:
		e.usesRuntime = true
		return e.retyped(x.Value, x.Typ, x.Span, func(v string, _ ir.Type) string { return rtPkg + ".Object(" + v + ")" })
	case *ir.Narrow:
		if x.Cast != "" {
			// Not retyped: a cast to fewer members is checked, though both are an Object.
			from, cast := x.Value.ExprType(), e.unionCast(elemOf(x.Value.ExprType()).Union, elemOf(x.Typ), x.Cast, x.Span)
			if from.Kind != ir.KindMaybe {
				return cast + "(" + e.expr(x.Value) + ", " + e.siteArg(x.Span) + ")"
			}
			return fmt.Sprintf("%s.MapMaybe(%s, func(o %s) %s { return %s(o, %s) })", rtPkg, e.expr(x.Value), e.typ(*from.Elem, x.Span), e.typ(*x.Typ.Elem, x.Span), cast, e.siteArg(x.Span))
		}
		what := strconv.Quote(e.unwrapped(x.Value))
		return e.retyped(x.Value, x.Typ, x.Span, func(v string, to ir.Type) string {
			return fmt.Sprintf("%s.Member[%s](%s, %s, %s)", rtPkg, e.typ(to, x.Span), v, what, strconv.Quote(to.String()))
		})
	case *ir.UnionGet:
		u := x.Object.ExprType().Union
		get := e.unionHelper(u, x.Name, x.Span, func(m *ir.Shape, i int) string { return "o." + fieldName(m.Fields[i].Name) }, e.typ(x.Typ, x.Span))
		return get + "(" + e.receiver(x.Object, reading(x.Name, x.Span)) + ")"
	case *ir.UnionHas:
		u := x.Object.ExprType().Union
		has := e.unionHelper(u, x.Name, x.Span, nil, "bool")
		return has + "(" + e.receiver(x.Object, searching(x.Name, x.Span)) + ")"
	}
	return e.cannot(x.ExprSpan(), fmt.Sprintf("the backend cannot emit %T yet", x))
}

// retyped emits v as a value of to, converted by convert, or, for a maybe,
// with what it holds converted. Two unions are both an Object, so a value
// of one is a value of the other as it is.
func (e *emitter) retyped(v ir.Expr, to ir.Type, at ir.Span, convert func(v string, to ir.Type) string) string {
	from := v.ExprType()
	if from.Kind != ir.KindMaybe {
		if from.Kind == ir.KindUnion && to.Kind == ir.KindUnion {
			return e.expr(v)
		}
		return convert(e.expr(v), to)
	}
	if from.Elem.Kind == ir.KindUnion && to.Elem.Kind == ir.KindUnion {
		return e.expr(v)
	}
	return fmt.Sprintf("%s.MapMaybe(%s, func(o %s) %s { return %s })", rtPkg, e.expr(v), e.typ(*from.Elem, at), e.typ(*to.Elem, at), convert("o", *to.Elem))
}

// unionHelper is the function reading the property name of a value of u:
// read's field of each member, or, with no read, whether the member the
// value is has the property.
func (e *emitter) unionHelper(u *ir.Union, name string, at ir.Span, read func(m *ir.Shape, i int) string, result string) string {
	e.usesRuntime = true
	kind := "Get"
	if read == nil {
		kind = "Has"
	}
	key := kind + strconv.Itoa(u.ID) + "." + name
	if fn, ok := e.unionHelpers[key]; ok {
		return fn
	}
	if e.unionHelpers == nil {
		e.unionHelpers = map[string]string{}
	}
	fn := "ts_union" + kind + strconv.Itoa(len(e.unionHelpers))
	e.unionHelpers[key] = fn
	e.noteShapes(ir.UnionOf(u), at)
	var cases strings.Builder
	bound := false
	for _, m := range u.Members {
		i := m.Index(name)
		var value string
		switch {
		case read != nil:
			value, bound = read(m, i), true
		case i < 0:
			continue // the function's last line
		case m.Fields[i].Optional:
			value, bound = "o."+layoutField+".Has("+strconv.Itoa(i)+")", true
		default:
			value = "true"
		}
		fmt.Fprintf(&cases, "\tcase *%s:\n\t\treturn %s\n", shapeName(m), value)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s is `%s` of a %s.\n", fn, map[bool]string{true: "o" + propertyAccess(name), false: strconv.Quote(name) + " in o"}[read != nil], u)
	fmt.Fprintf(&b, "func %s(o %s.Object) %s {\n", fn, rtPkg, result)
	if bound {
		b.WriteString("\tswitch o := o.(type) {\n")
	} else {
		b.WriteString("\tswitch o.(type) {\n")
	}
	b.WriteString(cases.String() + "\t}\n")
	if read == nil {
		b.WriteString("\treturn false\n}\n\n")
	} else {
		fmt.Fprintf(&b, "\tpanic(%s.NoMember(o))\n}\n\n", rtPkg)
	}
	e.decoderDecls = append(e.decoderDecls, b.String())
	return fn
}

// unionOperands are a union expression's operands, for the evaluation
// order (order.go), and ok is false for any other expression.
func unionOperands(x ir.Expr) ([]ir.Expr, bool) {
	switch x := x.(type) {
	case *ir.Widen:
		return []ir.Expr{x.Value}, true
	case *ir.Narrow:
		return []ir.Expr{x.Value}, true
	case *ir.UnionGet:
		return []ir.Expr{x.Object}, true
	case *ir.UnionHas:
		return []ir.Expr{x.Object}, true
	}
	return nil, false
}

// unionDecoder is the body of u's decoder (S2 plan D12): the member its
// tag's value names, decoded as that member is.
func (e *emitter) unionDecoder(u *ir.Union) string {
	var b strings.Builder
	var want []string
	fmt.Fprintf(&b, "\tif o, ok := v.(%s.Object); ok {\n\t\tswitch o.(type) {\n\t\tcase ", rtPkg)
	for i, m := range u.Members {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("*" + shapeName(m))
	}
	b.WriteString(":\n\t\t\treturn o\n\t\t}\n\t}\n")
	fmt.Fprintf(&b, "\tswitch tag := %s.DecodeTag(v, at, %s); tag {\n", rtPkg, strconv.Quote(u.Tag))
	for _, c := range u.Cases {
		lit := caseLit(c.Value)
		want = append(want, tagText(c.Value))
		fmt.Fprintf(&b, "\tcase %s:\n\t\treturn %s(v, at)\n", lit, e.decoderFor(ir.ObjectOf(c.Shape)))
	}
	fmt.Fprintf(&b, "\tdefault:\n\t\t%s.DecodeTagMismatch(tag, at, %s, %s)\n\t}\n\treturn nil\n",
		rtPkg, strconv.Quote(u.Tag), strconv.Quote(orList(want)))
	return b.String()
}

// caseLit is a tag's value as the Go constant an unknown holding it equals.
func caseLit(v any) string {
	switch v := v.(type) {
	case string:
		return strconv.Quote(v)
	case float64:
		return "float64(" + goFloat(v) + ")"
	case bool:
		return strconv.FormatBool(v)
	}
	return "nil"
}

// tagText is a tag's value as a message writes it: 'a', 1, true.
func tagText(v any) string {
	switch v := v.(type) {
	case string:
		return "'" + v + "'"
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return fmt.Sprint(v)
}

// orList joins alternatives as English does: a, b or c.
func orList(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
}

// elemOf is what a maybe holds, or t itself.
func elemOf(t ir.Type) ir.Type {
	if t.Kind == ir.KindMaybe && t.Elem != nil {
		return *t.Elem
	}
	return t
}

// unionCast is the function for the program's own `o as T` of a value of
// u, T one of its members or a union of some (S2 plan D11): o where it is
// one, and the TypeError of a checked cast, saying which member it is,
// where it isn't.
func (e *emitter) unionCast(u *ir.Union, to ir.Type, cast string, at ir.Span) string {
	e.usesRuntime = true
	key := "Cast" + strconv.Itoa(u.ID) + "." + to.String() + "." + cast
	if fn, ok := e.unionHelpers[key]; ok {
		return fn
	}
	if e.unionHelpers == nil {
		e.unionHelpers = map[string]string{}
	}
	fn := "ts_unionCast" + strconv.Itoa(len(e.unionHelpers))
	e.unionHelpers[key] = fn
	e.noteShapes(ir.UnionOf(u), at)
	var b strings.Builder
	fmt.Fprintf(&b, "// %s is `o as %s` of a %s.\n", fn, cast, u)
	fmt.Fprintf(&b, "func %s(o %s.Object, site *%s.Site) %s {\n\tswitch o := o.(type) {\n", fn, rtPkg, rtPkg, e.typ(to, at))
	for _, m := range u.Members {
		if to.Kind == ir.KindObject && to.Shape == m || to.Kind == ir.KindUnion && to.Union.Has(m) {
			fmt.Fprintf(&b, "\tcase *%s:\n\t\treturn o\n", shapeName(m))
		} else {
			fmt.Fprintf(&b, "\tcase *%s:\n\t\t%s.CastMismatch(%s, %s, site)\n", shapeName(m), rtPkg, strconv.Quote(anA(m.String())), strconv.Quote(cast))
		}
	}
	fmt.Fprintf(&b, "\t}\n\tpanic(%s.NoMember(o))\n}\n\n", rtPkg)
	e.decoderDecls = append(e.decoderDecls, b.String())
	return fn
}

// anA puts "a" or "an" before name, by its first letter.
func anA(name string) string {
	if name != "" && strings.ContainsRune("AEIOUaeiou", rune(name[0])) {
		return "an " + name
	}
	return "a " + name
}
