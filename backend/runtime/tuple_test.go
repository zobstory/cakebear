package runtime

import "testing"

// newTestTuple is a tuple of values, each the field of its position.
func newTestTuple(values ...any) *testObject {
	fields := make([]int, len(values))
	for i := range fields {
		fields[i] = i
	}
	return &testObject{layout: NewTupleLayout(fields), values: values}
}

// TestTuplePrintsAndSerialisesAsAnArray holds a tuple to what Node 24.18
// prints and serialises for the same array (2026-12-13): on its own, past
// six elements where an array is grouped, inside an object and an array,
// and beside an object of the same fields, which stays an object.
func TestTuplePrintsAndSerialisesAsAnArray(t *testing.T) {
	t.Parallel()
	pair := newTestTuple("a", 1.0)
	for _, tt := range []struct {
		name          string
		v             any
		inspect, json string
	}{
		{"a pair", pair, "[ 'a', 1 ]", `["a",1]`},
		{"eight numbers", newTestTuple(1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0),
			"[\n  1, 2, 3, 4,\n  5, 6, 7, 8\n]", "[1,2,3,4,5,6,7,8]"},
		{"seven of two types", newTestTuple(1.0, "a", 2.0, "b", 3.0, "c", 4.0),
			"[\n  1, 'a', 2, 'b',\n  3, 'c', 4\n]", `[1,"a",2,"b",3,"c",4]`},
		{"in an object", newTestObject([]string{"p"}, []any{pair}), "{ p: [ 'a', 1 ] }", `{"p":["a",1]}`},
		{"in an array", NewArray[any](pair, pair), "[ [ 'a', 1 ], [ 'a', 1 ] ]", `[["a",1],["a",1]]`},
		{"of a tuple", newTestTuple("k", newTestTuple(1.0, true)), "[ 'k', [ 1, true ] ]", `["k",[1,true]]`},
		{"an object of the same keys", newTestObject([]string{"0", "1"}, []any{"a", 1.0}), "{ '0': 'a', '1': 1 }", `{"0":"a","1":1}`},
	} {
		if got := Inspect(tt.v); got != tt.inspect {
			t.Errorf("%s prints\n%s\nwant\n%s", tt.name, got, tt.inspect)
		}
		if got := JSONStringify(tt.v, JSONGap{}, nil); got != tt.json {
			t.Errorf("%s serialises as %s, want %s", tt.name, got, tt.json)
		}
	}
}

// TestDecodeTuple: a cast into a tuple takes an array of exactly its
// length, and says what it met where it isn't one.
func TestDecodeTuple(t *testing.T) {
	t.Parallel()
	root := DecodeRoot("[string, number]", nil)
	got := DecodeTuple(JSONParse(`["k",5]`), root, 2)
	if len(got) != 2 || got[0] != "k" || got[1] != 5.0 {
		t.Errorf("decoded %v, want [k 5]", got)
	}
	for _, tt := range []struct{ text, want string }{
		{`["k"]`, "$ is an array of length 1, where the type [string, number] wants an array of length 2"},
		{`["k",5,6]`, "$ is an array of length 3, where the type [string, number] wants an array of length 2"},
		{`{"0":"k","1":5}`, "$ is an object, where the type [string, number] wants an array"},
		{`null`, "$ is null, where the type [string, number] wants an array"},
	} {
		func() {
			defer func() {
				thrown, _ := recover().(*Thrown)
				if thrown == nil {
					t.Errorf("%s decoded, want a TypeError", tt.text)
					return
				}
				if e, ok := thrown.V.(*Error); !ok || e.Message() != tt.want {
					t.Errorf("%s threw %v, want %q", tt.text, thrown.V, tt.want)
				}
			}()
			DecodeTuple(JSONParse(tt.text), root, 2)
		}()
	}
}

// TestDictEntriesRoundTrip holds Object.entries and Object.fromEntries to
// Node's: entries in V8's order, and fromEntries defining each key, so
// `__proto__` is a key of its own and a key written twice keeps its first
// place with its last value.
func TestDictEntriesRoundTrip(t *testing.T) {
	t.Parallel()
	type pair struct {
		k string
		v float64
	}
	mk := func(k string, v float64) pair { return pair{k, v} }
	entry := func(p pair) (string, float64) { return p.k, p.v }
	d := DictFromEntries(NewArray(pair{"b", 1}, pair{"__proto__", 2}, pair{"2", 3}, pair{"b", 4}), entry)
	if got, want := Inspect(d), "{ '2': 3, b: 4, ['__proto__']: 2 }"; got != want {
		t.Errorf("fromEntries made %s, want %s", got, want)
	}
	listed := DictEntries(d, mk)
	want := []pair{{"2", 3}, {"b", 4}, {"__proto__", 2}}
	if listed.Len() != len(want) {
		t.Fatalf("entries lists %d, want %d", listed.Len(), len(want))
	}
	for i, w := range want {
		if got := listed.items[i]; got != w {
			t.Errorf("entry %d is %v, want %v", i, got, w)
		}
	}
	d.Set("z", 9)
	if listed.Len() != 3 {
		t.Errorf("a write after entries reached the list: %d entries", listed.Len())
	}
	if again := DictEntries(DictFromEntries(listed, entry), mk); again.Len() != 3 || again.items[2] != want[2] {
		t.Errorf("a round trip lists %v, want %v", again.items, want)
	}
}
