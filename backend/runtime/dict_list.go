package runtime

// Listing an object and decoding into a dictionary (S2 plan D4, D15).

// ObjectKeys is `Object.keys(o)`: o's own keys in the order it lists them,
// a dictionary's as V8 orders them and an object's as its literal wrote
// them (s2-node R14, R40), in a new array each time.
func ObjectKeys(o Object) *Array[string] {
	keys := o.Layout().keys
	return &Array[string]{items: append(make([]string, 0, len(keys)), keys...)}
}

// Values is `Object.values(d)`: a new array, in V8's order.
func (d *Dict[V]) Values() *Array[V] {
	vals := make([]V, 0, d.Len())
	d.Each(func(_ string, v V) { vals = append(vals, v) })
	return &Array[V]{items: vals}
}

// DecodeDict is a dictionary of V: one that is already, as it is, and
// otherwise a new one of an object's every key, its value decoded. The keys
// are defined, not assigned, as JSON.parse defines them, so `__proto__` is
// one like any other (R7), and they list as V8 orders them.
func DecodeDict[V any](v any, at *DecodePath, elem func(any, *DecodePath) V) *Dict[V] {
	if d, ok := v.(*Dict[V]); ok {
		return d
	}
	src := DecodeObject(v, at)
	d := NewDict[V](len(src.Keys))
	for i, k := range src.Keys {
		step := at.Step(k)
		d.set(k, elem(src.Vals[i], &step))
	}
	return d
}
