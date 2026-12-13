package lower

import (
	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/ir"
)

// `switch` (S2 plan D12, s2-node R30), as V8 runs it: the discriminant
// once, then each case's expression in source order, compared with `===`,
// until one matches; `default`, wherever it is written, when none does; and
// from the clause entered, every clause after it in source order until a
// break.
//
// The IR has no switch. One whose clauses each end in a break, a return, a
// throw or a continue, which is nearly every one written, is a chain of
// ifs. Any other holds the clause it enters in a number, and runs each
// clause from that one on. A `break` inside a clause needs something to
// leave, so a switch holding one is wrapped in a loop that runs once; a
// `continue` there, which would continue that loop, sets a flag instead and
// leaves it, and the flag continues the loop the program meant.

// switched is a switch being lowered, for a break or a continue inside it.
type switched struct {
	wrapped bool   // in a loop of its own, which a break leaves
	flag    string // the binding a continue sets, when it is wrapped
	module  string // what qualifies its bindings, at a module's top level
}

// clauseGroup is the clauses that share a body: `case 1: case 2: body`.
type clauseGroup struct {
	tests      []*ast.Node // the cases' expressions, in source order
	hasDefault bool
	body       []*ast.Node
	at         *ast.Node
}

func (l *lowerer) switchStmt(n *ast.Node) []ir.Stmt {
	s := n.AsSwitchStatement()
	clauses := s.CaseBlock.AsCaseBlock().Clauses.Nodes
	if !l.oneScopePerClause(clauses) {
		return nil
	}
	groups, simple := clauseGroups(clauses)
	sw := &switched{}
	if n.Parent != nil && n.Parent.Kind == ast.KindSourceFile {
		sw.module = string(l.file.FileName())
	}
	for _, g := range groups {
		for _, st := range g.body {
			sw.wrapped = sw.wrapped || jumpsOut(st, ast.KindBreakStatement)
		}
	}
	sw.wrapped = sw.wrapped || !simple
	continues := false
	for _, g := range groups {
		for _, st := range g.body {
			continues = continues || jumpsOut(st, ast.KindContinueStatement)
		}
	}
	span := l.span(n)
	var out []ir.Stmt
	if sw.wrapped && continues {
		sw.flag = l.tempName("continues")
		out = append(out, &ir.VarDecl{Name: sw.flag, Type: ir.Boolean, Init: &ir.BoolLit{Span: span}, Mutable: true, Span: span})
	}
	if l.switches == nil {
		l.switches = map[*ast.Node]*switched{}
	}
	l.switches[n] = sw
	defer delete(l.switches, n)

	disc := l.expr(s.Expression)
	if disc == nil {
		return nil
	}
	held := &ir.VarDecl{Name: l.tempName("switched"), Type: disc.ExprType(), Init: disc, Span: l.span(s.Expression)}
	out = append(out, held)
	read := func() ir.Expr {
		return &ir.Ident{Name: held.Name, Module: sw.module, Stable: true, Typ: held.Type, Span: held.Span}
	}
	var run []ir.Stmt
	if simple {
		run = l.switchChain(groups, read)
	} else {
		run = l.switchFrom(n, groups, read)
	}
	if !sw.wrapped {
		return append(out, run...)
	}
	out = append(out, &ir.For{Body: append(run, &ir.Break{Span: span}), Span: span})
	if sw.flag != "" {
		flag := &ir.Ident{Name: sw.flag, Module: sw.module, Typ: ir.Boolean, Span: span}
		out = append(out, &ir.If{Cond: flag, Then: l.continueFrom(n, span), Span: span})
	}
	return out
}

// switchChain is a switch none of whose clauses falls into the next: an if
// for each, in source order, and default's as the last else.
func (l *lowerer) switchChain(groups []clauseGroup, read func() ir.Expr) []ir.Stmt {
	var rest []ir.Stmt
	for _, g := range groups {
		if g.hasDefault {
			rest = l.clauseBody(g)
		}
	}
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		if g.hasDefault {
			continue
		}
		cond := l.matches(g.tests, read)
		if cond == nil {
			return nil
		}
		rest = []ir.Stmt{&ir.If{Cond: cond, Then: l.clauseBody(g), Else: rest, Span: l.span(g.at)}}
	}
	return rest
}

// switchFrom is a switch with a clause that falls into the next. The group
// it enters is held in a number, len(groups) when it enters none, and each
// group runs when the switch entered at it or before it. The number is
// declared in the switch's own loop, so it is no binding of a module's.
func (l *lowerer) switchFrom(n *ast.Node, groups []clauseGroup, read func() ir.Expr) []ir.Stmt {
	span := l.span(n)
	number := func(i int) ir.Expr { return &ir.NumberLit{Value: float64(i), Span: span} }
	entered := &ir.VarDecl{Name: l.tempName("entered"), Type: ir.Number, Init: number(len(groups)), Mutable: true, Span: span}
	enter := func(i int) []ir.Stmt {
		return []ir.Stmt{&ir.Assign{Name: entered.Name, Value: number(i), Span: span}}
	}
	var find []ir.Stmt
	for i, g := range groups {
		if g.hasDefault {
			find = enter(i)
		}
	}
	for i := len(groups) - 1; i >= 0; i-- {
		for j := len(groups[i].tests) - 1; j >= 0; j-- {
			cond := l.matches(groups[i].tests[j:j+1], read)
			if cond == nil {
				return nil
			}
			find = []ir.Stmt{&ir.If{Cond: cond, Then: enter(i), Else: find, Span: l.span(groups[i].tests[j])}}
		}
	}
	out := append([]ir.Stmt{entered}, find...)
	for i, g := range groups {
		if len(g.body) == 0 {
			continue
		}
		at := &ir.Ident{Name: entered.Name, Typ: ir.Number, Span: span}
		cond := &ir.Binary{Op: ir.OpLessEq, Left: at, Right: number(i), Typ: ir.Boolean, Span: span}
		out = append(out, &ir.If{Cond: cond, Then: l.clauseBody(g), Span: l.span(g.at)})
	}
	return out
}

// matches is whether the discriminant is `===` to one of tests, each
// evaluated only when those before it didn't match.
func (l *lowerer) matches(tests []*ast.Node, read func() ir.Expr) ir.Expr {
	var cond ir.Expr
	for _, t := range tests {
		eq := l.strictEqual(t, read(), l.expr(t))
		if eq == nil {
			return nil
		}
		if cond == nil {
			cond = eq
		} else {
			cond = &ir.Binary{Op: ir.OpOr, Left: cond, Right: eq, Typ: ir.Boolean, Span: eq.ExprSpan()}
		}
	}
	return cond
}

// strictEqual is `left === right`, for at, as binary lowers one.
func (l *lowerer) strictEqual(at *ast.Node, left, right ir.Expr) ir.Expr {
	if left == nil || right == nil {
		return nil
	}
	if out, ok := l.nullishCompare(at, ast.KindEqualsEqualsEqualsToken, left, right); ok {
		return out
	}
	left, right = l.numericOperands(at, ir.OpEqual, left, right)
	left, right, ok := l.maybeOperands(at, ir.OpEqual, left, right)
	if !ok {
		return nil
	}
	lt, rt := left.ExprType(), right.ExprType()
	if _, ok := resultType(ir.OpEqual, lt); !ok || !lt.Equal(rt) {
		l.failf(at, "a case of %s in a switch over %s is not supported yet; both must have the same type", aType(rt), aType(lt))
		return nil
	}
	return &ir.Binary{Op: ir.OpEqual, Left: left, Right: right, Typ: ir.Boolean, Span: l.span(at)}
}

func (l *lowerer) clauseBody(g clauseGroup) []ir.Stmt {
	out := []ir.Stmt{}
	for _, st := range g.body {
		out = append(out, l.stmt(st)...)
	}
	return out
}

// clauseGroups gathers a switch's clauses by the body they share, and
// reports whether it is simple: no group but the last can run on into the
// next, so nothing falls through. A simple switch's groups have lost the
// break that ends each.
func clauseGroups(clauses []*ast.Node) (groups []clauseGroup, simple bool) {
	open := false
	for _, c := range clauses {
		if !open {
			groups = append(groups, clauseGroup{at: c})
		}
		g := &groups[len(groups)-1]
		if c.Kind == ast.KindDefaultClause {
			g.hasDefault = true
		} else {
			g.tests = append(g.tests, c.AsCaseClause().Expression)
		}
		g.body = c.Statements()
		if len(g.body) == 1 && g.body[0].Kind == ast.KindBlock {
			g.body = g.body[0].Statements()
		}
		open = len(g.body) == 0
	}
	simple = true
	for i, g := range groups {
		last := ast.KindUnknown
		if len(g.body) > 0 {
			last = g.body[len(g.body)-1].Kind
		}
		switch {
		case g.hasDefault && len(g.tests) > 0:
			simple = false // `case f(): default:` still calls f
		case last == ast.KindBreakStatement && g.body[len(g.body)-1].AsBreakStatement().Label == nil:
		case last == ast.KindReturnStatement, last == ast.KindThrowStatement, last == ast.KindContinueStatement:
		case i < len(groups)-1:
			simple = false
		}
	}
	if simple {
		for i, g := range groups {
			if n := len(g.body); n > 0 && g.body[n-1].Kind == ast.KindBreakStatement {
				groups[i].body = g.body[:n-1]
			}
		}
	}
	return groups, simple
}

// jumpsOut reports whether n holds a break (kind) that leaves the switch n
// is a clause's statement of, or a continue that leaves it for a loop
// around it: one not inside a loop or a function of its own, nor, for a
// break, a switch of its own.
func jumpsOut(n *ast.Node, kind ast.Kind) bool {
	switch n.Kind {
	case kind:
		return true
	case ast.KindForStatement, ast.KindForOfStatement, ast.KindForInStatement, ast.KindWhileStatement, ast.KindDoStatement:
		return false
	case ast.KindSwitchStatement:
		if kind == ast.KindBreakStatement {
			return false
		}
	}
	if ast.IsFunctionLike(n) {
		return false
	}
	found := false
	n.ForEachChild(func(c *ast.Node) bool {
		found = found || jumpsOut(c, kind)
		return found
	})
	return found
}

// continueFrom is a continue written at n: through the innermost switch
// around it that is wrapped in a loop, if one is nearer than the loop the
// continue is for.
func (l *lowerer) continueFrom(n *ast.Node, span ir.Span) []ir.Stmt {
	for p := n.Parent; p != nil && !ast.IsFunctionLike(p); p = p.Parent {
		switch p.Kind {
		case ast.KindForStatement, ast.KindForOfStatement, ast.KindForInStatement, ast.KindWhileStatement, ast.KindDoStatement:
			return []ir.Stmt{&ir.Continue{Span: span}}
		case ast.KindSwitchStatement:
			if sw := l.switches[p]; sw != nil && sw.flag != "" {
				set := &ir.Assign{Name: sw.flag, Module: sw.module, Value: &ir.BoolLit{Value: true, Span: span}, Span: span}
				return []ir.Stmt{set, &ir.Break{Span: span}}
			}
		}
	}
	return []ir.Stmt{&ir.Continue{Span: span}}
}

// oneScopePerClause refuses a name declared in one clause and used in
// another. A switch's block is one scope in JavaScript, where each clause
// here is its own: Node would read the name before its declaration ran, a
// ReferenceError, or after, and neither is what a clause's own binding
// gives.
func (l *lowerer) oneScopePerClause(clauses []*ast.Node) bool {
	owner := map[*ast.Symbol]*ast.Node{}
	var declare func(clause, name *ast.Node)
	declare = func(clause, name *ast.Node) {
		if name == nil {
			return
		}
		if name.Kind == ast.KindIdentifier {
			if sym := l.checker.GetSymbolAtLocation(name); sym != nil {
				owner[sym] = clause
			}
			return
		}
		for _, e := range name.AsBindingPattern().Elements.Nodes {
			if e.Kind == ast.KindBindingElement {
				declare(clause, e.Name())
			}
		}
	}
	for _, c := range clauses {
		for _, st := range c.Statements() {
			switch st.Kind {
			case ast.KindVariableStatement:
				for _, d := range st.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
					declare(c, d.Name())
				}
			case ast.KindFunctionDeclaration, ast.KindClassDeclaration:
				declare(c, st.Name())
			}
		}
	}
	if len(owner) == 0 {
		return true
	}
	ok := true
	var visit func(clause, n *ast.Node) bool
	visit = func(clause, n *ast.Node) bool {
		if n.Kind == ast.KindIdentifier {
			if at, declared := owner[l.checker.GetSymbolAtLocation(n)]; declared && at != clause && ok {
				l.failf(n, "%s is declared in one case of the switch and used in another, which is not supported yet: declare it before the switch", n.Text())
				ok = false
			}
			return false
		}
		return n.ForEachChild(func(c *ast.Node) bool { return visit(clause, c) })
	}
	for _, c := range clauses {
		visit(c, c)
	}
	return ok
}
