package runtime

import (
	"slices"
	"testing"
)

// TestDecodeTag: a checked cast into a union reads the tag off the decoded
// object, nil where it has none, and a tag no member has throws a
// TypeError naming it and what the type wants.
func TestDecodeTag(t *testing.T) {
	t.Parallel()
	root := DecodeRoot("Event", nil)
	if got := DecodeTag(JSONParse(`{"x":1,"type":"click"}`), root, "type"); got != "click" {
		t.Errorf("the tag is %v, want click", got)
	}
	if got := DecodeTag(JSONParse(`{"x":1}`), root, "type"); got != nil {
		t.Errorf("the tag of an object with none is %v, want nil", got)
	}
	throws := func(name, want string, f func()) {
		defer func() {
			thrown, _ := recover().(*Thrown)
			if thrown == nil {
				t.Errorf("%s decoded, want a TypeError", name)
				return
			}
			if e, ok := thrown.V.(*Error); !ok || e.Message() != want {
				t.Errorf("%s threw %v, want %q", name, thrown.V, want)
			}
		}()
		f()
	}
	throws("an array", "$ is an array, where the type Event wants an object", func() { DecodeTag(JSONParse(`[1]`), root, "type") })
	for _, tt := range []struct{ text, is string }{
		{`{"type":"tap"}`, "'tap'"},
		{`{}`, "missing"},
		{`{"type":5}`, "5"},
		{`{"type":true}`, "true"},
		{`{"type":null}`, "null"},
		{`{"type":[1]}`, "an array"},
	} {
		throws(tt.text, "$.type is "+tt.is+", where the type Event wants 'click' or 'key'", func() {
			DecodeTagMismatch(DecodeTag(JSONParse(tt.text), root, "type"), root, "type", "'click' or 'key'")
		})
	}
}

// TestMapMaybe: a maybe is converted as what it holds, its null and
// undefined kept as they are.
func TestMapMaybe(t *testing.T) {
	t.Parallel()
	double := func(n float64) string { return NumberToString(n * 2) }
	if got := MapMaybe(Some(2.0), double); got.IsEmpty() || got.Must("it") != "4" {
		t.Errorf("a value maps to %v, want 4", got)
	}
	if got := MapMaybe(NullOf[float64](), double); !got.IsNull() {
		t.Errorf("null maps to %v, want null", got)
	}
	if got := MapMaybe(Maybe[float64]{}, double); !got.IsUndefined() {
		t.Errorf("undefined maps to %v, want undefined", got)
	}
}

// TestPromiseAllSettled: every promise's outcome in the promises' order,
// whichever settles first, none short-circuiting, and an empty list
// fulfilled at once (s2-node R21).
func TestPromiseAllSettled(t *testing.T) {
	t.Parallel()
	d := newDomain()
	ok := func(_ *Domain, v float64) string { return "ok " + NumberToString(v) }
	bad := func(_ *Domain, reason any) string { return "bad " + reason.(string) }
	var all, none *Promise[*Array[string]]
	d.runTask(func() {
		slow := Async(d, func(co *Co) float64 {
			Await(co, sleepFn(d, 5))
			return 1
		})
		failing := Async(d, func(co *Co) float64 {
			Await(co, sleepFn(d, 1))
			panic(&Thrown{V: "early"})
		})
		all = PromiseAllSettled(d, NewArray(slow, failing, PromiseResolve(d, 3.0)), ok, bad)
		none = PromiseAllSettled(d, NewArray[*Promise[float64]](), ok, bad)
		if !none.settled || len(none.value.items) != 0 {
			t.Errorf("allSettled of none is not settled at once with an empty array")
		}
		if all.settled {
			t.Errorf("allSettled is settled before its promises are")
		}
	})
	d.finish()
	if want := []string{"ok 1", "bad early", "ok 3"}; !all.settled || all.reason != nil || !slices.Equal(all.value.items, want) {
		t.Errorf("allSettled gave %v (settled %v, reason %v), want %q", all.value, all.settled, all.reason, want)
	}
}

// TestPromiseAllInto: build runs once, after every promise is fulfilled,
// and the first rejection rejects the whole with its reason, build unrun.
func TestPromiseAllInto(t *testing.T) {
	t.Parallel()
	d := newDomain()
	builds := 0
	var whole, failed, empty *Promise[string]
	d.runTask(func() {
		a := Async(d, func(co *Co) float64 {
			Await(co, sleepFn(d, 3))
			return 7
		})
		b := PromiseResolve(d, "b")
		whole = PromiseAllInto(d, func(*Domain) string {
			builds++
			return b.value + NumberToString(a.value)
		}, a, b)
		failed = PromiseAllInto(d, func(*Domain) string {
			t.Errorf("build ran for a rejected Promise.all")
			return ""
		}, a, PromiseReject[string](d, "no"))
		Async(d, func(co *Co) struct{} {
			defer func() {
				if thrown, _ := recover().(*Thrown); thrown == nil || thrown.V != "no" {
					t.Errorf("awaiting the rejected Promise.all threw %v, want no", thrown)
				}
			}()
			Await(co, failed)
			return struct{}{}
		})
		empty = PromiseAllInto(d, func(*Domain) string { return "none" })
		if whole.settled || !empty.settled || empty.value != "none" {
			t.Errorf("whole settled early (%v), or the empty one late (%v)", whole.settled, empty.settled)
		}
	})
	d.finish()
	if !whole.settled || whole.value != "b7" || builds != 1 {
		t.Errorf("Promise.all gave %q after %d builds, want b7 after 1", whole.value, builds)
	}
	if failed.reason == nil || failed.reason.V != "no" {
		t.Errorf("a rejected Promise.all has reason %v, want no", failed.reason)
	}
}

type testCat struct{ *testObject }
type testDog struct{ *testObject }

// TestMember: a union's value narrowed to the member it is comes back as
// it, the same object; narrowed to another, the program stops, saying a
// type guard was wrong and what Node does.
func TestMember(t *testing.T) {
	t.Parallel()
	cat := &testCat{newTestObject([]string{"name"}, []any{"Tom"})}
	if got := Member[*testCat](Object(cat), "p", "Cat"); got != cat {
		t.Errorf("a Cat narrowed to a Cat is another object")
	}
	defer func() {
		const want = "cakebear: p is not the Dog TypeScript had narrowed it to: a type guard said it is one (Node carries on with the object it is)"
		if got := recover(); got != want {
			t.Errorf("a Cat narrowed to a Dog panicked with %v, want %q", got, want)
		}
	}()
	Member[*testDog](Object(cat), "p", "Dog")
}

// TestCastMismatch: the program's own cast of a union's value to a member
// it isn't throws a TypeError a program can catch, saying which member it
// is and the type the cast named.
func TestCastMismatch(t *testing.T) {
	t.Parallel()
	defer func() {
		thrown, _ := recover().(*Thrown)
		if thrown == nil {
			t.Fatal("a cast to another member returned, want a TypeError")
		}
		const want = "cast to Found | undefined of a Missing, which isn't one"
		if e, ok := thrown.V.(*Error); !ok || e.Message() != want || e.Name() != "TypeError" {
			t.Errorf("threw %v, want the TypeError %q", thrown.V, want)
		}
	}()
	CastMismatch("a Missing", "Found | undefined", nil)
}
