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

// S2 step 1 (plan D2, D3): dictionaries, `Record<string, V>` and an index
// signature. The programs are in testdata/dict, each beside what Node
// 24.18 printed for it (`node --experimental-strip-types x.ts > x.node.txt`):
//   - reads: literals, reads and writes by bracket and by dot, numeric
//     keys and their order, `in`, delete, `??`, `??=`, `+=` and `++`;
//   - forms: evaluation order, dictionaries in fields and arrays, by
//     reference, null and optional values, closures, `||`, `?.`;
//   - values: unknown values, a cast `{}`, counting, nesting;
//   - missing: a missing key's value used as a receiver is Node's
//     TypeError, and Object.prototype's names as keys;
//   - listing (step 2): Object.keys, values and hasOwn, a loop over
//     Object.entries whose body writes the dictionary, and JSON cast into
//     dictionaries.
func TestDictionariesMatchNode(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"reads", "forms", "values", "missing", "listing"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, want := dictTestdata(t, name+".ts"), dictTestdata(t, name+".node.txt")
			matchesNode(t, buildProgram(t, name, src), want, 5)
		})
	}
}

func dictTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "dict", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestDictionaryMissingKeyUsedAsAValue: the accepted differences (D3 b).
// Where Node carries on with undefined in a slot TypeScript typed V, the
// program stops and says which read; a name every object inherits, read
// and not the dictionary's own, stops too; and an uncaught TypeError on a
// missing key's member is reported as Node reports it.
func TestDictionaryMissingKeyUsedAsAValue(t *testing.T) {
	t.Parallel()
	const head = "const ages: Record<string, number> = { ann: 3 };\nfunction key(): string { return K; }\n"
	for _, tt := range []struct {
		name, key, body string
		code            int
		want            string
	}{
		{"as a number", `"bob"`, "const n: number = ages[key()] + 1;\nconsole.log(n);\n", 2,
			"cakebear: ages[…] is undefined: the key isn't there, and the program uses the value as one that is (Node carries on with undefined)"},
		{"an inherited name", `"toString"`, "const v = ages[key()];\nconsole.log(v === undefined);\n", 2,
			"cakebear: toString is what every object inherits from Object.prototype, which a dictionary's value can't hold"},
		{"a function held in a const", `"triple"`, "const fns: Record<string, (n: number) => number> = { double: (n: number): number => n * 2 };\nconst h = fns[key()];\nconsole.log(h(2));\n", 1,
			"[TypeError: h is not a function]"}, // as Node, since S2 step 8: the const holds the read's undefined
		{"a member of it", `"bob"`, "console.log(ages[key()].toFixed(1));\n", 1,
			"[TypeError: Cannot read properties of undefined (reading 'toFixed')]"},
		{"present", `"ann"`, "const n: number = ages[key()] + 1;\nconsole.log(n);\n", 0, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bin := buildProgram(t, "main", strings.Replace(head, "K", tt.key, 1)+tt.body)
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
			if code != tt.code || !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("exit %d, want %d, with stderr containing %q:\n%s", code, tt.code, tt.want, stderr.String())
			}
			if tt.code == 0 && string(out) != "4\n" {
				t.Errorf("printed %q, want 4", out)
			}
		})
	}
}

// TestDictionaryCastChecked: a cast into a dictionary checks every value,
// and throws a TypeError naming the path where one doesn't fit (S1 D4's
// accepted difference, over S2's type); Node carries on.
func TestDictionaryCastChecked(t *testing.T) {
	t.Parallel()
	const src = `function cast(text: string): void {
  try {
    const d = JSON.parse(text) as Record<string, number[]>;
    console.log(Object.keys(d).length);
  } catch (e) {
    if (e instanceof TypeError) console.log(e.message);
  }
}
cast('{"a":[1],"b":[]}');
cast('{"a":[1],"b c":[1,"two"]}');
cast('[1]');
cast('null');
`
	const want = "2\n" +
		"$[\"b c\"][1] is a string, where the type Record<string, number[]> wants a number\n" +
		"$ is an array, where the type Record<string, number[]> wants an object\n" +
		"$ is null, where the type Record<string, number[]> wants an object\n"
	matchesNode(t, buildProgram(t, "cast", src), want, 1)
}

// dictServer shares two frozen dictionaries between requests, lists one,
// builds one of its own in every request, and reads a missing key three ways: tested,
// defaulted, and used as a string, which ends that request alone.
const dictServer = `import { createServer } from "node:http";
const names: Readonly<Record<string, string>> = { "/a": "Ann", "/b": "Bob" };
interface Route { status: number; body: string }
const routes: Readonly<Record<string, Readonly<Route>>> = { "/x": { status: 201, body: "made" } };
createServer((req, res) => {
  const u = req.url ?? "/";
  const seen: Record<string, number> = {};
  for (const c of u.split("")) seen[c] = (seen[c] ?? 0) + 1;
  const r = routes[u];
  if (r !== undefined) { res.writeHead(r.status); res.end(r.body); return; }
  if (u === "/miss") { const n: string = names[u]; res.end(n); return; }
  for (const [k, v] of Object.entries(names)) if (k === u) seen[v] = Object.keys(names).length;
  res.end((names[u] ?? "nobody") + " " + JSON.stringify(seen) + " " + String(Object.hasOwn(routes, u)));
}).listen(PORT, () => {
  console.log("listening");
});
`

// TestDictionariesInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, no race, and a request whose
// handler uses a missing key's value ends alone, the server still serving.
func TestDictionariesInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(dictServer, "PORT", port, 1))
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
		"/a":  `200 Ann {"/":1,"a":1,"Ann":2} false`,
		"/b":  `200 Bob {"/":1,"b":1,"Bob":2} false`,
		"/zz": `200 nobody {"/":1,"z":2} false`,
		"/x":  "201 made",
	}
	paths := []string{"/a", "/b", "/zz", "/x"}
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
					if _, _, _, err := request(client, http.MethodGet, "http://127.0.0.1:"+port+"/miss"); err == nil {
						errs <- errors.New("GET /miss replied, where its handler used a missing key's value")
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
	} else if !strings.Contains(log, "names[u] is undefined: the key isn't there") {
		t.Errorf("the server's log doesn't name the missing key's read:\n%s", log)
	}
}

// TestDictionaryRefusals: a handler can't share a dictionary a request
// could write, and what a dictionary doesn't hold yet is refused by name.
func TestDictionaryRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nconst hits: Record<string, number> = { a: 1 };\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	const shared = "this handler runs on many requests at once, so it can't use `hits`, an object created outside it"
	for _, tt := range []struct{ name, src, want string }{
		{"a write in a handler", strings.Replace(serve, "BODY", "hits[req.url ?? \"/\"] = 1;\n  res.end(\"ok\");", 1), shared},
		{"a read of a mutable one in a handler", strings.Replace(serve, "BODY", "res.end(String(hits[\"a\"]));", 1),
			"its keys can be written; write `Readonly<Record<string, …>>`, or a `readonly` index signature"},
		{"a frozen one passed as a mutable one", "const names: Readonly<Record<string, string>> = { a: \"Ann\" };\nfunction leak(d: Record<string, string>): void {\n  d[\"b\"] = \"Bob\";\n}\nleak(names);\n",
			"its keys are readonly in Readonly<Record<string, string>> and not in Record<string, string>"},
		{"listing a mutable one in a handler", strings.Replace(serve, "BODY", "res.end(Object.keys(hits).join(\"\"));", 1), shared},
		{"a write to a readonly one", "const d: Readonly<Record<string, number>> = { a: 1 };\nd[\"b\"] = 2;\n", "error TS2542"},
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
