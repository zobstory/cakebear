export {};
// A spread of an object: its keys where first set, its values the last set.
type P = { x: number; y: number };
type P3 = { x: number; y: number; z: number };
const p: P = { x: 1, y: 2 };
const q: P = { ...p, y: 5 };
const r: P3 = { ...p, z: 3 };
const t: P3 = { z: 0, ...p };
const c = { ...p };
const m: P3 = { ...r, ...p, x: 9 };
console.log(q, r, t, c, m, c === p);
type Opt = { host?: string; port?: number; tls?: boolean };
type Cfg = { host: string; port: number; tls?: boolean };
const defaults: Cfg = { host: "localhost", port: 80 };
function make(o: Opt): Cfg { return { ...defaults, ...o }; }
console.log(make({}), make({ port: 8080 }), make({ tls: true, host: "h" }));
// key order: where first set, value: last set
const a = { x: 1, y: 2 };
const b = { y: 20, x: 10 };
console.log({ ...a, ...b }, { ...b, ...a }, { ...a, y: 0 });
// optional present or not, in the source's own order
const o1: Opt = { port: 1, host: "a" };
const o2: Opt = { tls: false };
const o3: Opt = { ...o1, ...o2 };
const o4: Opt = { ...o2, ...o1 };
console.log(o3, o4, JSON.stringify(o3), JSON.stringify(o4));
// maybe sources spread nothing
function withExtra(base: Cfg, extra?: Opt, n: Opt | null = null): Opt { return { ...base, ...extra, ...n }; }
console.log(withExtra(defaults), withExtra(defaults, { tls: true }), withExtra(defaults, undefined, { port: 9 }));
// evaluation order
function say(s: string, v: number): number { console.log(s); return v; }
function src(): { x?: number; y: number } { console.log("src"); return { y: 2 }; }
console.log({ x: say("first", 1), ...src(), y: say("last", 3) });
// mixed with a conditional spread of literals
function mixed(c: boolean): Opt { return { ...o2, ...(c && { host: "cond" }), ...(c ? { port: 1 } : { port: 2 }) }; }
console.log(mixed(true), mixed(false));
// a copy is a new object; nested objects are shared
type N = { inner: { v: number }; n: number };
const n1: N = { inner: { v: 1 }, n: 1 };
const n2: N = { ...n1, n: 2 };
n2.inner.v = 5;
n2.n = 3;
console.log(n1, n2, n1 === n2, n1.inner === n2.inner);
// dictionaries
const d: Record<string, number> = { b: 1, a: 2, 1: 0 };
const e: Record<string, number> = { z: 0, ...d, ...a, b: 7, ...(a.x > 0 && { cond: 1 }) };
console.log(e, Object.keys(e));
const dd: Record<string, Record<string, number>> = { k: d };
console.log({ ...dd.k }, { ...d });
// functions ride along
type Svc = { name: string; run: (n: number) => number };
const svc: Svc = { name: "s", run: (n) => n + 1 };
const svc2: Svc = { ...svc, name: "t" };
console.log(svc2.run(1), svc2.name);
// spread of a narrowed value, and in an argument
function show(c: Cfg): string { return c.host + ":" + String(c.port); }
function f(c?: Cfg): string { if (c) return show({ ...c, port: 1 }); return "none"; }
console.log([f(defaults), f(), show({ ...defaults, host: "x" })]);
const arr = [a, b].map((p) => ({ ...p, z: p.x + p.y }));
console.log(arr);
