package backend

import (
	"fmt"
	"strings"

	"github.com/zobstory/cakebear/ir"
)

// Dictionaries (S2 plan D2–D5): a `Record<string, V>` is a
// *cakebearrt.Dict[V], a reference to its entries, which keeps its keys in
// the order V8 lists them (runtime/dict.go). Every access is a method call,
// so Go orders one among the calls of its expression, as it does an array's.

// dictAccess is the access of d[k]: Node's TypeError for a d that is null
// or undefined names k's value, so, as an element's does, only a key the
// source writes is named.
func dictAccess(kind string, key ir.Expr, at ir.Span) access {
	name := "an index"
	if s, ok := key.(*ir.StringLit); ok {
		name = quoteKey(s.Value)
	}
	return access{kind, name, at}
}

// dictExpr emits the dictionary expressions, and records any other as one
// the backend doesn't handle: it is expr's last case.
func (e *emitter) dictExpr(x ir.Expr) string {
	switch x := x.(type) {
	case *ir.Widen, *ir.Narrow, *ir.UnionGet, *ir.UnionHas:
		return e.union(x) // emit_union.go
	case *ir.CallValue:
		return e.callValue(x) // emit_spread.go
	case *ir.Spread:
		return e.spread(x)
	case *ir.DictLit:
		// cakebearrt.NewDict[float64](2).With("a", 1.0).With(k, 2.0): each
		// With a call, so the entries are evaluated in source order.
		e.usesRuntime = true
		var b strings.Builder
		fmt.Fprintf(&b, "%s.NewDict[%s](%d)", rtPkg, e.typ(*x.Typ.Elem, x.Span), len(x.Entries))
		for _, entry := range x.Entries {
			fmt.Fprintf(&b, ".With(%s, %s)", e.expr(entry.Key), e.expr(entry.Value))
		}
		return b.String()
	case *ir.DictGet:
		dict := e.receiver(x.Dict, dictAccess("Read", x.Key, x.Span))
		return e.orUndefined(x.Dict, dict+".Lookup("+e.expr(x.Key)+")")
	case *ir.ObjectList:
		e.usesRuntime = true
		if x.Values {
			return e.receiver(x.Object, access{}) + ".Values()"
		}
		return rtPkg + ".ObjectKeys(" + e.receiver(x.Object, access{}) + ")"
	case *ir.DictHas:
		// The key is evaluated first, as JavaScript evaluates `k in d`: it
		// is the argument of a function the dictionary's method is called
		// in, when the two could be told apart.
		dict := e.receiver(x.Dict, dictAccess("In", x.Key, x.Span))
		if x.Own {
			return dict + ".Has(" + e.expr(x.Key) + ")"
		}
		if !isCall(x.Dict) && !innerCall(x.Dict) && !isCall(x.Key) && !innerCall(x.Key) {
			return dict + ".In(" + e.expr(x.Key) + ")"
		}
		return fmt.Sprintf("func(k string) bool { return %s.In(k) }(%s)", dict, e.expr(x.Key))
	}
	if out, ok := e.entries(x); ok { // emit_tuple.go
		return out
	}
	e.unsupported = append(e.unsupported, Unsupported{Span: x.ExprSpan(), What: describeUnsupported(x)})
	return fmt.Sprintf("#error unhandled expression %T", x)
}

// dictStmt emits the dictionary statements, and records any other as one
// the backend doesn't handle: it is stmt's last case. Recorded rather than
// skipped: silence would produce a program that builds and quietly does less
// than the source said.
func (e *emitter) dictStmt(s ir.Stmt, pad string) {
	if out, ok := e.dictSimple(s); ok {
		fmt.Fprintf(&e.buf, "%s%s\n", pad, out)
		return
	}
	e.unsupported = append(e.unsupported, Unsupported{Span: s.StmtSpan(), What: describeUnsupported(s)})
	fmt.Fprintf(&e.buf, "%s#error unhandled statement %T\n", pad, s)
}

// dictSimple is `d[k] = v` or `delete d[k]`, as a Go simple statement.
// JavaScript evaluates d, then k, then v; with a call in any of them, the
// reads among them are ordered as an expression's are (order.go).
func (e *emitter) dictSimple(s ir.Stmt) (string, bool) {
	var parts []ir.Expr
	switch s := s.(type) {
	case *ir.DictSet:
		parts = []ir.Expr{s.Dict, s.Key, s.Value}
	case *ir.DictDelete:
		parts = []ir.Expr{s.Dict, s.Key}
	default:
		return "", false
	}
	saved := e.order
	e.order = false
	for _, x := range parts {
		e.order = e.order || isCall(x) || innerCall(x)
	}
	defer func() { e.order = saved }()
	switch s := s.(type) {
	case *ir.DictSet:
		dict := e.receiver(s.Dict, dictAccess("Write", s.Key, s.Span))
		return fmt.Sprintf("%s.Set(%s, %s)", dict, e.expr(s.Key), e.expr(s.Value)), true
	case *ir.DictDelete:
		return fmt.Sprintf("%s.Delete(%s)", e.receiver(s.Dict, deleting(s.Span)), e.expr(s.Key)), true
	}
	return "", false
}

// dictOperands are a dictionary expression's operands, for the evaluation
// order (order.go), and ok is false for any other expression.
func dictOperands(x ir.Expr) ([]ir.Expr, bool) {
	switch x := x.(type) {
	case *ir.DictLit:
		parts := make([]ir.Expr, 0, 2*len(x.Entries))
		for _, entry := range x.Entries {
			parts = append(parts, entry.Key, entry.Value)
		}
		return parts, true
	case *ir.DictGet:
		return []ir.Expr{x.Dict, x.Key}, true
	case *ir.DictHas:
		if x.Own {
			return []ir.Expr{x.Dict, x.Key}, true
		}
		return []ir.Expr{x.Key, x.Dict}, true
	case *ir.ObjectList:
		return []ir.Expr{x.Object}, true
	case *ir.Entries:
		return []ir.Expr{x.Dict}, true
	case *ir.FromEntries:
		return []ir.Expr{x.Pairs}, true
	case *ir.CallValue:
		return append([]ir.Expr{x.Fn}, x.Args...), true
	case *ir.Spread:
		return x.Operands(), true
	}
	return unionOperands(x) // emit_union.go
}
