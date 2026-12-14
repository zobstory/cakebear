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

// S2 step 7: the race rule over S2's values. The programs are in
// testdata/race:
//   - tables: tables of functions, frozen and called through, and a
//     dictionary of a union's members read into a const and tested, beside
//     what Node 24.18 printed for it (`node --experimental-strip-types
//     tables.ts > tables.node.txt`);
//   - server: a handler reading frozen consts of every S2 kind, a
//     dictionary of a union, of numbers and of a mixed union, tuples, a
//     table of handlers, an object with a method, an array of functions and
//     an object it spreads, and writing a dictionary of its own.

func raceTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "race", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFrozenTablesMatchNode(t *testing.T) {
	t.Parallel()
	matchesNode(t, buildProgram(t, "tables", raceTestdata(t, "tables.ts")), raceTestdata(t, "tables.node.txt"), 5)
}

// TestS2ValuesInHandlersUnderRace: 200 requests, 8 at a time, from a
// race-detector build: every reply as Node's, and no race.
func TestS2ValuesInHandlersUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	port := strconv.Itoa(freePort(t))
	path := writeTS(t, "server.ts", strings.Replace(raceTestdata(t, "server.ts"), "18080", port, 1))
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
	const keys, rest = `"keys":"home,about,old"`, `"total":6,"unit":"unit","size":7,"n":4,"mine":{"lang":"en","page":1,"name":`
	replies := map[string]string{
		"/":                      `200 application/json {"page":"page Home","name":"[home]","limit":"n5",` + keys + `,"known":true,"seen":{"home":31,"about":20,"old":10},` + rest + `"home"}}`,
		"/?page=about&how=shout": `200 application/json {"page":"page About","name":"[ABOUT]","limit":"all",` + keys + `,"known":true,"seen":{"home":30,"about":21,"old":10},` + rest + `"about"}}`,
		"/?page=old&how=tagged":  `200 application/json {"page":"to home","name":"[<old>]","limit":"per2",` + keys + `,"known":true,"seen":{"home":30,"about":20,"old":11},` + rest + `"old"}}`,
		"/?page=nope&how=quiet":  `200 application/json {"page":"missing","name":"[nope]","limit":"none",` + keys + `,"known":false,"seen":{"home":30,"about":20,"old":10,"nope":1},` + rest + `"nope"}}`,
		"/?page=home&how=none":   `200 application/json {"page":"page Home","name":"no handler","limit":"n5",` + keys + `,"known":true,"seen":{"home":31,"about":20,"old":10},` + rest + `"home"}}`,
	}
	paths := []string{"/", "/?page=about&how=shout", "/?page=old&how=tagged", "/?page=nope&how=quiet", "/?page=home&how=none"}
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

// TestS2RaceBuildRefusals: what a build refuses of S2's values under the
// race rule, each by name, at the line of the use.
func TestS2RaceBuildRefusals(t *testing.T) {
	t.Parallel()
	const serve = "import { createServer } from \"node:http\";\nDECL\ncreateServer((req, res) => {\n  BODY\n}).listen(0);\n"
	handler := func(decl, body string) string {
		return strings.Replace(strings.Replace(serve, "DECL", decl, 1), "BODY", body, 1)
	}
	const table = "let hits = 0;\ntype T = { readonly go: () => string };\n"
	for _, tt := range []struct{ name, src, want string }{
		{"a dictionary a handler writes", handler("const seen: Record<string, number> = {};", "seen.a = 1;\n  res.end(\"ok\");"),
			"main.ts:4:3: cannot compile yet: this handler runs on many requests at once, so it can't use `seen`, an object created outside it"},
		{"a table whose function changes a let", handler(table+"const t: T = { go: () => {\n  hits++;\n  return \"x\";\n} };", "res.end(t.go());"),
			"main.ts:9:11: cannot compile yet: this handler runs on many requests at once, so it can't use `t`, which changes `hits`, shared by them all"},
		{"a table of a function it can't see into", handler(table+"function mk(): () => string {\n  return () => {\n    hits++;\n    return \"x\";\n  };\n}\nconst made = mk();\nconst t: T = { go: made };", "res.end(t.go());"),
			"it holds the function `made`, which cakebear can't see into; declare it with `function`, or as a const bound to an arrow function"},
		{"a frozen const held as an unknown", handler("const tags = [\"a\"] as const;", "const u: unknown = tags;\n  (u as string[]).push(\"b\");\n  res.end(\"ok\");"),
			"main.ts:4:22: cannot compile yet: a readonly [\"a\"] as an unknown is not supported: it is readonly, and an unknown can be cast back to a type that isn't, so something frozen could be changed through it"},
		{"a frozen const thrown", handler("const tags = [\"a\"] as const;", "try {\n    throw tags;\n  } catch (e) {\n    (e as string[]).push(\"b\");\n  }\n  res.end(\"ok\");"),
			"a readonly [\"a\"] as an unknown is not supported: it is readonly"},
		{"a mixed union made by a call", handler("type M = string | { readonly n: number };\nfunction mk(): M {\n  return { n: 1 };\n}\nconst m: M = mk();", "if (typeof m === \"string\") {\n    res.end(m);\n  }"),
			"can't use `m`, an object or array created outside it"},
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
