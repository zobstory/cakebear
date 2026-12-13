const empty = {} as Record<string, number>;
empty["x"] = 1;
console.log(empty);
const u: Record<string, unknown> = { a: 1, b: "two", c: null, d: [1, 2], e: { f: true } };
console.log(u);
const a = u["a"];
if (typeof a === "number") console.log(a + 1);
console.log(u["zz"] === undefined, JSON.stringify(u));
u["g"] = 3;
for (const k of ["a", "g", "q"]) { const x = u[k]; console.log(1, k, x === undefined, x); }
function count(words: string[]): Record<string, number> {
  const out: Record<string, number> = {};
  for (const w of words) out[w] = (out[w] ?? 0) + 1;
  return out;
}
console.log(count(["a", "b", "a"]));
function total(d: Readonly<Record<string, number>>, keys: string[]): number {
  let t = 0;
  for (const k of keys) { const v = d[k]; if (v !== undefined) t += v; }
  return t;
}
console.log(total({ a: 1, b: 2 }, ["a", "b", "c"]));
const nested: { [k: string]: { [k: string]: number } } = { x: { y: 1 } };
nested["z"] = { w: 2 };
console.log(nested, nested["x"]["y"], nested["q"]?.["y"]);
