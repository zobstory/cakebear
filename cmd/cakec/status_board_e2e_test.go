package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// S2 done-check 12, the reference server: examples/status-board, a JSON API
// written the way S2's forms are used. Its routes and its services are
// frozen lookup tables, the routes' holding the functions that answer; a
// board fans out with Promise.allSettled and reads each outcome, and each
// service's status, as a tagged union in a switch; a service's JSON body is
// cast into that union; and counts are gathered by key into a dictionary,
// listed with Object.entries. Its upstream is the example's own stub,
// examples/status-board/upstream, a second program. Both build from their
// tsconfig.json, and the server answers every request as Node 24.18
// answered it running the same sources against the same stub, from a
// race-detector build too.
//
// Between the two stands a proxy of the test's, which counts the upstream
// calls each request makes.
//
//	CAKEBEAR_RECORD_FETCH=<node 24.18> go test ./cmd/cakec -run TestRecordBoardReplies
//
// records Node's replies into testdata/board-replies.json.

// boardRequests are the requests, each answered as Node answered it.
var boardRequests = []string{
	"GET /",
	"GET /board",
	"GET /board?only=auth,billing",
	"GET /board?only=auth,export",
	"GET /board?only=search",
	"GET /board?only=mail,feed",
	"GET /board?only=ledger",
	"GET /board?owner=payments",
	"GET /board?owner=growth",
	"GET /board?owner=discovery",
	"GET /board?owner=nobody",
	"GET /board?only=auth,search&owner=identity",
	"GET /board?only=auth,nope",
	"GET /board?only=toString",
	"GET /board?only=",
	"GET /board?only=,auth,,billing,auth",
	"GET /board/extra?only=export",
	"GET /service/billing",
	"GET /service/auth",
	"GET /service/ledger",
	"GET /service/search",
	"GET /service/feed",
	"GET /service/nope",
	"GET /service/constructor",
	"GET /service/",
	"GET /service",
	"GET /service/%E0",
	"GET /service/a/b",
	"GET /service/ex%70ort",
	"GET /owners",
	"GET /owners/x",
	"GET /nope",
	"GET /toString",
	"GET /x/y?z=1",
	"GET //board",
	"POST /board",
	"DELETE /",
}

const boardRepliesPath = "testdata/board-replies.json"

// The server's deadline, and how long the stub's slow service takes: far
// enough apart that a loaded machine can't swap them. /service has its own
// deadline, 4000 ms, in the routes' table.
const (
	boardDeadlineMs = 3000
	boardSlowMs     = 60000
)

// boardServers is a running pair: the server, its stub, and how to reach
// the server.
type boardServers struct {
	server *runningServer
	stub   *runningServer
	base   string
	calls  *atomic.Int64 // upstream calls so far
}

// startBoard starts the stub with upstreamCmd and the server with
// serverCmd, the counting proxy between them.
func startBoard(t *testing.T, upstreamCmd, serverCmd string) boardServers {
	t.Helper()
	upPort, port := strconv.Itoa(freePort(t)), strconv.Itoa(freePort(t))
	stub := launch(t, "upstream", "PORT="+upPort+" SLOW_MS="+strconv.Itoa(boardSlowMs), upstreamCmd)
	stub.waitForLine(t, "upstream listening on http://localhost:"+upPort, 30*time.Second)

	target, err := url.Parse("http://127.0.0.1:" + upPort)
	if err != nil {
		t.Fatal(err)
	}
	forward := httputil.NewSingleHostReverseProxy(target)
	forward.ErrorLog = log.New(io.Discard, "", 0) // a request the server's deadline ended
	calls := &atomic.Int64{}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	// The stub is stopped before the proxy closes, which waits for the
	// requests still open to it: the slow service's.
	t.Cleanup(func() {
		if !stub.done {
			_ = stub.cmd.Process.Kill()
		}
	})

	env := "PORT=" + port + " UPSTREAM=" + proxy.URL + " DEADLINE_MS=" + strconv.Itoa(boardDeadlineMs)
	server := launch(t, "server", env, serverCmd)
	server.waitForLine(t, "listening on http://localhost:"+port, 30*time.Second)
	return boardServers{server: server, stub: stub, base: "http://127.0.0.1:" + port, calls: calls}
}

// boardExample is examples/status-board's path.
func boardExample(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sends SIGINT, which a Windows process cannot receive")
	}
	dir, err := filepath.Abs(filepath.Join("..", "..", "examples", "status-board"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// builtBoard builds the example's two programs, with Go's race detector
// when race is set, and starts them.
func builtBoard(t *testing.T, race bool) boardServers {
	t.Helper()
	example, out := boardExample(t), t.TempDir()
	bins := map[string]string{}
	for name, project := range map[string]string{"server": example, "upstream": filepath.Join(example, "upstream")} {
		bin := filepath.Join(out, name)
		var stderr strings.Builder
		if code := runBuild(buildOptions{project: project, output: bin, race: race}, &stderr); code != exitOK {
			t.Fatalf("building %s failed (%d):\n%s", project, code, stderr.String())
		}
		if race {
			if info, err := exec.Command("go", "version", "-m", bin).Output(); err != nil || !strings.Contains(string(info), "-race=true") {
				t.Fatalf("%s wasn't built with the race detector (%v):\n%s", name, err, info)
			}
		}
		bins[name] = bin
	}
	return startBoard(t, bins["upstream"], bins["server"])
}

// ask sends one of boardRequests.
func (b boardServers) ask(client *http.Client, req string) (fanoutReply, error) {
	method, path, _ := strings.Cut(req, " ")
	status, typ, body, err := request(client, method, b.base+path)
	return fanoutReply{Status: status, Type: typ, Body: body}, err
}

func readBoardReplies(t *testing.T) map[string]fanoutReply {
	t.Helper()
	raw, err := os.ReadFile(boardRepliesPath)
	if err != nil {
		t.Fatalf("%v: record them with CAKEBEAR_RECORD_FETCH=<node 24.18>", err)
	}
	var want map[string]fanoutReply
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(boardRequests) {
		t.Fatalf("%s holds %d replies for %d requests: record them again", boardRepliesPath, len(want), len(boardRequests))
	}
	return want
}

// TestRecordBoardReplies runs the example under Node, when asked to, the
// server and its stub, and records the reply to each of boardRequests.
func TestRecordBoardReplies(t *testing.T) {
	t.Parallel()
	node := os.Getenv("CAKEBEAR_RECORD_FETCH")
	if node == "" {
		t.Skip("set CAKEBEAR_RECORD_FETCH to Node 24.18's binary to record the status board's replies")
	}
	example := boardExample(t)
	b := startBoard(t, node+" "+filepath.Join(example, "upstream", "main.ts"), node+" "+filepath.Join(example, "src", "main.ts"))
	client := &http.Client{Timeout: 30 * time.Second}
	out := map[string]fanoutReply{}
	for _, req := range boardRequests {
		before := b.calls.Load()
		reply, err := b.ask(client, req)
		if err != nil {
			t.Fatal(err)
		}
		reply.Upstream = b.calls.Load() - before
		out[req] = reply
	}
	b.server.interrupt(t)
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(boardRepliesPath, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestStatusBoardServes: each request gets Node's status, Content-Type and
// body, having made the upstream calls Node made for it.
func TestStatusBoardServes(t *testing.T) {
	t.Parallel()
	want := readBoardReplies(t)
	b := builtBoard(t, false)
	client := &http.Client{Timeout: 30 * time.Second}
	for _, req := range boardRequests {
		before := b.calls.Load()
		got, err := b.ask(client, req)
		if err != nil {
			t.Errorf("%s: %v", req, err)
			continue
		}
		got.Upstream = b.calls.Load() - before
		if got != want[req] {
			t.Errorf("%s = %+v\nwant, as Node answered, %+v", req, got, want[req])
		}
	}
	if code := b.server.interrupt(t); code != 130 {
		t.Errorf("exit code after SIGINT = %d, want 130", code)
	}
}

// TestStatusBoardUnderRace: every request from each of 8 clients at once,
// to race-detector builds of the server and its stub: every reply Node's,
// no race found. The requests read the frozen tables, call through the
// routes' functions and build their own dictionaries, all in parallel.
func TestStatusBoardUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	want := readBoardReplies(t)
	b := builtBoard(t, true)
	client := &http.Client{Timeout: 60 * time.Second}
	var wg sync.WaitGroup
	errs := make(chan error, 8*len(boardRequests))
	for w := range 8 {
		wg.Go(func() {
			for i := range boardRequests {
				req := boardRequests[(w*5+i)%len(boardRequests)]
				got, err := b.ask(client, req)
				r := want[req]
				r.Upstream = 0
				switch {
				case err != nil:
					errs <- err
				case got != r:
					errs <- fmt.Errorf("%s = %+v\nwant, as Node answered, %+v", req, got, r)
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if code := b.server.interrupt(t); code != 130 {
		t.Errorf("exit code after SIGINT = %d, want 130", code)
	}
	b.stub.interrupt(t)
	for name, s := range map[string]*runningServer{"server": b.server, "stub": b.stub} {
		if strings.Contains(s.stderr.String(), "DATA RACE") {
			t.Errorf("the race detector found a race in the %s:\n%s", name, s.stderr.String())
		}
	}
}
