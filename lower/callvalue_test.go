package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// callValues lists the calls of a function value in p's entry module, in
// the order Inspect meets them.
func callValues(p *ir.Program) []*ir.CallValue {
	var out []*ir.CallValue
	ir.Inspect(p.EntryModule(), func(node any) {
		if c, ok := node.(*ir.CallValue); ok {
			out = append(out, c)
		}
	})
	return out
}

// TestFunctionValuesAreCalled: a function a property, a dictionary, an
// element or a call's result holds is called where it is read (S2 plan
// D9). One that can't be missing is called as it is; one the program
// narrowed or asserted, or read from a dictionary, is called as the maybe
// under the read, with the name V8 gives it in `… is not a function`.
func TestFunctionValuesAreCalled(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `type Op = { run: (n: number) => number; maybe?: (n: number) => number; in: { deep: () => string } };
const op: Op = { run: (n) => n + 1, in: { deep: () => "d" } };
const table: Record<string, (n: number) => number> = { a: (n) => n };
const list: ((n: number) => number)[] = [(n) => n];
function make(): Op { return op; }
const k = "a";
const r1 = op.run(1);
const r2 = op.in.deep();
const r3 = make().run(2);
const r4 = ((n: number): number => n)(3);
const r5 = op.maybe!(4);
const r6 = table.a(5);
const r7 = table[k](6);
const r8 = table["two words"](7);
const r9 = list[0](8);
const r10 = op.maybe?.(9);
if (op.maybe) { op.maybe(10); }
`)
	calls := callValues(p)
	want := []struct {
		callee string
		maybe  bool
	}{
		{"", false}, {"", false}, {"", false}, {"", false},
		{"op.maybe", true}, {"table.a", true}, {"table[k]", true}, {"table.two words", true},
		{"", false}, {"op.maybe", true}, {"op.maybe", true},
	}
	if len(calls) != len(want) {
		t.Fatalf("%d calls of a function value, want %d", len(calls), len(want))
	}
	for i, w := range want {
		c := calls[i]
		if c.Callee != w.callee || (c.Fn.ExprType().Kind == ir.KindMaybe) != w.maybe {
			t.Errorf("call %d: callee %q of a %s, want %q and a maybe: %v", i, c.Callee, c.Fn.ExprType(), w.callee, w.maybe)
		}
		if _, unwrap := c.Fn.(*ir.Unwrap); unwrap {
			t.Errorf("call %d reads its function through an Unwrap, which would fail before the arguments ran", i)
		}
	}
	if types, _ := declared(p); types["r1"] != ir.Number || types["r2"] != ir.String || types["r10"].Kind != ir.KindMaybe {
		t.Errorf("results are %s, %s and %s, want a number, a string and a maybe", types["r1"], types["r2"], types["r10"])
	}
}

// TestCalleeText: the callee as V8 prints it (R23, R45, measured on Node
// 24.18): the source's own text for names, dots and simple keys, a string
// key as a dot, `!`, `as` and parentheses dropped, a call as `(...)`. A
// key of another form, a template or a conditional, is `(intermediate
// value)`, where V8 has a text of its own for each: an accepted difference
// (docs/semantics.md).
func TestCalleeText(t *testing.T) {
	t.Parallel()
	const head = `type F = () => void;
type A = { m?: F; d: Record<string, F>; xs: F[]; nested?: { deeper: Record<string, F> } };
function recv(): Record<string, F> { return {}; }
function keys(): Record<string, string> { return {}; }
function t(a: A, k: string): void {
`
	for src, want := range map[string]string{
		"a.m!()":                   "a.m",
		"(a.m)!()":                 "a.m",
		"(a.m as F)()":             "a.m",
		"a.d[k]()":                 "a.d[k]",
		"a.d[k + \"x\"]()":         "a.d[(k + \"x\")]",
		"a.d[\"m\"]()":             "a.d.m",
		"a.d[\"two words\"]()":     "a.d.two words",
		"a.d[k.length]()":          "a.d[k.length]",
		"a.d[-1]()":                "a.d[-1]",
		"a.d[1.5]()":               "a.d[1.5]",
		"recv().nope()":            "recv(...).nope",
		"recv()[k]()":              "recv(...)[k]",
		"a.d[keys().q]()":          "a.d[keys(...).q]",
		"a.nested!.deeper.m()":     "a.nested.deeper.m",
		"a.d[`t${k}`]()":           "a.d[(intermediate value)]",
		"a.d[k ? \"a\" : \"b\"]()": "a.d[(intermediate value)]",
	} {
		p, errs := lowerProgram(t, head+src+";\n}\n")
		if len(errs) > 0 {
			t.Errorf("%s: %s", src, joinMsgs(errs))
			continue
		}
		if calls := callValues(p); len(calls) == 0 || calls[0].Callee != want {
			t.Errorf("%s: %d calls, want the outer one's callee %q", src, len(calls), want)
		}
	}
}

// TestMethodsAreProperties: a method signature in the program's own type
// is a property holding a function, and a method written in a literal the
// function it holds, taking its parameters' types from the slot.
func TestMethodsAreProperties(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `interface Shape { area(): number; scale(k: number): Shape; name?(): string }
type Same = { area: () => number; scale: (k: number) => Shape; name?: () => string };
function square(side: number): Shape {
  return { area() { return side * side; }, scale(k) { return square(side * k); } };
}
const s: Shape = square(2);
const same: Same = s;
const table: Record<string, (n: number) => number> = { double(n) { return n * 2; } };
const loose = { twice(n: number) { return n * 2; } };
const n = s.scale(2).area() + loose.twice(1);
`)
	types, _ := declared(p)
	if got := types["s"]; got.Kind != ir.KindObject || !got.Equal(types["same"]) {
		t.Errorf("a type of method signatures is %s, and of function properties %s: want one shape", got, types["same"])
	}
	shape := types["s"].Shape
	if area, name := shape.Fields[shape.Index("area")], shape.Fields[shape.Index("name")]; len(shape.Fields) != 3 || area.Type.Kind != ir.KindFunc || !name.Optional || name.Type.Kind != ir.KindMaybe {
		t.Errorf("Shape's fields are %v, want two functions and an optional one", shape.Fields)
	}
	if got := count(p, func(node any) bool { _, ok := node.(*ir.FuncLit); return ok }); got != 4 {
		t.Errorf("%d function literals, want the 4 methods", got)
	}
}

// TestOwnNamesakesAreValues: a program's own JSON, console or
// ServerResponse is an ordinary value, recognised as Node's by nothing: a
// call of its member is a call of the property.
func TestOwnNamesakesAreValues(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"JSON":           "export {};\nconst JSON: { stringify: (n: number) => string } = { stringify: (n: number): string => \"x\" };\nconst s: string = JSON.stringify(1);\n",
		"console":        "export {};\nconst console: { log: (s: string) => void } = { log: (s: string): void => {} };\nconsole.log(\"x\");\n",
		"ServerResponse": "interface ServerResponse { end(chunk?: string): void; }\nfunction use(r: ServerResponse): void { r.end(\"x\"); }\n",
	} {
		p := lowerProgramClean(t, src)
		calls := len(callValues(p))
		hosts := count(p, func(node any) bool {
			switch node.(type) {
			case *ir.JSONStringify, *ir.ConsoleLog:
				return true
			}
			return false
		})
		if calls != 1 || hosts != 0 {
			t.Errorf("the program's own %s: %d calls of a function value and %d of Node's, want 1 and 0", name, calls, hosts)
		}
	}
}

// TestFunctionValueRefusals: what step 6 leaves refused, each by name.
func TestFunctionValueRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, want string }{
		{"this in a method", "const c = { n: 0, inc() { this.n = this.n + 1; return this.n; } };\n",
			"`this` is not supported yet: nothing has a receiver in cakebear yet (classes are S5's); in a method of an object literal, name the object instead"},
		{"this in a function", "function f(this: { n: number }): number { return this.n; }\n", "`this` is not supported yet"},
		{"a library's member", "console.log(Math.random());\n", "a call of Math.random, which is declared outside the program, is not supported yet"},
		{"a method of a library's type", "function f(it: Iterator<number>): void {}\n", "method `next` of a type declared outside the program is not supported yet"},
		{"printing a function's holder", "const o = { f: (): number => 1 };\nconsole.log(o);\n", "console.log cannot print a { f: () => number } yet: it holds a function"},
		{"a function alone as JSON", "const o = { f: (): number => 1 };\nconst s = JSON.stringify(o.f);\n", "JSON.stringify of a function is not supported yet"},
		{"a function as an unknown", "const o = { f: (): number => 1 };\nconst u: unknown = o;\n", "it holds a function"},
		{"JSON cast to a function's holder", "type T = { f: () => number };\nconst t = JSON.parse(\"{}\") as T;\n", "JSON.parse returns any"},
		{"a generator method", "const o = { *g() { yield 1; } };\n", "not supported yet"},
		{"an accessor", "const o = { get x(): number { return 1; } };\n", "accessor `x` is not supported yet"},
		{"a shared table in a handler", raceImport + "const routes: Readonly<Record<string, () => string>> = { a: () => \"a\" };\ncreateServer((req, res) => {\n  res.end(routes.a());\n});\n",
			"it holds a function, whose captures can change"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}

// TestOptionalCallOfNothing: `f?.(x)` of a function returning nothing is a
// conditional with no value and no else (S2 plan D9): the call where there
// is a function, and nothing where there isn't.
func TestOptionalCallOfNothing(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, "type H = { log?: (s: string) => void; n?: () => number };\nconst h: H = {};\nh.log?.(\"x\");\nconst n = h.n?.();\n")
	var void *ir.Cond
	ir.Inspect(p.EntryModule(), func(node any) {
		if c, ok := node.(*ir.Cond); ok && c.Typ == ir.Void {
			void = c
		}
	})
	if void == nil || void.Else != nil {
		t.Fatalf("h.log?.() lowered to %v, want a void conditional with no else", void)
	}
	if _, ok := void.Then.(*ir.CallValue); !ok {
		t.Errorf("the conditional calls a %T, want the function's call", void.Then)
	}
	if types, _ := declared(p); types["n"].Kind != ir.KindMaybe {
		t.Errorf("h.n?.() is a %s, want a maybe of a number", types["n"])
	}
}
