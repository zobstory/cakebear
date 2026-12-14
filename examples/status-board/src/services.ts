import { upstream } from "./config.ts";

// A service the board watches. `critical` ones decide the board's overall
// state; the others only show on it.
export interface Service {
  readonly path: string;
  readonly owner: string;
  readonly critical: boolean;
}

// The services, by name. The table is readonly all the way down and built
// from literals, so it is frozen: every request reads it, none can write it.
export const services: Readonly<Record<string, Service>> = {
  auth: { path: "/svc/auth", owner: "identity", critical: true },
  billing: { path: "/svc/billing", owner: "payments", critical: true },
  ledger: { path: "/svc/ledger", owner: "payments", critical: true },
  search: { path: "/svc/search", owner: "discovery", critical: true },
  mail: { path: "/svc/mail", owner: "growth", critical: false },
  feed: { path: "/svc/feed", owner: "discovery", critical: false },
  export: { path: "/svc/export", owner: "growth", critical: false },
};

// What a service says of itself: a union told apart by `state`. A cast into
// it is checked: the body's `state` names the member, and that member's
// properties are checked.
export interface Up {
  state: "up";
  latencyMs: number;
  version: string;
}

export interface Degraded {
  state: "degraded";
  latencyMs: number;
  reason: string;
}

export interface Down {
  state: "down";
  since: string;
  error: string;
}

export type Status = Up | Degraded | Down;

// check asks one service how it is, under the request's deadline. A service
// that doesn't answer 200, or not with JSON, or not in time, is an error
// thrown, which the board reads as a rejection.
export async function check(name: string, signal: AbortSignal): Promise<Status> {
  const r = await fetch(new URL(services[name].path, upstream), { headers: { accept: "application/json" }, signal: signal });
  if (!r.ok) {
    throw new Error(`${name} answered ${r.status}`);
  }
  const status: Status = await r.json();
  return status;
}
