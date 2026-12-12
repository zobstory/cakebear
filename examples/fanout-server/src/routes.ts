import { deadlineMs } from "./config.ts";
import { air, alerts, forecast } from "./weather.ts";
import type { Forecast } from "./weather.ts";

// Reply is what a route answers with, as JSON.
export interface Reply {
  status: number;
  body: string;
}

interface Row {
  city: string;
  high: number;
  low: number;
}

function reply(status: number, body: string): Reply {
  return { status: status, body: body + "\n" };
}

// route answers one request. Under cakebear requests run in parallel, so it
// shares nothing that can change: the settings are consts of strings and
// numbers, and every URL, signal, response and object here is the request's
// own, which the race rule checks through every module.
//
// One deadline covers a request's upstream calls. When it passes, each call
// still waiting rejects with a TimeoutError, which is a 504 here; a
// RangeError, or decodeURIComponent's URIError, is a bad request, and any
// other Error an upstream that failed.
export async function route(method: string, url: string): Promise<Reply> {
  if (method !== "GET") {
    return reply(405, JSON.stringify({ error: `${method} is not allowed` }));
  }
  const here = new URL(url, "http://localhost");
  const signal = AbortSignal.timeout(deadlineMs);
  try {
    return await answer(here, signal);
  } catch (e) {
    if (e instanceof RangeError || e instanceof URIError) {
      return reply(400, JSON.stringify({ error: e.message }));
    }
    if (e instanceof Error && e.name === "TimeoutError") {
      return reply(504, JSON.stringify({ error: `the upstream took too long: ${e.message}` }));
    }
    if (e instanceof Error) {
      return reply(502, JSON.stringify({ error: e.message }));
    }
    throw e;
  }
}

// answer is a GET's reply.
async function answer(here: URL, signal: AbortSignal): Promise<Reply> {
  const path: string = here.pathname;
  if (path === "/") {
    return reply(200, JSON.stringify({ service: "cakebear fan-out", routes: ["/city/:id", "/compare?cities=a,b"] }));
  }
  if (path.startsWith("/city/")) {
    return city(decodeURIComponent(path.slice("/city/".length)), count(here.searchParams.get("days")), signal);
  }
  if (path === "/compare") {
    const ids: string[] = (here.searchParams.get("cities") ?? "").split(",").filter((id: string): boolean => id !== "");
    if (ids.length < 2 || ids.length > 5) {
      throw new RangeError(`compare takes 2 to 5 cities, not ${ids.length}`);
    }
    return compare(ids, signal);
  }
  return reply(404, JSON.stringify({ error: `no route ${path}` }));
}

// count is the days asked for: 3 when the query has none, else 1 to 4.
function count(days: string | null): number {
  if (days === null || days === "") {
    return 3;
  }
  const n: number = Number(days);
  if (!Number.isInteger(n) || n < 1 || n > 4) {
    throw new RangeError(`days must be a whole number from 1 to 4, not ${JSON.stringify(days)}`);
  }
  return n;
}

// city is one city's report: three upstream GETs at once.
async function city(id: string, days: number, signal: AbortSignal): Promise<Reply> {
  const [found, warnings, quality] = await Promise.all([forecast(id, days, signal), alerts(id, signal), air(id, signal)]);
  if (found === null) {
    return reply(404, JSON.stringify({ error: `no city ${id}` }));
  }
  let high: number = found.days[0].high;
  let low: number = found.days[0].low;
  for (const day of found.days) {
    high = day.high > high ? day.high : high;
    low = day.low < low ? day.low : low;
  }
  return reply(200, JSON.stringify({ id: id, high: high, low: low, forecast: found, alerts: warnings, air: quality }));
}

// compare is tomorrow in each city: one upstream GET a city, all at once.
async function compare(ids: string[], signal: AbortSignal): Promise<Reply> {
  const found: (Forecast | null)[] = await Promise.all(ids.map((id: string): Promise<Forecast | null> => forecast(id, 1, signal)));
  const rows: Row[] = [];
  const unknown: string[] = [];
  let warmest: string | null = null;
  let top: number = 0;
  for (let i = 0; i < ids.length; i++) {
    const f: Forecast | null = found[i];
    if (f === null) {
      unknown.push(ids[i]);
      continue;
    }
    const high: number = f.days[0].high;
    rows.push({ city: f.city, high: high, low: f.days[0].low });
    if (warmest === null || high > top) {
      warmest = f.city;
      top = high;
    }
  }
  return reply(200, JSON.stringify({ warmest: warmest, cities: rows, unknown: unknown }));
}
