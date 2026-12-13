package main

import (
	"errors"
	"fmt"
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

// S2 step 3 (plan D4, D5): tuples, `as const` and array destructuring. The
// programs are in testdata/tuple, each beside what Node 24.18 printed for
// it (`node --experimental-strip-types x.ts > x.node.txt`):
//   - tuples: a tuple's literal, reads, length, printing and JSON, `as
//     const`, patterns with a default, a hole and a rest, a swap,
//     Object.entries as a value and Object.fromEntries, patterns as
//     parameters, and JSON cast into a tuple;
//   - patterns: when a default runs, a default reading an earlier name,
//     top-level names a function uses, undefined in a tuple, identity,
//     tuples of objects and arrays, array methods over tuples, the order
//     of entries, fromEntries defining its keys, `satisfies`, a tuple
//     awaited and destructured, and nested patterns.
func TestTuplesMatchNode(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"tuples", "patterns"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, want := tupleTestdata(t, name+".ts"), tupleTestdata(t, name+".node.txt")
			matchesNode(t, buildProgram(t, name, src), want, 5)
		})
	}
}

func tupleTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "tuple", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestTupleCastChecked: a cast into a tuple checks its length and every
// element, and throws a TypeError naming the path where one doesn't fit
// (S1 D4's accepted difference, over S2's type); Node carries on.
func TestTupleCastChecked(t *testing.T) {
	t.Parallel()
	const src = `function cast(text: string): void {
  try {
    const d = JSON.parse(text) as { p: [string, number] };
    console.log(d.p[1] + 1);
  } catch (e) {
    if (e instanceof TypeError) console.log(e.message);
  }
}
cast('{"p":["k",5]}');
cast('{"p":["k","v"]}');
cast('{"p":5}');
cast('{"p":["k"]}');
cast('{"p":["k",5,6]}');
const pairs = JSON.parse('[["a",1],["b",2]]') as [string, number][];
console.log(Object.fromEntries(pairs));
try {
  console.log(JSON.parse('[["a",1],["b"]]') as [string, number][]);
} catch (e) {
  if (e instanceof TypeError) console.log(e.message);
}
`
	const want = "6\n" +
		"$.p[1] is a string, where the type { p: [string, number]; } wants a number\n" +
		"$.p is a number, where the type { p: [string, number]; } wants an array\n" +
		"$.p is an array of length 1, where the type { p: [string, number]; } wants an array of length 2\n" +
		"$.p is an array of length 3, where the type { p: [string, number]; } wants an array of length 2\n" +
		"{ a: 1, b: 2 }\n" +
		"$[1] is an array of length 1, where the type [string, number][] wants an array of length 2\n"
	matchesNode(t, buildProgram(t, "cast", src), want, 1)
}

// TestArrayPatternPastTheEnd: an array pattern's element is the read
// `xs[i]`, under that read's rule (M4 D8). Past the array's end, where
// TypeScript typed the name as the element, the program stops, saying so,
// where Node carries on with undefined; with a default, or under
// noUncheckedIndexedAccess's type, it is Node's undefined.
func TestArrayPatternPastTheEnd(t *testing.T) {
	t.Parallel()
	const head = "const xs: number[] = [1];\n"
	for _, tt := range []struct {
		name, body string
		code       int
		want       string
	}{
		{"used as the element", "const [a, b] = xs;\nconsole.log(a, b);\n", 2,
			"cakebear: index 1 is out of range for an array of length 1 (Node reads undefined)"},
		{"defaulted", "const [a, b = 7] = xs;\nconsole.log(a + b);\n", 0, "8\n"},
		{"a rest past the end", "const [a, b = 7, ...rest] = xs;\nconsole.log(a + b + rest.length);\n", 0, "8\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bin := buildProgram(t, "main", head+tt.body)
			var stderr strings.Builder
			cmd := exec.Command(bin)
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			code := 0
			if exit, ok := errors.AsType[*exec.ExitError](err); ok {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			got := stderr.String()
			if tt.code == 0 {
				got = string(out)
			}
			if code != tt.code || !strings.Contains(got, tt.want) {
				t.Errorf("exit %d, want %d, with %q:\n%s%s", code, tt.code, tt.want, out, stderr.String())
			}
		})
	}
}

// TestArrayPatternUnderUncheckedIndexedAccess: with the flag, TypeScript
// types a pattern's name as the element or undefined, and it is Node's
// undefined past the end.
func TestArrayPatternUnderUncheckedIndexedAccess(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "p")
	writeProject(t, dir, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noUncheckedIndexedAccess":true},"files":["main.ts"],"cakebear":{"main":"main.ts"}}`,
		"main.ts":       "const xs: number[] = [1];\nconst [a, b, ...rest] = xs;\nconsole.log(a, b, rest);\nlet c: number | undefined = 5;\nlet d: number | undefined = 6;\n[c, d] = xs;\nconsole.log(d, c);\n",
	})
	if code, stderr := projectBuild(t, dir, buildOptions{}); code != exitOK {
		t.Fatalf("build failed (%d):\n%s", code, stderr)
	}
	matchesNode(t, filepath.Join(dir, "main"), "1 undefined []\nundefined 1\n", 1)
}

// TestTuplesCrossDomains: a spawned function reads a frozen tuple made
// outside it, and its result, a tuple, is the caller's own to write.
func TestTuplesCrossDomains(t *testing.T) {
	t.Parallel()
	const src = `const routes = [["/", 200], ["/gone", 410]] as const;
const limit: readonly [string, number] = ["max", 3];
const made = await spawn((): [string, number][] => {
  const out: [string, number][] = [];
  for (const [path, code] of routes) out.push([path, code + limit[1]]);
  return out;
});
made.push([limit[0], made.length]);
const [[p0, c0], ...rest] = made;
console.log(c0, p0, rest, JSON.stringify(made));
export {};
`
	const want = "203 / [ [ '/gone', 413 ], [ 'max', 2 ] ] [[\"/\",203],[\"/gone\",413],[\"max\",2]]\n"
	matchesNode(t, buildProgram(t, "spawned", src), want, 5)
}

// tupleServer shares two frozen tuples between requests, builds tuples of
// its own in every request, lists a dictionary's entries and rebuilds one
// from them, and destructures past an array's end, which ends that request
// alone.
const tupleServer = `import { createServer } from "node:http";
const routes = [["/a", 200, "Ann"], ["/b", 201, "Bob"]] as const;
const fallback: readonly [number, string] = [404, "nobody"];
createServer((req, res) => {
  const u = req.url ?? "/";
  if (u === "/short") { const [, , third] = u.split("/"); res.end(third); return; }
  let found: [number, string] = [fallback[0], fallback[1]];
  for (const [path, status, name] of routes) if (path === u) found = [status, name];
  const [status, name] = found;
  const counts: Record<string, number> = {};
  for (const c of u.split("")) counts[c] = (counts[c] ?? 0) + 1;
  const pairs = Object.entries(counts);
  const [[k0, n0], ...rest] = pairs;
  res.writeHead(status);
  res.end(name + " " + JSON.stringify(pairs) + " " + k0 + String(n0) + " " + String(rest.length) + " " + JSON.stringify(Object.fromEntries(rest)));
}).listen(PORT, () => {
  console.log("listening");
});
`

// TestTuplesInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, no race, and a request whose
// handler destructures past an array's end ends alone, the server still
// serving.
func TestTuplesInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(tupleServer, "PORT", port, 1))
	bin := filepath.Join(filepath.Dir(path), "server")
	var stderr strings.Builder
	if code := runBuild(buildOptions{files: []string{path}, output: bin, race: true}, &stderr); code != exitOK {
		t.Fatalf("build failed (%d):\n%s", code, stderr.String())
	}
	server := startServer(t, bin)
	server.waitForLine(t, "listening", 30*time.Second)
	client := &http.Client{Timeout: 30 * time.Second}
	// What Node 24.18 replied to each (2026-12-13).
	replies := map[string]string{
		"/a":  `200 Ann [["/",1],["a",1]] /1 1 {"a":1}`,
		"/b":  `201 Bob [["/",1],["b",1]] /1 1 {"b":1}`,
		"/zz": `404 nobody [["/",1],["z",2]] /1 1 {"z":2}`,
	}
	paths := []string{"/a", "/b", "/zz"}
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for w := range 8 {
		wg.Go(func() {
			for i := range 25 {
				p := paths[(w+i)%len(paths)]
				status, _, body, err := request(client, http.MethodGet, "http://127.0.0.1:"+port+p)
				if got := strconv.Itoa(status) + " " + body; err != nil {
					errs <- fmt.Errorf("GET %s: %w", p, err)
				} else if got != replies[p] {
					errs <- fmt.Errorf("GET %s = %q, want %q", p, got, replies[p])
				}
				if i == 12 {
					if _, _, _, err := request(client, http.MethodGet, "http://127.0.0.1:"+port+"/short"); err == nil {
						errs <- errors.New("GET /short replied, where its handler destructured past an array's end")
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
	} else if !strings.Contains(log, "index 2 is out of range for an array of length 2") {
		t.Errorf("the server's log doesn't name the read past the end:\n%s", log)
	}
}

// TestTupleRefusals: a handler can't share a tuple a request could write,
// and what a tuple doesn't do yet is refused by name.
func TestTupleRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nDECL\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	handler := func(decl, body string) string {
		return strings.Replace(strings.Replace(serve, "DECL", decl, 1), "BODY", body, 1)
	}
	for _, tt := range []struct{ name, src, want string }{
		{"a mutable tuple read in a handler", handler("const hits: [string, number] = [\"h\", 0];", "res.end(hits[0]);"),
			"this handler runs on many requests at once, so it can't use `hits`"},
		{"a readonly tuple of a mutable dictionary in a handler", handler("const hits: readonly [Record<string, number>, number] = [{ a: 1 }, 0];", "res.end(String(hits[1]));"),
			"its keys can be written"},
		{"a let tuple written in a handler", handler("let hits: readonly [string, number] = [\"h\", 0];", "hits = [req.url ?? \"/\", 1];\n  res.end(\"ok\");"),
			"this handler runs on many requests at once"},
		{"a frozen tuple passed as a mutable one", "const first: readonly [string, number] = [\"x\", 1];\nfunction leak(p: [string, number]): void {\n  console.log(p);\n}\nleak(first);\n",
			"error TS"},
		{"a frozen dictionary in a tuple passed as a mutable one", "const ages: Readonly<Record<string, number>> = { ann: 3 };\nconst first: readonly [Readonly<Record<string, number>>, number] = [ages, 1];\nfunction leak(p: readonly [Record<string, number>, number]): void {\n  p[0][\"bob\"] = p[1];\n}\nleak(first);\n",
			"its keys are readonly in Readonly<Record<string, number>> and not in Record<string, number>"},
		{"a write to a tuple's element", "const p: [string, number] = [\"a\", 1];\np[1] = 2;\nconsole.log(p);\n",
			"writing an element of [string, number] is not supported yet: its elements have different types"},
		{"a tuple in a template", "const p: [string, number] = [\"a\", 1];\nconsole.log(`${p}`);\n",
			"its elements joined with commas"},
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
