package lower

import (
	"strings"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/internal/checker"
	"github.com/zobstory/cakebear/ir"
)

// Frozen consts (M4 plan D10b). A request handler or a spawned function may
// not use an object or array declared outside it, because whatever else holds
// it could change it while the function runs (D10). A frozen const is the
// exception: a const whose type is readonly all the way down, and whose
// initialiser creates everything it holds, so nothing anywhere can change any
// of it. That is what lets a handler read a route table or a config object.
//
// Two things keep it so. TypeScript refuses a write through a readonly
// property or a ReadonlyArray. And lowering refuses a flow from a readonly
// type into a mutable one (readonlyFlow), which TypeScript allows for
// properties, so no mutable alias of any part of a frozen const can be made.

// frozenWhy says why decl, a const's declaration or a name its pattern binds,
// isn't frozen, or returns "" when it is. The answer is kept per declaration,
// since the race rule asks at every use.
func (l *lowerer) frozenWhy(decl *ast.Node) string {
	if why, ok := l.p.frozen[decl]; ok {
		return why
	}
	if l.p.frozen == nil {
		l.p.frozen = map[*ast.Node]string{}
	}
	l.p.frozen[decl] = "it refers to itself" // while it is being decided
	why := l.decideFrozen(decl)
	l.p.frozen[decl] = why
	return why
}

func (l *lowerer) decideFrozen(decl *ast.Node) string {
	if !isConstDecl(decl) {
		switch root := bindingRoot(decl); {
		case decl.Kind == ast.KindExportAssignment:
			return "it is the default export of an expression; declare it as a const and `export default` the const's name"
		case root != nil && root.Kind == ast.KindParameter:
			return "it is a parameter"
		case root != nil && root.Kind == ast.KindVariableDeclaration:
			return "it is a let"
		}
		return "it isn't a const"
	}
	if why := l.deepReadonly(l.checker.GetTypeAtLocation(decl.Name()), nil); why != "" {
		return "its type isn't readonly all the way down: " + why
	}
	root := bindingRoot(decl)
	init := root.Initializer()
	if init == nil {
		return "it has no initialiser"
	}
	return l.fresh(init)
}

// deepReadonly says what in a value of type t could be changed through it, or
// returns "": a primitive, or a ReadonlyArray or an object of readonly
// properties holding only such values. A function, a promise or a host value
// is refused, since what it captures or stands for can change.
func (l *lowerer) deepReadonly(t *checker.Type, seen map[*checker.Type]bool) string {
	if seen[t] {
		return ""
	}
	if seen == nil {
		seen = map[*checker.Type]bool{}
	}
	seen[t] = true
	if checker.IsTupleType(t) {
		return l.tupleReadonly(t, seen) // tuple.go
	}
	it := l.typeFromType(t)
	if members := objectMembers(t); len(members) > 1 && (it.Kind == ir.KindUnion || it.Kind == ir.KindObject) {
		for _, m := range members { // each member, and not what they share (union.go)
			if why := l.deepReadonly(m, seen); why != "" {
				return why
			}
		}
		return ""
	}
	switch it.Kind {
	case ir.KindMaybe:
		// Frozen when what it may hold is; null and undefined are values.
		return l.deepReadonly(l.checker.GetNonNullableType(t), seen)
	case ir.KindArray:
		if !l.isReadonlyArray(t) {
			return withArticle(it.String()) + " is mutable; write `readonly " + it.String() + "`"
		}
		return l.deepReadonly(l.checker.GetElementTypeOfArrayType(t), seen)
	case ir.KindDict:
		info := l.checker.GetIndexInfosOfType(t)[0]
		if !info.IsReadonly() {
			return "its keys can be written; write `Readonly<Record<string, …>>`, or a `readonly` index signature"
		}
		return l.deepReadonly(info.ValueType(), seen)
	case ir.KindObject:
		for _, prop := range l.checker.GetPropertiesOfType(t) {
			if !l.checker.IsReadonlySymbol(prop) {
				return "property `" + prop.Name() + "` isn't readonly"
			}
			if why := l.deepReadonly(l.checker.GetTypeOfSymbol(prop), seen); why != "" {
				return why
			}
		}
		return ""
	case ir.KindFunc:
		// What a function captures can change, so a frozen const holds
		// only functions the race rule sees into: fresh holds each to
		// that (freshFunc), and the rule summarises the const as it does
		// a function (racetable.go).
		return ""
	case ir.KindPromise:
		return "it holds a promise"
	case ir.KindHost:
		return "it holds " + aType(it)
	case ir.KindUnknown:
		if it.Mixed != nil {
			// A mixed union is frozen when each thing it may hold is.
			for _, m := range l.checker.GetNonNullableType(t).Types() {
				if why := l.deepReadonly(m, seen); why != "" {
					return why
				}
			}
			return ""
		}
		// What it holds is known only at run time, and may be an object
		// held elsewhere: a call's result, say.
		return "it is an unknown, which may hold an object or an array that can change"
	case ir.KindError:
		// An Error never changes once made: lowering refuses writes to its
		// message and name (lower.go's assignment), it has no other field
		// a program can reach, and the runtime sets its own only while
		// making one. So any Error is frozen, wherever it came from (M6
		// plan D10, amended 2026-10-27). ⚠ Revisit when an Error gains a
		// field that can change: Error's options (a cause), or the
		// program's own Error classes (M12).
		return ""
	case ir.KindInvalid:
		return "it holds a type the backend cannot represent yet"
	}
	return "" // a primitive, or one of cakebear's extension types
}

// isReadonlyArray reports whether t is ReadonlyArray<T>, which
// `readonly T[]` also spells.
func (l *lowerer) isReadonlyArray(t *checker.Type) bool {
	if !l.checker.IsArrayType(t) || t.ObjectFlags()&checker.ObjectFlagsReference == 0 {
		return false
	}
	sym := t.Target().Symbol()
	return sym != nil && sym.Name() == "ReadonlyArray" && onlyInBundledLib(sym, "")
}

// fresh says what in the initialiser n of a frozen const might also be held
// elsewhere, or returns "": every object and array in it is a literal written
// there, or another frozen const. A primitive can come from anything.
func (l *lowerer) fresh(n *ast.Node) string {
	n = ast.SkipParentheses(n)
	t := l.typeOf(n)
	if t.Kind == ir.KindMaybe && t.Elem != nil {
		t = *t.Elem // a maybe object is an object, held elsewhere or not
	}
	switch {
	case t.Kind == ir.KindObject, t.Kind == ir.KindArray, t.Kind == ir.KindDict, t.Kind == ir.KindUnion:
	case t.Mixed != nil && len(t.Mixed.Objects()) > 0: // a mixed union that may be one
	case t.Kind == ir.KindFunc:
		if n.Kind != ast.KindAsExpression && n.Kind != ast.KindSatisfiesExpression {
			return l.freshFunc(n) // frozenflow.go
		}
	default:
		return ""
	}
	switch n.Kind {
	case ast.KindAsExpression, ast.KindSatisfiesExpression:
		return l.fresh(n.Expression())
	case ast.KindObjectLiteralExpression:
		for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
			var why string
			switch p.Kind {
			case ast.KindPropertyAssignment:
				why = l.fresh(p.AsPropertyAssignment().Initializer)
			case ast.KindShorthandPropertyAssignment:
				if l.typeOf(p.Name()).Kind == ir.KindFunc {
					why = l.freshFuncNamed(p.Name(), l.checker.GetShorthandAssignmentValueSymbol(p))
				} else {
					why = l.freshName(p.Name(), l.checker.GetShorthandAssignmentValueSymbol(p))
				}
			case ast.KindMethodDeclaration: // a function written here
			default:
				why = "it holds a " + describeKind(p.Kind)
			}
			if why != "" {
				return why
			}
		}
		return ""
	case ast.KindArrayLiteralExpression:
		for _, e := range n.AsArrayLiteralExpression().Elements.Nodes {
			if why := l.fresh(e); why != "" {
				return why
			}
		}
		return ""
	case ast.KindIdentifier:
		return l.freshName(n, l.checker.GetSymbolAtLocation(n))
	}
	return "it holds a value from a " + describeKind(n.Kind) + ", which something else may hold too; build it from literals"
}

// freshName says why the aggregate name refers to, sym, might be held
// elsewhere, or returns "" when it is a frozen const.
func (l *lowerer) freshName(name *ast.Node, sym *ast.Symbol) string {
	sym = l.p.resolve(sym)
	if sym == nil || sym.ValueDeclaration() == nil {
		return "it holds `" + name.Text() + "`, which cakebear can't see"
	}
	if why := l.frozenWhy(sym.ValueDeclaration()); why != "" {
		return "it holds `" + name.Text() + "`, which isn't frozen: " + why
	}
	return ""
}

// readonlyFlow says where a value of type src flowing into a slot of type dst
// would be writable through dst though readonly in src, or returns "".
// TypeScript allows that for properties; cakebear refuses it, so that no
// mutable alias of a frozen const can be made. The walk follows the IR's own
// kinds, so it enters only shapes, arrays, promises and function types the
// subset holds, never a library's types. A function type is checked both
// ways: its result flows out, and its parameters flow in.
func (l *lowerer) readonlyFlow(src, dst *checker.Type, seen map[[2]*checker.Type]bool) string {
	if src == nil || dst == nil || src == dst || seen[[2]*checker.Type{src, dst}] {
		return ""
	}
	if seen == nil {
		seen = map[[2]*checker.Type]bool{}
	}
	seen[[2]*checker.Type{src, dst}] = true
	c := l.checker
	if why, ok := l.unionFlow(src, dst, seen); ok { // union.go
		return why
	}
	if dst.Flags()&checker.TypeFlagsUnknown != 0 { // frozenflow.go
		return l.unknownFlow(src)
	}
	if why, ok := l.mixedFlow(src, dst, seen); ok { // frozenflow.go
		return why
	}
	kind := l.typeFromType(dst).Kind
	if l.typeFromType(src).Kind != kind {
		return ""
	}
	if checker.IsTupleType(src) || checker.IsTupleType(dst) {
		return l.tupleFlow(src, dst, seen) // tuple.go
	}
	switch kind {
	case ir.KindMaybe:
		return l.readonlyFlow(c.GetNonNullableType(src), c.GetNonNullableType(dst), seen)
	case ir.KindArray:
		if l.isReadonlyArray(src) && !l.isReadonlyArray(dst) { // only a cast gets here: TypeScript refuses the flow
			return c.TypeToString(src) + " is readonly, and " + c.TypeToString(dst) + " is not"
		}
		return l.readonlyFlow(c.GetElementTypeOfArrayType(src), c.GetElementTypeOfArrayType(dst), seen)
	case ir.KindPromise:
		return l.readonlyFlow(c.GetPromisedTypeOfPromise(src), c.GetPromisedTypeOfPromise(dst), seen)
	case ir.KindDict:
		s, d := c.GetIndexInfosOfType(src)[0], c.GetIndexInfosOfType(dst)[0]
		if s.IsReadonly() && !d.IsReadonly() {
			return "its keys are readonly in " + c.TypeToString(src) + " and not in " + c.TypeToString(dst)
		}
		return l.readonlyFlow(s.ValueType(), d.ValueType(), seen)
	case ir.KindObject:
		for _, d := range c.GetPropertiesOfType(dst) {
			s := c.GetPropertyOfType(src, d.Name())
			if s == nil {
				continue
			}
			if c.IsReadonlySymbol(s) && !c.IsReadonlySymbol(d) {
				return "`" + d.Name() + "` is readonly in " + c.TypeToString(src) + " and not in " + c.TypeToString(dst)
			}
			if why := l.readonlyFlow(c.GetTypeOfSymbol(s), c.GetTypeOfSymbol(d), seen); why != "" {
				return why
			}
		}
	case ir.KindFunc:
		ss, ds := c.GetSignaturesOfType(src, checker.SignatureKindCall), c.GetSignaturesOfType(dst, checker.SignatureKindCall)
		if len(ss) != 1 || len(ds) != 1 {
			return ""
		}
		if why := l.readonlyFlow(c.GetReturnTypeOfSignature(ss[0]), c.GetReturnTypeOfSignature(ds[0]), seen); why != "" {
			return "its result: " + why
		}
		sps, dps := ss[0].Parameters(), ds[0].Parameters()
		for i := 0; i < len(sps) && i < len(dps); i++ {
			if given := c.GetTypeOfSymbol(dps[i]); l.readonlyFlow(given, c.GetTypeOfSymbol(sps[i]), seen) != "" {
				return "its parameter " + sps[i].Name() + " is given a " + c.TypeToString(given) + ", and " +
					l.readonlyFlow(given, c.GetTypeOfSymbol(sps[i]), nil)
			}
		}
	}
	return ""
}

// readonlyOK refuses, at n, a value of a readonly type filling a slot of a
// mutable one (readonlyFlow). Only a value that is or holds an object can be
// changed through its slot. A function literal is held to its slot where it
// is lowered (closureFor), parameters and all. An object literal is held to
// its slot as a whole, which covers a shorthand property in it.
//
// The value an unannotated pattern destructures, `const { a } = n`, needs no
// exception: the checker's contextual type there is one it makes up from the
// pattern, `{ a: any }`, which no shape matches, so readonlyFlow finds nothing.
func (l *lowerer) readonlyOK(n *ast.Node, v ir.Expr) bool {
	if !aliasable(v.ExprType()) || n.Kind == ast.KindArrowFunction || n.Kind == ast.KindFunctionExpression {
		return true
	}
	dst := l.contextualType(n)
	if dst == nil {
		return true
	}
	if dst.Flags()&checker.TypeFlagsUnknown != 0 {
		return !l.readonlyAsUnknown(n, v) // frozenflow.go
	}
	src := l.checker.GetTypeAtLocation(n)
	if why := l.readonlyFlow(src, dst, nil); why != "" {
		l.failReadonlyFlow(n, src, dst, why)
		return false
	}
	return true
}

// failReadonlyFlow refuses, at n, a flow readonlyFlow found.
func (l *lowerer) failReadonlyFlow(n *ast.Node, src, dst *checker.Type, why string) {
	l.failf(n, "a %s can't be used as a %s: %s; cakebear refuses a readonly value where a mutable one is wanted, so nothing frozen can be changed through another name",
		l.checker.TypeToString(src), l.checker.TypeToString(dst), why)
}

// withArticle puts "a" or "an" before name, by its first letter.
func withArticle(name string) string {
	if name != "" && strings.ContainsRune("AEIOUaeiou", rune(name[0])) {
		return "an " + name
	}
	return "a " + name
}
