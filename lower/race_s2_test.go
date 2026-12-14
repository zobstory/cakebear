package lower

import (
	"strings"
	"testing"
)

// The race rule over S2's values (S2 step 7).

const s2Handler = "createServer((req, res) => {\n%s\n}).listen(3000);\n"

func s2Server(top, body string) string {
	return raceImport + top + strings.Replace(s2Handler, "%s", body, 1)
}

// TestFrozenS2ValuesAreShared: a const of each of S2's kinds, readonly all
// the way down and built from literals, is read by a handler.
func TestFrozenS2ValuesAreShared(t *testing.T) {
	t.Parallel()

	const table = "type T = Readonly<Record<string, () => string>>;\n"
	const obj = "type O = { readonly go: () => string };\n"
	for _, tt := range []struct{ name, top, body string }{
		{"a dictionary", "const d: Readonly<Record<string, number>> = { a: 1 };\n", "  res.end(`${d.a ?? 0}`);"},
		{"a dictionary of objects", "const d: Readonly<Record<string, { readonly n: number }>> = { a: { n: 1 } };\n", "  const o = d.a;\n  res.end(o ? `${o.n}` : \"\");"},
		{"a tuple", "const t = [1, \"a\"] as const;\n", "  res.end(t[1]);"},
		{"a union of objects", "type U = { readonly k: \"a\"; readonly n: number } | { readonly k: \"b\" };\nconst u: U = { k: \"a\", n: 1 };\n", "  res.end(u.k);"},
		{"a mixed union", "type M = string | { readonly n: number };\nconst m: M = { n: 1 };\n", "  if (typeof m === \"string\") {\n    res.end(m);\n  } else {\n    res.end(`${m.n}`);\n  }"},
		{"a spread of one into a new object", "const base = { a: 1 } as const;\n", "  const mine = { ...base, b: 2 };\n  res.end(`${mine.a}`);"},
		{"a table of functions", table + "const t: T = { a: () => \"a\" };\n", "  const f = t.a;\n  res.end(f ? f() : \"\");"},
		{"a table naming a function declaration", table + "function hi(): string {\n  return \"hi\";\n}\nconst t: T = { a: hi };\n", "  const f = t.a;\n  res.end(f ? f() : \"\");"},
		{"a table naming a const bound to an arrow", obj + "const go = () => \"x\";\nconst t: O = { go };\n", "  res.end(t.go());"},
		{"an object with a method", obj + "const t: O = { go() { return \"x\"; } };\n", "  res.end(t.go());"},
		{"a function expression", obj + "const t: O = { go: function () { return \"x\"; } };\n", "  res.end(t.go());"},
		{"functions nested", "type N = { readonly inner: { readonly go: () => string } };\nconst t: N = { inner: { go: () => \"x\" } };\n", "  res.end(t.inner.go());"},
		{"an array of functions", "const t: readonly (() => string)[] = [() => \"x\"];\n", "  const f = t[0];\n  res.end(f ? f() : \"\");"},
		{"as const with a function", "const t = { go: () => \"x\", n: 1 } as const;\n", "  res.end(t.go());"},
		{"a function reading a frozen const", obj + "const cfg = { name: \"n\" } as const;\nconst t: O = { go: () => cfg.name };\n", "  res.end(t.go());"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p, errs := lowerProgram(t, s2Server(tt.top, tt.body))
			if len(errs) > 0 {
				t.Fatalf("errors: %v", joinMsgs(errs))
			}
			if err := p.Validate(); err != nil {
				t.Errorf("Validate: %v", err)
			}
		})
	}
}

// TestSharedS2ValuesAreRefused: each of S2's values a handler could change,
// or reach something that changes through, is refused by name.
func TestSharedS2ValuesAreRefused(t *testing.T) {
	t.Parallel()

	const obj = "let hits = 0;\ntype O = { readonly go: () => string };\n"
	const bump = "() => {\n  hits++;\n  return \"x\";\n}"
	const changes = "which changes `hits`, shared by them all"
	for _, tt := range []struct{ name, top, body, want string }{
		{"a dictionary written", "const d: Record<string, number> = {};\n", "  d.a = 1;\n  res.end(\"\");", "can't use `d`, an object created outside it"},
		{"a dictionary read", "const d: Record<string, number> = { a: 1 };\n", "  res.end(`${d.a ?? 0}`);", "can't use `d`, an object created outside it"},
		{"a dictionary listed", "const d: Record<string, number> = { a: 1 };\n", "  res.end(Object.keys(d).join());", "can't use `d`, an object created outside it"},
		{"a tuple", "const t: [number, string] = [1, \"a\"];\n", "  res.end(t[1]);", "can't use `t`, an object created outside it"},
		{"a union of objects", "type U = { k: \"a\"; n: number } | { k: \"b\" };\nconst u: U = { k: \"a\", n: 1 };\n", "  res.end(u.k);", "can't use `u`, an object created outside it"},
		{"a mixed union in a let", "type M = string | { readonly n: number };\nlet m: M = \"s\";\n", "  if (typeof m === \"string\") {\n    res.end(m);\n  }", "can't use `m`, an object or array created outside it"},
		{"a mixed union from a call", "type M = string | { readonly n: number };\nfunction mk(): M {\n  return { n: 1 };\n}\nconst m: M = mk();\n", "  if (typeof m === \"string\") {\n    res.end(m);\n  }",
			"it holds a value from a call expression"},
		{"a table whose function changes a let", obj + "const t: O = { go: " + bump + " };\n", "  res.end(t.go());", "can't use `t`, " + changes},
		{"a table's function held by a name", "let hits = 0;\nconst t: Readonly<Record<string, () => string>> = { a: " + bump + " };\n", "  const f = t.a;\n  res.end(f ? f() : \"\");", "can't use `t`, " + changes},
		{"a name outside that may hold a function", "function mk(): (() => string) | undefined {\n  return undefined;\n}\nconst f: (() => string) | undefined = mk();\n", "  res.end(f ? f() : \"\");", "can't use `f`, which may hold a function"},
		{"a table only read from", obj + "const t: O = { go: " + bump + " };\n", "  const f = t.go;\n  res.end(\"\");", "can't use `t`, " + changes},
		{"a method that changes a let", obj + "const t: O = { go() {\n  hits++;\n  return \"x\";\n} };\n", "  res.end(t.go());", "can't use `t`, " + changes},
		{"a function expression that does", obj + "const t: O = { go: function () {\n  hits++;\n  return \"x\";\n} };\n", "  res.end(t.go());", "can't use `t`, " + changes},
		{"a table naming a declaration that does", obj + "function b(): string {\n  hits++;\n  return \"x\";\n}\nconst t: O = { go: b };\n", "  res.end(t.go());", "can't use `t`, " + changes},
		{"a shorthand of a const that does", obj + "const go = " + bump + ";\nconst t: O = { go };\n", "  res.end(t.go());", "can't use `t`, " + changes},
		{"a function nested", "let hits = 0;\ntype N = { readonly inner: { readonly go: () => string } };\nconst t: N = { inner: { go: " + bump + " } };\n", "  res.end(t.inner.go());", "can't use `t`, " + changes},
		{"an array of functions", "let hits = 0;\nconst t: readonly (() => string)[] = [" + bump + "];\n", "  const f = t[0];\n  res.end(f ? f() : \"\");", "can't use `t`, " + changes},
		{"a tuple of functions", "let hits = 0;\nconst t: readonly [() => string, number] = [" + bump + ", 1];\n", "  res.end(t[0]());", "can't use `t`, " + changes},
		{"a dictionary of objects of functions", obj + "const t: Readonly<Record<string, O>> = { a: { go: " + bump + " } };\n", "  const o = t.a;\n  res.end(o ? o.go() : \"\");", "can't use `t`, " + changes},
		{"a union holding a function", "let hits = 0;\ntype U = { readonly k: \"a\"; readonly go: () => string } | { readonly k: \"b\" };\nconst t: U = { k: \"a\", go: " + bump + " };\n", "  res.end(t.k === \"a\" ? t.go() : \"\");", "can't use `t`, " + changes},
		{"a table calling a table", obj + "const a: O = { go: " + bump + " };\nconst b: O = { go: () => a.go() };\n", "  res.end(b.go());", "can't use `b`, " + changes},
		{"a table through a helper", obj + "const t: O = { go: " + bump + " };\nfunction run(): string {\n  return t.go();\n}\n", "  res.end(run());", "can't call `run()`, " + changes},
		{"a table reading a mutable array", "type O = { readonly go: () => string };\nconst xs: number[] = [1];\nconst t: O = { go: () => `${xs.length}` };\n", "  res.end(t.go());", "can't use `t`, which uses `xs`, an array created outside the handler"},
		{"a function made by a call", obj + "function mk(): () => string {\n  return " + bump + ";\n}\nconst g = mk();\nconst t: O = { go: g };\n", "  res.end(t.go());",
			"it holds the function `g`, which cakebear can't see into; declare it with `function`, or as a const bound to an arrow function"},
		{"a function in a let", "type O = { readonly go: () => string };\nlet g = () => \"x\";\nconst t: O = { go: g };\n", "  res.end(t.go());", "it holds the function `g`, which cakebear can't see into"},
		{"a function chosen", "type O = { readonly go: () => string };\nconst a = () => \"x\";\nconst t: O = { go: req ? a : a };\n", "  res.end(t.go());", "it holds a function from a conditional expression, which cakebear can't see into"},
		{"a function of another table", obj + "const a: O = { go: " + bump + " };\nconst b: O = { go: a.go };\n", "  res.end(b.go());", "it holds a function from a property access expression, which cakebear can't see into"},
		{"a table that isn't readonly", "interface Svc { go(): string }\nconst t: Svc = { go() { return \"x\"; } };\n", "  res.end(t.go());", "its type isn't readonly all the way down"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, errs := lowerProgram(t, s2Server(tt.top, tt.body))
			if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
				t.Errorf("errors = %q, want one containing %q", msgs, tt.want)
			}
		})
	}
}

// TestSpawnSeesIntoATable: the rule for a spawned function is the
// handler's.
func TestSpawnSeesIntoATable(t *testing.T) {
	t.Parallel()

	const src = "let hits = 0;\ntype O = { readonly go: () => string };\nconst t: O = { go: () => {\n  hits++;\n  return \"x\";\n} };\n" +
		"spawn(() => {\n  console.log(t.go());\n});\n"
	_, errs := lowerProgram(t, src)
	if msgs, want := joinMsgs(errs), "can't use `t`, which changes `hits`, shared with its caller"; !strings.Contains(msgs, want) {
		t.Errorf("errors = %q, want one containing %q", msgs, want)
	}
}

// TestReadonlyAsUnknown: a readonly value can't be held as an unknown,
// which a cast would turn back into a mutable one; and a readonly member
// of a mixed union is held to the mutable one it would become.
func TestReadonlyAsUnknown(t *testing.T) {
	t.Parallel()

	const cfg = "const cfg = { tags: [\"a\"], port: 1 } as const;\ntype Cfg = { port: number };\nconst ro: readonly string[] = [\"a\"];\n"
	const tags = "a readonly [\"a\"] as an unknown is not supported: it is readonly, and an unknown can be cast back to a type that isn't, " +
		"so something frozen could be changed through it. Give the slot the value's own type, or pass on a copy or the parts it needs"
	const asUnknown = "as an unknown is not supported: it is readonly"
	for _, tt := range []struct{ name, src, want string }{
		{"an unknown const", "const u: unknown = cfg.tags;\n(u as string[]).push(\"x\");\n", tags},
		{"a whole object", "const u: unknown = cfg;\n", asUnknown},
		{"a parameter", "function f(v: unknown): void {\n  (v as string[]).push(\"x\");\n}\nf(cfg.tags);\n", asUnknown},
		{"a result", "function f(): unknown {\n  return cfg.tags;\n}\n", asUnknown},
		{"an element", "const us: unknown[] = [cfg.tags];\n", asUnknown},
		{"a cast", "const u = cfg.tags as unknown;\n", asUnknown},
		{"a throw", "try {\n  throw cfg.tags;\n} catch (e) {\n  (e as string[]).push(\"x\");\n}\n", asUnknown},
		{"a rejection", "async function f(): Promise<void> {\n  await Promise.reject(cfg.tags);\n}\n", asUnknown},
		{"a default", "function f(v: string[] | undefined): unknown {\n  return v ?? cfg.tags;\n}\n", asUnknown},
		{"a readonly type of the program's", "const xs: readonly number[] = [1];\nconst u: unknown = xs;\n", "a readonly number[] " + asUnknown},
		{"a readonly property inside", "type W = { inner: { readonly n: number } };\nconst w: W = { inner: { n: 1 } };\nconst u: unknown = w;\n", "a W " + asUnknown},
		{"a mixed union into an unknown", "type M = string | readonly string[];\nfunction f(m: M): unknown {\n  return m;\n}\n", "a M " + asUnknown},
		{"a mixed union as an argument", "type M = string | readonly string[];\nfunction g(u: unknown): void {}\nfunction f(m: M): void {\n  g(m);\n}\n", "a M " + asUnknown},
		{"a mixed union's readonly member", "type M = string | { n: number };\nconst held: { readonly n: number } = { n: 1 };\nconst m: M = held;\n", "`n` is readonly in"},
		{"a function's result", "const f: () => unknown = (): readonly string[] => ro;\n", "its result: readonly string[] is readonly, and an unknown can be cast back to a type that isn't"},
		{"an async function's result", "const f: () => Promise<unknown> = async (): Promise<readonly string[]> => ro;\n", "is readonly, and an unknown can be cast back to a type that isn't"},
		{"an array of a mixed union", "type M = string | readonly string[];\nconst ms: M[] = [ro];\nconst us: unknown[] = ms;\n", "M is readonly, and an unknown can be cast back to a type that isn't"},
		{"a spread", "type B = { v: unknown };\nconst src = { v: ro };\nconst b: B = { ...src };\n", "is readonly, and an unknown can be cast back to a type that isn't"},
		{"a cast between mixed unions", "type R = string | { readonly port: number };\ntype M = string | Cfg;\nfunction f(r: R): M {\n  return r as M;\n}\n", "`port` is readonly in"},
		{"a mixed union into a mutable one", "type R = string | { readonly port: number };\ntype M = string | Cfg;\nfunction f(r: R): M {\n  return r;\n}\n", "`port` is readonly in"},
		{"a mixed union of a readonly array, cast", "type R = string | readonly string[];\nfunction f(r: R): string | string[] {\n  return r as string | string[];\n}\n", "is readonly, and string[] is not"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, errs := lowerProgram(t, cfg+tt.src)
			if msgs := joinMsgs(errs); !strings.Contains(msgs, tt.want) {
				t.Errorf("errors = %q, want one containing %q", msgs, tt.want)
			}
		})
	}

	for _, tt := range []struct{ name, src string }{
		{"a mutable value", "const xs: number[] = [1];\nconst u: unknown = xs;\nconsole.log(u);\n"},
		{"a readonly value's primitive", "const u: unknown = cfg.port;\nconsole.log(u);\n"},
		{"printing one", "console.log(cfg, cfg.tags);\n"},
		{"its JSON", "console.log(JSON.stringify(cfg));\n"},
		{"a copy", "const u: unknown = ro.slice();\nconsole.log(u);\n"},
		{"a mixed union's mutable member", "type M = string | string[];\nfunction f(m: M): unknown {\n  return m;\n}\nconsole.log(f(\"a\"));\n"},
		{"a mixed union of primitives", "function f(m: string | number): unknown {\n  return m;\n}\nconsole.log(f(1));\n"},
		{"a mixed union into itself", "type R = string | readonly string[];\nfunction f(r: R): R {\n  return r;\n}\nconsole.log(f(ro));\n"},
		{"a readonly member into a readonly one", "type M = string | readonly string[];\nconst m: M = ro;\nconsole.log(m);\n"},
	} {
		t.Run("accepts "+tt.name, func(t *testing.T) {
			t.Parallel()
			if _, errs := lowerProgram(t, cfg+tt.src); len(errs) > 0 {
				t.Errorf("errors: %v", joinMsgs(errs))
			}
		})
	}
}
