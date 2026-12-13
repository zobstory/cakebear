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

// S2 step 4 (plan D6, D7, D8): switch, unions of objects and
// Promise.allSettled. The programs are in testdata/union, each beside what
// Node 24.18 printed for it (`node --experimental-strip-types x.ts >
// x.node.txt`):
//   - switch: fall-through, default in any place, break and continue
//     through loops, a discriminant read once, strict equality, returns;
//   - unions: a tag narrowed by switch, ===, !== and truthiness, `in`,
//     printing and JSON, identity, a maybe of a union, members of one shape;
//   - narrowing: sub-unions, a shared property read with no narrowing,
//     type guards, numeric tags, unions through async functions;
//   - recursive: a union naming itself, and JSON cast into a tagged union;
//   - settled: Promise.allSettled's results, in order, printed, narrowed
//     and in JSON, its reasons as unknowns, an empty list, and its hops;
//   - all: Promise.all of different types held whole, as a tuple.
func TestUnionsMatchNode(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"switch", "unions", "narrowing", "recursive", "settled", "all"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, want := unionTestdata(t, name+".ts"), unionTestdata(t, name+".node.txt")
			matchesNode(t, buildProgram(t, name, src), want, 5)
		})
	}
}

func unionTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "union", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestUnionCastChecked: a cast into a tagged union reads the tag, decodes
// the member it names, and throws a TypeError naming the path where the
// tag is missing, is no member's, or the member doesn't fit (S1 D4's
// accepted difference, over S2's type); Node carries on.
func TestUnionCastChecked(t *testing.T) {
	t.Parallel()
	const src = `export {};
type Event = { type: "click"; x: number; y: number } | { type: "key"; key: string } | { type: "scroll" | "wheel"; dy: number };
for (const text of ['{"type":"wheel","dy":2,"extra":1}', '{"type":"tap"}', '{"x":1}', '[1]', '{"type":"click","x":"1","y":2}', '{"type":5}', 'null']) {
  try {
    const e = JSON.parse(text) as Event;
    console.log([e.type], e);
  } catch (err) {
    console.log(err instanceof TypeError, err instanceof Error ? err.message : "");
  }
}
`
	const wants = "'click', 'key', 'scroll' or 'wheel'\n"
	const want = "[ 'wheel' ] { type: 'wheel', dy: 2, extra: 1 }\n" +
		"true $.type is 'tap', where the type Event wants " + wants +
		"true $.type is missing, where the type Event wants " + wants +
		"true $ is an array, where the type Event wants an object\n" +
		"true $.x is a string, where the type Event wants a number\n" +
		"true $.type is 5, where the type Event wants " + wants +
		"true $ is null, where the type Event wants an object\n"
	matchesNode(t, buildProgram(t, "cast", src), want, 1)
}

// TestUnionAcceptedDifferences: where a union differs from Node, saying so
// (docs/semantics.md): a type guard that is wrong stops the program at the
// read it licensed, where Node reads undefined; and `in` asks which member
// an object is, so a key a cast kept beyond its member's isn't one.
func TestUnionAcceptedDifferences(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, src string
		code      int
		want      string
	}{
		{"a wrong type guard", `type Cat = { name: string; meow: boolean };
type Dog = { name: string; bark: boolean };
function isCat(p: Cat | Dog): p is Cat {
  return p.name.length > 0;
}
function f(p: Cat | Dog): void {
  if (isCat(p)) {
    console.log(p.meow);
  }
}
f({ name: "Rex", bark: true });
`, 2, "cakebear: p is not the Cat TypeScript had narrowed it to: a type guard said it is one (Node carries on with the object it is)"},
		// Node prints true true: the object has both keys.
		{"in with a key the cast kept", `type A = { k: "a"; v: number };
type B = { k: "b"; w: string };
const x = JSON.parse('{"k":"a","v":1,"w":"s"}') as A | B;
console.log("w" in x, "v" in x, x);
`, 0, "false true { k: 'a', v: 1, w: 's' }\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bin := buildProgram(t, "main", tt.src)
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

// TestUnionsCrossDomains: a frozen array of a union read from spawned
// functions, a union built in one and handed back, and allSettled over
// spawned functions, one of which throws. The output is Node 24.18's, with
// spawn as `async (f) => f()` (2026-12-13).
func TestUnionsCrossDomains(t *testing.T) {
	t.Parallel()
	const src = `type Hit = { readonly kind: "hit"; readonly path: string; readonly ms: number };
type Miss = { readonly kind: "miss"; readonly path: string };
type Entry = Hit | Miss;
const seed: readonly Entry[] = [{ kind: "hit", path: "/", ms: 3 }, { kind: "miss", path: "/gone" }];
function cost(e: Entry): number {
  switch (e.kind) {
    case "hit":
      return e.ms;
    case "miss":
      return 0;
  }
}
const made = await spawn((): Entry[] => {
  const out: Entry[] = [];
  for (const e of seed) out.push(e.kind === "hit" ? { kind: "hit", path: e.path, ms: e.ms * 2 } : { kind: "miss", path: e.path + "!" });
  return out;
});
made.push({ kind: "hit", path: "/new", ms: made.length });
const settled = await Promise.allSettled([spawn((): number => cost(seed[0])), spawn((): number => { throw new RangeError("far"); })]);
const [a, b] = settled;
console.log(made.map(cost), made, a, b.status === "rejected" && b.reason instanceof RangeError);
export {};
`
	const want = "[ 6, 0, 2 ] [\n  { kind: 'hit', path: '/', ms: 6 },\n  { kind: 'miss', path: '/gone!' },\n  { kind: 'hit', path: '/new', ms: 2 }\n] { status: 'fulfilled', value: 3 } true\n"
	matchesNode(t, buildProgram(t, "spawned", src), want, 5)
}

// unionServer shares a frozen dictionary of a union between requests,
// narrows it by switch, by a tag and by `in`, casts JSON into an array of
// it, settles a promise per member, and casts JSON no member's tag names,
// which ends that request alone.
const unionServer = `import { createServer } from "node:http";
type Page = { readonly kind: "page"; readonly status: 200; readonly body: string };
type Moved = { readonly kind: "moved"; readonly status: 301 | 302; readonly to: string };
type Gone = { readonly kind: "gone"; readonly status: 404 };
type Route = Page | Moved | Gone;
const routes: Readonly<Record<string, Route>> = {
  "/": { kind: "page", status: 200, body: "home" },
  "/old": { kind: "moved", status: 301, to: "/" },
  "/tmp": { kind: "moved", status: 302, to: "/old" },
};
const missing: Readonly<Gone> = { kind: "gone", status: 404 };
function reply(r: Route): string {
  switch (r.kind) {
    case "page":
      return r.body;
    case "moved":
      return ` + "`" + `to ${r.to}` + "`" + `;
    default:
      return "gone";
  }
}
createServer(async (req, res) => {
  const u = req.url ?? "/";
  if (u === "/bad") {
    const r = JSON.parse('{"kind":"teapot"}') as Route;
    res.end(reply(r));
    return;
  }
  const r: Route = routes[u] ?? missing;
  const seen: Route[] = [r];
  if (r.kind === "moved") seen.push(routes[r.to] ?? missing);
  const parsed = JSON.parse(JSON.stringify(seen)) as Route[];
  const settled = await Promise.allSettled(parsed.map(async (p): Promise<string> => {
    if (p.kind === "gone") throw new Error("gone");
    return reply(p);
  }));
  const parts: string[] = [];
  for (const s of settled) parts.push(s.status === "fulfilled" ? s.value : "rejected");
  res.writeHead(r.status);
  res.end(` + "`" + `${reply(r)} ${parts.join(",")} ${"to" in r ? r.to : "-"} ${JSON.stringify(seen)}` + "`" + `);
}).listen(PORT, () => {
  console.log("listening");
});
`

// TestUnionsInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, no race, and a request whose
// cast fails ends alone, the server still serving.
func TestUnionsInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(unionServer, "PORT", port, 1))
	bin := filepath.Join(filepath.Dir(path), "server")
	var stderr strings.Builder
	if code := runBuild(buildOptions{files: []string{path}, output: bin, race: true}, &stderr); code != exitOK {
		t.Fatalf("build failed (%d):\n%s", code, stderr.String())
	}
	server := startServer(t, bin)
	server.waitForLine(t, "listening", 30*time.Second)
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// What Node 24.18 replied to each (2026-12-13).
	replies := map[string]string{
		"/":    `200 home home - [{"kind":"page","status":200,"body":"home"}]`,
		"/old": `301 to / to /,home / [{"kind":"moved","status":301,"to":"/"},{"kind":"page","status":200,"body":"home"}]`,
		"/tmp": `302 to /old to /old,to / /old [{"kind":"moved","status":302,"to":"/old"},{"kind":"moved","status":301,"to":"/"}]`,
		"/zz":  `404 gone rejected - [{"kind":"gone","status":404}]`,
	}
	paths := []string{"/", "/old", "/tmp", "/zz"}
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
					if _, _, _, err := request(client, http.MethodGet, "http://127.0.0.1:"+port+"/bad"); err == nil {
						errs <- errors.New("GET /bad replied, where its handler cast JSON of no member's tag")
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
	} else if !strings.Contains(log, "$.kind is 'teapot', where the type Route wants 'gone', 'moved' or 'page'") {
		t.Errorf("the server's log doesn't name the failed cast:\n%s", log)
	}
}

// TestUnionRefusals: a handler can't share a union a request could write,
// nor a readonly member pass as a writable one beside undefined (a gap the
// race rule had before step 4), and a build refuses by name.
func TestUnionRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nDECL\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	handler := func(decl, body string) string {
		return strings.Replace(strings.Replace(serve, "DECL", decl, 1), "BODY", body, 1)
	}
	const ab = "type A = { k: \"a\"; n: number };\ntype B = { k: \"b\"; s: string };\n"
	for _, tt := range []struct{ name, src, want string }{
		{"a mutable union read in a handler", handler(ab+"const cur: A | B = { k: \"a\", n: 0 };", "res.end(cur.k);"),
			"this handler runs on many requests at once, so it can't use `cur`"},
		{"a union whose members can be written, in a handler", handler(ab+"const all: readonly (A | B)[] = [{ k: \"a\", n: 0 }];", "res.end(String(all.length));"),
			"property `k` isn't readonly"},
		{"a readonly member as a writable one or undefined", "interface RO { readonly x: number }\ninterface RW { x: number }\nconst ro: RO = { x: 1 };\nconst rw: RW | undefined = ro;\nconsole.log(rw);\n",
			"`x` is readonly in RO and not in RW"},
		{"a readonly member as its writable union", "type RA = { readonly k: \"a\" };\ntype WA = { k: \"a\" };\ntype WB = { k: \"b\" };\nconst ro: RA = { k: \"a\" };\nconst rw: WA | WB = ro;\nconsole.log(rw);\n",
			"`k` is readonly in RA and not in WA"},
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
