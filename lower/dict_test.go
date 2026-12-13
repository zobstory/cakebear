package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// TestDictionaryTypes: `Record<string, V>`, `Record<number, V>` and an index
// signature are one dictionary of V, and `Record<"a" | "b", V>` is still the
// shape it always was (S2 plan D2).
func TestDictionaryTypes(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `const a: Record<string, number> = { x: 1 };
const b: { [k: string]: number } = {};
const c: Record<number, number> = { 1: 2 };
const d: Readonly<Record<string, number>> = { y: 2 };
const s: Record<"p" | "q", number> = { p: 1, q: 2 };
console.log(a === b, c === d, s.p);
`)
	want := map[string]ir.Kind{"a": ir.KindDict, "b": ir.KindDict, "c": ir.KindDict, "d": ir.KindDict, "s": ir.KindObject}
	seen := 0
	ir.Inspect(p.EntryModule(), func(node any) {
		d, ok := node.(*ir.VarDecl)
		if !ok {
			return
		}
		seen++
		if d.Type.Kind != want[d.Name] {
			t.Errorf("%s is a %s, want kind %v", d.Name, d.Type, want[d.Name])
		}
		if d.Type.Kind == ir.KindDict && !d.Type.Elem.Equal(ir.Number) {
			t.Errorf("%s holds %s, want numbers", d.Name, d.Type.Elem)
		}
	})
	if seen != len(want) {
		t.Errorf("saw %d declarations, want %d", seen, len(want))
	}
}

// TestDictionaryReads: a read is one that may be undefined, whatever the
// checker types it (D3). Typed V, it is under an Unwrap marked Missing; a
// test of it, `??` and a const holding it see the read itself.
func TestDictionaryReads(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, body string
		missing    int    // Unwraps marked Missing
		held       string // the type of the const `v`, if the body declares one
	}{
		{"used as a number", "const n: number = d[k] + 1;\nconsole.log(n);\n", 1, ""},
		{"by dot", "const n: number = d.a + 1;\nconsole.log(n);\n", 1, ""},
		{"compared with undefined", "console.log(d[k] === undefined);\n", 0, ""},
		{"defaulted", "const n: number = d[k] ?? 0;\nconsole.log(n);\n", 0, ""},
		{"tested", "if (d[k]) {\n  console.log(1);\n}\n", 0, ""},
		{"held in a const", "const v = d[k];\nconsole.log(v === undefined);\n", 0, "number | null | undefined"},
		{"held, then used", "const v = d[k];\nconsole.log(v + 1);\n", 1, "number | null | undefined"},
		{"held in an annotated const", "const v: number = d[k];\nconsole.log(v);\n", 1, "number"},
		{"held in a let", "let v = d[k];\nv = 2;\nconsole.log(v);\n", 1, "number"},
	} {
		p := lowerProgramClean(t, "const d: Record<string, number> = { a: 1 };\nfunction key(): string { return \"b\"; }\nconst k = key();\n"+tt.body)
		missing, held := 0, ""
		ir.Inspect(p.EntryModule(), func(node any) {
			switch n := node.(type) {
			case *ir.Unwrap:
				if n.Missing {
					missing++
				}
			case *ir.VarDecl:
				if n.Name == "v" {
					held = n.Type.String()
				}
			case *ir.DictGet:
				if want := ir.OrUndefined(ir.Number); !n.Typ.Equal(want) {
					t.Errorf("%s: the read is a %s, want %s", tt.name, n.Typ, want)
				}
			}
		})
		if missing != tt.missing || held != tt.held {
			t.Errorf("%s: %d reads marked Missing and v a %q, want %d and %q", tt.name, missing, held, tt.missing, tt.held)
		}
	}
}

// TestDictionaryRefusals: what a dictionary doesn't hold yet is refused by
// name, and nothing reaches the backend half-made.
func TestDictionaryRefusals(t *testing.T) {
	t.Parallel()
	const d = "const d: Record<string, number> = { a: 1 };\n"
	for _, tt := range []struct{ name, src, want string }{
		{"a property beside the signature", "const r: { [k: string]: number; a: number } = { a: 1 };\n",
			"an object type with named properties beside its index signature is not supported yet"},
		{"two signatures", "const r: { [k: string]: number; [n: number]: number } = {};\n",
			"an object type with more than one index signature is not supported yet"},
		{"a symbol key", "const r: { [k: symbol]: number } = {};\n",
			"an index signature keyed by symbol is not supported yet; a dictionary's keys are strings or numbers"},
		{"a type holding itself", "interface Tree { [k: string]: Tree }\nconst r: Tree = {};\n",
			"a dictionary type that refers to itself is not supported yet"},
		{"a spread", d + "const e: Record<string, number> = { ...d };\n", "a spread in a dictionary's literal is not supported yet"},
		{"__proto__ in a literal", "const e: Record<string, number> = { __proto__: 1 };\n",
			"`__proto__: v` in a literal sets the object's prototype, not a key, and is not supported"},
		{"a method in a literal", "const e: Record<string, () => number> = { f(): number { return 1; } };\n",
			"a method in an object literal is not supported yet; use a property holding an arrow function"},
		{"an inherited member by dot", d + "console.log(d.toString === d.toString);\n",
			"toString of a dictionary is every object's own member, not a key, and is not supported yet; a key of that name is read as [\"toString\"]"},
		{"a join", "const a: Record<string, number>[] = [{}];\nconsole.log(a.join());\n", "join of an array of dictionaries is not supported yet"},
		{"a call of a read", "const f: Record<string, () => number> = {};\nconsole.log(f[\"a\"]());\n", "only calls to a function by name are supported yet"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}

// TestObjectStatics: Object.keys, values and hasOwn are nodes of their own,
// and a loop over Object.entries lists the keys and the values once, before
// it, with no pair built (S2 step 2).
func TestObjectStatics(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `const d: Record<string, number> = { a: 1 };
const p = { x: 1, y: "s" };
console.log(Object.keys(d), Object.values(d), Object.keys(p), Object.hasOwn(d, "a"), "a" in d);
for (const [k, v] of Object.entries(d)) {
  console.log(1, k, v);
}
for (const [k] of Object.entries(d)) {
  console.log(2, k);
}
`)
	keys, values, own, in, loops := 0, 0, 0, 0, 0
	ir.Inspect(p.EntryModule(), func(node any) {
		switch n := node.(type) {
		case *ir.ObjectList:
			if n.Values {
				values++
			} else {
				keys++
			}
		case *ir.DictHas:
			if n.Own {
				own++
			} else {
				in++
			}
		case *ir.ForOf:
			loops++
			if n.Type != ir.String {
				t.Errorf("a loop over entries binds a %s, want its key, a string", n.Type)
			}
		}
	})
	// Two keys listed by name and one for each loop; the values listed by
	// name, and once for the loop that binds them.
	if keys != 4 || values != 2 || own != 1 || in != 1 || loops != 2 {
		t.Errorf("keys %d, values %d, hasOwn %d, in %d, loops %d; want 4, 2, 1, 1, 2", keys, values, own, in, loops)
	}
}

// TestObjectStaticRefusals: what Object's statics don't do yet is refused
// by name.
func TestObjectStaticRefusals(t *testing.T) {
	t.Parallel()
	const d = "const d: Record<string, number> = { a: 1 };\nconst p = { a: 1, b: 2 };\n"
	for _, tt := range []struct{ name, src, want string }{
		{"entries of an object as a value", d + "console.log(Object.entries(p));\n", "Object.entries of a { a: number; b: number } is not supported yet; only of a dictionary"},
		{"fromEntries of arrays", "const xs: string[][] = [[\"a\", \"b\"]];\nObject.fromEntries(xs);\n", "Object.fromEntries of a string[][] is not supported yet; only of an array of pairs of a string key and a value"},
		{"fromEntries of number keys", "const xs: [number, string][] = [[1, \"b\"]];\nObject.fromEntries(xs);\n", "Object.fromEntries of a [number, string][] is not supported yet"},
		{"another static", d + "Object.freeze(d);\n", "Object.freeze is not supported yet; only Object.keys, Object.values, Object.entries, Object.fromEntries and Object.hasOwn"},
		{"values of an object", d + "console.log(Object.values(p));\n", "Object.values of a { a: number; b: number } is not supported yet; only of a dictionary"},
		{"entries of an object", d + "for (const [k, v] of Object.entries(p)) {\n  console.log(k, v);\n}\n", "Object.entries of a { a: number; b: number } is not supported yet; only of a dictionary"},
		{"hasOwn of an object", d + "console.log(Object.hasOwn(p, \"a\"));\n", "Object.hasOwn of a { a: number; b: number } is not supported yet; only of a dictionary"},
		{"keys of an array", "console.log(Object.keys([1, 2]));\n", "Object.keys of a number[] is not supported yet; only of a dictionary or an object"},
		{"a nested pattern", "const n: Record<string, { x: number }> = {};\nfor (const [k, { x }] of Object.entries(n)) {\n  console.log(k, x);\n}\n",
			"a pattern nested in an entry's destructuring is not supported yet"},
		{"a default", d + "for (const [k, v = 1] of Object.entries(d)) {\n  console.log(k, v);\n}\n", "a default in an entry's destructuring is not supported yet"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}
