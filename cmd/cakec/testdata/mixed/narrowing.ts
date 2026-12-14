// S2 step 6b, mixed unions: narrowing by typeof, a literal, a guard, truthiness, null and Array.isArray.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
type Size = number | "auto" | "full";
function css(s: Size): string {
  if (s === "auto") return "a";
  if (s === "full") return "100%";
  return `${s}px`;
}
console.log([css(3), css("auto"), css("full")]);
function isStr(v: string | number): v is string { return typeof v === "string"; }
function up(v: string | number): string { return isStr(v) ? v.toUpperCase() : v.toFixed(1); }
console.log([up("a"), up(2)]);
function sw(v: string | number | boolean): string {
  if (typeof v == "string") return "S"; else if (typeof v != "number") return "B"; return "N";
}
console.log([sw("a"), sw(1), sw(false)]);
function orDash(v: string | number | undefined | null): string | number { return v ?? "-"; }
console.log([orDash(undefined), orDash(null), orDash(0), orDash("x")]);
function truthy(v: string | number | undefined): string { if (v) { return String(v); } return "falsy"; }
console.log([truthy(0), truthy(""), truthy(undefined), truthy(5), truthy("s")]);
function pass(v: string | number): unknown { return v; }
const u = pass(4);
console.log([u], typeof u === "number");
function same(a: string | number, b: string | number): boolean { return a === b; }
console.log(same(1, 1), same("1", 1), same("a", "a"));
function opt(name?: string): string | number | undefined { return name; }
console.log([opt(), opt("n")]);
type Circle = { kind: "circle"; r: number };
type Square = { kind: "square"; side: number };
function area(s: string | Circle | Square): number {
  if (typeof s === "string") return -1;
  return s.kind === "circle" ? s.r * s.r * 3 : s.side * s.side;
}
console.log(area("x"), area({ kind: "circle", r: 1 }), area({ kind: "square", side: 2 }));
async function later(v: string | number): Promise<string | number> { return v; }
const got = await later("z");
const both = await Promise.all([later(1), later("b")]);
console.log([got], both);
const [first, second] = [1, "b"] as (string | number)[];
console.log([first, second]);
function def(v: string | number = "dflt"): string { return String(v); }
console.log([def(), def(3)]);
const dict: Record<string, string | string[]> = { a: "x", b: ["y"] };
for (const [k, v] of Object.entries(dict)) { console.log([k], Array.isArray(v) ? v.length : v); }
function nm(who: string | { name: string }): string { return `${typeof who === "string" ? who : who.name}`; }
console.log([nm("s"), nm({ name: "obj" })]);
function f(x: string | number | undefined): string {
  if (x === undefined) { return "u"; }
  if (!x) { return "falsy"; }
  return `${x}`;
}
console.log([f(undefined), f(0), f(""), f(3), f("s")]);
function g(x: string | number | null): number { return x === null ? -1 : typeof x === "string" ? x.length : x; }
console.log([g(null), g("ab"), g(9)]);
function h(x?: string | string[]): string[] { return x === undefined ? [] : Array.isArray(x) ? x : [x]; }
console.log([h(), h("a"), h(["b", "c"])]);
interface Held { a: number }
function viaObject(x: string | Held | undefined): string {
  if (typeof x === "object") { return `${x.a}`; }
  return x ?? "none";
}
console.log([viaObject({ a: 1 }), viaObject("s"), viaObject(undefined)]);
function viaNull(x: string | Held | null): string {
  if (typeof x === "object") { return x === null ? "null" : `${x.a}`; }
  return x;
}
console.log([viaNull({ a: 1 }), viaNull("s"), viaNull(null)]);
function viaNot(x: number | Held): number { return typeof x !== "number" ? x.a : x; }
console.log([viaNot(1), viaNot({ a: 2 })]);
