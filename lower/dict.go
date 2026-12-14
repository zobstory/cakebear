package lower

import (
	"math"
	"slices"
	"strconv"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Dictionaries (S2 plan D2–D5, D18): an object type with one index
// signature and no properties of its own, `Record<string, V>` or
// `{ [key: string]: V }`, is a dictionary of V (ir.KindDict), whose keys the
// program chooses as it runs. A type with named properties beside its index
// signature is refused by name, and `Record<"a" | "b", V>` is a shape: the
// checker lists its properties.
//
// A read gives undefined for a key that isn't there, whatever TypeScript
// types it as (D3). Where the checker types `d[k]` as V, which it does
// without noUncheckedIndexedAccess, the read is an ir.Unwrap marked Missing:
// the forms that test a value (tested) read the undefined under it, as Node
// does, and a use of it as a V stops the program, saying the key isn't
// there.

// dictType classifies t, an object type with an index signature.
func (l *lowerer) dictType(t *checker.Type) (ir.Type, string) {
	c := l.checker
	infos := c.GetIndexInfosOfType(t)
	switch {
	case len(c.GetPropertiesOfType(t)) > 0:
		return ir.Invalid, "an object type with named properties beside its index signature is not supported yet"
	case len(infos) != 1:
		return ir.Invalid, "an object type with more than one index signature is not supported yet"
	case infos[0].KeyType().Flags()&(checker.TypeFlagsString|checker.TypeFlagsNumber) == 0:
		return ir.Invalid, "an index signature keyed by " + c.TypeToString(infos[0].KeyType()) + " is not supported yet; a dictionary's keys are strings or numbers"
	}
	l.p.dicts++ // no step away from a union that holds itself (mixed.go)
	elem := l.typeFromType(infos[0].ValueType())
	l.p.dicts--
	switch {
	case l.p.pending[t] != nil:
		return ir.Invalid, "a dictionary type that refers to itself is not supported yet"
	case !storable(elem):
		if l.why != "" {
			return ir.Invalid, "a dictionary's values: " + l.why
		}
		return ir.Invalid, "a dictionary's values have a type the backend cannot represent yet"
	}
	return ir.DictOf(elem), ""
}

// dictKey lowers n, a dictionary's key, as the string it is: a number is
// converted as JavaScript converts a property key, an integer the source
// writes at compile time.
func (l *lowerer) dictKey(n *ast.Node) ir.Expr {
	v := l.expr(n)
	if v == nil {
		return nil
	}
	switch t := v.ExprType(); {
	case t == ir.String:
		return v
	case t.IsNumeric():
		if lit, ok := v.(*ir.NumberLit); ok && lit.Value == math.Trunc(lit.Value) && math.Abs(lit.Value) < 1<<53 {
			return &ir.StringLit{Value: strconv.FormatInt(int64(lit.Value), 10), Span: lit.Span}
		}
		return &ir.BuiltinCall{Fn: ir.ToString, Args: []ir.Expr{asNumber(v)}, Typ: ir.String, Span: l.span(n)}
	}
	l.failf(n, "a dictionary's key must be a string or a number, not %s", aType(v.ExprType()))
	return nil
}

// dictPlace lowers n when it is `d[k]` or `d.name` for a dictionary d: d
// and the key. is reports whether n was one, and dict is nil once something
// in it was refused.
func (l *lowerer) dictPlace(n *ast.Node) (dict, key ir.Expr, is bool) {
	var recv *ast.Node
	switch n.Kind {
	case ast.KindElementAccessExpression:
		recv = n.AsElementAccessExpression().Expression
	case ast.KindPropertyAccessExpression:
		recv = n.AsPropertyAccessExpression().Expression
	default:
		return nil, nil, false
	}
	if l.typeOf(recv).Kind != ir.KindDict {
		return nil, nil, false
	}
	if n.Kind == ast.KindPropertyAccessExpression {
		name := n.AsPropertyAccessExpression().Name()
		if l.inheritedMember(recv, name.Text()) {
			l.failf(n, "%s of a dictionary is every object's own member, not a key, and is not supported yet; a key of that name is read as [%q]", name.Text(), name.Text())
			return nil, nil, true
		}
		key = &ir.StringLit{Value: name.Text(), Span: l.span(name)}
	} else if key = l.dictKey(n.AsElementAccessExpression().ArgumentExpression); key == nil {
		return nil, nil, true
	}
	if dict = l.expr(recv); dict == nil {
		return nil, nil, true
	}
	return dict, key, true
}

// inheritedMember reports whether name is a member every object has, as the
// checker sees recv's type: toString, hasOwnProperty and the rest of
// Object.prototype's.
func (l *lowerer) inheritedMember(recv *ast.Node, name string) bool {
	t := l.checker.GetNonNullableType(l.checker.GetTypeAtLocation(recv))
	return l.checker.GetPropertyOfType(t, name) != nil
}

// dictGet lowers the read `d[k]` or `d.name`, and reports whether n was one.
func (l *lowerer) dictGet(n *ast.Node) (ir.Expr, bool) {
	dict, key, is := l.dictPlace(n)
	if !is || dict == nil {
		return nil, is
	}
	span := l.recordedCaret(l.span(n), n)
	elem, use := *dict.ExprType().Elem, l.typeOf(n)
	get := &ir.DictGet{Dict: dict, Key: key, Typ: ir.OrUndefined(elem), Span: span}
	if !get.Typ.Equal(elem) && use.Equal(elem) {
		return &ir.Unwrap{Value: get, Typ: elem, Missing: true, Span: span}, true
	}
	return narrowed(get, use, l.span(n)), true
}

// dictAssign lowers `d[k] = v` or `d.name = v`, and reports whether target
// was a dictionary's.
func (l *lowerer) dictAssign(stmt, target, value *ast.Node) ([]ir.Stmt, bool) {
	dict, key, is := l.dictPlace(target)
	if !is || dict == nil {
		return nil, is
	}
	v := l.expr(value)
	if v = l.dictValue(value, v, dict.ExprType()); v == nil {
		return nil, true
	}
	return []ir.Stmt{&ir.DictSet{Dict: dict, Key: key, Value: v, Span: l.caretAfter(l.span(stmt), target)}}, true
}

// dictValue is v, lowered from n, as a value of t's, a dictionary's, or nil
// once it is refused.
func (l *lowerer) dictValue(n *ast.Node, v ir.Expr, t ir.Type) ir.Expr {
	if v == nil {
		return nil
	}
	elem := *t.Elem
	if v = into(v, elem); v.ExprType().Equal(elem) {
		return v
	}
	if elem.Kind == ir.KindUnknown {
		return l.boxInto(n, v, elem) // frozenflow.go
	}
	l.failf(n, "%s can't be a value of %s", aType(v.ExprType()), aType(t))
	return nil
}

// dictDelete lowers the statement `delete d[k]`, and reports whether target
// was a dictionary's.
func (l *lowerer) dictDelete(stmt, target *ast.Node) ([]ir.Stmt, bool) {
	dict, key, is := l.dictPlace(target)
	if !is || dict == nil {
		return nil, is
	}
	at, object := l.span(stmt), target.Expression()
	if records(object) { // as a field's delete is recorded (optional.go)
		at = l.recordedCaret(at, object)
	}
	return []ir.Stmt{&ir.DictDelete{Dict: dict, Key: key, Span: at}}, true
}

// dictHas lowers `k in d` for a dictionary d.
func (l *lowerer) dictHas(n *ast.Node, b *ast.BinaryExpression) ir.Expr {
	key := l.dictKey(b.Left)
	dict := l.expr(b.Right)
	if key == nil || dict == nil {
		return nil
	}
	return &ir.DictHas{Dict: dict, Key: key, Span: l.caretAfter(l.span(n), b.Left)}
}

// dictLit lowers n, an object literal filling the slot of t, a dictionary.
// Its keys are any the source writes, computed ones too, in the order
// written, which the dictionary lists as V8 does.
func (l *lowerer) dictLit(n *ast.Node, t ir.Type) ir.Expr {
	props := n.AsObjectLiteralExpression().Properties.Nodes
	if slices.ContainsFunc(props, func(p *ast.Node) bool { return p.Kind == ast.KindSpreadAssignment }) {
		return l.spreadObject(n, t, props) // spreadvalue.go
	}
	out := &ir.DictLit{Typ: t, Span: l.span(n)}
	for _, p := range props {
		key, value, ok := l.dictEntry(p, t)
		if !ok {
			return nil
		}
		out.Entries = append(out.Entries, ir.DictEntry{Key: key, Value: value, Span: l.span(p)})
	}
	return out
}

// dictEntry lowers p, a property of a literal of t, a dictionary: its key
// and its value.
func (l *lowerer) dictEntry(p *ast.Node, t ir.Type) (key, value ir.Expr, ok bool) {
	switch p.Kind {
	case ast.KindPropertyAssignment:
		if key = l.dictLitKey(p.Name()); key == nil {
			return nil, nil, false
		}
		init := p.AsPropertyAssignment().Initializer
		value = l.dictValue(init, l.expr(init), t)
	case ast.KindShorthandPropertyAssignment:
		// `{ __proto__ }` is a key of that name, as Node makes it.
		key = &ir.StringLit{Value: p.Name().Text(), Span: l.span(p.Name())}
		value = l.dictValue(p, l.shorthand(p), t)
	case ast.KindMethodDeclaration:
		if key = l.dictLitKey(p.Name()); key == nil {
			return nil, nil, false
		}
		if value = l.method(p, *t.Elem); value != nil { // callvalue.go
			value = l.dictValue(p, value, t)
		}
	default:
		l.failf(p, "%s in an object literal is not supported yet", describeKind(p.Kind))
		return nil, nil, false
	}
	return key, value, value != nil
}

// dictLitKey lowers the key a dictionary's literal writes: a name, a
// string, a number or a computed key. `__proto__: v`, written so, sets the
// object's prototype rather than a key, and is refused.
func (l *lowerer) dictLitKey(name *ast.Node) ir.Expr {
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		if name.Text() == "__proto__" {
			l.failf(name, "`__proto__: v` in a literal sets the object's prototype, not a key, and is not supported; a key of that name is written [\"__proto__\"]")
			return nil
		}
		return &ir.StringLit{Value: name.Text(), Span: l.span(name)}
	case ast.KindNumericLiteral:
		return l.dictKey(name)
	case ast.KindComputedPropertyName:
		return l.dictKey(name.AsComputedPropertyName().Expression)
	}
	l.failf(name, "%s as a dictionary's key is not supported yet", describeKind(name.Kind))
	return nil
}

// tested is v as a test of it reads it: for a maybe read as its value (an
// Unwrap the checker's narrowing made, or a dictionary's read used as its
// value), the maybe itself, and v otherwise. A test is a condition, `??`,
// `?.`, a comparison, console.log, a template's ${}, or a slot that may hold
// undefined: each means the same of a maybe as of its value where the
// narrowing holds, and what Node does where it doesn't, as it doesn't for a
// key a dictionary lacks. The program's own `!` is left to fail.
func tested(v ir.Expr) ir.Expr {
	if u, ok := v.(*ir.Unwrap); ok && !u.Asserted {
		return u.Value
	}
	return v
}

// readAs is the Unwrap tested sees under, or nil: v as a maybe read as its
// value.
func readAs(v ir.Expr) *ir.Unwrap {
	if u, ok := v.(*ir.Unwrap); ok && !u.Asserted {
		return u
	}
	return nil
}

// heldMissing is the maybe a const is stored as when it is declared, with
// no type of its own, as a dictionary's read the checker types as its value:
// `const v = d[k]`. The const holds the read's undefined, so `if (v)` and
// `v === undefined` test it as Node does, and each read of it is one used as
// its value (missingRead). It is decided from the declaration alone, so
// every module reading the const agrees.
func (l *lowerer) heldMissing(sym *ast.Symbol) (ir.Type, bool) {
	if sym == nil {
		return ir.Invalid, false
	}
	d := sym.ValueDeclaration()
	if d == nil || d.Kind != ast.KindVariableDeclaration || !isConstDecl(d) {
		return ir.Invalid, false
	}
	decl := d.AsVariableDeclaration()
	if decl.Type != nil || decl.Initializer == nil || decl.Name().Kind != ast.KindIdentifier {
		return ir.Invalid, false
	}
	init := ast.SkipParentheses(decl.Initializer)
	if init.Kind != ast.KindElementAccessExpression && init.Kind != ast.KindPropertyAccessExpression || ast.IsOptionalChain(init) {
		return ir.Invalid, false
	}
	recv := init.Expression()
	t := l.typeFromTypeQuiet(l.checker.GetTypeAtLocation(recv))
	if t.Kind != ir.KindDict || t.Elem.Kind == ir.KindMaybe || t.Elem.Kind == ir.KindUnknown || t.Elem.Kind == ir.KindFunc {
		return ir.Invalid, false // a function is called by its name, which a maybe has none to call by
	}
	if !l.typeFromTypeQuiet(l.checker.GetTypeAtLocation(init)).Equal(*t.Elem) {
		return ir.Invalid, false // typed V | undefined: a maybe as any other
	}
	if init.Kind == ast.KindPropertyAccessExpression && l.inheritedMember(recv, init.Name().Text()) {
		return ir.Invalid, false
	}
	return ir.MaybeOf(*t.Elem), true
}

// missingRead marks v, a read of the binding n names, as one used as its
// value when the binding holds a dictionary's read (heldMissing).
func (l *lowerer) missingRead(n *ast.Node, v ir.Expr) ir.Expr {
	if u, ok := v.(*ir.Unwrap); ok && !u.Asserted {
		if _, held := l.heldMissing(l.p.resolve(l.valueSymbol(n))); held {
			u.Missing = true
		}
	}
	return v
}

// initialized lowers the initialiser of d, a declaration of one name whose
// type is t, and gives the type the binding is stored as: t, or the maybe
// of heldMissing.
func (l *lowerer) initialized(d *ast.Node, t ir.Type) (ir.Type, ir.Expr) {
	init := l.expr(d.AsVariableDeclaration().Initializer)
	m, held := l.heldMissing(l.checker.GetSymbolAtLocation(d.Name()))
	if init == nil || !held {
		return t, init
	}
	if v := tested(init); v.ExprType().Equal(m) {
		return m, v
	}
	l.failf(d, "a dictionary's read declared as a const was not lowered as one, a bug in lowering")
	return t, nil
}
