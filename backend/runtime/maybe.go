package runtime

import (
	"fmt"
	"reflect"
)

// Maybe is `T | null | undefined` (M5 plan D2): a T, null or undefined.
// Its zero value is undefined, so a field or a variable nothing has set
// reads as undefined, as in JavaScript.
//
// A Maybe that is null or undefined holds T's zero value, and nothing else
// ever, so Go's == on two Maybes is JavaScript's ===: the states, then the
// values, NaN unequal to itself and -0 equal to 0, as for a T.
type Maybe[T any] struct {
	v     T
	state maybeState
}

type maybeState uint8

const (
	stateUndefined maybeState = iota // the zero value
	stateNull
	stateValue
)

// Some is v, as a Maybe.
func Some[T any](v T) Maybe[T] { return Maybe[T]{v: v, state: stateValue} }

// NullOf is null, as a Maybe of T. Undefined is the zero Maybe.
func NullOf[T any]() Maybe[T] { return Maybe[T]{state: stateNull} }

// OrUndefined is v as a `T | undefined`, for a read that may find nothing
// (D9): v, or undefined when ok is false. It takes a comma-ok result as it
// comes, `OrUndefined(xs.Pop())`.
func OrUndefined[T any](v T, ok bool) Maybe[T] {
	if !ok {
		return Maybe[T]{}
	}
	return Some(v)
}

// MaybeOrUndefined is OrUndefined for a read of a maybe, an element of a
// `(T | undefined)[]`: the element as it is, whose own undefined is the
// read's, or undefined when there is none. A Maybe of a Maybe would hold a
// state no JavaScript value has.
func MaybeOrUndefined[T any](v Maybe[T], ok bool) Maybe[T] {
	if !ok {
		return Maybe[T]{}
	}
	return v
}

// IsUndefined is `m === undefined`.
func (m Maybe[T]) IsUndefined() bool { return m.state == stateUndefined }

// IsNull is `m === null`.
func (m Maybe[T]) IsNull() bool { return m.state == stateNull }

// IsEmpty is `m == null`: null or undefined.
func (m Maybe[T]) IsEmpty() bool { return m.state != stateValue }

// Must is m as the T TypeScript has narrowed it to (D4). TypeScript's
// narrowing can be unsound, as when a callback empties a property between
// the check and the use, and where Node would carry on with undefined, this
// panics, saying so. what names the value, for the message.
//
// Assert is the same for a program's own `m!`, which can be wrong too. The
// Read, Write, Delete, In and Iterate forms of each are for an m the program
// reads a property of, writes one of, deletes one of, looks for one in with
// `in`, or iterates, where Node throws: so these throw the TypeError Node
// throws, made at site (M6 plan D9, R32). key names the property as Node's
// message does, quoted, 'x' or '0', or as "an index" for one the program
// computes, which cakebear fails before evaluating. An iterated m's message
// is what, then " is not iterable", so what is the expression as V8 writes
// it (R33): `box.list`, or for a call `get is not a function or its return
// value`.
func (m Maybe[T]) Must(what string) T   { return m.unwrap(what, false, useValue, "", nil) }
func (m Maybe[T]) Assert(what string) T { return m.unwrap(what, true, useValue, "", nil) }

// Found is Must for a dictionary's `d[k]` used as the value TypeScript
// types it as, without noUncheckedIndexedAccess: the V of a key d may not
// have (S2 plan D3). A test of the read sees the undefined; a use of it as
// a V stops here, where Node carries on with undefined.
func (m Maybe[T]) Found(what string) T {
	if m.state != stateValue {
		panic(fmt.Sprintf("cakebear: %s is %s: the key isn't there, and the program uses the value as one that is (Node carries on with %s)", what, m.emptyName(), m.emptyName()))
	}
	return m.v
}

// Callee is m as the function a call calls, `o.f(x)` for an f that may be
// null or undefined (S2 plan D9, R23, R24). Node reads the function, then
// evaluates the arguments, and only then finds it has nothing to call, so
// an empty m is no failure here: it is a function of F's type that throws
// Node's TypeError, `o.f is not a function`, when it is called, callee being
// the callee as V8 writes it. F is a function type.
func Callee[F any](m Maybe[F], callee string, site *Site) F {
	if m.state == stateValue {
		return m.v
	}
	return reflect.MakeFunc(reflect.TypeFor[F](), func([]reflect.Value) []reflect.Value {
		throwError(ErrorType, callee+" is not a function", site)
		return nil
	}).Interface().(F)
}

func (m Maybe[T]) MustRead(what, key string, site *Site) T {
	return m.unwrap(what, false, useRead, key, site)
}
func (m Maybe[T]) AssertRead(what, key string, site *Site) T {
	return m.unwrap(what, true, useRead, key, site)
}
func (m Maybe[T]) MustWrite(what, key string, site *Site) T {
	return m.unwrap(what, false, useWrite, key, site)
}
func (m Maybe[T]) AssertWrite(what, key string, site *Site) T {
	return m.unwrap(what, true, useWrite, key, site)
}
func (m Maybe[T]) MustDelete(what string, site *Site) T {
	return m.unwrap(what, false, useDelete, "", site)
}
func (m Maybe[T]) AssertDelete(what string, site *Site) T {
	return m.unwrap(what, true, useDelete, "", site)
}
func (m Maybe[T]) MustIn(what, key string, site *Site) T {
	return m.unwrap(what, false, useIn, key, site)
}
func (m Maybe[T]) AssertIn(what, key string, site *Site) T {
	return m.unwrap(what, true, useIn, key, site)
}
func (m Maybe[T]) MustIterate(what string, site *Site) T {
	return m.unwrap(what, false, useIterate, "", site)
}
func (m Maybe[T]) AssertIterate(what string, site *Site) T {
	return m.unwrap(what, true, useIterate, "", site)
}

// unwrapUse is what the program does with an unwrapped value, which decides
// what Node does with an empty one.
type unwrapUse uint8

const (
	useValue   unwrapUse = iota // uses it: Node carries on with it
	useRead                     // reads a property of it: Node throws
	useWrite                    // writes a property of it: Node throws
	useDelete                   // deletes a property of it: Node throws
	useIn                       // is the right of `in`: Node throws
	useIterate                  // iterates it, with for…of: Node throws
)

func (m Maybe[T]) unwrap(what string, asserted bool, use unwrapUse, key string, site *Site) T {
	if m.state != stateValue {
		if use == useValue {
			panic(unwrapFailure(what, m.emptyName(), asserted))
		}
		throwError(ErrorType, unwrapError(what, m.emptyName(), use, key), site)
	}
	return m.v
}

// unwrapFailure says what was empty, why the program thought it wasn't, and
// that Node carries on with it.
func unwrapFailure(what, empty string, asserted bool) string {
	why := " where TypeScript had narrowed it to a value"
	if asserted {
		why = ", though a ! asserted it isn't"
	}
	return fmt.Sprintf("cakebear: %s is %s%s (Node carries on with %s)", what, empty, why, empty)
}

// unwrapError is the message of the TypeError Node 24.18 throws for use of
// an empty value, verbatim when key is the property's own.
func unwrapError(what, empty string, use unwrapUse, key string) string {
	switch use {
	case useRead:
		return fmt.Sprintf("Cannot read properties of %s (reading %s)", empty, key)
	case useWrite:
		return fmt.Sprintf("Cannot set properties of %s (setting %s)", empty, key)
	case useDelete:
		return "Cannot convert undefined or null to object"
	case useIn:
		return fmt.Sprintf("Cannot use 'in' operator to search for %s in %s", key, empty)
	}
	return what + " is not iterable"
}

func (m Maybe[T]) emptyName() string {
	if m.state == stateNull {
		return "null"
	}
	return "undefined"
}

// MaybeToString is ToString of m (D8): "undefined", "null", or str of its
// value, as a template literal or String() writes it.
func MaybeToString[T any](m Maybe[T], str func(T) string) string {
	if m.state != stateValue {
		return m.emptyName()
	}
	return str(m.v)
}

// maybe is what inspect, JSON.stringify and the cloner need of a Maybe[T],
// whatever T is.
type maybe interface {
	// maybeState is m's state, and its value when it has one.
	maybeState() (state maybeState, value any)
	// cloneMaybe copies m for a Cloner: its value, when it is an object or an
	// array, the way a T alone would be (D11).
	cloneMaybe(c *Cloner) any
}

func (m Maybe[T]) maybeState() (maybeState, any) {
	if m.state != stateValue {
		return m.state, nil
	}
	return m.state, m.v
}

func (m Maybe[T]) cloneMaybe(c *Cloner) any {
	if m.state != stateValue {
		return m
	}
	return Some(CloneValue(c, m.v))
}

// unwrapForLog is a Maybe as util.format sees it at the top level, where a
// string is written as it is: the value it holds, or the Maybe itself when
// it is empty, which inspect writes as undefined or null.
func unwrapForLog(v any) any {
	if m, ok := v.(maybe); ok {
		if state, value := m.maybeState(); state == stateValue {
			return value
		}
	}
	return v
}
