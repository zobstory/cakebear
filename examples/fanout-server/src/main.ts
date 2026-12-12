// A JSON API that answers each request from an upstream service: it fans out
// to two to five upstream GETs at once with Promise.all, each a URL with
// headers under one deadline (AbortSignal.timeout), checks each status, and
// reads each JSON body by a checked cast or by narrowing (weather.ts). Built
// from this directory's tsconfig.json into one native binary, it serves what
// Node serves from these same sources, unmodified. Start the upstream first
// (upstream/main.ts), then:
//
//   cakec build -p examples/fanout-server && examples/fanout-server/bin/server
//   node examples/fanout-server/src/main.ts
//
//   curl localhost:3000/                              # the service
//   curl localhost:3000/city/oslo                     # forecast, alerts and air: 3 upstream GETs
//   curl 'localhost:3000/city/lima?days=2'            # two days of it
//   curl localhost:3000/city/tromso                   # air is null: the upstream has no station (a 404)
//   curl localhost:3000/city/atlantis                 # 404: the upstream knows no such city
//   curl 'localhost:3000/city/oslo?days=9'            # 400, a RangeError caught
//   curl localhost:3000/city/faultline                # 502: the upstream answered 500
//   curl localhost:3000/city/glacier                  # 504: the deadline passed
//   curl 'localhost:3000/compare?cities=oslo,lima,tromso'   # one GET a city, 2 to 5
//
// PORT (3000), UPSTREAM (http://localhost:3001), API_KEY and DEADLINE_MS
// (2000) come from the environment (config.ts).
import { createServer } from "node:http";
import { port } from "./config.ts";
import { route } from "./routes.ts";
import type { Reply } from "./routes.ts";

createServer(async (req, res) => {
  const reply: Reply = await route(req.method, req.url);
  res.setHeader("Content-Type", "application/json");
  res.writeHead(reply.status);
  res.end(reply.body);
}).listen(port, () => {
  console.log(`listening on http://localhost:${port}`);
});
