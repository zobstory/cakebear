import { check, services } from "./services.ts";
import type { Status } from "./services.ts";
import { reply } from "./reply.ts";
import type { Reply } from "./reply.ts";

// A row of the board: a service's own status under its name, or what went
// wrong asking for it.
type Row = (Status & { name: string }) | { name: string; state: "unknown"; detail: string };

// How bad each state is. A board is as bad as its worst critical service.
const rank: Readonly<Record<string, number>> = { up: 0, degraded: 1, unknown: 2, down: 3 };

// why is a rejection's reason, in words.
function why(reason: unknown): string {
  if (reason instanceof Error) {
    return reason.name === "TimeoutError" ? "no answer in time" : reason.message;
  }
  return String(reason);
}

// row is one service's row, from how its check settled.
function row(name: string, outcome: PromiseSettledResult<Status>): Row {
  switch (outcome.status) {
    case "fulfilled": {
      const status: Status = outcome.value;
      switch (status.state) {
        case "up":
          return { ...status, name: name };
        case "degraded":
          return { ...status, name: name };
        case "down":
          return { ...status, name: name };
      }
    }
    case "rejected":
      return { name: name, state: "unknown", detail: why(outcome.reason) };
  }
}

// note is a row in a line, for the board's summary.
function note(r: Row): string {
  switch (r.state) {
    case "up":
      return `${r.name} is up (${r.version}, ${r.latencyMs} ms)`;
    case "degraded":
      return `${r.name} is degraded: ${r.reason}`;
    case "down":
      return `${r.name} is down since ${r.since}: ${r.error}`;
    default:
      return `${r.name} is unknown: ${r.detail}`;
  }
}

// board asks every service named, all at once, and waits for each to settle:
// one that fails doesn't fail the board. It counts the states by name into a
// dictionary of the request's own, and lists them in the order first seen.
export async function board(names: string[], signal: AbortSignal): Promise<Reply> {
  const outcomes = await Promise.allSettled(names.map((name: string): Promise<Status> => check(name, signal)));
  const rows: Row[] = [];
  const counts: Record<string, number> = {};
  let overall: string = "up";
  let slowest: [string, number] | undefined = undefined;
  for (let i = 0; i < names.length; i++) {
    const r: Row = row(names[i], outcomes[i]);
    rows.push(r);
    counts[r.state] = (counts[r.state] ?? 0) + 1;
    if (services[r.name].critical && rank[r.state] > rank[overall]) {
      overall = r.state;
    }
    if (r.state === "up" || r.state === "degraded") {
      if (slowest === undefined || r.latencyMs > slowest[1]) {
        slowest = [r.name, r.latencyMs];
      }
    }
  }
  const summary: string[] = [];
  for (const [state, n] of Object.entries(counts)) {
    summary.push(`${n} ${state}`);
  }
  return reply(
    overall === "down" ? 503 : 200,
    JSON.stringify({
      overall: overall,
      summary: summary.join(", "),
      counts: counts,
      slowest: slowest,
      services: rows,
      notes: rows.map(note),
    }),
  );
}

// owners is the services each team owns: gathered by key into a dictionary
// of lists, then listed as pairs.
export function owners(): Reply {
  const byOwner: Record<string, string[]> = {};
  for (const [name, service] of Object.entries(services)) {
    const list: string[] = byOwner[service.owner] ?? [];
    list.push(name);
    byOwner[service.owner] = list;
  }
  const teams: [string, number][] = Object.entries(byOwner).map(([owner, list]): [string, number] => [owner, list.length]);
  return reply(200, JSON.stringify({ owners: byOwner, teams: teams }));
}
