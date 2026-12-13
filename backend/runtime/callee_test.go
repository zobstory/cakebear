package runtime

import (
	"slices"
	"testing"
)

// TestCalleeThrowsWhenCalled: a function that may be missing is read
// before its arguments are evaluated and found missing after (R24): Callee
// gives the function there is, and for none one that throws Node's
// TypeError, naming the callee as V8 does, only once it is called.
func TestCalleeThrowsWhenCalled(t *testing.T) {
	t.Parallel()
	type fn = func(*Domain, float64) float64
	double := func(_ *Domain, n float64) float64 { return n * 2 }
	site := &Site{File: "/t.ts", Line: 3, Col: 1}
	if got := Callee(Some[fn](double), "o.f", site)(nil, 4); got != 8 {
		t.Errorf("a function there is returned %v, want 8", got)
	}
	for name, m := range map[string]Maybe[fn]{"undefined": {}, "null": NullOf[fn]()} {
		missing := Callee(m, "o.f", site) // no throw yet: the arguments run first
		th := thrown(t, func() { missing(nil, 1) })
		e := Unbox[*Error](th.V, "e")
		if e.Message() != "o.f is not a function" || e.Name() != "TypeError" {
			t.Errorf("%s called threw %s: %s, want TypeError: o.f is not a function", name, e.Name(), e.Message())
		}
	}
	// A function of no result, and of several parameters, is made the same.
	th := thrown(t, func() { Callee(Maybe[func(*Domain, string, bool)]{}, "h[k]", site)(nil, "", true) })
	if got := Unbox[*Error](th.V, "e").Message(); got != "h[k] is not a function" {
		t.Errorf("a missing handler threw %q", got)
	}
}

// TestDictSpread: a spread of a dictionary into another sets each of its
// keys in V8's order, a key the target has keeping its place and taking the
// source's value (R13), and the source left as it was.
func TestDictSpread(t *testing.T) {
	t.Parallel()
	src := NewDict[float64](0).With("b", 1).With("a", 2).With("1", 3)
	d := NewDict[float64](0).With("z", 0).With("a", 9).Spread(src).With("b", 7)
	if got := d.Keys().items; !slices.Equal(got, []string{"1", "z", "a", "b"}) {
		t.Errorf("keys %v, want the index first, then z, a, b as first set", got)
	}
	for k, want := range map[string]float64{"z": 0, "a": 2, "b": 7, "1": 3} {
		if got, ok := d.Lookup(k); !ok || got != want {
			t.Errorf("%s is %v (%v), want %v", k, got, ok, want)
		}
	}
	if got := src.Keys().items; !slices.Equal(got, []string{"1", "b", "a"}) {
		t.Errorf("the source's keys are now %v", got)
	}
	if empty := NewDict[float64](0).Spread(NewDict[float64](0)); len(empty.Keys().items) != 0 {
		t.Errorf("an empty spread made keys")
	}
}

// TestLayoutFields: a key table lists the fields its keys name in the keys'
// order, which is what a spread of its object copies.
func TestLayoutFields(t *testing.T) {
	t.Parallel()
	l := NewLayout([]string{"b", "a"}, []int{1, 0})
	if got := l.Fields(); !slices.Equal(got, []int{1, 0}) {
		t.Errorf("fields %v, want b's then a's", got)
	}
	if got := l.With(2, "c").Without(1).Fields(); !slices.Equal(got, []int{0, 2}) {
		t.Errorf("after adding c and deleting b: fields %v, want a's then c's", got)
	}
}
