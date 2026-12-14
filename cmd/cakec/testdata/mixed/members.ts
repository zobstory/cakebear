// S2 step 6b, mixed unions: dictionaries, booleans, literals and arrays among the members.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
type Sizes = string | Record<string, number>;
const s1: Sizes = { a: 1, b: 2 };
console.log([s1]);
function show(s: Sizes): string {
  return typeof s === "string" ? s : Object.keys(s).join(",");
}
console.log([show(s1), show("x")]);
function pick(b: boolean): string | number { return b ? "str" : 7; }
const v = pick(true);
const asS = v as string;
console.log([asS.length]);
type Flag = boolean | string;
function fl(f: Flag): string {
  if (typeof f === "boolean") { return f ? "yes" : "no"; }
  return f;
}
console.log([fl(true), fl(false), fl("maybe")]);
function fl2(f: Flag): number {
  if (f === true) { return 1; }
  if (f === false) { return 0; }
  return f.length;
}
console.log([fl2(true), fl2(false), fl2("abc")]);
type Lit = "a" | 1 | true;
function lit(l: Lit): string { return `${l}`; }
console.log([lit("a"), lit(1), lit(true)]);
interface Author { name: string; posts: Post[] }
interface Post { title: string; author: string | Author }
const p: Post = { title: "t", author: { name: "ann", posts: [] } };
if (typeof p.author !== "string") {
  p.author.name = "zed";
  console.log([p.author.name]);
}
const q: Post = { ...p, author: "id-1" };
console.log(q);
const { author } = q;
console.log([author]);
for (const e of [1, "two", 3] as (string | number)[]) {
  console.log(typeof e === "number" ? e + 1 : e.toUpperCase());
}
async function later(b: boolean): Promise<string | number> { return b ? 1 : "one"; }
console.log([await later(true), await later(false)]);
type Many = number | number[] | Record<string, number>;
function many(m: Many): number {
  if (typeof m === "number") { return m; }
  if (Array.isArray(m)) { return m.length; }
  return Object.keys(m).length;
}
console.log([many(4), many([1, 2]), many({ a: 1, b: 2, c: 3 })]);
let w: string | number | undefined;
console.log([w]);
w = 5;
console.log([w]);
w = "five";
console.log([w, w === "five"]);
const n: number = 3;
function sn(): string | number { return n; }
console.log([sn() === n, sn() === 3, sn() !== "3"]);
const xs = [1, "a", true];
const c = xs.length > 2 ? 1 : "a";
let l = xs.length > 5 ? 1 : "a";
l = 4;
console.log(xs, [c, l]);
const o = { v: xs.length > 2 ? 1 : "a", w: [1, "b"] };
console.log(o);
interface A { a: number }
const one: string | number[] = [1];
const two: string | A[] = [{ a: 1 }];
const three: number | (string | number)[] = [1, "x"];
console.log(one, two, three);
