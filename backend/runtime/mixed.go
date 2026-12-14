package runtime

// DecodeMixed is a checked cast's value as a mixed union holds it (S2 plan,
// step 6b), for a v that is none of the union's primitives: undefined or
// null where the union may be, an array decoded by array, an object by
// object, each nil for a union with none. Anything else is the cast's
// TypeError, saying what the union wants.
func DecodeMixed(v any, at *DecodePath, undefined, null bool, array, object func(any, *DecodePath) any, want string) any {
	switch v.(type) {
	case nil:
		if undefined {
			return v
		}
	case jsNull:
		if null {
			return v
		}
	case *Error:
	case arrayValue:
		if array != nil {
			return array(v, at)
		}
	case *JSONObject, Object:
		if object != nil {
			return object(v, at)
		}
	}
	DecodeMismatch(v, at, want)
	return nil
}

// arrayValue is the arrays' own interface, named apart from the parameter.
type arrayValue = array

// DecodeMixedArray is DecodeArray for an array of a mixed union. Such an
// array and one JSON.parse made are one Go type, so being that type
// already says nothing of its elements: each is decoded, and the array
// is itself where every element was already what the union holds.
func DecodeMixedArray(v any, at *DecodePath, elem func(any, *DecodePath) any) *Array[any] {
	a, ok := v.(*Array[any])
	if !ok {
		return DecodeArray(v, at, elem)
	}
	n, same := a.inspectLen(), true
	items := make([]any, n)
	for i := range n {
		step, was := at.At(i), asUnknown(a.inspectAt(i))
		items[i] = elem(was, &step)
		same = same && items[i] == was
	}
	if same {
		return a
	}
	return NewArray(items...)
}

// DecodeMixedDict is DecodeDict for a dictionary of a mixed union, as
// DecodeMixedArray is DecodeArray.
func DecodeMixedDict(v any, at *DecodePath, elem func(any, *DecodePath) any) *Dict[any] {
	d, ok := v.(*Dict[any])
	if !ok {
		return DecodeDict(v, at, elem)
	}
	src, same := DecodeObject(v, at), true
	out := NewDict[any](len(src.Keys))
	for i, k := range src.Keys {
		step := at.Step(k)
		got := elem(src.Vals[i], &step)
		same = same && got == src.Vals[i]
		out.set(k, got)
	}
	if same {
		return d
	}
	return out
}
