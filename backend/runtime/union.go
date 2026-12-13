package runtime

import (
	"fmt"
	"strconv"
)

// Unions of objects (S2 plan D7, D12). A value of a union is an Object,
// one of its members' structs; the backend generates what tells them apart.

// NoMember is what a read through a union panics with for an object that
// is none of its members: a bug in cakebear, since TypeScript's checker
// and the checked cast let in no other.
func NoMember(o Object) string {
	return fmt.Sprintf("cakebear: a %T is no member of the union it was read as", o)
}

// DecodeTag is the value of v's property key, the tag a checked cast into
// a union picks the member by, or nil when v has none. v is an object, or
// a mismatch.
func DecodeTag(v any, at *DecodePath, key string) any {
	src := DecodeObject(v, at)
	for i, k := range src.Keys {
		if k == key {
			return src.Vals[i]
		}
	}
	return nil
}

// DecodeTagMismatch throws the TypeError of a tag that names no member of
// the cast's union: what it is, and the values the type wants there.
func DecodeTagMismatch(tag any, at *DecodePath, key, want string) {
	step := at.Step(key)
	var is string
	switch tag := tag.(type) {
	case nil:
		is = "missing"
	case string:
		is = "'" + tag + "'"
	case float64:
		is = strconv.FormatFloat(tag, 'g', -1, 64)
	case bool:
		is = strconv.FormatBool(tag)
	default:
		is = describeDecoded(tag)
	}
	decodeFail(&step, is, want)
}

// MapMaybe is m with what it holds converted by f, and m's null or
// undefined as it is: a maybe of a union's member as a maybe of the union,
// and back.
func MapMaybe[T, U any](m Maybe[T], f func(T) U) Maybe[U] {
	if m.state != stateValue {
		return Maybe[U]{state: m.state}
	}
	return Maybe[U]{v: f(m.v), state: stateValue}
}

// Member is o as the member T of its union, which TypeScript's checker
// narrowed it to. It is one, unless the program told the checker so
// wrongly, as a type guard that returns true for another member does: Node
// carries on with the object it has, and this stops, saying so.
func Member[T Object](o Object, what, as string) T {
	m, ok := o.(T)
	if !ok {
		panic(fmt.Sprintf("cakebear: %s is not the %s TypeScript had narrowed it to: a type guard said it is one (Node carries on with the object it is)", what, as))
	}
	return m
}

// CastMismatch throws the TypeError of the program's own `v as T` of a
// union's value that is another member, saying which: Node erases the
// cast and carries on with the object it is.
func CastMismatch(is, cast string, site *Site) {
	throwError(ErrorType, "cast to "+cast+" of "+is+", which isn't one", site)
}
