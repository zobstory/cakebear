package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// S2 step 6b (plan D18): mixed unions, a union whose members are of
// different kinds, held as an unknown is. The programs are in
// testdata/mixed, each beside what Node 24.18 printed for it (`node
// --experimental-strip-types x.ts > x.node.txt`):
//   - primitives: `string | number` and the like as a parameter, a
//     variable, a property, an element and a dictionary's value; printed,
//     in a template, through String() and JSON, and compared;
//   - narrowing: by typeof (with == and != too), a literal, a type guard,
//     truthiness, null and undefined, Array.isArray, and typeof "object"
//     with null among the members; a union of objects left after;
//   - inferred: a result and a conditional TypeScript infers as a union,
//     a switch over one, `??` with a default of another type, and a union
//     that holds itself through an object's property;
//   - documents: an id or its document, recursive, in arrays, changed
//     through the narrowed value, and one object kept one object;
//   - members: a dictionary, booleans, literal types and arrays among the
//     members, a literal picking its member, spread, destructuring, loops;
//   - flows: through promises, all, allSettled and race, loops, optional
//     properties, tuples, nested arrays and JSON;
//   - casts: a checked cast into a mixed union, an array, a dictionary and
//     a shape holding one, of values that fit; an array already of the
//     type kept as it is; a cast to a member; JSON's any in a mixed slot.
func TestMixedUnionsMatchNode(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"primitives", "narrowing", "inferred", "documents", "members", "flows", "casts"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			read := func(file string) string {
				b, err := os.ReadFile(filepath.Join("testdata", "mixed", file))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			matchesNode(t, buildProgram(t, name, read(name+".ts")), read(name+".node.txt"), 5)
		})
	}
}

// TestMixedDifferencesFromNode: where a mixed union stops the program,
// saying so, and Node carries on (docs/semantics.md). A checked cast of a
// value that is none of the union's members is a TypeError naming the
// path, as every cast's is; so is a cast of the union to a member it
// isn't. And a value changed behind a narrowing, by a function called
// between the test and the use, stops at the use.
func TestMixedDifferencesFromNode(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, stdout, stderr string }{
		{"property", `interface P { id: string | number; tags: string | string[] }
console.log(JSON.parse('{"id":7,"tags":["a"]}') as P);
console.log(JSON.parse('{"id":true,"tags":["a"]}') as P);
`, "{ id: 7, tags: [ 'a' ] }\n", "TypeError: $.id is a boolean, where the type P wants a number or a string"},
		{"element", `const u: unknown = JSON.parse("[1,true]");
console.log(u as (string | number)[]);
`, "", "TypeError: $[1] is a boolean, where the type (string | number)[] wants a number or a string"},
		{"member", `const d = JSON.parse('{"a":1,"b":[3]}') as Record<string, number | string[]>;
console.log(d);
`, "", "TypeError: $.b[0] is a number, where the type Record<string, number | string[]> wants a string"},
		{"document", `interface Doc { id: string; author: string | Doc | null }
console.log(JSON.parse('{"id":"1","author":{"id":"2","author":7}}') as Doc);
`, "", "TypeError: $.author.author is a number, where the type Doc wants an object, a string or null"},
		{"slot", `const n: string | number = JSON.parse("null");
console.log([n]);
`, "", "TypeError: $ is null, where the type string | number wants a number or a string"},
		{"to a member", `function pick(b: boolean): string | number { return b ? "str" : 7; }
const v = pick(false);
console.log([v]);
const s = v as string;
console.log([s]);
`, "[ 7 ]\n", "TypeError: $ is a number, where the type string wants a string"},
		{"narrowed, then changed", `let v: string | number = 1;
function set(): void { v = "s"; }
if (typeof v === "number") {
  console.log(v + 1);
  set();
  console.log(v + 1);
}
`, "2\n", "v is a string where TypeScript had narrowed it to a number (Node carries on with it)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stdout, stderr, code := runToEnd(t, buildProgram(t, "mixed", tt.src))
			if stdout != tt.stdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.stdout)
			}
			if code == 0 || !strings.Contains(stderr, tt.stderr) {
				t.Errorf("exit code %d, want a failure and stderr containing %q:\n%s", code, tt.stderr, stderr)
			}
		})
	}
}

// mixedServer is a server whose handler reads a frozen table of posts,
// each with an author that is an id or the author, and tags that are one
// or several; takes a limit that is a number or "all"; shares a const of
// a mixed union of primitives; and folds keys that are numbers or
// strings.
const mixedServer = `import { createServer } from "node:http";
interface Author { readonly name: string }
interface Post { readonly title: string; readonly author: string | Author; readonly tags: string | readonly string[] }
type Limit = number | "all";
interface Item { title: string; by: string; tags: string[]; key: string | number }
const authors: Readonly<Record<string, Author>> = { a1: { name: "ann" } };
const posts: readonly Post[] = [
  { title: "one", author: "a1", tags: "solo" },
  { title: "two", author: { name: "bob" }, tags: ["x", "y"] },
  { title: "three", author: "a9", tags: [] },
];
function pick(): string | number { return posts.length > 2 ? "many" : posts.length; }
const size: string | number = pick();
function byline(p: Post): string {
  const a = p.author;
  if (typeof a === "string") {
    return authors[a]?.name ?? ` + "`" + `#${a}` + "`" + `;
  }
  return a.name;
}
function limit(raw: string | null): Limit {
  if (raw === null || raw === "all") {
    return "all";
  }
  return Number(raw);
}
createServer((req, res) => {
  const url = new URL(req.url ?? "/", "http://localhost");
  const lim = limit(url.searchParams.get("limit"));
  const max = typeof lim === "number" ? lim : posts.length;
  const items: Item[] = [];
  for (const p of posts) {
    if (items.length < max) {
      const n = items.length;
      items.push({ title: p.title, by: byline(p), tags: typeof p.tags === "string" ? [p.tags] : p.tags.map((t) => t), key: n % 2 === 0 ? n : p.title });
    }
  }
  let keys: string | number = 0;
  for (const it of items) {
    keys = typeof keys === "number" && typeof it.key === "number" ? keys + it.key : ` + "`" + `${keys}${it.key}` + "`" + `;
  }
  res.setHeader("content-type", "application/json");
  res.end(JSON.stringify({ limit: lim, size, keys, items }));
}).listen(PORT, () => {
  console.log("listening");
});
`

// TestMixedUnionsInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, and no race.
func TestMixedUnionsInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(mixedServer, "PORT", port, 1))
	bin := filepath.Join(filepath.Dir(path), "server")
	var stderr strings.Builder
	if code := runBuild(buildOptions{files: []string{path}, output: bin, race: true}, &stderr); code != exitOK {
		t.Fatalf("build failed (%d):\n%s", code, stderr.String())
	}
	server := startServer(t, bin)
	server.waitForLine(t, "listening", 30*time.Second)
	client := &http.Client{Timeout: 30 * time.Second}
	get := func(p string) (string, error) {
		resp, err := client.Get("http://127.0.0.1:" + port + p)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		return fmt.Sprintf("%d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), b), err
	}
	// What Node 24.18 replied to each (2026-12-13).
	const one, two, three = `{"title":"one","by":"ann","tags":["solo"],"key":0}`, `{"title":"two","by":"bob","tags":["x","y"],"key":"two"}`, `{"title":"three","by":"#a9","tags":[],"key":2}`
	replies := map[string]string{
		"/":           `200 application/json {"limit":"all","size":"many","keys":"0two2","items":[` + one + "," + two + "," + three + "]}",
		"/?limit=all": `200 application/json {"limit":"all","size":"many","keys":"0two2","items":[` + one + "," + two + "," + three + "]}",
		"/?limit=2":   `200 application/json {"limit":2,"size":"many","keys":"0two","items":[` + one + "," + two + "]}",
		"/?limit=1":   `200 application/json {"limit":1,"size":"many","keys":0,"items":[` + one + "]}",
		"/?limit=0":   `200 application/json {"limit":0,"size":"many","keys":0,"items":[]}`,
	}
	paths := []string{"/", "/?limit=all", "/?limit=2", "/?limit=1", "/?limit=0"}
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for w := range 8 {
		wg.Go(func() {
			for i := range 25 {
				p := paths[(w+i)%len(paths)]
				if got, err := get(p); err != nil {
					errs <- fmt.Errorf("GET %s: %w", p, err)
				} else if got != replies[p] {
					errs <- fmt.Errorf("GET %s = %q, want %q", p, got, replies[p])
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if code := server.interrupt(t); code != 130 {
		t.Errorf("exit code after SIGINT = %d, want 130", code)
	}
	if log := server.stderr.String(); strings.Contains(log, "DATA RACE") {
		t.Errorf("the race detector found a race:\n%s", log)
	}
}

// TestMixedBuildRefusals: what a build still refuses of mixed unions,
// each by name: a function, a host value or a tuple among the members, a
// union that holds itself in an array, a member read from one not
// narrowed, and one a handler would share that isn't frozen.
func TestMixedBuildRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nDECL\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	handler := func(decl, body string) string {
		return strings.Replace(strings.Replace(serve, "DECL", decl, 1), "BODY", body, 1)
	}
	for _, tt := range []struct{ name, src, want string }{
		{"a function member", "function f(x: string | (() => string)): string {\n  return typeof x === \"string\" ? x : x();\n}\nconsole.log(f(\"a\"));\n",
			"a union with a () => string among members of other kinds is not supported yet: a function is called by what it is"},
		{"an Error member", "function f(x: string | Error): string {\n  return typeof x === \"string\" ? x : x.message;\n}\nconsole.log(f(\"a\"));\n",
			"a union with an Error among members of other kinds is not supported yet"},
		{"a tuple member", "function f(x: string | [number, string]): string {\n  return typeof x === \"string\" ? x : x[1];\n}\nconsole.log(f(\"a\"));\n",
			"a union with a [number, string] among members of other kinds is not supported yet: it holds a tuple of differing types"},
		{"JSON's own type", "type J = string | number | J[] | { [k: string]: J };\nconst j: J = [1, \"a\"];\nconsole.log(j);\n",
			"a union that holds itself in an array or a dictionary, J, is not supported yet"},
		{"a member's property, not narrowed", "function f(x: string | string[]): number {\n  return x.length;\n}\nconsole.log(f(\"abc\"));\n",
			"length of a value that may be a string[] or a string is not supported yet: narrow it to one of them first, with typeof or Array.isArray"},
		{"shared by a handler", handler("const tags: string | string[] = [\"a\"];", "res.end(typeof tags === \"string\" ? tags : tags.join(\",\"));"),
			"can't use `tags`, an object or array created outside it"},
		{"changed by a handler", handler("let last: string | number = 0;", "last = req.url ?? 1;\n  res.end(\"ok\");"),
			"this handler runs on many requests at once, so it can't change `last`"},
	} {
		dir := filepath.Join(t.TempDir(), "p")
		writeProject(t, dir, map[string]string{
			"tsconfig.json": `{"compilerOptions":{"strict":true},"files":["main.ts"],"cakebear":{"main":"main.ts"}}`,
			"main.ts":       tt.src,
		})
		code, stderr := projectBuild(t, dir, buildOptions{})
		if code == exitOK || !strings.Contains(stderr, tt.want) {
			t.Errorf("%s: exit %d, want a refusal containing %q:\n%s", tt.name, code, tt.want, stderr)
		}
	}
}
