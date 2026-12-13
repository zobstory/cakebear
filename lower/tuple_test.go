package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// TestTupleTypes: a tuple of one element type is the array of it, and a
// tuple of differing types an object of a tuple shape, one per list of
// element types, read by its fields.
func TestTupleTypes(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `const same: [number, number] = [1, 2];
const pair: [string, number] = ["a", 1];
const again: readonly [string, number] = ["b", 2];
const lit = ["c", 3] as const;
const first: string = pair[0];
const n: number = pair.length + again[1] + lit[1] + same[0];
`)
	types := map[string]ir.Type{}
	gets := 0
	ir.Inspect(p.EntryModule(), func(node any) {
		switch n := node.(type) {
		case *ir.VarDecl:
			types[n.Name] = n.Type
			if n.Type.IsTuple() {
				if _, ok := n.Init.(*ir.ObjectLit); !ok {
					t.Errorf("%s is initialised by a %T, want a literal of its shape", n.Name, n.Init)
				}
			}
		case *ir.FieldGet:
			gets++
		}
	})
	if got := types["same"]; !got.Equal(ir.ArrayOf(ir.Number)) {
		t.Errorf("same is a %s, want number[]", got)
	}
	for _, name := range []string{"pair", "again", "lit"} {
		got := types[name]
		if !got.IsTuple() || got.String() != "[string, number]" {
			t.Errorf("%s is a %s, want the tuple [string, number]", name, got)
		}
		if got.Shape != types["pair"].Shape {
			t.Errorf("%s has a shape of its own, want pair's", name)
		}
	}
	if gets != 3 {
		t.Errorf("%d field reads, want 3: pair[0], again[1] and lit[1]", gets)
	}
}

// TestArrayPatterns: an array pattern reads its source by position, an
// array's element as undefined past the end only where its name's type or a
// default admits it, a rest as a slice, and an assignment through a held
// value, so a swap swaps.
func TestArrayPatterns(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `const xs: number[] = [1, 2, 3];
const [a, b = 5, , ...rest] = xs;
const t: [string, number] = ["k", 1];
const [k, v] = t;
let x = 1;
let y = 2;
[x, y] = [y, x];
function f([m, [s]]: [number, [string, number]]): string {
  return s;
}
for (const [key, value] of [t]) {
  console.log(value, key);
}
`)
	types := map[string]ir.Type{}
	plain, maybes, slices, assigns := 0, 0, 0, 0
	ir.Inspect(p.EntryModule(), func(node any) {
		switch n := node.(type) {
		case *ir.VarDecl:
			types[n.Name] = n.Type
		case *ir.IndexGet:
			if n.OrUndefined {
				maybes++
			} else {
				plain++
			}
		case *ir.ArrayOp:
			if n.Method == ir.ArraySlice {
				slices++
			}
		case *ir.Assign:
			assigns++
		}
	})
	for name, want := range map[string]ir.Type{
		"a": ir.Number, "b": ir.Number, "rest": ir.ArrayOf(ir.Number), "k": ir.String, "v": ir.Number,
		"s": ir.String, "m": ir.Number, "key": ir.String, "value": ir.Number,
	} {
		if got, ok := types[name]; !ok || !got.Equal(want) {
			t.Errorf("%s is bound as a %s, want %s", name, got, want)
		}
	}
	// a, and x and y from the held swap, read plainly; b, with a default,
	// may be undefined.
	if plain != 3 || maybes != 1 || slices != 1 || assigns != 2 {
		t.Errorf("plain reads %d, maybe reads %d, slices %d, assignments %d; want 3, 1, 1, 2", plain, maybes, slices, assigns)
	}
}

// TestEntriesAsValues: Object.entries of a dictionary is an array of pairs,
// arrays for a dictionary of strings and tuples otherwise, and
// Object.fromEntries of either is the dictionary.
func TestEntriesAsValues(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `const d: Record<string, number> = { a: 1 };
const s: Record<string, string> = { a: "b" };
const de = Object.entries(d);
const se = Object.entries(s);
const d2 = Object.fromEntries(de);
const s2 = Object.fromEntries(se);
for (const e of Object.entries(d)) {
  console.log(e);
}
`)
	types := map[string]ir.Type{}
	entries, from := 0, 0
	ir.Inspect(p.EntryModule(), func(node any) {
		switch n := node.(type) {
		case *ir.VarDecl:
			types[n.Name] = n.Type
		case *ir.Entries:
			entries++
		case *ir.FromEntries:
			from++
		}
	})
	for name, want := range map[string]string{
		"de": "[string, number][]", "se": "string[][]",
		"d2": "{ [key: string]: number }", "s2": "{ [key: string]: string }",
	} {
		if got := types[name].String(); got != want {
			t.Errorf("%s is a %s, want %s", name, got, want)
		}
	}
	if entries != 3 || from != 2 {
		t.Errorf("%d Entries and %d FromEntries, want 3 and 2", entries, from)
	}
}

// TestTupleRefusals: what a tuple of differing types can't do yet is
// refused by name.
func TestTupleRefusals(t *testing.T) {
	t.Parallel()
	const p = "const p: [string, number] = [\"a\", 1];\n"
	for _, tt := range []struct{ name, src, want string }{
		{"a write", p + "p[0] = \"b\";\n", "writing an element of [string, number] is not supported yet: its elements have different types"},
		{"a computed index", p + "const i: number = 0;\nconsole.log(p[i]);\n", "an element of [string, number] is read by a literal index"},
		{"a method", p + "p.push(\"b\");\n", "push of [string, number] is not supported yet"},
		{"a loop", p + "for (const x of p) {\n  console.log(x);\n}\n", "for…of over a [string, number] is not supported yet; only over an array"},
		{"a rest", p + "const [a, ...rest] = p;\n", "a rest element over [string, number] is not supported yet"},
		{"an optional element", "const o: [number, string?] = [1];\n", "a tuple with an optional or a rest element is not supported yet"},
		{"a spread in its literal", "const xs: [string, number] = [\"a\", 1];\nconst t: [string, number] = [...xs];\n", "a spread or a hole in a tuple's literal is not supported yet"},
		{"as an unknown", p + "const u: unknown = p;\n", "a [string, number] as an unknown is not supported yet: it holds a tuple of differing types"},
		{"joined", p + "console.log([p].join());\n", "join of an array of tuples of differing types is not supported yet"},
		{"a string destructured", "const [c] = \"abc\";\n", "array destructuring of a string is not supported yet; only of an array or a tuple"},
		{"a default past a literal's end", "const o = { a: 1 };\nconst [first, second = 4] = [o];\nconsole.log(first, second);\n", "a default of another type than the array's elements, for a position past its literal's end, is not supported yet"},
		{"an assignment's rest", "let a = 1;\nlet r: number[] = [];\n[a, ...r] = [1, 2];\n", "a rest element in a destructuring assignment is not supported yet"},
		{"an assignment's default", "let a = 1;\nconst xs: number[] = [];\n[a = 2] = xs;\n", "a default in a destructuring assignment is not supported yet"},
		{"an assignment to a property", "const o = { a: 1 };\n[o.a] = [2];\n", "a destructuring assignment to anything but a variable is not supported yet"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}
