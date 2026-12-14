// Package lower translates the checked TypeScript AST into cakebear IR.
//
// It is the only package that sees both worlds: it imports the forked compiler
// for the AST and the checker, and ir/ for the output. That isolation is
// deliberate -- ir/ stays free of upstream so backend/ can be extracted, and
// this is where the coupling is paid for instead.
//
// The Phase-1 language subset is enforced here, not in the checker. cakec
// type-checks all of TypeScript; this package decides what the backend can
// currently give a representation to, and refuses the rest with a diagnostic
// naming the construct rather than failing somewhere in codegen.
package lower

import (
	"fmt"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/internal/scanner"
	"github.com/zobstory/cakebear/ir"
	"github.com/zobstory/cakebear/types"
)

// Kind separates the two very different things lowering can refuse.
type Kind int

const (
	// Unsupported is a construct a later phase will handle. Nothing is wrong
	// with the source; the backend just cannot represent it yet.
	Unsupported Kind = iota
	// Invalid is a genuine error in the source that no future phase will make
	// legal, such as a literal outside its type's range.
	//
	// Conflating the two would be a lie in both directions: it tells someone
	// their correct-but-early code is broken, and tells someone whose value is
	// out of range to wait for a release that will never fix it.
	Invalid
)

// Error is something lowering refused, with a span so the CLI can point at it.
type Error struct {
	Span ir.Span
	Msg  string
	Kind Kind
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Span, e.Msg)
}

// lowerer lowers one module of a program.
type lowerer struct {
	p       *program
	file    *ast.SourceFile
	checker *checker.Checker
	name    string
	errs    []*Error
	// funcDepth counts function types being mapped, to stop a recursive one.
	funcDepth int
	// discard drops what a function literal filling a void slot returns.
	discard bool
	returns ir.Type // what a return in the function being lowered carries
	// async is set while lowering an async body, where an await may be.
	async bool
	// resolvers holds the type of each Promise executor's resolve parameter,
	// which the checker types as a union the IR cannot hold (async.go).
	resolvers map[*ast.Symbol]ir.Type
	// adopters names the adopt beside an adopting executor's resolve.
	adopters map[*ast.Symbol]string
	// why says what the type mapped last can't represent, for the message
	// refusing it (object.go); typeDepth tells the outermost mapping, which
	// starts it afresh, from those it makes of the type's parts.
	why       string
	typeDepth int
	// temps counts the names lowering makes up, such as for the object a
	// pattern destructures (destructure.go).
	temps int
	// native holds, while a conversion's argument is lowered, the
	// arithmetic in it that is native to the conversion's type (arith.go).
	native map[*ast.Node]ir.Type
	// held maps the receiver of each optional chain's `?.`, while the chain
	// is lowered, to its tested value, and chaining marks the chain's last
	// link, which then lowers as a plain one (cond.go).
	held     map[*ast.Node]ir.Expr
	switches map[*ast.Node]*switched // the switches being lowered (switch.go)
	chaining map[*ast.Node]bool
}

// module lowers the lowerer's file into a module of the program.
func (l *lowerer) module() *ir.Module {
	m := &ir.Module{Name: l.name, File: string(l.file.FileName()), Lines: stripTypes(l.file)}
	if await := firstTopLevelAwait(l.file); await != nil {
		m.Async = true
		// M3 plan D8: an importer of a module with a top-level await waits for
		// it, and ES interleaves sibling async modules. Not reproduced yet.
		if l.file != l.p.entry {
			l.failf(await, "a top-level await is supported only in the entry module; every module importing this one would have to wait for it")
		}
	}
	for _, stmt := range l.file.AsNode().Statements() {
		switch stmt.Kind {
		case ast.KindFunctionDeclaration:
			if fn := l.function(stmt); fn != nil {
				m.Funcs = append(m.Funcs, fn)
			}
		case ast.KindImportDeclaration:
			if file := l.importDecl(stmt); file != "" {
				m.Imports = append(m.Imports, file)
			}
		case ast.KindExportDeclaration:
			if file := l.exportDecl(stmt); file != "" {
				m.Imports = append(m.Imports, file)
			}
		case ast.KindExportAssignment:
			l.inBody(m.Async, func() { m.Main = append(m.Main, l.defaultExport(stmt)...) })
		default:
			if stmt.Kind == ast.KindVariableStatement && ast.HasSyntacticModifier(stmt, ast.ModifierFlagsExport) {
				l.exportedVariables(stmt)
			}
			// With a top-level await, top-level code is an async body.
			l.inBody(m.Async, func() { m.Main = append(m.Main, l.stmt(stmt)...) })
		}
	}
	return m
}

func (l *lowerer) span(n *ast.Node) ir.Span {
	// Pos() includes leading trivia, so it points at the end of whatever came
	// before -- a statement on line 2 would report line 1. GetTokenPosOfNode
	// skips the trivia, which is what diagnostics mean by a node's position.
	pos := scanner.GetTokenPosOfNode(n, l.file, false /*includeJSDoc*/)
	end := n.End()
	line, col := lineAndColumn(l.file, pos)
	return ir.Span{
		File:  string(l.file.FileName()),
		Start: pos,
		End:   end,
		Line:  line + 1,
		Col:   col + 1,
	}
}

// failf records a construct the backend does not support yet.
func (l *lowerer) failf(n *ast.Node, format string, args ...any) {
	l.errs = append(l.errs, &Error{Span: l.span(n), Msg: fmt.Sprintf(format, args...), Kind: Unsupported})
}

// invalidf records a genuine error in the source, which no later phase will make
// legal.
func (l *lowerer) invalidf(n *ast.Node, format string, args ...any) {
	l.errs = append(l.errs, &Error{Span: l.span(n), Msg: fmt.Sprintf(format, args...), Kind: Invalid})
}

// typeOf maps the checked type of a node onto the IR's type surface.
func (l *lowerer) typeOf(n *ast.Node) ir.Type {
	if t, ok := l.resolverType(n); ok {
		return t
	}
	if v, ok := l.held[n]; ok {
		return v.ExprType()
	}
	return chainLinkType(n, l.typeFromType(l.checker.GetTypeAtLocation(n)))
}

// typeFromType maps a checked TypeScript type onto the IR's type surface.
func (l *lowerer) typeFromType(t *checker.Type) ir.Type {
	if t == nil {
		return ir.Invalid
	}
	if l.typeDepth == 0 {
		l.why = ""
	}
	l.typeDepth++
	defer func() { l.typeDepth-- }()

	// cakebear's extensions are checked first: they are intersections whose
	// primitive half would otherwise match below and lose the brand, turning
	// an i32 back into a float64.
	if brand := types.BrandOf(l.checker, t); brand != "" {
		return extensionType(brand)
	}

	flags := t.Flags()
	switch {
	case flags&checker.TypeFlagsAnyOrUnknown != 0:
		return l.anyOrUnknown(flags) // errors.go
	case flags&checker.TypeFlagsNumberLike != 0:
		return ir.Number
	case flags&checker.TypeFlagsStringLike != 0:
		return ir.String
	case flags&checker.TypeFlagsBooleanLike != 0:
		return ir.Boolean
	case flags&(checker.TypeFlagsVoid|checker.TypeFlagsNever) != 0:
		// never is what a function that ends in a throw returns: nothing a
		// caller can use (M6 plan D1). A binding of either is refused.
		return ir.Void
	case flags&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0:
		// A binding of null alone has nothing to hold; null and undefined as
		// values are NullLit and UndefinedLit, and a maybe's states (maybe.go).
		l.because("a type that is only " + l.checker.TypeToString(t) + " is not supported yet; give it a type it may also be")
		return ir.Invalid
	default:
		// Promises and host types first: both are objects with members, and
		// funcType would refuse them for having properties.
		if p, ok := l.promiseType(t); ok {
			return p
		}
		if h := l.hostType(t); h != ir.HostNone {
			return ir.HostOf(h)
		}
		if isErrorType(t) {
			return ir.Error // errors.go (M6 plan D4)
		}
		switch {
		case flags&checker.TypeFlagsUnion != 0:
			return l.unionType(t) // maybe.go
		case flags&checker.TypeFlagsIntersection != 0:
			return l.intersectionType(t) // intersection.go
		case l.checker.IsArrayType(t):
			return l.arrayType(t)
		case checker.IsTupleType(t):
			return l.tupleType(t) // tuple.go
		case l.isObjectType(t):
			return l.objectType(t)
		}
		return l.funcType(t)
	}
}

func (l *lowerer) function(n *ast.Node) *ir.Func {
	decl := n.AsFunctionDeclaration()

	name := ast.InternalSymbolNameDefault // an anonymous default (defaults.go)
	if decl.Name() != nil {
		name = decl.Name().Text()
	}
	if decl.Body == nil {
		if n.Flags&ast.NodeFlagsAmbient == 0 { // `declare function f()` has no code, as a const's
			l.failf(n, "function %s has no body; overload signatures are not supported yet", name)
		}
		return nil
	}

	fn := &ir.Func{Name: name, Span: l.span(n)}
	var prologues []func() []ir.Stmt // what opens the body: defaults, patterns (params.go)

	if decl.Parameters != nil {
		for _, p := range decl.Parameters.Nodes {
			param := p.AsParameterDeclaration()
			if param.Name() == nil {
				l.invalidf(p, "a parameter with no name")
				continue
			}
			t := l.signatureParam(p)
			if t == ir.Invalid {
				l.failf(p, "parameter %s has a type the backend cannot represent yet%s", bindingText(param.Name()), l.reason())
				continue
			}
			name, open, ok := l.param(p, t)
			if !ok {
				continue
			}
			if open != nil {
				prologues = append(prologues, open)
			}
			appended := open == nil && param.Name().Kind == ast.KindIdentifier && l.appended(param.Name())
			fn.Params = append(fn.Params, ir.Param{Name: name, Type: t, Appended: appended, Span: l.span(p)})
		}
	}

	l.funcResult(n, fn)
	l.inFunc(fn.Result, fn.Async, func() { fn.Body = append(opening(prologues), l.block(decl.Body)...) })
	fn.Body = undefinedReturns(fn.Body, returnedType(fn.Result, fn.Async), fn.Span)
	return fn
}

func (l *lowerer) block(n *ast.Node) []ir.Stmt {
	if n == nil {
		return nil
	}
	var out []ir.Stmt
	for _, s := range n.Statements() {
		out = append(out, l.stmt(s)...)
	}
	return out
}

// stmt returns a slice because one TypeScript statement can lower to several:
// `const a = 1, b = 2;` is a single VariableStatement holding two declarations.
func (l *lowerer) stmt(n *ast.Node) []ir.Stmt {
	switch n.Kind {
	case ast.KindVariableStatement:
		return l.varStatement(n)

	case ast.KindExpressionStatement:
		return l.exprStatement(n, n.AsExpressionStatement().Expression)

	case ast.KindIfStatement:
		s := n.AsIfStatement()
		cond := l.condition(s.Expression)
		if cond == nil {
			return nil
		}
		out := &ir.If{Cond: cond, Then: l.statementBody(s.ThenStatement), Span: l.span(n)}
		if s.ElseStatement != nil {
			out.Else = l.statementBody(s.ElseStatement)
		}
		return []ir.Stmt{out}

	case ast.KindWhileStatement:
		s := n.AsWhileStatement()
		cond := l.condition(s.Expression)
		if cond == nil {
			return nil
		}
		return []ir.Stmt{&ir.While{Cond: cond, Body: l.statementBody(s.Statement), Span: l.span(n)}}

	case ast.KindReturnStatement:
		return l.returnStmt(n)

	case ast.KindForStatement:
		return l.forStmt(n)

	case ast.KindForOfStatement:
		return l.forOf(n)

	case ast.KindBreakStatement, ast.KindContinueStatement:
		return l.jump(n)

	case ast.KindSwitchStatement:
		return l.switchStmt(n) // switch.go

	case ast.KindThrowStatement, ast.KindTryStatement:
		return l.errorStmt(n) // errors.go

	case ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration:
		// Types alone: erased at runtime, so there is nothing to lower.
		return nil

	case ast.KindBlock:
		return l.block(n)

	case ast.KindEmptyStatement:
		return nil

	default:
		if n.Kind == ast.KindModuleDeclaration && strippedNamespace(n) {
			return nil // `declare global`, `declare module "x"`: types alone (module.go)
		}
		l.failf(n, "%s is not supported yet", describeKind(n.Kind))
		return nil
	}
}

// statementBody normalises `if (c) x;` and `if (c) { x }` to the same shape.
func (l *lowerer) statementBody(n *ast.Node) []ir.Stmt {
	if n == nil {
		return nil
	}
	if n.Kind == ast.KindBlock {
		return l.block(n)
	}
	return l.stmt(n)
}

func (l *lowerer) varStatement(n *ast.Node) []ir.Stmt {
	list := n.AsVariableStatement().DeclarationList
	if list == nil || n.Flags&ast.NodeFlagsAmbient != 0 {
		return nil // `declare const x: T`: no code, and a read is refused (module.go)
	}
	return l.declarations(n, list)
}

// declarations lowers a list of const or let declarations, from a statement
// or a for loop's first clause. at is where a refusal of the whole list
// points.
func (l *lowerer) declarations(at, list *ast.Node) []ir.Stmt {
	n := at
	declList := list.AsVariableDeclarationList()

	// `var` is hoisted and function-scoped; `const` and `let` are not. Rather
	// than emit something with subtly different scoping, refuse it.
	mutable := declList.Flags&ast.NodeFlagsConst == 0
	if declList.Flags&(ast.NodeFlagsConst|ast.NodeFlagsLet) == 0 {
		l.failf(n, "`var` is not supported; use `const` or `let`")
		return nil
	}

	var out []ir.Stmt
	for _, d := range declList.Declarations.Nodes {
		decl := d.AsVariableDeclaration()
		if decl.Name() == nil {
			l.invalidf(d, "a declaration with no name")
			continue
		}
		if decl.Name().Kind != ast.KindIdentifier {
			if decl.Initializer == nil {
				l.invalidf(d, "a destructuring declaration with no initialiser")
				continue
			}
			topLevel := at.Parent != nil && at.Parent.Kind == ast.KindSourceFile
			if stmts, ok := l.allDestructured(decl.Name(), decl.Initializer, mutable, topLevel); ok { // promise.go
				out = append(out, stmts...)
				continue
			}
			// exprOf: the checker types the value's slot by the pattern,
			// `{ a?: number }` for `{ a = 2 }`, which is no slot of its own.
			if init := l.exprOf(decl.Initializer); init != nil {
				out = append(out, l.destructure(d, decl.Name(), init, mutable, topLevel)...)
			}
			continue
		}
		name := decl.Name().Text()
		t := l.typeOf(decl.Name())
		if t == ir.Invalid {
			if why := l.reason(); decl.Initializer == nil || !l.explainInitializer(decl.Initializer) {
				l.failf(d, "%s has a type the backend cannot represent yet%s", name, why)
			}
			continue
		}
		// A declaration with no value: a maybe is undefined until it is given
		// one, and anything else holds Go's zero value (Init nil), which
		// TypeScript makes sure nothing reads before an assignment, but for a
		// closure called before it (see the accepted differences).
		var init ir.Expr
		if t.Kind == ir.KindMaybe {
			init = &ir.Empty{Typ: t, Span: l.span(d)}
		}
		if decl.Initializer != nil {
			if t, init = l.initialized(d, t); init == nil { // dict.go
				continue
			}
		}
		out = append(out, &ir.VarDecl{
			Name: name, Type: t, Init: init, Mutable: mutable, Appended: l.appended(decl.Name()), Span: l.span(d),
		})
	}
	return out
}

// explainInitializer reports why a variable's initialiser cannot be stored,
// for the initialisers that can say more than "has a type the backend cannot
// represent": a function literal (async, a rest parameter, …), one of
// node:http's members used as a value, and a library global such as parseInt.
// It reports whether it said anything.
func (l *lowerer) explainInitializer(init *ast.Node) bool {
	if call, ok := l.jsonResult(init); ok { // unknown_json.go
		l.expr(call) // which says to give the result the type unknown
		return true
	}
	var name *ast.Node
	switch init.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return !l.closureShapeOK(init)
	case ast.KindIdentifier:
		name = init
	case ast.KindPropertyAccessExpression:
		name = init.Name()
	default:
		return false
	}
	if m, found, _ := l.hostMemberOf(l.checker.GetSymbolAtLocation(name)); found {
		l.failHostValue(init, m)
		return true
	}
	if init.Kind == ast.KindIdentifier && l.libraryName(init) {
		l.failOutside(init, init, "global")
		return true
	}
	return false
}

func (l *lowerer) assignment(stmt *ast.Node, bin *ast.BinaryExpression) []ir.Stmt {
	if out, ok := l.fieldSet(stmt, bin.Left, bin.Right); ok {
		return out
	}
	if out, ok := l.arrayAssign(stmt, bin.Left, bin.Right); ok {
		return out
	}
	if bin.Left.Kind == ast.KindPropertyAccessExpression && isErrorType(l.checker.GetTypeAtLocation(bin.Left.Expression())) {
		l.failf(stmt, "assigning an Error's %s is not supported yet: cakebear's Errors don't change once made", bin.Left.Name().Text())
		return nil
	}
	if bin.Left.Kind != ast.KindIdentifier {
		l.failf(stmt, "only assignment to a simple variable is supported yet")
		return nil
	}
	value := l.expr(bin.Right)
	if value == nil {
		return nil
	}
	name, module := l.ref(bin.Left)
	if a := appendStmt(l.span(stmt), name, module, value); a != nil {
		return []ir.Stmt{a}
	}
	return []ir.Stmt{&ir.Assign{
		Name: name, Module: module, Value: value, Span: l.span(stmt),
	}}
}
