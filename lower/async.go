package lower

import (
	"path"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/bundled"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Lowering async code (M2 plan, D2 and D3): async functions and arrows,
// `await`, `new Promise` with a resolve function, and the DOM's setTimeout and
// clearTimeout.
//
// Promise is TypeScript's own type, recognised by its declarations: every one
// must be in a bundled lib. The interface is spread across five of them, and a
// program that augments it has added members with nothing behind them.
//
// What is still refused by name: adopting one promise into another, .then
// and the other promise methods, an async executor, and a timer callback
// that is anything but `() => void`. reject came with errors (M6 step 4).

// firstTopLevelAwait returns file's first await outside any function, or nil.
// An ES module's top-level code may await, and then runs as an async body (M2
// step 7). TypeScript allows it only in a module, a file with an import or an
// export, which is why an empty `export {}` is accepted (exportDecl).
func firstTopLevelAwait(file *ast.SourceFile) *ast.Node {
	var found *ast.Node
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		switch {
		case found != nil:
			return true
		case n.Kind == ast.KindAwaitExpression:
			found = n
			return true
		case ast.IsFunctionLike(n) || n.Kind == ast.KindClassDeclaration || n.Kind == ast.KindClassExpression:
			return false // its own scope: an await there is the function's
		}
		n.ForEachChild(visit)
		return false
	}
	file.AsNode().ForEachChild(visit)
	return found
}

// isAsync reports whether a function declaration or literal is async.
func isAsync(n *ast.Node) bool { return ast.GetFunctionFlags(n)&ast.FunctionFlagsAsync != 0 }

// inBody runs f with l.async set for a function body, restoring it after, so
// the body of a plain function nested in an async one is not async.
func (l *lowerer) inBody(async bool, f func()) {
	saved := l.async
	l.async = async
	defer func() { l.async = saved }()
	f()
}

// inFunc is inBody for a function of the given result, which a return in it
// is held to where the checker gives its value no slot: a function written
// without a result's annotation, whose `return 1` and `return "a"` each fill
// the union TypeScript inferred.
func (l *lowerer) inFunc(result ir.Type, async bool, f func()) {
	saved := l.returns
	l.returns = bodyResult(result, async)
	defer func() { l.returns = saved }()
	l.inBody(async, f)
}

// bodyResult is what a return statement in a function body carries: the
// function's result, or for an async function the promise's element.
func bodyResult(result ir.Type, async bool) ir.Type {
	if async && result.Kind == ir.KindPromise && result.Elem != nil {
		return *result.Elem
	}
	return result
}

func inBundledLib(decl *ast.Node) bool {
	f := ast.GetSourceFileOfNode(decl)
	return f != nil && bundled.IsBundled(string(f.FileName()))
}

// onlyInBundledLib reports whether every declaration of sym is in one of
// TypeScript's bundled libs, and, when file is not "", in that one.
func onlyInBundledLib(sym *ast.Symbol, file string) bool {
	if sym == nil || len(sym.Declarations()) == 0 {
		return false
	}
	for _, d := range sym.Declarations() {
		if !inBundledLib(d) || (file != "" && path.Base(string(ast.GetSourceFileOfNode(d).FileName())) != file) {
			return false
		}
	}
	return true
}

// promiseType maps TypeScript's Promise<T> onto the IR. ok reports whether t
// is that Promise at all; the type is ir.Invalid when T is not representable.
func (l *lowerer) promiseType(t *checker.Type) (ir.Type, bool) {
	sym := t.Symbol()
	if sym == nil || sym.Name() != "Promise" || sym.Flags()&ast.SymbolFlagsInterface == 0 || !onlyInBundledLib(sym, "") {
		return ir.Invalid, false
	}
	elem := l.typeFromType(l.checker.GetPromisedTypeOfPromise(t))
	if elem != ir.Void && !storable(elem) {
		return ir.Invalid, true
	}
	return ir.PromiseOf(elem), true
}

// asyncResult settles an async function's result. Without an annotation it is
// the promise the checker inferred.
func (l *lowerer) asyncResult(n *ast.Node, fn *ir.Func) {
	decl := n.AsFunctionDeclaration()
	if decl.Type == nil {
		sigs := l.checker.GetSignaturesOfType(l.checker.GetTypeAtLocation(decl.Name()), checker.SignatureKindCall)
		if len(sigs) == 1 {
			fn.Result = l.typeFromType(l.checker.GetReturnTypeOfSignature(sigs[0]))
		}
	}
	switch {
	case fn.Result == ir.Invalid && decl.Type == nil:
		// Inferred, as Promise<null> is from `return null`: refused here, as
		// a function's is (result.go), or nothing would.
		l.failf(n, "async function %s returns a type the backend cannot represent yet%s; annotating its result may help", fn.Name, l.reason())
	case fn.Result.Kind != ir.KindPromise && fn.Result != ir.Invalid:
		l.failf(n, "async function %s returns a type the backend cannot represent yet", fn.Name)
	}
}

// returnStmt lowers `return` and `return v`. In an async function, a v that
// is a promise is adopted, the function's promise settling as p does
// (promise.go).
func (l *lowerer) returnStmt(n *ast.Node) []ir.Stmt {
	s := n.AsReturnStatement()
	out := &ir.Return{Span: l.span(n)}
	if s.Expression != nil {
		v := l.exprOf(s.Expression)
		if v == nil {
			return nil
		}
		if a, ok := l.adopted(s.Expression, v); ok {
			if a == nil {
				return nil
			}
			if a.ExprType() == ir.Void {
				// A promise of nothing: wait for it, then return.
				return []ir.Stmt{&ir.ExprStmt{Expr: a, Span: out.Span}, out}
			}
			// The value it settles with fills the result's slot.
			if v = l.boxed(s.Expression, l.wrapped(s.Expression, l.widened(s.Expression, a))); v == nil {
				return nil
			}
		} else if v = l.fit(s.Expression, v); v == nil {
			return nil
		}
		if r := l.returns; (r.Kind == ir.KindMaybe || r.Mixed != nil) && !v.ExprType().Equal(r) && l.contextualType(s.Expression) == nil {
			if held := into(v, r); held.ExprType().Equal(r) {
				v = held
			}
		}
		out.Value = v
		if l.never(s.Expression, out.Value) { // errors.go
			return []ir.Stmt{&ir.ExprStmt{Expr: out.Value, Span: out.Span}}
		}
	}
	if l.discard && out.Value != nil {
		// A void slot: evaluate the value for its effects, then return.
		value := out.Value
		out.Value = nil
		return []ir.Stmt{&ir.ExprStmt{Expr: value, Span: out.Span}, out}
	}
	return []ir.Stmt{out}
}

func (l *lowerer) await(n *ast.Node) ir.Expr {
	if !l.async {
		// TypeScript rejects this first; lowering is the backstop.
		l.failf(n, "await is allowed only in an async function or at the top level of a module")
		return nil
	}
	value := l.expr(n.AsAwaitExpression().Expression)
	if value == nil {
		return nil
	}
	t := value.ExprType()
	if t.Kind != ir.KindPromise || t.Elem == nil {
		l.failf(n, "await needs a promise; awaiting a %s is not supported yet", t)
		return nil
	}
	return &ir.Await{Value: value, Typ: *t.Elem, Span: l.span(n)}
}

// newExpr lowers `new Promise((resolve) => …)` and `new Error(message)` and its
// kinds (errors.go), the only constructors so far.
func (l *lowerer) newExpr(n *ast.Node) ir.Expr {
	ne := n.AsNewExpression()
	callee := ne.Expression
	if callee.Kind == ast.KindIdentifier {
		if k, ok := errorKindOf(l.checker.GetSymbolAtLocation(callee)); ok {
			return l.newError(n, k, n.Arguments())
		}
		if callee.Text() == "Headers" && declaredForFetch(l.checker.GetSymbolAtLocation(callee)) {
			return l.newHeaders(n, n.Arguments()) // fetch_call.go
		}
		if sym := l.checker.GetSymbolAtLocation(callee); declaredForURL(sym) && callee.Text() == "URL" {
			return l.newURL(n, n.Arguments()) // url.go
		} else if declaredForURL(sym) && callee.Text() == "URLSearchParams" {
			return l.newSearchParams(n, n.Arguments())
		}
	}
	if callee.Kind != ast.KindIdentifier || callee.Text() != "Promise" ||
		!onlyInBundledLib(l.checker.GetSymbolAtLocation(callee), "") {
		if callee.Kind == ast.KindIdentifier {
			l.failf(n, "new %s is not supported yet", callee.Text())
		} else {
			l.failf(n, "new expression is not supported yet")
		}
		return nil
	}
	typ := l.typeOf(n)
	if typ.Kind != ir.KindPromise || typ.Elem == nil {
		l.failf(n, "this promise holds a type the backend cannot represent yet")
		return nil
	}
	var args []*ast.Node
	if ne.Arguments != nil {
		args = ne.Arguments.Nodes
	}
	if len(args) != 1 {
		l.failf(n, "new Promise takes 1 argument, its executor")
		return nil
	}
	exec := args[0]
	if exec.Kind != ast.KindArrowFunction && exec.Kind != ast.KindFunctionExpression {
		l.failf(exec, "new Promise needs its executor written inline, as (resolve) => { … }")
		return nil
	}
	if isAsync(exec) {
		l.failf(exec, "an async executor is not supported; the executor runs at once, so await inside an async function instead")
		return nil
	}
	params := exec.Parameters()
	if !l.closureShapeOK(exec) {
		return nil
	}

	// resolve is typed `(value: T | PromiseLike<T>) => void`. The union is
	// there for adopting another promise, which an executor's own resolve(p)
	// does through adopt (adoptingExecutor, promise.go), so what is left is a
	// plain function (ir.ResolveType). reject is typed
	// `(reason?: any) => void`, and takes its reason as an unknown holds it
	// (ir.RejectType): a call boxes it (boxedArgs), and leaving it out
	// passes undefined.
	elem := *typ.Elem
	for i, t := range []ir.Type{ir.ResolveType(elem), ir.RejectType()} {
		if i >= len(params) || params[i].Name().Kind != ast.KindIdentifier {
			continue
		}
		if sym := l.checker.GetSymbolAtLocation(params[i].Name()); sym != nil {
			if l.resolvers == nil {
				l.resolvers = map[*ast.Symbol]ir.Type{}
			}
			l.resolvers[sym] = t
		}
	}
	if adopt, ok := l.adoptingExecutor(n, exec, params, typ); ok { // promise.go
		return adopt
	}
	executor := l.closureFor(exec, ir.ExecutorType(elem).Sig, nil, true)
	if executor == nil {
		return nil
	}
	return &ir.NewPromise{Executor: executor, Typ: typ, Span: l.span(n)}
}

// resolverType is the type of a reference to an executor's resolve.
func (l *lowerer) resolverType(n *ast.Node) (ir.Type, bool) {
	if len(l.resolvers) == 0 || n.Kind != ast.KindIdentifier {
		return ir.Invalid, false
	}
	t, ok := l.resolvers[l.checker.GetSymbolAtLocation(n)]
	return t, ok
}

// resolvesWithPromise refuses resolve(p) for a promise p that adoptCall
// didn't make a call of the executor's adopt: a backstop, since both find
// the call by the same symbol and the argument's type.
func (l *lowerer) resolvesWithPromise(n *ast.Node, call *ir.Call) bool {
	if _, ok := l.resolverType(n.AsCallExpression().Expression); !ok {
		return false
	}
	for _, a := range call.Args {
		if a.ExprType().Kind == ir.KindPromise {
			l.failf(n, "resolving a promise with another promise is not supported yet; await it, then resolve with its value")
			return true
		}
	}
	return false
}

// voidCallback is the only callback type setTimeout accepts here.
var voidCallback = ir.FuncType(nil, ir.Void)

// timerCall lowers setTimeout and clearTimeout: the DOM's, or @types/node's,
// recognised by being declared only in lib.dom.d.ts and @types/node's
// timers.d.ts, so a program's own function of the same name is an ordinary
// call (D3). The DOM's setTimeout returns a number, and @types/node's a
// Timeout (S1 plan D12).
func (l *lowerer) timerCall(n *ast.Node, c *ast.CallExpression) (ir.Expr, bool) {
	callee := c.Expression
	if callee.Kind != ast.KindIdentifier || (callee.Text() != "setTimeout" && callee.Text() != "clearTimeout") ||
		!timerDeclared(l.checker.GetSymbolAtLocation(callee)) {
		return nil, false
	}
	var args []*ast.Node
	if c.Arguments != nil {
		args = c.Arguments.Nodes
	}

	if callee.Text() == "clearTimeout" {
		if len(args) != 1 {
			l.failf(n, "clearTimeout takes 1 argument, got %d", len(args))
			return nil, true
		}
		id := l.expr(args[0])
		if id == nil {
			return nil, true
		}
		if id.ExprType() != ir.Number && id.ExprType() != ir.HostOf(ir.HostTimeout) {
			l.failf(args[0], "clearTimeout takes what setTimeout returned, not a %s", id.ExprType())
			return nil, true
		}
		return &ir.HostCall{Op: ir.HostClearTimeout, Args: []ir.Expr{id}, Typ: ir.Void, Span: l.span(n)}, true
	}

	switch {
	case len(args) < 2:
		l.failf(n, "setTimeout without a delay is not supported yet; pass one, such as 0")
		return nil, true
	case len(args) > 2:
		l.failf(args[2], "setTimeout's extra arguments are not supported yet; pass values to the callback through a closure")
		return nil, true
	}
	cb := l.timerCallback(args[0])
	delay := l.expr(args[1])
	if cb == nil || delay == nil {
		return nil, true
	}
	if delay.ExprType() != ir.Number {
		l.failf(args[1], "setTimeout's delay must be a number, not a %s", delay.ExprType())
		return nil, true
	}
	id := ir.Number // the DOM's
	if l.nodeTimer(n) {
		id = ir.HostOf(ir.HostTimeout) // @types/node's (typesnode.go)
	}
	return &ir.HostCall{Op: ir.HostSetTimeout, Args: []ir.Expr{cb, delay}, Typ: id, Span: l.span(n)}, true
}

// timerCallback lowers setTimeout's callback, which must be a function taking
// nothing. A literal is emitted as `() => void` whatever it returns, as a
// timer drops the result. A function value must already be one, which is
// what rules out resolve for anything but Promise<void>: a timer would call
// it with no value.
func (l *lowerer) timerCallback(arg *ast.Node) ir.Expr {
	if l.checker.GetTypeAtLocation(arg).Flags()&checker.TypeFlagsStringLike != 0 {
		l.failf(arg, "a string handler for setTimeout is not supported; pass a function")
		return nil
	}
	if arg.Kind == ast.KindArrowFunction || arg.Kind == ast.KindFunctionExpression {
		if !l.closureShapeOK(arg) {
			return nil
		}
		own := l.typeOf(arg)
		if own.Kind != ir.KindFunc {
			l.failClosureType(arg)
			return nil
		}
		return l.closureFor(arg, own.Sig, voidCallback.Sig, false)
	}
	cb := l.expr(arg)
	if cb == nil {
		return nil
	}
	if !cb.ExprType().Equal(voidCallback) {
		l.failf(arg, "setTimeout's callback must take no arguments, and this one is %s; wrap the call in an arrow function", cb.ExprType())
		return nil
	}
	return cb
}

// promiseMemberCall refuses the promise methods by name, rather than as
// "only calls to a function by name". It reports whether it refused.
// Promise's statics are promiseCall's (promise.go).
func (l *lowerer) promiseMemberCall(n *ast.Node, c *ast.CallExpression) bool {
	if c.Expression.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	recv, name := c.Expression.Expression(), c.Expression.Name().Text()
	if l.typeOf(recv).Kind == ir.KindPromise {
		l.failf(n, "promise methods such as .%s are not supported yet; use await", name)
		return true
	}
	return false
}
