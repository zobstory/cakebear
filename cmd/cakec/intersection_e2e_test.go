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

// S2 step 5 (plan D8, D11, D18): intersections, brands on primitives and
// casts between held types. The programs are in testdata/intersection,
// each beside what Node 24.18 printed for it (`node
// --experimental-strip-types x.ts > x.node.txt`):
//   - intersections: of interfaces and aliases, the shape an object type
//     declaring the same is; of three; nested; over a union; destructured,
//     printed and in JSON; cast from JSON; readonly; in a maybe, a promise
//     and a dictionary;
//   - brands: a branded string, number and boolean used as its primitive,
//     as a dictionary's key, in a template, compared, sorted and in JSON,
//     made by a cast and by a function, and cast from JSON;
//   - casts: one that drops undefined or null, to the same shape under
//     another name, from a member to its union and back, to fewer members,
//     of a maybe, to and from readonly, and those Node erases already;
//   - satisfies (step 8): a literal checked by `satisfies` keeps its own
//     type: a shape where the type satisfied is a dictionary, a required
//     property where its is optional (the re-measurement found both
//     failing as invalid IR).
func TestIntersectionsMatchNode(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"intersections", "brands", "casts", "satisfies"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			read := func(file string) string {
				b, err := os.ReadFile(filepath.Join("testdata", "intersection", file))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			matchesNode(t, buildProgram(t, name, read(name+".ts")), read(name+".node.txt"), 5)
		})
	}
}

// TestMemberCastChecked: the program's own cast of a union's value to a
// member, or to fewer members, is checked (S2 plan D11): the value where it
// is one, and a TypeError a program can catch, saying which member it is,
// where it isn't; uncaught, it ends the program as an error does. Node
// erases the cast and carries on with the object it is, printing undefined
// for a property it lacks: an accepted difference (docs/semantics.md).
func TestMemberCastChecked(t *testing.T) {
	t.Parallel()
	const src = `export {};
type Ok = { kind: "ok"; value: number };
type Err = { kind: "err"; message: string };
type Pending = { kind: "pending" };
type Result = Ok | Err | Pending;
function settle(i: number): Result | undefined {
  return i === 0 ? { kind: "ok", value: 1 } : i === 1 ? { kind: "err", message: "no" } : i === 2 ? { kind: "pending" } : undefined;
}
for (const i of [0, 1, 2]) {
  const r = settle(i);
  try {
    console.log((r as Ok).value);
  } catch (e) {
    console.log(e instanceof TypeError, e instanceof Error ? e.message : "");
  }
  try {
    console.log((r as Ok | Err).kind);
  } catch (e) {
    console.log(e instanceof TypeError, e instanceof Error ? e.message : "");
  }
  try {
    console.log((r as Err | undefined)?.message);
  } catch (e) {
    console.log(e instanceof TypeError, e instanceof Error ? e.message : "");
  }
}
async function later(): Promise<Result> {
  return { kind: "pending" };
}
try {
  const ok = (await later()) as Ok;
  console.log(ok.value);
} catch (e) {
  console.log(e instanceof TypeError, e instanceof Error ? e.message : "");
}
const done = (await later()) as Ok;
console.log(done.value);
`
	const want = "1\nok\ntrue cast to Err | undefined of an Ok, which isn't one\n" +
		"true cast to Ok of an Err, which isn't one\nerr\nno\n" +
		"true cast to Ok of a Pending, which isn't one\n" +
		"true cast to Err | Ok of a Pending, which isn't one\n" +
		"true cast to Err | undefined of a Pending, which isn't one\n" +
		"true cast to Ok of a Pending, which isn't one\n"
	bin := buildProgram(t, "checked", src)
	cmd := exec.Command(bin)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if code := cmd.ProcessState.ExitCode(); err == nil || code != 1 {
		t.Errorf("exit code = %d (%v), want 1: the last cast is uncaught", code, err)
	}
	if log := stderr.String(); !strings.Contains(log, "[TypeError: cast to Ok of a Pending, which isn't one]") || !strings.Contains(log, "checked.ts:36") {
		t.Errorf("stderr doesn't name the uncaught cast and its line:\n%s", log)
	}
}

// intersectionServer shares a frozen dictionary of an intersection between
// requests, keyed by a branded string cast from the request's URL, builds
// an intersection per request, casts JSON into one, casts a union to its
// member where it is one, and where it isn't, which ends that request alone.
const intersectionServer = `import { createServer } from "node:http";
type UserId = string & { readonly __brand: "UserId" };
type Named = { readonly name: string };
type Aged = { readonly age: number };
type User = Named & Aged & { readonly id: UserId };
type Found = { readonly kind: "found"; readonly user: User };
type Missing = { readonly kind: "missing"; readonly id: UserId };
type Lookup = Found | Missing;
const users: Readonly<Record<string, User>> = {
  "u-1": { id: "u-1" as UserId, name: "Ann", age: 30 },
  "u-2": { id: "u-2" as UserId, name: "Bo", age: 41 },
};
function find(id: UserId): Lookup {
  const user = users[id];
  return user === undefined ? { kind: "missing", id } : { kind: "found", user };
}
function older(u: Named & Aged, by: number): Named & Aged {
  return { name: u.name, age: u.age + by };
}
createServer((req, res) => {
  const id = (req.url ?? "/").slice(1) as UserId;
  const hit = find(id);
  if (id.startsWith("strict-")) {
    const found = find(id.slice(7) as UserId) as Found;
    res.end(found.user.name);
    return;
  }
  if (hit.kind === "missing") {
    res.writeHead(404);
    res.end(` + "`" + `no ${hit.id} (${id.length})` + "`" + `);
    return;
  }
  const next = older({ name: hit.user.name, age: hit.user.age }, 1);
  const again = JSON.parse(JSON.stringify(hit.user)) as User;
  res.end(` + "`" + `${(hit as Found).user.id} ${JSON.stringify(next)} ${again.name === hit.user.name} ${JSON.stringify(hit as Lookup)}` + "`" + `);
}).listen(PORT, () => {
  console.log("listening");
});
`

// TestIntersectionsInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, no race, and a request whose
// cast fails ends alone, the server still serving.
func TestIntersectionsInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(intersectionServer, "PORT", port, 1))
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
		"/u-1":        `200 u-1 {"name":"Ann","age":31} true {"kind":"found","user":{"id":"u-1","name":"Ann","age":30}}`,
		"/u-2":        `200 u-2 {"name":"Bo","age":42} true {"kind":"found","user":{"id":"u-2","name":"Bo","age":41}}`,
		"/u-9":        `404 no u-9 (3)`,
		"/strict-u-1": `200 Ann`,
	}
	paths := []string{"/u-1", "/u-2", "/u-9", "/strict-u-1"}
	var wg sync.WaitGroup
	errs := make(chan error, 300)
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
					if _, _, _, err := request(client, http.MethodGet, "http://127.0.0.1:"+port+"/strict-u-9"); err == nil {
						errs <- errors.New("GET /strict-u-9 replied, where its handler cast a Missing to Found")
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
	} else if !strings.Contains(log, "cast to Found of a Missing, which isn't one") {
		t.Errorf("the server's log doesn't name the failed cast:\n%s", log)
	}
}

// TestIntersectionBuildRefusals: a handler can't share an intersection a
// request could write, nor reach a frozen array as a mutable one through a
// cast (a gap the race rule had before step 5: the cast was erased), and a
// build refuses by name.
func TestIntersectionBuildRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nDECL\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	handler := func(decl, body string) string {
		return strings.Replace(strings.Replace(serve, "DECL", decl, 1), "BODY", body, 1)
	}
	for _, tt := range []struct{ name, src, want string }{
		{"a mutable intersection in a handler", handler("type Named = { name: string };\ntype Counted = { hits: number };\nconst state: Named & Counted = { name: \"s\", hits: 0 };", "state.hits = state.hits + 1;\n  res.end(state.name);"),
			"this handler runs on many requests at once, so it can't use `state`"},
		{"a frozen array cast to a mutable one in a handler", handler("const seen: readonly string[] = [\"a\"];", "(seen as string[]).push(req.url ?? \"\");\n  res.end(String(seen.length));"),
			"readonly string[] is readonly, and string[] is not"},
		{"a frozen object cast to a mutable one in a handler", handler("type RO = { readonly n: number };\nconst seen: RO = { n: 0 };", "(seen as { n: number }).n = 1;\n  res.end(String(seen.n));"),
			"`n` is readonly in RO and not in { n: number; }"},
		{"a cast between shapes", "type P = { a: number };\nconst p3 = { a: 1, b: 2 };\nconst p = p3 as P;\nconsole.log(p);\n",
			"is not supported yet: cakebear erases a cast only where the value is that type already"},
		{"a brand's property", "type Id = string & { readonly __brand: \"Id\" };\nconst id = \"a\" as Id;\nconsole.log([id.__brand]);\n",
			"__brand is a brand's property, which only TypeScript sees"},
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
