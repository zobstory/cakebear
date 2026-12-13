package lower

import (
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// TestUnionTypes: a union of objects of two shapes or more is a union
// (S2 plan D7), one per set of members, with the tag TypeScript's literal
// types give it; members of one shape are that shape; and null or
// undefined beside it make a maybe of it.
func TestUnionTypes(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `type Circle = { kind: "circle"; r: number };
type Square = { kind: "square"; side: number };
type Shape = Circle | Square;
const c: Circle = { kind: "circle", r: 1 };
const s: Shape = c;
const again: Square | Circle = { kind: "square", side: 2 };
const maybe: Shape | undefined = s;
const one: { kind: "a"; n: number } | { kind: "b"; n: number } = { kind: "a", n: 1 };
const untagged: { a: number } | { b: string } = { a: 1 };
const flag: { ok: true; v: number } | { ok: false; e: string } = { ok: true, v: 1 };
`)
	types := map[string]ir.Type{}
	inits := map[string]ir.Expr{}
	ir.Inspect(p.EntryModule(), func(node any) {
		if d, ok := node.(*ir.VarDecl); ok {
			types[d.Name], inits[d.Name] = d.Type, d.Init
		}
	})
	s := types["s"]
	if s.Kind != ir.KindUnion || s.String() != "Shape" || len(s.Union.Members) != 2 || s.Union.Tag != "kind" || len(s.Union.Cases) != 2 {
		t.Fatalf("s is a %s (%v), want the union Shape of 2 members tagged by kind", s, s.Kind)
	}
	if _, ok := inits["s"].(*ir.Widen); !ok {
		t.Errorf("s is initialised by a %T, want c widened", inits["s"])
	}
	if w, ok := inits["again"].(*ir.Widen); !ok || !w.Value.ExprType().Equal(ir.ObjectOf(s.Union.Members[1])) && !w.Value.ExprType().Equal(ir.ObjectOf(s.Union.Members[0])) {
		t.Errorf("again is initialised by a %T, want a member's literal widened", inits["again"])
	}
	if !types["again"].Equal(s) {
		t.Errorf("again is a %s, want s's union: the same members in another order", types["again"])
	}
	if m := types["maybe"]; m.Kind != ir.KindMaybe || !m.Elem.Equal(s) {
		t.Errorf("maybe is a %s, want a maybe of Shape", m)
	}
	if one := types["one"]; one.Kind != ir.KindObject {
		t.Errorf("one is a %s (%v), want the one shape both members are", one, one.Kind)
	}
	if u := types["untagged"]; u.Kind != ir.KindUnion || u.Union.Tag != "" || ir.Decodable(u) == "" {
		t.Errorf("untagged is a %s with tag %q, decodable %q: want a union with no tag, which no cast checks", u, u.Union.Tag, ir.Decodable(u))
	}
	if f := types["flag"]; f.Kind != ir.KindUnion || f.Union.Tag != "ok" || ir.Decodable(f) != "" {
		t.Errorf("flag is a %s tagged by %q, want a union tagged by its boolean", f, f.Union.Tag)
	}
}

// TestUnionNarrowing: a read of a union's name where TypeScript's checker
// narrowed it is a Narrow to that member or sub-union, so a member's
// property is a field read; a property every member has reads through the
// union; and `in` asks which member it is.
func TestUnionNarrowing(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `type A = { k: "a"; id: number; n: number };
type B = { k: "b"; id: number; s: string };
type C = { k: "c"; id: number };
function f(x: A | B | C): number {
  if (x.k === "c") return x.id;
  const rest: A | B = x;
  if ("s" in x) return x.s.length;
  switch (rest.k) {
    case "a":
      return rest.n;
    default:
      return rest.id;
  }
}
console.log(f({ k: "c", id: 1 }));
`)
	var toMember, toUnion, gets, has, widens int
	ir.Inspect(p.EntryModule(), func(node any) {
		switch n := node.(type) {
		case *ir.Narrow:
			if n.Typ.Kind == ir.KindUnion {
				toUnion++
			} else {
				toMember++
			}
		case *ir.UnionGet:
			gets++
		case *ir.UnionHas:
			has++
		case *ir.Widen:
			widens++
		}
	})
	// x.id of C, x.s of B, rest.n of A; `rest = x`, `"s" in x` and the
	// default's rest (B alone, so a member) aside.
	if toMember < 3 || toUnion < 1 {
		t.Errorf("%d narrowings to a member and %d to a sub-union, want at least 3 and 1", toMember, toUnion)
	}
	if gets < 2 || has != 1 || widens != 1 {
		t.Errorf("%d reads through a union, %d in tests and %d widenings, want at least 2 (x.k, rest.k), 1 and 1 (the literal argument)", gets, has, widens)
	}
}

// TestSettledAndAllHeldWhole: Promise.allSettled is a host call making an
// array of the library's union, its reason an unknown, and Promise.all of
// different types held whole one making the tuple.
func TestSettledAndAllHeldWhole(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `async function n(): Promise<number> {
  return 1;
}
async function s(): Promise<string> {
  return "s";
}
const rs = await Promise.allSettled([n(), n()]);
const t = await Promise.all([n(), s()]);
export {};
`)
	ops := map[ir.HostOp]ir.Type{}
	ir.Inspect(p.EntryModule(), func(node any) {
		if c, ok := node.(*ir.HostCall); ok {
			ops[c.Op] = c.Typ
		}
	})
	settled, ok := ops[ir.HostPromiseAllSettled]
	if !ok || settled.Kind != ir.KindPromise || settled.Elem.Kind != ir.KindArray || settled.Elem.Elem.Kind != ir.KindUnion {
		t.Fatalf("allSettled is a %s, want a promise of an array of a union", settled)
	}
	u := settled.Elem.Elem.Union
	if u.Tag != "status" || len(u.Members) != 2 {
		t.Errorf("its union has tag %q and %d members, want status and 2", u.Tag, len(u.Members))
	}
	for _, m := range u.Members {
		if i := m.Index("reason"); i >= 0 && !m.Fields[i].Type.Equal(ir.Unknown) {
			t.Errorf("a rejection's reason is a %s, want an unknown", m.Fields[i].Type)
		}
	}
	if all, ok := ops[ir.HostPromiseAllInto]; !ok || all.Kind != ir.KindPromise || !all.Elem.IsTuple() || all.Elem.String() != "[number, string]" {
		t.Errorf("Promise.all held whole is a %s, want a promise of [number, string]", all)
	}
}

// TestUnionRefusals: what a union doesn't do yet, each by name.
func TestUnionRefusals(t *testing.T) {
	t.Parallel()
	const ab = "interface A { k: \"a\"; v: number }\ninterface B { k: \"b\"; w: string }\n"
	for _, tt := range []struct{ name, src, want string }{
		{"with a primitive", "interface A { a: number }\nconst x: A | string = { a: 1 };\n", "a union of a string and an A is not supported yet"},
		{"a property of two types", "interface A { k: \"a\"; v: number }\ninterface B { k: \"b\"; v: string }\nfunction f(x: A | B): void {\n  console.log([x.v]);\n}\n",
			"a union of a string and a number is not supported yet"},
		{"narrowed to never", ab + "function f(x: A | B): void {\n  if (x.k === \"a\") { return; }\n  if (x.k === \"b\") { return; }\n  const z: never = x;\n}\n",
			"x is narrowed to never here, every member of A | B ruled out, and a value of no type is not supported yet: throw an Error in its place"},
		{"a literal of more than one member", "interface A { v: number }\ninterface B { v: number; w?: string }\nconst x: A | B = { v: 1 };\n",
			"this literal could be more than one member of A | B (A, B), which is not supported yet"},
		{"an untagged cast", "interface A { a: number }\ninterface B { b: number }\nconst u: unknown = JSON.parse(\"{}\");\nconst x = u as A | B;\n",
			"a cast to A | B, which holds a union of objects that no one property's literal types tell apart, is not supported"},
		{"in with no member's key", "interface A { v: number }\ninterface B { w: string }\nfunction f(x: A | B): boolean {\n  return \"zz\" in x;\n}\n",
			"in with \"zz\", which isn't a property of any member of A | B, is not supported yet"},
		{"destructured", ab + "function f(x: A | B): void {\n  const { k } = x;\n}\n", "destructuring an A | B is not supported yet; only an object"},
		{"filter narrowing its array", ab + "const xs: (A | B)[] = [{ k: \"a\", v: 1 }];\nconst bs = xs.filter((x) => x.k === \"b\");\n",
			"filter narrowing a (A | B)[] to a B[] is not supported yet"},
		{"a readonly member as a writable one or undefined", "interface RO { readonly x: number }\ninterface RW { x: number }\nconst ro: RO = { x: 1 };\nconst rw: RW | undefined = ro;\n",
			"`x` is readonly in RO and not in RW"},
		{"Promise.any", "async function n(): Promise<number> {\n  return 1;\n}\nconst p = Promise.any([n()]);\n", "Promise.any is not supported yet"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}
