// The upstream the status board asks: a stub of a company's services, each
// answering how it is at /svc/:name. What each answers is a frozen table of
// a tagged union. It is a program of its own, built from this directory's
// tsconfig.json, and Node runs the same source:
//
//   cakec build -p examples/status-board/upstream && examples/status-board/upstream/bin/upstream
//   node examples/status-board/upstream/main.ts
//
//   curl localhost:3001/svc/auth      # up
//   curl localhost:3001/svc/billing   # degraded
//   curl localhost:3001/svc/search    # down
//   curl localhost:3001/svc/mail      # 500
//   curl localhost:3001/svc/feed      # 200, but not JSON
//   curl localhost:3001/svc/ledger    # answers after SLOW_MS
//
// PORT (3001) and SLOW_MS (5000) come from the environment.
import { createServer } from "node:http";

// How a service behaves: it answers a body, fails with a status, or takes
// its time before answering a body.
type Behaviour =
  | { readonly kind: "answers"; readonly body: Readonly<Record<string, string | number>> }
  | { readonly kind: "fails"; readonly status: number; readonly text: string }
  | { readonly kind: "garbled"; readonly text: string }
  | { readonly kind: "slow"; readonly body: Readonly<Record<string, string | number>> };

const behaviours: Readonly<Record<string, Behaviour>> = {
  auth: { kind: "answers", body: { state: "up", latencyMs: 12, version: "2.4.1" } },
  billing: { kind: "answers", body: { state: "degraded", latencyMs: 480.5, reason: "replica lag" } },
  search: { kind: "answers", body: { state: "down", since: "2026-12-01T08:00:00Z", error: "index rebuild \"v7\"" } },
  export: { kind: "answers", body: { state: "up", latencyMs: 3, version: "0.9.0-β" } },
  mail: { kind: "fails", status: 500, text: "smtp pool exhausted" },
  feed: { kind: "garbled", text: "<html>bad gateway</html>" },
  ledger: { kind: "slow", body: { state: "up", latencyMs: 9000, version: "7.0.0" } },
};

const port: number = Number(process.env.PORT ?? "3001");
const slowMs: number = Number(process.env.SLOW_MS ?? "5000");

interface Reply {
  status: number;
  type: string;
  body: string;
}

function json(status: number, body: string): Reply {
  return { status: status, type: "application/json", body: body };
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}

// answer is the reply to one GET.
async function answer(path: string): Promise<Reply> {
  if (!path.startsWith("/svc/")) {
    return json(404, JSON.stringify({ error: `no route ${path}` }));
  }
  const name: string = path.slice("/svc/".length);
  if (!Object.hasOwn(behaviours, name)) {
    return json(404, JSON.stringify({ error: `no service ${name}` }));
  }
  const b: Behaviour = behaviours[name];
  switch (b.kind) {
    case "answers":
      return json(200, JSON.stringify(b.body));
    case "fails":
      return json(b.status, JSON.stringify({ error: b.text }));
    case "garbled":
      return { status: 200, type: "text/html", body: b.text };
    case "slow":
      await sleep(slowMs);
      return json(200, JSON.stringify(b.body));
  }
}

createServer(async (req, res) => {
  const reply: Reply = await answer(new URL(req.url, "http://upstream").pathname);
  res.setHeader("Content-Type", reply.type);
  res.writeHead(reply.status);
  res.end(reply.body);
}).listen(port, () => {
  console.log(`upstream listening on http://localhost:${port}`);
});
