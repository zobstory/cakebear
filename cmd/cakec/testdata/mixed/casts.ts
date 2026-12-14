// S2 step 6b, mixed unions: checked casts of values that fit.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
const u: unknown = JSON.parse("[1,\"a\"]");
const xs = u as (string | number)[];
console.log(xs);
const back: unknown = xs;
const again = back as (string | number)[];
console.log([again === xs]);
const d = JSON.parse("{\"a\":1,\"b\":[\"x\"]}") as Record<string, number | string[]>;
console.log(d);
interface Doc { id: string; author: string | Doc | null }
const doc = JSON.parse("{\"id\":\"1\",\"author\":{\"id\":\"2\",\"author\":null},\"extra\":true}") as Doc;
console.log(doc, typeof doc.author === "object" && doc.author !== null ? doc.author.id : "none");
const one: string | number = JSON.parse("5");
console.log([one]);
interface P { id: string | number; tags: string | string[]; ttl?: number | { seconds: number } | null }
const ps: P[] = JSON.parse("[{\"id\":7,\"tags\":[\"a\"]},{\"id\":\"k\",\"tags\":\"t\",\"ttl\":{\"seconds\":3}},{\"id\":1,\"tags\":[],\"ttl\":null}]");
console.log(ps);
for (const p of ps) {
  const ttl = p.ttl;
  console.log([typeof p.id === "number" ? p.id + 1 : p.id.length, Array.isArray(p.tags) ? p.tags.length : p.tags, ttl === undefined ? "none" : ttl === null ? "null" : typeof ttl === "number" ? ttl : ttl.seconds]);
}
function pick(b: boolean): string | number { return b ? "str" : 7; }
const s = pick(true) as string;
console.log([s.length]);
const wide = pick(false) as string | number | boolean;
const narrow = wide as string | number;
const asUnknown = narrow as unknown;
console.log([wide, narrow, asUnknown, narrow === wide]);
const sat = pick(true) satisfies string | number;
const lit = "lit" as string | number;
console.log([sat, lit]);
async function load(text: string): Promise<string | string[]> {
  return JSON.parse(text);
}
console.log([await load("[\"a\"]"), await load("\"b\"")]);
const flags = JSON.parse("[true,\"on\",false]") as (boolean | string)[];
console.log(flags, flags.map((f) => (typeof f === "boolean" ? !f : f.length)));
