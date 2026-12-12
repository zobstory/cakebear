package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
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

// S1 done-check 11, the reference server: examples/fanout-server, a JSON API
// whose handler fans out to two to five upstream GETs at once with
// Promise.all, each a URL with headers under one AbortSignal.timeout, checks
// each status, and reads each body by a checked cast or by narrowing. Its
// upstream is the example's own stub, examples/fanout-server/upstream, a
// second program. Both build from their tsconfig.json, and the server
// answers every request as Node 24.18 answered it running the same sources
// against the same stub, from a race-detector build too.
//
// Between the two stands a proxy of the test's, which answers 401 unless a
// request carries the server's headers: node:http's subset has no
// req.headers for the stub to check them with. It also counts the upstream
// calls each request makes.
//
//	CAKEBEAR_RECORD_FETCH=<node 24.18> go test ./cmd/cakec -run TestRecordFanoutReplies
//
// records Node's replies into testdata/fanout-replies.json.

// fanoutRequests are the requests, each answered as Node answered it.
var fanoutRequests = []string{
	"GET /",
	"GET /city/oslo",
	"GET /city/lima?days=2",
	"GET /city/tromso",
	"GET /city/tromso?days=4",
	"GET /city/atlantis",
	"GET /city/oslo?days=9",
	"GET /city/oslo?days=abc",
	"GET /city/oslo?days=1.5",
	"GET /city/oslo?days=",
	"GET /city/faultline",
	"GET /city/glacier",
	"GET /city/",
	"GET /city/s%C3%A3o%20paulo",
	"GET /city/%E0",
	"GET /compare?cities=oslo,lima,tromso",
	"GET /compare?cities=oslo,lima,tromso,oslo,lima",
	"GET /compare?cities=oslo,atlantis",
	"GET /compare?cities=atlantis,,lemuria",
	"GET /compare?cities=oslo",
	"GET /compare?cities=oslo,lima,tromso,oslo,lima,tromso",
	"GET /compare?cities=lima,glacier",
	"GET /compare?cities=oslo,faultline",
	"GET /compare",
	"GET /nope",
	"POST /city/oslo",
	"DELETE /",
}

const fanoutRepliesPath = "testdata/fanout-replies.json"

// fanoutReply is one reply, and the upstream calls its request made.
type fanoutReply struct {
	Status   int    `json:"status"`
	Type     string `json:"type"`
	Body     string `json:"body"`
	Upstream int64  `json:"upstream"`
}

// fanoutKey is the API key the server sends and the proxy asks for.
const fanoutKey = "test-key"

// The server's deadline, and how long the stub's slow city takes: far
// enough apart that a loaded machine can't swap them.
const (
	fanoutDeadlineMs = 3000
	fanoutSlowMs     = 60000
)

// fanoutServers is a running pair: the server, its stub, and how to reach
// the server.
type fanoutServers struct {
	server *runningServer
	stub   *runningServer
	base   string
	calls  *atomic.Int64 // upstream calls so far
	conns  *atomic.Int64 // connections the server has opened to its upstream
}

// launch starts command under env, by a script that execs it, so a signal
// reaches the program itself.
func launch(t *testing.T, name, env, command string) *runningServer {
	t.Helper()
	script := filepath.Join(t.TempDir(), name+".sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"+env+" exec "+command+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return startServer(t, script)
}

// startFanout starts the stub with upstreamCmd and the server with
// serverCmd, the proxy between them.
func startFanout(t *testing.T, upstreamCmd, serverCmd string) fanoutServers {
	t.Helper()
	upPort, port := strconv.Itoa(freePort(t)), strconv.Itoa(freePort(t))
	stub := launch(t, "upstream", "PORT="+upPort+" SLOW_MS="+strconv.Itoa(fanoutSlowMs), upstreamCmd)
	stub.waitForLine(t, "upstream listening on http://localhost:"+upPort, 30*time.Second)

	target, err := url.Parse("http://127.0.0.1:" + upPort)
	if err != nil {
		t.Fatal(err)
	}
	forward := httputil.NewSingleHostReverseProxy(target)
	forward.ErrorLog = log.New(io.Discard, "", 0) // a request the server's deadline ended
	calls := &atomic.Int64{}
	conns := &atomic.Int64{}
	proxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Api-Key") != fanoutKey || r.Header.Get("Accept") != "application/json" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"the request's headers are missing"}`)
			return
		}
		forward.ServeHTTP(w, r)
	}))
	proxy.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			conns.Add(1)
		}
	}
	proxy.Start()
	t.Cleanup(proxy.Close)
	// The stub is stopped before the proxy closes, which waits for the
	// requests still open to it: the slow city's.
	t.Cleanup(func() {
		if !stub.done {
			_ = stub.cmd.Process.Kill()
		}
	})

	env := "PORT=" + port + " UPSTREAM=" + proxy.URL + " API_KEY=" + fanoutKey + " DEADLINE_MS=" + strconv.Itoa(fanoutDeadlineMs)
	server := launch(t, "server", env, serverCmd)
	server.waitForLine(t, "listening on http://localhost:"+port, 30*time.Second)
	return fanoutServers{server: server, stub: stub, base: "http://127.0.0.1:" + port, calls: calls, conns: conns}
}

// fanoutExample is examples/fanout-server's path.
func fanoutExample(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sends SIGINT, which a Windows process cannot receive")
	}
	dir, err := filepath.Abs(filepath.Join("..", "..", "examples", "fanout-server"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// builtFanout builds the example's two programs, with Go's race detector
// when race is set, and starts them.
func builtFanout(t *testing.T, race bool) fanoutServers {
	t.Helper()
	example, out := fanoutExample(t), t.TempDir()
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
	return startFanout(t, bins["upstream"], bins["server"])
}

// ask sends one of fanoutRequests.
func (f fanoutServers) ask(client *http.Client, req string) (fanoutReply, error) {
	method, path, _ := strings.Cut(req, " ")
	status, typ, body, err := request(client, method, f.base+path)
	return fanoutReply{Status: status, Type: typ, Body: body}, err
}

func readFanoutReplies(t *testing.T) map[string]fanoutReply {
	t.Helper()
	raw, err := os.ReadFile(fanoutRepliesPath)
	if err != nil {
		t.Fatalf("%v: record them with CAKEBEAR_RECORD_FETCH=<node 24.18>", err)
	}
	var want map[string]fanoutReply
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(fanoutRequests) {
		t.Fatalf("%s holds %d replies for %d requests: record them again", fanoutRepliesPath, len(want), len(fanoutRequests))
	}
	return want
}

// TestRecordFanoutReplies runs the example under Node, when asked to, the
// server and its stub, and records the reply to each of fanoutRequests.
func TestRecordFanoutReplies(t *testing.T) {
	t.Parallel()
	node := os.Getenv("CAKEBEAR_RECORD_FETCH")
	if node == "" {
		t.Skip("set CAKEBEAR_RECORD_FETCH to Node 24.18's binary to record the fan-out server's replies")
	}
	example := fanoutExample(t)
	f := startFanout(t, node+" "+filepath.Join(example, "upstream", "main.ts"), node+" "+filepath.Join(example, "src", "main.ts"))
	client := &http.Client{Timeout: 30 * time.Second}
	out := map[string]fanoutReply{}
	for _, req := range fanoutRequests {
		before := f.calls.Load()
		reply, err := f.ask(client, req)
		if err != nil {
			t.Fatal(err)
		}
		reply.Upstream = f.calls.Load() - before
		out[req] = reply
	}
	f.server.interrupt(t)
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fanoutRepliesPath, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestFanoutServerServes: each request gets Node's status, Content-Type and
// body, having made the upstream calls Node made for it.
func TestFanoutServerServes(t *testing.T) {
	t.Parallel()
	want := readFanoutReplies(t)
	f := builtFanout(t, false)
	client := &http.Client{Timeout: 30 * time.Second}
	for _, req := range fanoutRequests {
		before := f.calls.Load()
		got, err := f.ask(client, req)
		if err != nil {
			t.Errorf("%s: %v", req, err)
			continue
		}
		got.Upstream = f.calls.Load() - before
		if got != want[req] {
			t.Errorf("%s = %+v\nwant, as Node answered, %+v", req, got, want[req])
		}
	}
	if code := f.server.interrupt(t); code != 130 {
		t.Errorf("exit code after SIGINT = %d, want 130", code)
	}
}

// TestFanoutServerUnderRace: 216 requests, 8 at a time, from race-detector
// builds of the server and its stub: every reply Node's, no race found.
func TestFanoutServerUnderRace(t *testing.T) {
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("the race detector needs cgo, which this toolchain has disabled")
	}
	want := readFanoutReplies(t)
	f := builtFanout(t, true)
	client := &http.Client{Timeout: 60 * time.Second}
	var wg sync.WaitGroup
	errs := make(chan error, 8*len(fanoutRequests))
	for w := range 8 {
		wg.Go(func() {
			for i := range fanoutRequests {
				req := fanoutRequests[(w*5+i)%len(fanoutRequests)]
				got, err := f.ask(client, req)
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
	if code := f.server.interrupt(t); code != 130 {
		t.Errorf("exit code after SIGINT = %d, want 130", code)
	}
	f.stub.interrupt(t)
	for name, s := range map[string]*runningServer{"server": f.server, "stub": f.stub} {
		if strings.Contains(s.stderr.String(), "DATA RACE") {
			t.Errorf("the race detector found a race in the %s:\n%s", name, s.stderr.String())
		}
	}
}

// TestFanoutServerKeepsItsUpstreamConnections: 60 requests, one after
// another, each fanning out to five upstream GETs at once, reuse the
// connections the first ones opened, as Node's fetch keeps every connection
// it opens to an origin. Go's client keeps two idle connections a host
// unless told otherwise, closing the rest after each fan-out: about three a
// request here, and under load every local port within seconds (found by
// the CPU bench, whose requests then failed with EADDRNOTAVAIL).
func TestFanoutServerKeepsItsUpstreamConnections(t *testing.T) {
	t.Parallel()
	f := builtFanout(t, false)
	client := &http.Client{Timeout: 30 * time.Second}
	const req = "GET /compare?cities=oslo,lima,tromso,oslo,lima"
	for range 60 {
		if got, err := f.ask(client, req); err != nil || got.Status != http.StatusOK {
			t.Fatalf("%s = %+v, %v", req, got, err)
		}
	}
	// Five at once need five connections. The bound leaves room for a
	// loaded machine, where an idle connection can time out between two
	// requests; without reuse there are about 180.
	calls, conns := f.calls.Load(), f.conns.Load()
	t.Logf("%d upstream calls over %d connections", calls, conns)
	if calls != 300 || conns > 40 {
		t.Errorf("%d upstream calls over %d connections, want 300 calls over about 5 connections", calls, conns)
	}
	if code := f.server.interrupt(t); code != 130 {
		t.Errorf("exit code after SIGINT = %d, want 130", code)
	}
}
