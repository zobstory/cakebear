package runtime

import "strconv"

// Tuples (S2 plan D6, s2-node R15, R16). A tuple of differing types is a
// struct the compiler generates, as an object's is, with a field per
// position; its layout says it is a tuple, and so an array wherever Node
// shows what a value is: console.log prints it as one, grouped past six
// elements as any array is, and JSON.stringify writes one.

// NewTupleLayout is the layout of a tuple whose element at each position
// is the field of that index.
func NewTupleLayout(fields []int) *Layout {
	keys := make([]string, len(fields))
	for i := range keys {
		keys[i] = strconv.Itoa(i)
	}
	l := NewLayout(keys, fields)
	l.tuple = true
	return l
}

// tupleOf is o as the array it is, when it is a tuple.
func tupleOf(v any) (tuple, bool) {
	o, ok := v.(Object)
	if !ok || !o.Layout().tuple {
		return tuple{}, false
	}
	return tuple{o}, true
}

// tuple is a tuple as inspect and JSON read an array.
type tuple struct{ o Object }

func (t tuple) inspectLen() int     { return len(t.o.Layout().fields) }
func (t tuple) inspectAt(i int) any { return t.o.Field(t.o.Layout().fields[i]) }

// numeric reports whether every element is a number, as an array's does.
func (t tuple) numeric() bool {
	for i := range t.inspectLen() {
		switch x := t.inspectAt(i).(type) {
		case float64, float32, int32, int64, uint32, uint64:
		case maybe:
			state, v := x.maybeState()
			if _, number := v.(float64); state != stateValue || !number {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// appendJSON is SerializeJSONArray for a tuple: every element, an undefined
// one as null.
func (t tuple) appendJSON(e *jsonEncoder, via jsonKey) {
	e.enter(t.o, via)
	e.buf = append(e.buf, '[')
	for i := range t.inspectLen() {
		e.entry(i)
		e.value(t.inspectAt(i), jsonKey{index: i, isIndex: true})
	}
	e.leave(']')
}

// DecodeTuple is the elements of v, an array of exactly n, each as an
// unknown holds it: a tuple's decoder decodes each into its position. A
// value that isn't an array, or is one of another length, is a mismatch.
func DecodeTuple(v any, at *DecodePath, n int) []any {
	a, ok := v.(array)
	if !ok {
		DecodeMismatch(v, at, "an array")
	}
	if a.inspectLen() != n {
		decodeFail(at, "an array of length "+strconv.Itoa(a.inspectLen()), "an array of length "+strconv.Itoa(n))
	}
	out := make([]any, n)
	for i := range n {
		out[i] = asUnknown(a.inspectAt(i))
	}
	return out
}

// DictEntries is `Object.entries(d)`: a new array of d's entries in V8's
// order, each a pair that pair makes of the key and the value.
func DictEntries[V, P any](d *Dict[V], pair func(string, V) P) *Array[P] {
	pairs := make([]P, 0, d.Len())
	d.Each(func(k string, v V) { pairs = append(pairs, pair(k, v)) })
	return &Array[P]{items: pairs}
}

// DictFromEntries is `Object.fromEntries(pairs)`: a new dictionary with
// each pair's key defined, in the pairs' order, as entry reads a pair.
func DictFromEntries[V, P any](pairs *Array[P], entry func(P) (string, V)) *Dict[V] {
	d := NewDict[V](len(pairs.items))
	for _, p := range pairs.items {
		k, v := entry(p)
		d.set(k, v)
	}
	return d
}
