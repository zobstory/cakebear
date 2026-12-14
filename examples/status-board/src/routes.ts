import { deadlineMs } from "./config.ts";
import { board, owners } from "./board.ts";
import { services } from "./services.ts";
import { fail, reply } from "./reply.ts";
import type { Reply } from "./reply.ts";

// A route: the function that answers it, and its settings. `deadline` is the
// time its upstream calls get, in ms, or the server's own.
interface Route {
  readonly about: string;
  readonly deadline: number | "default";
  readonly answer: (rest: string, query: URLSearchParams, signal: AbortSignal) => Promise<Reply>;
}

// The routes, by the first segment of the path. The table is frozen: a
// readonly dictionary of readonly routes, built from literals, whose
// functions are written here, so every request may call through it, and is
// held to what those functions touch.
const routes: Readonly<Record<string, Route>> = {
  "": {
    about: "the routes",
    deadline: "default",
    answer: async (rest: string): Promise<Reply> => {
      if (rest !== "") {
        return fail(404, `no route /${rest}`);
      }
      const list: Record<string, string> = {};
      for (const [name, r] of Object.entries(routes)) {
        list["/" + name] = r.about;
      }
      return reply(200, JSON.stringify({ service: "cakebear status board", routes: list }));
    },
  },
  board: {
    about: "every service's status; ?only=a,b names some, ?owner=team a team's",
    deadline: "default",
    answer: async (rest: string, query: URLSearchParams, signal: AbortSignal): Promise<Reply> => {
      return board(pick(query), signal);
    },
  },
  service: {
    about: "one service's status: /service/:name",
    deadline: 4000,
    answer: async (rest: string, query: URLSearchParams, signal: AbortSignal): Promise<Reply> => {
      if (!Object.hasOwn(services, rest)) {
        return fail(404, `no service ${rest}`);
      }
      return board([rest], signal);
    },
  },
  owners: {
    about: "the services each team owns",
    deadline: "default",
    answer: async (): Promise<Reply> => owners(),
  },
};

// pick is the services a board is asked for: all of them, the ones `only`
// names, or the ones `owner` owns.
function pick(query: URLSearchParams): string[] {
  const only: string | null = query.get("only");
  const owner: string | null = query.get("owner");
  let names: string[] = Object.keys(services);
  if (only !== null) {
    names = only.split(",").filter((name: string): boolean => name !== "");
    for (const name of names) {
      if (!Object.hasOwn(services, name)) {
        throw new RangeError(`no service ${name}`);
      }
    }
  }
  if (owner !== null) {
    names = names.filter((name: string): boolean => services[name].owner === owner);
  }
  if (names.length === 0) {
    throw new RangeError("no services to show");
  }
  return names;
}

// route answers one request. Under cakebear requests run in parallel, so it
// shares nothing that can change: the tables are frozen, and every URL,
// signal, response, dictionary and row is the request's own, which the race
// rule checks through every module and every function the table holds.
export async function route(method: string, url: string): Promise<Reply> {
  if (method !== "GET") {
    return fail(405, `${method} is not allowed`);
  }
  const here = new URL(url, "http://localhost");
  const [, first = "", ...more] = here.pathname.split("/");
  // hasOwn, not a read tested for undefined: in Node routes["toString"] is
  // the function every object inherits.
  if (!Object.hasOwn(routes, first)) {
    return fail(404, `no route ${here.pathname}`);
  }
  const found: Route = routes[first];
  const ms: number = typeof found.deadline === "number" ? found.deadline : deadlineMs;
  try {
    return await found.answer(decodeURIComponent(more.join("/")), here.searchParams, AbortSignal.timeout(ms));
  } catch (e) {
    if (e instanceof RangeError || e instanceof URIError) {
      return fail(400, e.message);
    }
    throw e;
  }
}
