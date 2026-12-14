// A status board: a JSON API that asks each of a company's services how it
// is, all at once, and answers with what it found, a service that failed to
// answer included. It is written the way S2's object types are used:
//
//   - the services and the routes are frozen lookup tables, dictionaries
//     every request reads (services.ts, routes.ts), the routes' holding the
//     function that answers each;
//   - a board fans out with Promise.allSettled, and reads each outcome, and
//     each service's status, as a tagged union in a switch (board.ts);
//   - a service's JSON body is cast into that tagged union, checked;
//   - counts are gathered by key into a dictionary, and listed with
//     Object.entries and a destructuring for...of.
//
// Built from this directory's tsconfig.json into one native binary, it
// serves what Node serves from these same sources, unmodified. Start the
// upstream first (upstream/main.ts), then:
//
//   cakec build -p examples/status-board && examples/status-board/bin/server
//   node examples/status-board/src/main.ts
//
//   curl localhost:3000/                              # the routes
//   curl localhost:3000/board                         # every service, 7 upstream GETs at once
//   curl 'localhost:3000/board?only=auth,search'      # some of them
//   curl 'localhost:3000/board?owner=growth'          # one team's
//   curl localhost:3000/service/billing               # one service
//   curl localhost:3000/service/nope                  # 404: no such service
//   curl localhost:3000/owners                        # the services by team
//
// PORT (3000), UPSTREAM (http://localhost:3001) and DEADLINE_MS (2000) come
// from the environment (config.ts).
import { createServer } from "node:http";
import { port } from "./config.ts";
import { route } from "./routes.ts";
import type { Reply } from "./reply.ts";

createServer(async (req, res) => {
  const reply: Reply = await route(req.method, req.url);
  res.setHeader("Content-Type", "application/json");
  res.writeHead(reply.status);
  res.end(reply.body);
}).listen(port, () => {
  console.log(`listening on http://localhost:${port}`);
});
