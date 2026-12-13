package ir

import (
	"errors"
	"fmt"
)

// CallValue is a call of a function that is a value where the call is, not
// a name (S2 plan D9): one held in a property, `o.f(x)`, in a dictionary,
// `handlers[k](x)`, or returned by a call, `make()(x)`. JavaScript reads
// the function, then evaluates the arguments, then calls.
//
// Fn is a function, or a maybe of one: a dictionary's read, a property a
// program asserts with `!`, or one TypeScript narrowed. Calling one that
// turns out to be null or undefined throws Node's TypeError, `o.f is not a
// function`, after the arguments were evaluated, as Node throws it. Callee
// is the callee as V8 writes it in that message, from the source.
type CallValue struct {
	Fn     Expr
	Args   []Expr
	Callee string
	Typ    Type
	Span   Span
}

func (*CallValue) isExpr()          {}
func (e *CallValue) ExprType() Type { return e.Typ }
func (e *CallValue) ExprSpan() Span { return e.Span }

// checkCallValue checks that x calls a function, with the arguments its
// parameters take, for the result it gives.
func checkCallValue(x *CallValue) error {
	ft := x.Fn.ExprType()
	if ft.Kind == KindMaybe && ft.Elem != nil {
		if x.Callee == "" {
			return errors.New("a call of a function that may be none, with no name for it")
		}
		ft = *ft.Elem
	}
	if ft.Kind != KindFunc || ft.Sig == nil {
		return fmt.Errorf("a call of a %s", x.Fn.ExprType())
	}
	if len(x.Args) != len(ft.Sig.Params) {
		return fmt.Errorf("a call of a %s with %d arguments", ft, len(x.Args))
	}
	for i, a := range x.Args {
		if !a.ExprType().Equal(ft.Sig.Params[i]) {
			return fmt.Errorf("argument %d of a call of a %s is a %s", i, ft, a.ExprType())
		}
	}
	if !x.Typ.Equal(ft.Sig.Result) {
		return fmt.Errorf("a call of a %s typed %s", ft, x.Typ)
	}
	return nil
}
