package main

import (
	"errors"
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

// S2 step 6 (plan D9, D10, D18): functions in properties and object
// spread. The programs are in testdata/function, each beside what Node
// 24.18 printed for it (`node --experimental-strip-types x.ts >
// x.node.txt`):
//   - calls: a function a property, an element, a dictionary or a call's
//     result holds, called there; async ones; the function read before its
//     arguments run (R24); a missing one's TypeError, named as V8 names it,
//     thrown after the arguments ran (R23); optional calls, of a function
//     returning nothing too; and JSON leaving functions out;
//   - methods: method signatures and methods written in a literal, in an
//     object and a dictionary, async ones, and a closure where `this` would
//     be;
//   - spread: an object spread into a known shape, its keys where first
//     set and its values the last set (R13, R33), optional properties as
//     the source has them, a source that is null or undefined (R36), the
//     order of evaluation, conditional spreads beside it, copies sharing
//     what they hold, and functions riding along;
//   - spreaddict: dictionaries and objects spread into a dictionary;
//   - spreadfrom: a spread of a choice, a default, and a narrowed or
//     asserted maybe;
//   - named (step 8): a function a name may hold, or nothing, called by
//     that name once tested or asserted: a dictionary's read kept in a
//     const (`const h = table[k]; if (h) …`), an optional parameter, an
//     optional property read out, a call's result, a let; and a local
//     named inside a function its own value holds, which failed in go
//     build until step 8 (the Hono spike's probe found it).
func TestFunctionsAndSpreadsMatchNode(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"calls", "methods", "spread", "spreaddict", "spreadfrom", "named"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			read := func(file string) string {
				b, err := os.ReadFile(filepath.Join("testdata", "function", file))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			matchesNode(t, buildProgram(t, name, read(name+".ts")), read(name+".node.txt"), 5)
		})
	}
}

// runToEnd runs bin, a program, and returns what it wrote and its exit
// code.
func runToEnd(t *testing.T, bin string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(bin)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	_ = cmd.Run()
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// TestMissingFunctionEndsTheProgram: a call of a function a dictionary
// lacks, caught by nothing, ends the program as Node ends it: after the
// arguments ran, with exit code 1 and V8's message.
func TestMissingFunctionEndsTheProgram(t *testing.T) {
	t.Parallel()
	const src = `type H = (n: number) => number;
const hs: Record<string, H> = {};
function arg(): number { console.log("arg evaluated"); return 3; }
console.log(hs.missing(arg()));
console.log("not reached");
`
	stdout, stderr, code := runToEnd(t, buildProgram(t, "missing", src))
	if stdout != "arg evaluated\n" || code != 1 {
		t.Errorf("stdout %q and exit code %d, want the argument evaluated and 1", stdout, code)
	}
	if !strings.Contains(stderr, "TypeError: hs.missing is not a function") || !strings.Contains(stderr, "missing.ts:4") {
		t.Errorf("stderr doesn't report the TypeError at line 4:\n%s", stderr)
	}
}

// TestSpreadDifferencesFromNode: where a spread stops the program, saying
// so, and Node carries on (docs/semantics.md): an optional property holding
// undefined copied where TypeScript types the result as its value, and a
// spread of a dictionary's missing key used as the object TypeScript says
// it is. And a key a checked cast kept beyond its type is not copied.
func TestSpreadDifferencesFromNode(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, src, stdout, stderr string }{
		{"undefined", `type Opt = { port?: number };
type Cfg = { port: number };
const d: Cfg = { port: 80 };
const o: Opt = { port: undefined };
console.log({ ...d, ...{ port: 81 } });
const c: Cfg = { ...d, ...o };
console.log(c);
`, "{ port: 81 }\n", "o.port is undefined where TypeScript had narrowed it to a value (Node carries on with undefined)"},
		{"missing", `const d: Record<string, { a: number }> = { k: { a: 1 } };
console.log({ ...d.k });
console.log({ ...d.missing });
`, "{ a: 1 }\n", `d["missing"] is undefined: the key isn't there, and the program uses the value as one that is (Node carries on with undefined)`},
		{"extra", `type T = { a: number };
const t = JSON.parse('{"a":1,"extra":2}') as T;
console.log(t, { ...t }, { ...t, a: 2 });
`, "{ a: 1, extra: 2 } { a: 1 } { a: 2 }\n", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stdout, stderr, code := runToEnd(t, buildProgram(t, tt.name, tt.src))
			if stdout != tt.stdout {
				t.Errorf("stdout = %q, want %q", stdout, tt.stdout)
			}
			if (tt.stderr == "") != (code == 0) || !strings.Contains(stderr, tt.stderr) {
				t.Errorf("exit code %d, want stderr containing %q:\n%s", code, tt.stderr, stderr)
			}
		})
	}
}

// functionServer is a server whose handler builds its route table, a
// dictionary of functions and methods, for each request, since a handler
// can't share one (TestFunctionBuildRefusals): it calls a route through the
// table, optionally, runs a hook that may be missing, and builds its
// replies and their headers by spread from frozen defaults.
const functionServer = `import { createServer } from "node:http";
type Ctx = { readonly path: string; readonly query: Record<string, string> };
type Reply = { status: number; body: string; headers?: Readonly<Record<string, string>> };
type Route = (ctx: Ctx) => Reply;
interface Logger { log(line: string): void; lines(): number }
const defaults: Readonly<{ status: number; headers: Readonly<Record<string, string>> }> = { status: 200, headers: { "x-served-by": "cakebear" } };
function logger(): Logger {
  let n = 0;
  return { log(line) { n = n + line.length; }, lines() { return n; } };
}
function routes(log: Logger): Record<string, Route> {
  return {
    "/hello": (ctx): Reply => ({ ...defaults, body: "hello " + (ctx.query.name ?? "you") }),
    "/teapot": (): Reply => ({ ...defaults, status: 418, body: "short and stout" }),
    "/echo"(ctx) {
      log.log(ctx.path);
      const echoed: Record<string, string> = { ...ctx.query, path: ctx.path };
      return { status: 200, body: JSON.stringify(echoed), headers: { ...defaults.headers, "content-type": "application/json" } };
    },
    "/count"(ctx) {
      log.log(ctx.path);
      log.log(ctx.path);
      return { ...defaults, body: String(log.lines()) };
    },
  };
}
createServer((req, res) => {
  const url = new URL(req.url ?? "/", "http://localhost");
  const query: Record<string, string> = {};
  const name = url.searchParams.get("name");
  if (name !== null) query.name = name;
  const log = logger();
  const table = routes(log);
  const hooks: { before?: (ctx: Ctx) => void } = url.pathname === "/echo" ? { before: (ctx) => log.log(ctx.path) } : {};
  const ctx: Ctx = { path: url.pathname, query };
  hooks.before?.(ctx);
  const reply = url.pathname === "/boom" ? table[url.pathname](ctx) : (table[url.pathname]?.(ctx) ?? { status: 404, body: "no " + url.pathname });
  const headers: Record<string, string> = { ...reply.headers, "x-lines": String(log.lines()) };
  for (const [k, v] of Object.entries(headers)) res.setHeader(k, v);
  res.writeHead(reply.status);
  res.end(reply.body);
}).listen(PORT, () => {
  console.log("listening");
});
`

// TestFunctionsInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, no race, and a request that
// calls a route the table lacks ends alone, with Node's TypeError in the
// log, the server still serving.
func TestFunctionsInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(functionServer, "PORT", port, 1))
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
		h := resp.Header
		return fmt.Sprintf("%d %s|%s|%s [%s]", resp.StatusCode, h.Get("X-Served-By"), h.Get("Content-Type"), h.Get("X-Lines"), b), err
	}
	// What Node 24.18 replied to each (2026-12-13): its status, the
	// x-served-by, content-type and x-lines headers, and its body.
	replies := map[string]string{
		"/hello":          `200 cakebear||0 [hello you]`,
		"/hello?name=zed": `200 cakebear||0 [hello zed]`,
		"/teapot":         `418 cakebear||0 [short and stout]`,
		"/echo?name=a":    `200 cakebear|application/json|10 [{"name":"a","path":"/echo"}]`,
		"/count":          `200 cakebear||12 [12]`,
		"/nope":           `404 ||0 [no /nope]`,
	}
	paths := []string{"/hello", "/hello?name=zed", "/teapot", "/echo?name=a", "/count", "/nope"}
	var wg sync.WaitGroup
	errs := make(chan error, 300)
	for w := range 8 {
		wg.Go(func() {
			for i := range 25 {
				p := paths[(w+i)%len(paths)]
				if got, err := get(p); err != nil {
					errs <- fmt.Errorf("GET %s: %w", p, err)
				} else if got != replies[p] {
					errs <- fmt.Errorf("GET %s = %q, want %q", p, got, replies[p])
				}
				if i == 12 {
					if _, err := get("/boom"); err == nil {
						errs <- errors.New("GET /boom replied, where its handler called a route the table lacks")
					}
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
	} else if !strings.Contains(log, "TypeError: table[url.pathname] is not a function") {
		t.Errorf("the server's log doesn't name the missing route as Node does:\n%s", log)
	}
}

// TestFunctionBuildRefusals: what a build still refuses of functions in
// properties and of spread, each by name: `this`, a table of functions or
// an object a handler would share, a readonly value spread into a mutable
// type, and a spread bringing a property its type lacks.
func TestFunctionBuildRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nDECL\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	handler := func(decl, body string) string {
		return strings.Replace(strings.Replace(serve, "DECL", decl, 1), "BODY", body, 1)
	}
	for _, tt := range []struct{ name, src, want string }{
		{"this in a method", "const counter = { n: 0, inc() { this.n = this.n + 1; return this.n; } };\nconsole.log(counter.inc());\n",
			"`this` is not supported yet: nothing has a receiver in cakebear yet (classes are S5's); in a method of an object literal, name the object instead"},
		{"a table of functions shared by a handler", handler("let hits = 0;\nconst routes: Readonly<Record<string, () => string>> = { a: () => {\n  hits++;\n  return \"a\";\n} };", "res.end(routes.a());"),
			"can't use `routes`, which changes `hits`, shared by them all"},
		{"a spread of a shared object in a handler", handler("const state: { inner: { hits: number } } = { inner: { hits: 0 } };", "const mine = { ...state };\n  mine.inner.hits = mine.inner.hits + 1;\n  res.end(String(mine.inner.hits));"),
			"this handler runs on many requests at once, so it can't use `state`"},
		{"a frozen object spread into a mutable type", handler("const frozen: { readonly inner: { readonly hits: number } } = { inner: { hits: 0 } };", "const mine: { inner: { hits: number } } = { ...frozen };\n  mine.inner.hits = 1;\n  res.end(String(mine.inner.hits));"),
			"cakebear refuses a readonly value where a mutable one is wanted"},
		{"a spread bringing more than its type has", "type P = { x: number };\nconst p3 = { x: 1, y: 2 };\nconst p: P = { ...p3 };\nconsole.log(p);\n",
			"it has a property the literal's type lacks, y, and an object has exactly the properties of its type in cakebear"},
		{"a library's method", "console.log(Math.random());\n", "a call of Math.random, which is declared outside the program, is not supported yet"},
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
