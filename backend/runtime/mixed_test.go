package runtime

import "testing"

// mixedThrows runs f, which must throw a TypeError with this message.
func mixedThrows(t *testing.T, name, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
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

// TestDecodeMixed: a value that is none of a mixed union's primitives is
// undefined or null where the union may be, an array or an object decoded
// by the union's own member, and a TypeError otherwise, a union with no
// such member included.
func TestDecodeMixed(t *testing.T) {
	t.Parallel()
	root := DecodeRoot("Id", nil)
	tag := func(s string) func(any, *DecodePath) any {
		return func(any, *DecodePath) any { return s }
	}
	const want = "a string or an array"
	if got := DecodeMixed(nil, root, true, false, nil, nil, want); got != nil {
		t.Errorf("undefined decodes to %v, want undefined", got)
	}
	if got := DecodeMixed(Null, root, false, true, nil, nil, want); got != Null {
		t.Errorf("null decodes to %v, want null", got)
	}
	if got := DecodeMixed(JSONParse(`[1]`), root, false, false, tag("array"), tag("object"), want); got != "array" {
		t.Errorf("an array decodes by %v, want the array's decoder", got)
	}
	if got := DecodeMixed(JSONParse(`{"a":1}`), root, false, false, tag("array"), tag("object"), want); got != "object" {
		t.Errorf("an object decodes by %v, want the object's decoder", got)
	}
	for _, tt := range []struct {
		name, is        string
		v               any
		undefined, null bool
		array, object   func(any, *DecodePath) any
	}{
		{name: "undefined in a union with none", is: "undefined", v: nil, null: true},
		{name: "null in a union with none", is: "null", v: Null, undefined: true},
		{name: "an array in a union with none", is: "an array", v: JSONParse(`[1]`), object: tag("object")},
		{name: "an object in a union with none", is: "an object", v: JSONParse(`{}`), array: tag("array")},
		{name: "a number the union doesn't hold", is: "a number", v: 5.0, array: tag("array"), object: tag("object")},
		{name: "a boolean the union doesn't hold", is: "a boolean", v: true, undefined: true, null: true},
	} {
		mixedThrows(t, tt.name, "$ is "+tt.is+", where the type Id wants "+want, func() {
			DecodeMixed(tt.v, root, tt.undefined, tt.null, tt.array, tt.object, want)
		})
	}
}

// TestDecodeMixedArray: an array of a mixed union is the Go type an array
// JSON.parse made is, so every element is decoded: the array is itself
// where each was already the union's, a new one where one changed, and a
// TypeError naming the index where one is no member.
func TestDecodeMixedArray(t *testing.T) {
	t.Parallel()
	root := DecodeRoot("Ids", nil)
	strOrNum := func(v any, at *DecodePath) any {
		switch v.(type) {
		case string, float64:
			return v
		}
		DecodeMismatch(v, at, "a string or a number")
		return nil
	}
	src := NewArray[any]("a", 2.0)
	if got := DecodeMixedArray(src, root, strOrNum); got != src {
		t.Errorf("an array already the union's decodes to another array, want itself")
	}
	doubled := func(v any, _ *DecodePath) any {
		if n, ok := v.(float64); ok {
			return n * 2
		}
		return v
	}
	got := DecodeMixedArray(src, root, doubled)
	if got == src {
		t.Errorf("an array with a changed element decodes to itself, want a new array")
	}
	if got.inspectLen() != 2 || got.inspectAt(0) != any("a") || got.inspectAt(1) != any(4.0) {
		t.Errorf("decoded %v, want [a 4]", got)
	}
	if src.inspectAt(1) != any(2.0) {
		t.Errorf("the source's element is now %v, want it left 2", src.inspectAt(1))
	}
	mixedThrows(t, "a boolean element", "$[1] is a boolean, where the type Ids wants a string or a number", func() {
		DecodeMixedArray(NewArray[any]("a", true), root, strOrNum)
	})
	mixedThrows(t, "an object", "$ is an object, where the type Ids wants an array", func() {
		DecodeMixedArray(JSONParse(`{}`), root, strOrNum)
	})
	if parsed := DecodeMixedArray(JSONParse(`["a",1]`), root, strOrNum); parsed.inspectLen() != 2 {
		t.Errorf("parsed JSON decoded to %d elements, want 2", parsed.inspectLen())
	}
}

// TestDecodeMixedDict is TestDecodeMixedArray for a dictionary: itself
// where nothing changed, a new one in the same key order where a value
// did, and a TypeError naming the key.
func TestDecodeMixedDict(t *testing.T) {
	t.Parallel()
	root := DecodeRoot("Sizes", nil)
	strOrNum := func(v any, at *DecodePath) any {
		switch v.(type) {
		case string, float64:
			return v
		}
		DecodeMismatch(v, at, "a string or a number")
		return nil
	}
	src := NewDict[any](2)
	src.set("b", "x")
	src.set("a", 2.0)
	if got := DecodeMixedDict(src, root, strOrNum); got != src {
		t.Errorf("a dictionary already the union's decodes to another, want itself")
	}
	doubled := func(v any, _ *DecodePath) any {
		if n, ok := v.(float64); ok {
			return n * 2
		}
		return v
	}
	got := DecodeMixedDict(src, root, doubled)
	if got == src {
		t.Errorf("a dictionary with a changed value decodes to itself, want a new one")
	}
	obj := DecodeObject(got, root)
	if len(obj.Keys) != 2 || obj.Keys[0] != "b" || obj.Keys[1] != "a" || obj.Vals[0] != any("x") || obj.Vals[1] != any(4.0) {
		t.Errorf("decoded %v %v, want b: x, a: 4", obj.Keys, obj.Vals)
	}
	bad := NewDict[any](1)
	bad.set("k", true)
	mixedThrows(t, "a boolean value", "$.k is a boolean, where the type Sizes wants a string or a number", func() {
		DecodeMixedDict(bad, root, strOrNum)
	})
}
