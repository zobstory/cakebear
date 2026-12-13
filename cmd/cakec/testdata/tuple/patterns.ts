function side(n: number): number {
  console.log("default ran", n);
  return n;
}
const ys: (number | null)[] = [null, 2];
const [n0 = side(1), n1 = side(2), n2 = side(3)] = ys;
console.log(n0, n1, n2);
const xs: number[] = [10, 20, 30];
const [a, b = a + 1, c = b + 1] = xs;
console.log(a, b, c);
function pair(): [string, number] {
  return ["p", 7];
}
const [ps, pn] = pair();
function useTop(): string {
  return `${ps}:${pn}`;
}
console.log(useTop());
const opt: [string, number | undefined] = ["a", undefined];
console.log(opt, JSON.stringify(opt), JSON.stringify({ opt }));
const [, od = 5] = opt;
console.log(od);
let t: [string, number] = ["a", 1];
const alias = t;
t = ["b", 2];
console.log(t, alias, t === alias, alias === alias);
const mixed: [{ a: number }, number[], string] = [{ a: 1 }, [1, 2], "s"];
console.log(mixed, mixed[0].a, mixed[1].length);
const pairs: [string, number][] = [["b", 2], ["a", 1], ["c", 3]];
pairs.sort((l, r) => l[1] - r[1]);
console.log(pairs.map(([k, v]) => `${k}=${v}`).join("&"));
console.log(pairs.filter(([, v]) => v > 1).length);
const d: Record<string, number> = { z: 26, 2: 2, a: 1 };
console.log(Object.entries(d).map(([k, v]) => k + String(v)));
console.log(Object.entries(d).length, Object.entries(d) === Object.entries(d));
const fe = Object.fromEntries([["__proto__", 1], ["b", 2], ["1", 3], ["b", 4]]);
console.log(fe, Object.keys(fe));
const conf = { modes: ["r", "w"], limits: [1, "x"], on: true } as const;
console.log(conf, conf.modes.length, conf.limits[1]);
const sat = ["a", 1] satisfies [string, number];
console.log(sat);
async function later(): Promise<[string, number]> {
  return ["l", 8];
}
const [ls, ln] = await later();
console.log(ln, ls);
const [w0, w1] = await Promise.all([later(), Promise.resolve(5)]);
console.log(w0, w1);
let i = 0;
let j = 1;
for (let step = 0; step < 3; step++) {
  [i, j] = [j, i + j];
}
console.log(i, j);
const grid: [number, number][] = [[1, 2], [3, 4]];
for (const [gx, gy] of grid) {
  console.log(gx + gy);
}
const [[g00], [, g11]] = grid;
console.log(g00, g11);
export {};
