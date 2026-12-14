package lower

import (
	"strings"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/internal/scanner"
	"github.com/zobstory/cakebear/ir"
)

// Functions in properties (S2 plan D9). A property holding a function is
// called through its object, `o.f(x)`, and so is any function that is a
// value where the call is: a dictionary's, `handlers[k](x)`, an element's,
// one a call returned. A method signature in a type, `m(x: T): U`, and a
// method written in a literal, `{ m(x) { … } }`, are that same property: a
// function the object holds. `this` in one is refused by name: nothing in
// the subset has a receiver yet (S5).

// calleeSig is the signature of a callee of type t: a function's, or that
// of a maybe of one, which TypeScript lets a program call where it has
// narrowed or asserted it. It is nil for anything else.
func calleeSig(t ir.Type) *ir.Signature {
	if t.Kind == ir.KindMaybe && t.Elem != nil {
		t = *t.Elem
	}
	if t.Kind != ir.KindFunc {
		return nil
	}
	return t.Sig
}

// valueCall lowers n, a call whose callee is not a name. JavaScript reads
// the function, evaluates the arguments, then calls, and for a callee that
// is null or undefined by then throws a TypeError naming it as the source
// writes it (R23, R24): the backend's business, given the maybe and the
// name (ir.CallValue).
func (l *lowerer) valueCall(n *ast.Node, c *ast.CallExpression) ir.Expr {
	if l.mixedMemberOf(c.Expression) { // mixed.go
		return nil
	}
	if calleeSig(l.typeOf(c.Expression)) == nil {
		l.failf(n, "only calls to a function by name, or to one a property or a dictionary holds, are supported yet")
		return nil
	}
	if sym := l.checker.GetSymbolAtLocation(c.Expression); sym != nil && declaredOutside(sym) {
		// A library's member lowering has no code for: what it has, it
		// lowered before this.
		l.failf(n, "a call of %s, which is declared outside the program, is not supported yet", l.calleeText(c.Expression))
		return nil
	}
	fn := l.exprOf(c.Expression) // a callee fills no slot
	if fn == nil {
		return nil
	}
	call := &ir.CallValue{Fn: fn, Span: l.recordedCaret(l.span(n), c.Expression)}
	if u, ok := fn.(*ir.Unwrap); ok {
		// Read as the maybe it is: narrowed, asserted, or a dictionary's
		// key, any of which may turn out to hold nothing to call.
		call.Fn, call.Callee = u.Value, l.calleeText(c.Expression)
	}
	sig := calleeSig(call.Fn.ExprType())
	if sig == nil || call.Fn.ExprType().Kind == ir.KindMaybe && call.Callee == "" {
		l.failf(n, "calling a function that may be null or undefined is not supported yet")
		return nil
	}
	call.Typ = sig.Result
	var nodes []*ast.Node
	if c.Arguments != nil {
		nodes = c.Arguments.Nodes
	}
	for _, a := range nodes {
		lowered := l.expr(a)
		if lowered == nil {
			return nil
		}
		call.Args = append(call.Args, lowered)
	}
	call.Args = fillArgs(call.Args, sig.Params, l.span(n)) // params.go
	if !l.boxedArgs(nodes, call.Args, sig.Params) {
		return nil
	}
	if len(call.Args) != len(sig.Params) {
		l.failf(n, "a call with %d arguments of a function taking %d is not supported yet", len(call.Args), len(sig.Params))
		return nil
	}
	return call
}

// voidCall reports whether n is a call of a function that returns nothing:
// the one link an optional chain may end in that has no value, `f?.(x)`.
func (l *lowerer) voidCall(n *ast.Node) bool {
	if n.Kind != ast.KindCallExpression {
		return false
	}
	sig := l.checker.GetResolvedSignature(n)
	if sig == nil {
		return false
	}
	// In a chain the checker gives the call `void | undefined`.
	result := l.checker.GetReturnTypeOfSignature(sig)
	members := []*checker.Type{result}
	if result.Flags()&checker.TypeFlagsUnion != 0 {
		members = result.Types()
	}
	void := false
	for _, m := range members {
		switch {
		case m.Flags()&checker.TypeFlagsVoid != 0:
			void = true
		case m.Flags()&checker.TypeFlagsUndefined == 0:
			return false
		}
	}
	return void
}

// calleeText is callee as V8 writes it in `… is not a function`
// (CallPrinter; measured on Node 24.18, R23 and R45): the source's own
// names and dots, a string key as a property, a call's arguments as `...`,
// an operator's operands in parentheses, and nothing for what TypeScript
// adds, which Node strips before V8 reads the program. A form not measured
// is V8's `(intermediate value)`.
func (l *lowerer) calleeText(callee *ast.Node) string {
	n := ast.SkipOuterExpressions(callee, ast.OEKAll)
	switch n.Kind {
	case ast.KindIdentifier:
		return n.Text()
	case ast.KindNumericLiteral:
		return scanner.GetTextOfNode(n)
	case ast.KindStringLiteral:
		return `"` + n.Text() + `"`
	case ast.KindPropertyAccessExpression:
		access := n.AsPropertyAccessExpression()
		dot := "."
		if access.QuestionDotToken != nil {
			dot = "?."
		}
		return l.calleeText(access.Expression) + dot + access.Name().Text()
	case ast.KindElementAccessExpression:
		access := n.AsElementAccessExpression()
		recv := l.calleeText(access.Expression)
		key := ast.SkipOuterExpressions(access.ArgumentExpression, ast.OEKAll)
		if key.Kind == ast.KindStringLiteral || key.Kind == ast.KindNoSubstitutionTemplateLiteral {
			return recv + "." + key.Text()
		}
		return recv + "[" + l.calleeText(key) + "]"
	case ast.KindCallExpression:
		return l.calleeText(n.AsCallExpression().Expression) + "(...)"
	case ast.KindPrefixUnaryExpression:
		u := n.AsPrefixUnaryExpression()
		if u.Operator == ast.KindMinusToken && u.Operand.Kind == ast.KindNumericLiteral {
			return "-" + scanner.GetTextOfNode(u.Operand)
		}
	case ast.KindBinaryExpression:
		b := n.AsBinaryExpression()
		left, right := l.calleeText(b.Left), l.calleeText(b.Right)
		if op := scanner.TokenToString(b.OperatorToken.Kind); !strings.Contains(left+right, "(intermediate value)") {
			return "(" + left + " " + op + " " + right + ")"
		}
	}
	return "(intermediate value)"
}

// method lowers p, a method written in an object literal, `m(x) { … }`,
// as the function the property holds, of slot's type when the literal fills
// a slot: what `m: function (x) { … }` is, but for `this`, which neither
// has here.
func (l *lowerer) method(p *ast.Node, slot ir.Type) ir.Expr {
	if p.AsMethodDeclaration().PostfixToken != nil {
		l.invalidf(p, "an optional method in an object literal")
		return nil
	}
	if !l.closureShapeOK(p) { // closure.go
		return nil
	}
	own := l.typeFromType(l.checker.GetTypeOfSymbol(l.checker.GetSymbolAtLocation(p.Name())))
	if own.Kind != ir.KindFunc {
		l.failClosureType(p)
		return nil
	}
	if slot.Kind == ir.KindMaybe && slot.Elem != nil {
		slot = *slot.Elem // an optional property's, which Wrap fills
	}
	var sig *ir.Signature
	if slot.Kind == ir.KindFunc {
		sig = slot.Sig
	}
	return l.closureFor(p, own.Sig, sig, false)
}

// functionSlot is the checker's type for the slot the function literal n
// fills, or nil. The checker gives a method of an object literal none of
// its own: its slot is the property of that name in the literal's.
func (l *lowerer) functionSlot(n *ast.Node) *checker.Type {
	if n.Kind != ast.KindMethodDeclaration {
		return l.contextualType(n)
	}
	ct := l.contextualType(n.Parent)
	if ct == nil {
		return nil
	}
	ct = l.checker.GetNonNullableType(ct)
	name := n.Name()
	if name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral {
		return nil
	}
	if prop := l.checker.GetPropertyOfType(ct, name.Text()); prop != nil {
		return l.checker.GetNonNullableType(l.checker.GetTypeOfSymbol(prop))
	}
	if infos := l.checker.GetIndexInfosOfType(ct); len(infos) == 1 {
		return infos[0].ValueType()
	}
	return nil
}
