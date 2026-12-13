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
