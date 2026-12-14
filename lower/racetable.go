package lower

import (
	"slices"

	"github.com/zobstory/cakebear/internal/ast"
	"github.com/zobstory/cakebear/ir"
)

// Tables of functions under the race rule (S2 plan, step 7). A const
// holding functions, a table of handlers or an object with methods, is
// frozen when its type is readonly all the way down and every function in
// its initialiser is one the rule sees into (frozen.go's fresh). To the
// rule such a const is a callable whose body is its initialiser: using
// the const may call any function in it, so what they touch, and what the
// functions they name touch, is what using it touches.

// collectTable adds decl, a variable's declaration, as a callable where it
// holds a function without being one. A let is refused before it is asked
// what it touches.
func (rc *raceChecker) collectTable(decl *ast.Node) {
	d := decl.AsVariableDeclaration()
	name, init := d.Name(), d.Initializer
	if name == nil || name.Kind != ast.KindIdentifier || init == nil {
		return
	}
	if t := rc.l.typeFromTypeQuiet(rc.l.checker.GetTypeAtLocation(name)); t.Kind == ir.KindFunc || !holdsFunction(t, nil) {
		return
	}
	rc.add(name, init)
}

// holdsFunction reports whether a value of type t holds a function
// anywhere in it.
func holdsFunction(t ir.Type, seen map[*ir.Shape]bool) bool {
	if t.Mixed != nil {
		return slices.ContainsFunc(t.Mixed.Members, func(m ir.Type) bool { return holdsFunction(m, seen) })
	}
	switch t.Kind {
	case ir.KindFunc:
		return true
	case ir.KindArray, ir.KindMaybe, ir.KindDict:
		return t.Elem != nil && holdsFunction(*t.Elem, seen)
	case ir.KindUnion:
		for _, m := range t.Union.Members {
			if holdsFunction(ir.ObjectOf(m), seen) {
				return true
			}
		}
	case ir.KindObject:
		if t.Shape == nil || seen[t.Shape] {
			return false
		}
		if seen == nil {
			seen = map[*ir.Shape]bool{}
		}
		seen[t.Shape] = true
		for _, f := range t.Shape.Fields {
			if holdsFunction(f.Type, seen) {
				return true
			}
		}
	}
	return false
}

// bodyOf is what the rule scans of a callable: a function's body, or the
// whole initialiser of a const that holds functions.
func bodyOf(fn *ast.Node) *ast.Node {
	if ast.IsFunctionLike(fn) {
		return fn.Body()
	}
	return fn
}
