package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// declared is the type and initialiser of each variable p's entry module
// declares, by name.
func declared(p *ir.Program) (map[string]ir.Type, map[string]ir.Expr) {
	types, inits := map[string]ir.Type{}, map[string]ir.Expr{}
	ir.Inspect(p.EntryModule(), func(node any) {
		if d, ok := node.(*ir.VarDecl); ok {
			types[d.Name], inits[d.Name] = d.Type, d.Init
		}
	})
	return types, inits
}

// TestIntersectionTypes: an intersection of object types is the one shape
// with the properties of all of them (S2 plan D8), the shape an interface
// declaring them is; over a union it is a union; and a brand is its
// primitive, alone or in a maybe, an array or a property.
func TestIntersectionTypes(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `interface Named { name: string }
interface Aged { age: number }
type Person = Named & Aged;
const both: { name: string; age: number } = { name: "a", age: 1 };
const person: Person = both;
const three: Named & Aged & { tags: string[] } = { name: "a", age: 1, tags: [] };
const nested: { in: { a: number } } & { in: { b: string } } = { in: { a: 1, b: "" } };
type Tagged = ({ k: "a"; n: number } | { k: "b"; s: string }) & { id: number };
const tagged: Tagged = { k: "a", n: 1, id: 2 };
type UserId = string & { readonly __brand: "UserId" };
type Cm = number & { readonly __unit: "cm" };
const id = "u" as UserId;
const cm = 1 as Cm;
const flag = true as boolean & { __on: true };
const maybe: UserId | undefined = id;
const ids: UserId[] = [id];
const holder: { id: UserId; cm?: Cm } = { id };
const len = id.length + cm.toFixed(0).length;
`)
	types, inits := declared(p)
	if got := types["person"]; got.Kind != ir.KindObject || !got.Equal(types["both"]) || len(got.Shape.Fields) != 2 {
		t.Errorf("person is a %s (%v), want the shape of both: name and age", got, got.Kind)
	}
	if _, ok := inits["person"].(*ir.Ident); !ok {
		t.Errorf("person is initialised by a %T, want both as it is", inits["person"])
	}
	if got := types["three"]; got.Kind != ir.KindObject || len(got.Shape.Fields) != 3 {
		t.Errorf("three is a %s, want one shape of 3 fields", got)
	}
	if got := types["nested"]; got.Kind != ir.KindObject || len(got.Shape.Fields) != 1 || len(got.Shape.Fields[0].Type.Shape.Fields) != 2 {
		t.Errorf("nested is a %s, want a shape whose one property has a and b", got)
	}
	if got := types["tagged"]; got.Kind != ir.KindUnion || got.Union.Tag != "k" || len(got.Union.Members) != 2 || got.Union.Members[0].Index("id") < 0 {
		t.Errorf("tagged is a %s (%v), want a union tagged by k whose members each have id", got, got.Kind)
	}
	for name, want := range map[string]ir.Type{
		"id": ir.String, "cm": ir.Number, "flag": ir.Boolean,
		"maybe": ir.MaybeOf(ir.String), "ids": ir.ArrayOf(ir.String),
	} {
		if got := types[name]; !got.Equal(want) {
			t.Errorf("%s is a %s, want a %s: a brand is its primitive", name, got, want)
		}
	}
	for _, name := range []string{"id", "cm", "flag"} {
		switch inits[name].(type) {
		case *ir.StringLit, *ir.NumberLit, *ir.BoolLit:
		default:
			t.Errorf("%s is initialised by a %T, want the literal: a cast to a brand is erased", name, inits[name])
		}
	}
	h := types["holder"]
	if h.Kind != ir.KindObject || h.Shape.Fields[h.Shape.Index("id")].Type != ir.String || !h.Shape.Fields[h.Shape.Index("cm")].Type.Equal(ir.MaybeOf(ir.Number)) {
		t.Errorf("holder is a %s, want { id: string; cm?: number }", h)
	}
}

// TestIntersectionRefusals: an intersection that is no one object, and a
// brand's property, which no value has.
func TestIntersectionRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, want string }{
		{"with a dictionary", "const d: Record<string, number> & { a: number } = { a: 1 };\n",
			"an intersection with a { [key: string]: number } is not supported yet; only of object types"},
		{"with an array", "function f(a: number[] & { extra: string }): void {}\n",
			"an intersection with a number[] is not supported yet; only of object types"},
		{"with a function", "function f(h: (() => number) & { tag: string }): void {}\n",
			"an intersection with a () => number is not supported yet; only of object types"},
		{"a brand on a bigint", "function f(b: bigint & { readonly __b: 1 }): void {}\n",
			"an intersection with bigint is not supported yet; only of object types, or of a primitive and the object types that brand it"},
		{"with a tuple", "function f(h: [number, string] & { tag: string }): void {}\n",
			"is not supported yet; only of object types"},
		{"over a union with a primitive", "const t: { a: number } & (string | { b: number }) = { a: 1, b: 2 };\n",
			"a union of a string and a { a: number; b: number } is not supported yet"},
		{"a string brand's property", "type Id = string & { readonly __brand: \"Id\" };\nconst id = \"a\" as Id;\nconsole.log(id.__brand);\n",
			"__brand is a brand's property, which only TypeScript sees: the value is its primitive, and has no such property when the program runs"},
		{"a number brand's property", "type Cm = number & { readonly __unit: \"cm\" };\nconst c = 1 as Cm;\nconsole.log(c.__unit);\n",
			"__unit is a brand's property, which only TypeScript sees"},
		{"a flow from a wider shape", "type N = { name: string };\ntype A = { age: number };\nconst u = { name: \"a\", age: 1, id: 2 };\nconst p: N & A = u;\n",
			"an object has exactly the fields of its type in cakebear, and it has `id` too"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}

// TestCastsBetweenHeldTypes: `v as T` between two held types (S2 plan
// D11) is v where v can only be a T, `v!` where T drops null or undefined,
// a widening to a union, and a checked narrowing from one, which alone
// carries the cast's own type.
func TestCastsBetweenHeldTypes(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `interface A { a: number }
type SameA = { a: number };
type T1 = { k: "one"; n: number };
type T2 = { k: "two"; s: string };
type T3 = { k: "three" };
type U = T1 | T2 | T3;
const a: A = { a: 1 };
const one: T1 = { k: "one", n: 1 };
function src(): A | undefined { return a; }
function any(): U { return one; }
function anyOrNot(): U | undefined { return one; }
const same = a as SameA;
const dropped = src() as A;
const added = a as A | undefined;
const widened = one as U;
const member = any() as T2;
const fewer = any() as T1 | T2;
const kept = anyOrNot() as T2 | undefined;
const both = anyOrNot() as T2;
const par = (any()) as T2;
const opt = any() as T2 | undefined;
const mode = "a" as "a" | "b";
const sat = { a: 1 } satisfies A;
`)
	types, inits := declared(p)
	if _, ok := inits["same"].(*ir.Ident); !ok || !types["same"].Equal(types["a"]) {
		t.Errorf("same is a %s initialised by a %T, want a as it is", types["same"], inits["same"])
	}
	if u, ok := inits["dropped"].(*ir.Unwrap); !ok || !u.Asserted {
		t.Errorf("dropped is initialised by %#v, want an asserted unwrap, as `src()!` is", inits["dropped"])
	}
	if _, ok := inits["added"].(*ir.Wrap); !ok {
		t.Errorf("added is initialised by a %T, want a wrapped", inits["added"])
	}
	if _, ok := inits["widened"].(*ir.Widen); !ok {
		t.Errorf("widened is initialised by a %T, want one widened", inits["widened"])
	}
	if w, ok := inits["opt"].(*ir.Wrap); !ok {
		t.Errorf("opt is initialised by a %T, want the member it is checked as, wrapped", inits["opt"])
	} else if n, ok := w.Value.(*ir.Narrow); !ok || n.Cast != "T2 | undefined" || n.Typ.Kind != ir.KindObject {
		t.Errorf("opt wraps %#v, want a narrowing to T2 checked as the cast", w.Value)
	}
	for name, cast := range map[string]string{"member": "T2", "par": "T2", "fewer": "T1 | T2", "kept": "T2 | undefined"} {
		n, ok := inits[name].(*ir.Narrow)
		if !ok || n.Cast != cast || !n.Typ.Equal(types[name]) {
			t.Errorf("%s is initialised by %#v, want a narrowing checked as the cast %s", name, inits[name], cast)
		}
	}
	n, ok := inits["both"].(*ir.Narrow)
	if !ok || n.Cast != "T2" {
		t.Fatalf("both is initialised by %#v, want a narrowing checked as the cast T2", inits["both"])
	}
	if u, ok := n.Value.(*ir.Unwrap); !ok || !u.Asserted {
		t.Errorf("both narrows %#v, want the asserted unwrap of what it casts", n.Value)
	}
	if _, ok := inits["mode"].(*ir.StringLit); !ok {
		t.Errorf("mode is initialised by a %T, want the literal", inits["mode"])
	}
	// What the checker narrowed carries no cast: it is asserted, not thrown.
	if checked := count(p, func(node any) bool { n, ok := node.(*ir.Narrow); return ok && n.Cast != "" }); checked != 6 {
		t.Errorf("%d checked narrowings, want the 6 casts", checked)
	}
}

// TestCastRefusalsBetweenHeldTypes: a cast that would change the value, and
// one that would name a frozen value as a mutable one, the one flow where
// TypeScript lets an array's readonly go.
func TestCastRefusalsBetweenHeldTypes(t *testing.T) {
	t.Parallel()
	const frozen = "cakebear refuses a readonly value where a mutable one is wanted"
	for _, tt := range []struct{ name, src, want string }{
		{"to fewer fields", "type P = { a: number };\ntype P3 = { a: number; b: number };\nconst p3: P3 = { a: 1, b: 2 };\nconst p = p3 as P;\n",
			"a cast from a P3 to a P is not supported yet: cakebear erases a cast only where the value is that type already"},
		{"to more fields", "type P = { a: number };\ntype P3 = { a: number; b?: number };\nconst p: P = { a: 1 };\nconst p3 = p as P3;\n",
			"a cast from a P to a P3 is not supported yet"},
		{"to another union", "type A = { k: \"a\"; a: number };\ntype B = { k: \"b\"; b: number };\ntype C = { k: \"c\"; c: number };\nfunction f(x: A | B): B | C {\n  return x as B | C;\n}\n",
			"a cast from an A | B to a B | C is not supported yet"},
		{"a readonly property as a mutable one", "type RO = { readonly a: number };\ntype RW = { a: number };\nconst ro: RO = { a: 1 };\nconst rw = ro as RW;\n",
			"`a` is readonly in RO and not in RW; " + frozen},
		{"a readonly array as a mutable one", "const ro: readonly string[] = [\"a\"];\nconst rw = ro as string[];\n",
			"readonly string[] is readonly, and string[] is not; " + frozen},
		{"a readonly array in a property", "const ro: { readonly xs: readonly number[] } = { xs: [1] };\nconst rw = ro as { readonly xs: number[] };\n",
			"readonly number[] is readonly, and number[] is not; " + frozen},
		{"a readonly tuple as a mutable one", "const ro: readonly [number, string] = [1, \"a\"];\nconst rw = ro as [number, string];\n",
			"readonly [number, string] is readonly, and [number, string] is not; " + frozen},
		{"a readonly member as its mutable union", "type RA = { readonly k: \"a\" };\ntype WA = { k: \"a\" };\ntype WB = { k: \"b\" };\nconst ro: RA = { k: \"a\" };\nconst rw = ro as WA | WB;\n",
			"`k` is readonly in RA and not in WA; " + frozen},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
	// The other way is a flow TypeScript allows anywhere.
	for _, src := range []string{
		"const xs: string[] = [\"a\"];\nconst ro = xs as readonly string[];\nconsole.log(ro);\n",
		"const o = { a: 1 };\nconst ro = o as { readonly a: number };\nconsole.log(ro);\n",
	} {
		if _, errs := lowerProgram(t, src); len(errs) > 0 {
			t.Errorf("%s: errors = %q, want none", src, joinMsgs(errs))
		}
	}
}

// TestShorthandOfAHeldDictionaryRead: `{ v }` of `const v = d[k]` reads the
// maybe the const is stored as, used as its value, as `{ v: v }` does. It
// was read as the value itself, which go build refused (found in step 5).
func TestShorthandOfAHeldDictionaryRead(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `type U = { n: number };
const d: Record<string, U> = { a: { n: 1 } };
function f(k: string): { u: U } {
  const u = d[k];
  return { u };
}
console.log(f("a"));
`)
	if missing := count(p, func(node any) bool { u, ok := node.(*ir.Unwrap); return ok && u.Missing }); missing != 1 {
		t.Errorf("%d reads used as the value a missing key hasn't, want the shorthand's 1", missing)
	}
}
