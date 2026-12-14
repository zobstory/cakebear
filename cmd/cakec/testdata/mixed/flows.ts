// S2 step 6b, mixed unions: through promises, loops, optional properties, tuples and JSON.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
async function a(): Promise<string | number> { return 1; }
async function b(): Promise<string | number> { return "b"; }
const [x, y] = await Promise.all([a(), b()]);
console.log([x, y]);
const all: (string | number)[] = await Promise.all([a(), b()]);
console.log(all);
const settled = await Promise.allSettled([a(), b()]);
for (const s of settled) {
  if (s.status === "fulfilled") {
    console.log([s.value]);
  }
}
const first = await Promise.race([a(), b()]);
console.log([first]);
const r = await Promise.resolve<string | number>("r");
console.log([r]);
function tick(): Promise<string | number> {
  return new Promise<string | number>((resolve) => { setTimeout(() => resolve(7), 1); });
}
console.log([await tick()]);
let acc: string | number = 0;
for (const v of [1, "a", 2] as (string | number)[]) {
  if (typeof acc === "number" && typeof v === "number") { acc = acc + v; } else { acc = `${acc}${v}`; }
}
console.log([acc]);
const opt: { v?: string | number } = {};
console.log([opt.v, opt.v ?? "none"]);
opt.v = 3;
console.log([opt.v]);
function swap(p: string | number): number | string { return typeof p === "string" ? p.length : `${p}`; }
console.log([swap("abc"), swap(5)]);
const tuple: [string | number, boolean] = ["a", true];
console.log(tuple);
const nested: (string | number)[][] = [[1, "a"], []];
console.log(nested, nested[0][1]);
console.log(JSON.stringify({ a: x, b: y, c: [x, y], d: opt }));
console.log([String(x), `${y}`, x === 1, y === "b", x === y]);
