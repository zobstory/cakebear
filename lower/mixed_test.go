package lower

import (
	"slices"
	"strings"
	"testing"

	"github.com/zobstory/cakebear/ir"
)

// TestMixedTypes (S2 step 6b): a union whose members differ in kind is a
// mixed union, of an unknown's kind and knowing its members; one per set
// of members, however they are ordered or aliased, with literal types as
// their base types and null and undefined as its own flags.
func TestMixedTypes(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `interface Author { name: string; posts: Post[] }
interface Post { title: string; author: string | Author }
type Size = number | "auto" | "full";
const a: string | number = 1;
const b: number | string = "b";
const size: Size = "auto";
const maybe: string | number | null | undefined = null;
const flag: boolean | string = true;
const tags: string | string[] = ["t"];
const ids: (string | number)[] = [1, "two"];
const dict: Record<string, string | number> = { k: 1 };
const sizes: string | Record<string, number> = { s: 1 };
const post: Post = { title: "t", author: { name: "n", posts: [] } };
`)
	types := map[string]ir.Type{}
	inits := map[string]ir.Expr{}
	ir.Inspect(p.EntryModule(), func(node any) {
		if d, ok := node.(*ir.VarDecl); ok {
			types[d.Name], inits[d.Name] = d.Type, d.Init
		}
	})
	for name, want := range map[string]string{
		"a": "number | string", "b": "number | string", "size": "number | string",
		"maybe": "number | string | null | undefined", "flag": "boolean | string", "tags": "string[] | string",
		"ids": "(number | string)[]", "dict": "{ [key: string]: number | string }",
		"sizes": "{ [key: string]: number } | string",
	} {
		if got := types[name].String(); got != want {
			t.Errorf("%s is a %s, want a %s", name, got, want)
		}
	}
	a := types["a"]
	if a.Kind != ir.KindUnknown || a.Mixed == nil || len(a.Mixed.Members) != 2 || a.Mixed.Undefined || a.Mixed.Null {
		t.Fatalf("a is %#v, want a mixed union of two members, of an unknown's kind", a)
	}
	if types["b"].Mixed != a.Mixed || types["size"].Mixed != a.Mixed {
		t.Errorf("b and size are other unions than a: one set of members is one union, in any order and with literal types")
	}
	if m := types["maybe"].Mixed; m == nil || m == a.Mixed || !m.Undefined || !m.Null || len(m.Members) != 2 {
		t.Errorf("maybe is %s, want a union of its own that may be null and undefined, and no maybe", types["maybe"])
	}
	if !a.Equal(ir.Unknown) || a == ir.Unknown {
		t.Errorf("a mixed union must be Equal to an unknown, which it is held as, and not the bare one")
	}
	for name, want := range map[string]string{"a": "number", "b": "string", "flag": "boolean", "tags": "string[]", "sizes": "{ [key: string]: number }"} {
		box, ok := inits[name].(*ir.Box)
		if !ok || box.Value.ExprType().String() != want {
			t.Errorf("%s is initialised by a %T, want a %s boxed", name, inits[name], want)
		}
	}
	if _, ok := inits["maybe"].(*ir.Box); !ok {
		t.Errorf("maybe is initialised by a %T, want null boxed: a mixed union holds it itself", inits["maybe"])
	}
	// The recursive form: the property's union holds the shape that holds it.
	field := func(s *ir.Shape, name string) ir.Type {
		for _, f := range s.Fields {
			if f.Name == name {
				return f.Type
			}
		}
		t.Fatalf("%s has no field %s", s, name)
		return ir.Invalid
	}
	author := field(types["post"].Shape, "author")
	if author.Mixed == nil || len(author.Mixed.Objects()) != 1 || author.Mixed.Objects()[0].String() != "Author" {
		t.Fatalf("post.author is a %s, want a mixed union holding Author", author)
	}
	posts := field(author.Mixed.Objects()[0].Shape, "posts")
	if posts.Kind != ir.KindArray || field(posts.Elem.Shape, "author").Mixed != author.Mixed {
		t.Errorf("an Author's posts hold an author of another union than the one that holds the Author")
	}
	if lit, ok := inits["post"].(*ir.ObjectLit); !ok {
		t.Errorf("post is initialised by a %T, want an object literal", inits["post"])
	} else if !slices.ContainsFunc(lit.Fields, func(f ir.FieldInit) bool {
		box, ok := f.Value.(*ir.Box)
		return ok && box.Value.ExprType().String() == "Author"
	}) {
		t.Errorf("post.author isn't set to the Author its literal is, boxed")
	}
}

// TestMixedNarrowing: a read the checker has narrowed is unboxed to what
// it narrowed it to, a member or a union of objects; one it hasn't is the
// union as it is, into the same union's slot, an unknown's, a template and
// a comparison.
func TestMixedNarrowing(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `type Circle = { kind: "circle"; r: number };
type Square = { kind: "square"; side: number };
function f(v: string | number, t: string | string[], s: string | Circle | Square, m: string | number | undefined): void {
  if (typeof v === "string") {
    const narrowedString: string = v;
  } else {
    const narrowedNumber: number = v;
  }
  if (Array.isArray(t)) {
    const narrowedArray: string[] = t;
  }
  if (typeof s !== "string") {
    const narrowedUnion: Circle | Square = s;
  }
  if (typeof m !== "string") {
    const narrowedMaybe: number | undefined = m;
  }
  const same: string | number = v;
  const wider: string | number | boolean = v;
  const unknown: unknown = v;
  const text: string = `+"`${v}`"+`;
  const equal: boolean = v === 1;
}
`)
	inits := map[string]ir.Expr{}
	ir.Inspect(p.EntryModule(), func(node any) {
		if d, ok := node.(*ir.VarDecl); ok {
			inits[d.Name] = d.Init
		}
	})
	for name, want := range map[string]string{
		"narrowedString": "string", "narrowedNumber": "number", "narrowedArray": "string[]",
		"narrowedUnion": "Circle | Square", "narrowedMaybe": "number | null | undefined",
	} {
		un, ok := inits[name].(*ir.Unbox)
		if !ok || un.Typ.String() != want {
			t.Errorf("%s is initialised by a %T of %s, want the union unboxed to a %s", name, inits[name], inits[name].ExprType(), want)
		}
	}
	for _, name := range []string{"same", "wider", "unknown"} {
		if _, ok := inits[name].(*ir.Ident); !ok {
			t.Errorf("%s is initialised by a %T, want v as it is: a mixed union is held as an unknown is", name, inits[name])
		}
	}
}

// TestMixedFlows: where a value meets a mixed union with no slot of the
// checker's to say so: a return in a function whose result TypeScript
// inferred, a default of another type than its parameter's member, `??`
// with a default of another type, a literal picking its member, JSON's
// any decoded, and casts, checked unless the value is a member already.
func TestMixedFlows(t *testing.T) {
	t.Parallel()
	p := lowerProgramClean(t, `interface A { a: number }
function either(b: boolean) {
  if (b) {
    return 1;
  }
  return "a";
}
function def(v: string | number = "dflt"): string {
  return String(v);
}
function num(): number | undefined {
  return undefined;
}
function pick(): string | number {
  return 1;
}
const orNone = num() ?? "none";
const object: string | A = { a: 1 };
const array: string | number[] = [1];
const elems: number | (string | number)[] = [1, "x"];
const parsed: string | number = JSON.parse("1");
const u: unknown = JSON.parse("[]");
const cast = u as (string | number)[];
const member = pick() as string;
const widened = "s" as string | number;
const space: string = JSON.stringify([1], null, 2);
function show(v: number | boolean): void {
  console.log(v, 1);
}
function maybe(b: boolean) {
  if (b) {
    return 1;
  }
  return undefined;
}
async function load(): Promise<void> {
  const res = await fetch("http://127.0.0.1:1/");
  const [id, n]: [string | number, number] = await Promise.all([res.json(), Promise.resolve(1)]);
  console.log([id, n]);
}
`)
	inits := map[string]ir.Expr{}
	var returns []ir.Expr
	ir.Inspect(p.EntryModule(), func(node any) {
		switch n := node.(type) {
		case *ir.VarDecl:
			inits[n.Name] = n.Init
		case *ir.Return:
			returns = append(returns, n.Value)
		}
	})
	var either, maybe *ir.Func
	for _, fn := range p.EntryModule().Funcs {
		switch fn.Name {
		case "either":
			either = fn
		case "maybe":
			maybe = fn
		}
	}
	if maybe.Result.Kind != ir.KindMaybe || *maybe.Result.Elem != ir.Number {
		t.Errorf("maybe returns a %s, want the number that may be undefined TypeScript inferred", maybe.Result)
	}
	if d, ok := inits["id"].(*ir.Decode); !ok || d.Typ.String() != "number | string" {
		t.Errorf("id, JSON destructured from Promise.all, is initialised by a %T, want a checked cast to its union", inits["id"])
	}
	if either.Result.String() != "number | string" {
		t.Errorf("either returns a %s, want the union TypeScript inferred", either.Result)
	}
	for i, r := range returns[:2] {
		if _, ok := r.(*ir.Box); !ok {
			t.Errorf("either's return %d is a %T, want its value boxed into the inferred union", i, r)
		}
	}
	if got := inits["orNone"].ExprType(); got.String() != "number | string" {
		t.Errorf("orNone is a %s, want the union of x's type and the default's", got)
	}
	for name, want := range map[string]string{"object": "A", "array": "number[]", "elems": "(number | string)[]"} {
		if box, ok := inits[name].(*ir.Box); !ok || box.Value.ExprType().String() != want {
			t.Errorf("%s is initialised by a %T, want a literal of the member %s, boxed", name, inits[name], want)
		}
	}
	if arr, ok := inits["array"].(*ir.Box).Value.(*ir.ArrayLit); !ok || arr.Elems[0].ExprType() != ir.Number {
		t.Errorf("array's element is boxed, where its member is an array of numbers")
	}
	for name, want := range map[string]string{"parsed": "number | string", "cast": "(number | string)[]", "member": "string"} {
		if d, ok := inits[name].(*ir.Decode); !ok || d.Typ.String() != want {
			t.Errorf("%s is initialised by a %T, want a checked cast to a %s", name, inits[name], want)
		}
	}
	if _, ok := inits["widened"].(*ir.Box); !ok {
		t.Errorf("widened is initialised by a %T, want the string boxed: a member needs no check", inits["widened"])
	}
	if s := inits["space"].(*ir.JSONStringify).Space; s.ExprType() != ir.Number {
		t.Errorf("JSON.stringify's space is a %s, want the number it is, not boxed into the parameter's union", s.ExprType())
	}
}

// TestMixedRefusals: what lowering refuses of a mixed union, by name.
func TestMixedRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, want string }{
		{"a function member", "const x: string | (() => string) = \"a\";\n",
			"a union with a () => string among members of other kinds is not supported yet: a function is called by what it is, and printed as nothing cakebear has"},
		{"an Error member", "function f(x: string | Error): void {}\n", "a union with an Error among members of other kinds is not supported yet: only strings, numbers, booleans, the program's own objects, arrays and dictionaries are"},
		{"a promise member", "function f(x: string | Promise<string>): void {}\n", "a union with a Promise<string> among members of other kinds is not supported yet"},
		{"a tuple member", "function f(x: string | [number, string]): void {}\n", "a union with a [number, string] among members of other kinds is not supported yet: it holds a tuple of differing types"},
		{"an extension type member", "function f(x: string | i32): void {}\n", "a union with an i32 among members of other kinds is not supported yet: its values are held as a number or a string, which the union would then hold too"},
		{"an object holding a function", "function f(x: string | { run: () => void }): void {}\n", "among members of other kinds is not supported yet: it holds a function"},
		{"itself in an array", "type J = string | J[];\nconst j: J = \"a\";\n", "a union that holds itself in an array or a dictionary, J, is not supported yet"},
		{"itself in a dictionary", "type J = number | { [k: string]: J };\nconst j: J = 1;\n", "a union that holds itself in an array or a dictionary, J, is not supported yet"},
		{"a property, not narrowed", "function f(x: string | string[]): number {\n  return x.length;\n}\n",
			"length of a value that may be a string[] or a string is not supported yet: narrow it to one of them first, with typeof or Array.isArray"},
		{"a method, not narrowed", "function f(x: string | number | null): string {\n  return x?.toString() ?? \"\";\n}\n",
			"toString of a value that may be a number, a string or null is not supported yet"},
		{"+ a string", "function f(x: string | number): string {\n  return x + \"\";\n}\n", "+ between number | string and string is not supported yet; write a template literal"},
		{"Number()", "function f(x: string | number): number {\n  return Number(x);\n}\n", "Number() of a number | string is not supported yet"},
		{"a literal of more than one member", "interface A { v: number }\ninterface B { v: number; w?: string }\nconst x: string | A | B = { v: 1 };\n",
			"this literal could be more than one member of A | B | string (A, B), which is not supported yet: give it a type of its own"},
		{"a cast telling two arrays apart", "const u: unknown = JSON.parse(\"[]\");\nconst x = u as string | string[] | number[];\n",
			"a cast to string | string[] | number[], which holds a union of more than one array, which a value doesn't tell apart, is not supported"},
		{"a cast telling two objects apart", "interface A { a: number }\ninterface B { b: number }\nconst u: unknown = JSON.parse(\"{}\");\nconst x = u as string | A | B;\n",
			"a cast to string | A | B, which holds a union of more than one object, which a value doesn't tell apart, is not supported"},
		{"a cast of a value that is no member", "interface A { a: number }\ninterface B { a: number; b?: string }\nfunction f(a: A): string | B {\n  return a as string | B;\n}\n",
			"a cast of an A to B | string, which it is no member of, is not supported"},
		{"an array of one member", "const ns: number[] = [1];\nconst xs: (string | number)[] = ns;\n",
			"a number[] can't be used as a (number | string)[] yet: an array holds values of one type in cakebear, so build one of that type instead"},
		{"a space of either", "function f(s: string | number): string {\n  return JSON.stringify([1], null, s);\n}\n", "a space that may be a string or a number is not supported yet: narrow it with typeof first"},
		{"a string first in console.log", "function f(s: string | number): void {\n  console.log(s, 1);\n}\n", "a string before console.log's other arguments is a format to Node"},
		{"filter narrowing its array", "const xs: (string | number)[] = [1];\nconst ss: string[] = xs.filter((x) => typeof x === \"string\");\n",
			"filter narrowing a (number | string)[] to a string[] is not supported yet"},
	} {
		_, errs := lowerProgram(t, tt.src)
		if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}

// TestMixedInHandlers: to the race rule a mixed union of primitives is a
// primitive, so a const of one is shared; one that may hold an object or
// an array is shared only frozen, each member readonly all the way down;
// and one that isn't is refused, saying which member isn't.
func TestMixedInHandlers(t *testing.T) {
	t.Parallel()
	const serve = "createServer((req, res) => {\n  BODY\n}).listen(3000);\n"
	for _, tt := range []struct{ name, decl, body, want string }{
		{"a const of primitives", "function env(): string | number {\n  return 8080;\n}\nconst port: string | number | null = env();\n", "res.end(typeof port === \"string\" ? port : \"n\");", ""},
		{"a frozen object holding them", "interface Cfg { readonly port: string | number; readonly tags: string | readonly string[]; readonly owner: string | { readonly name: string } }\n" +
			"const cfg: Cfg = { port: 8080, tags: [\"a\"], owner: { name: \"o\" } };\n", "res.end(JSON.stringify(cfg));", ""},
		{"a frozen const of the union", "const tags: string | readonly string[] = [\"a\"];\n", "res.end(JSON.stringify(tags));", ""},
		{"a mutable array member", "const tags: string | string[] = [\"a\"];\n", "res.end(JSON.stringify(tags));",
			"can't use `tags`, an object or array created outside it; an object or array can be shared between requests only if it is frozen (a const, readonly all the way down, built from literals), and this one isn't: its type isn't readonly all the way down: a string[] is mutable; write `readonly string[]`"},
		{"a mutable member of a property", "interface Cfg { readonly owner: string | { name: string } }\nconst cfg: Cfg = { owner: \"o\" };\n", "res.end(JSON.stringify(cfg));",
			"can't use `cfg`, an object created outside it; an object can be shared between requests only if it is frozen (a const, readonly all the way down, built from literals), and this one isn't: its type isn't readonly all the way down: property `name` isn't readonly"},
		{"a let", "let last: string | number = 0;\n", "last = req.url ?? 1;\n  res.end(\"ok\");", "this handler runs on many requests at once, so it can't change `last`"},
		{"a let of objects, read", "function mk(): string | readonly string[] {\n  return \"a\";\n}\nlet tags: string | readonly string[] = mk();\n", "res.end(typeof tags === \"string\" ? tags : \"many\");", "can't use `tags`, an object or array created outside it"},
	} {
		_, errs := lowerSource(t, raceImport+tt.decl+strings.Replace(serve, "BODY", tt.body, 1))
		switch msgs := joinMsgs(errs); {
		case tt.want == "" && msgs != "":
			t.Errorf("%s: errors = %q, want none", tt.name, msgs)
		case tt.want != "" && !strings.Contains(msgs, tt.want):
			t.Errorf("%s: errors = %q, want one containing %q", tt.name, msgs, tt.want)
		}
	}
}
