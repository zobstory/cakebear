package lower

import (
	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/ir"
)

// Object's statics over a dictionary (S2 plan D4, s2-node R14, R40, R42):
// `Object.keys(o)` of a dictionary or an object, `Object.values(d)` and
// `Object.hasOwn(d, k)` of a dictionary, and `Object.entries(d)` as what a
// for…of destructures, `for (const [k, v] of Object.entries(d))`. An entry
// held whole is a tuple, and so is what `Object.fromEntries` takes: both
// wait for tuples. Object is recognised as JSON is, as the global
// TypeScript's libs declare.

// objectStatic is the member name when call is `Object.name(…)` of the
// global Object, and its arguments.
func (l *lowerer) objectStatic(call *ast.Node) (name string, args []*ast.Node, ok bool) {
	if call.Kind != ast.KindCallExpression {
		return "", nil, false
	}
	c := call.AsCallExpression()
	if c.Expression.Kind != ast.KindPropertyAccessExpression {
		return "", nil, false
	}
	access := c.Expression.AsPropertyAccessExpression()
	recv := access.Expression
	if recv.Kind != ast.KindIdentifier || recv.Text() != "Object" {
		return "", nil, false
	}
	if sym := l.checker.GetSymbolAtLocation(recv); sym == nil || sym.ValueDeclaration() == nil || !inBundledLib(sym.ValueDeclaration()) {
		return "", nil, false
	}
	if c.Arguments != nil {
		args = c.Arguments.Nodes
	}
	return access.Name().Text(), args, true
}

// objectCall lowers a call of one of Object's statics.
func (l *lowerer) objectCall(n *ast.Node) (ir.Expr, bool) {
	name, args, ok := l.objectStatic(n)
	if !ok {
		return nil, false
	}
	want := 1
	switch name {
	case "keys", "values":
	case "hasOwn":
		want = 2
	case "entries":
		l.failf(n, "Object.entries as a value is an array of tuples, which is not supported yet; loop over it as `for (const [k, v] of Object.entries(d))`")
		return nil, true
	case "fromEntries":
		l.failf(n, "Object.fromEntries takes an array of tuples, which is not supported yet")
		return nil, true
	default:
		l.failf(n, "Object.%s is not supported yet; only Object.keys, Object.values, Object.hasOwn, and Object.entries in a for…of", name)
		return nil, true
	}
	for _, a := range args {
		if a.Kind == ast.KindSpreadElement {
			l.failf(a, "spreading arguments into Object.%s is not supported yet", name)
			return nil, true
		}
	}
	if len(args) != want {
		l.invalidf(n, "Object.%s takes %d argument(s)", name, want)
		return nil, true
	}
	o := l.expr(args[0])
	if o == nil {
		return nil, true
	}
	t := o.ExprType()
	switch {
	case name == "keys" && (t.Kind == ir.KindDict || t.Kind == ir.KindObject):
		return &ir.ObjectList{Object: o, Typ: ir.ArrayOf(ir.String), Span: l.span(n)}, true
	case name == "values" && t.Kind == ir.KindDict:
		return &ir.ObjectList{Object: o, Values: true, Typ: ir.ArrayOf(*t.Elem), Span: l.span(n)}, true
	case name == "hasOwn" && t.Kind == ir.KindDict:
		key := l.dictKey(args[1])
		if key == nil {
			return nil, true
		}
		return &ir.DictHas{Dict: o, Key: key, Own: true, Span: l.span(n)}, true
	case name == "keys":
		l.failf(args[0], "Object.keys of %s is not supported yet; only of a dictionary or an object", aType(t))
	default:
		l.failf(args[0], "Object.%s of %s is not supported yet; only of a dictionary", name, aType(t))
	}
	return nil, true
}

// forEntries lowers `for (const [k, v] of Object.entries(d))` over a
// dictionary, and reports whether n was a loop over Object.entries. The
// entries are a snapshot, as the array Node builds is (R14): the keys and
// the values are listed once, before the first iteration, and the loop
// walks the two side by side, so a body that writes d sees what Node's
// sees. No pair is ever built.
func (l *lowerer) forEntries(n *ast.Node, decl *ast.Node, mutable bool) ([]ir.Stmt, bool) {
	s := n.AsForInOrOfStatement()
	name, args, ok := l.objectStatic(ast.SkipParentheses(s.Expression))
	if !ok || name != "entries" {
		return nil, false
	}
	if len(args) != 1 || args[0].Kind == ast.KindSpreadElement {
		l.invalidf(s.Expression, "Object.entries takes one argument")
		return nil, true
	}
	pattern := decl.Name()
	if pattern.Kind != ast.KindArrayBindingPattern {
		l.failf(pattern, "an entry held whole is a tuple, which is not supported yet; destructure it, as in `for (const [k, v] of Object.entries(d))`")
		return nil, true
	}
	var names [2]*ast.Node // the key's and the value's, nil where the pattern has none
	for i, e := range pattern.AsBindingPattern().Elements.Nodes {
		if e.Kind == ast.KindOmittedExpression || e.Name() == nil {
			continue // `[, v]`
		}
		el := e.AsBindingElement()
		switch {
		case i > 1:
			l.failf(e, "an entry has a key and a value, and nothing after them")
			return nil, true
		case el.DotDotDotToken != nil:
			l.failf(e, "a rest element in destructuring is not supported yet")
			return nil, true
		case el.Initializer != nil:
			l.failf(e, "a default in an entry's destructuring is not supported yet")
			return nil, true
		case el.Name().Kind != ast.KindIdentifier:
			l.failf(e, "a pattern nested in an entry's destructuring is not supported yet; name the value, and destructure it in the loop")
			return nil, true
		}
		names[i] = el.Name()
	}
	d := l.expr(args[0])
	if d == nil {
		return nil, true
	}
	t := d.ExprType()
	if t.Kind != ir.KindDict {
		l.failf(args[0], "Object.entries of %s is not supported yet; only of a dictionary", aType(t))
		return nil, true
	}
	span := l.span(n)
	held := &ir.VarDecl{Name: l.tempName("entries"), Type: t, Init: d, Span: span}
	dict := &ir.Ident{Name: held.Name, Stable: true, Typ: t, Span: span}
	out := []ir.Stmt{held}
	var prologue []ir.Stmt
	if names[1] != nil {
		vals := &ir.VarDecl{Name: l.tempName("values"), Type: ir.ArrayOf(*t.Elem), Span: span,
			Init: &ir.ObjectList{Object: dict, Values: true, Typ: ir.ArrayOf(*t.Elem), Span: span}}
		at := &ir.VarDecl{Name: l.tempName("index"), Type: ir.Number, Mutable: true, Init: &ir.NumberLit{Value: 0, Span: span}, Span: span}
		out = append(out, vals, at)
		index := &ir.Ident{Name: at.Name, Typ: ir.Number, Span: span}
		prologue = []ir.Stmt{
			&ir.VarDecl{Name: names[1].Text(), Type: *t.Elem, Mutable: mutable, Span: l.span(names[1]),
				Init: &ir.IndexGet{Array: &ir.Ident{Name: vals.Name, Stable: true, Typ: vals.Type, Span: span}, Index: index, Typ: *t.Elem, Span: span}},
			&ir.Assign{Name: at.Name, Span: span,
				Value: &ir.Binary{Op: ir.OpAdd, Left: index, Right: &ir.NumberLit{Value: 1, Span: span}, Typ: ir.Number, Span: span}},
		}
	}
	key := l.tempName("key")
	if names[0] != nil {
		key = names[0].Text()
	}
	body := append(prologue, l.statementBody(s.Statement)...)
	return append(out, &ir.ForOf{
		Name: key, Type: ir.String, Mutable: mutable, Body: body, Span: span,
		Array: &ir.ObjectList{Object: dict, Typ: ir.ArrayOf(ir.String), Span: span},
	}), true
}
