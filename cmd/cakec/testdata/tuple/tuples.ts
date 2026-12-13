type Pair = [string, number];
const p: Pair = ["a", 1];
console.log(p);
console.log([p[0]], p[1], p.length);
console.log(JSON.stringify(p));
const [k, v] = p;
console.log(v, k);
const q = ["x", 2, true] as const;
console.log(q, q[2]);
const o = { name: "n", pos: [1, 2] } as const;
console.log(o, o.pos[1]);
const xs: number[] = [1, 2, 3, 4];
const [first, second = 9, , ...rest] = xs;
console.log(first, second, rest);
let a = 1;
let b = 2;
[a, b] = [b, a];
console.log(a, b);
const d: Record<string, number> = { one: 1, two: 2, 3: 3 };
const es = Object.entries(d);
console.log(es);
for (const e of es) {
  console.log(e[1], e[0]);
}
for (const [key, [n, s]] of [["a", [1, "x"]]] as [string, [number, string]][]) {
  console.log(n, key, s);
}
const back = Object.fromEntries(es);
console.log(back);
const sd: Record<string, string> = { a: "A", b: "B" };
console.log(Object.entries(sd), Object.fromEntries(Object.entries(sd)));
console.log(Object.fromEntries(xs.map((x): [string, number] => [`k${x}`, x * 2])));
function f([x, y]: [number, string], [m, n2]: number[]): string {
  return `${x}${y}${m}${n2}`;
}
console.log(f([1, "z"], [5, 6]));
const big: [number, string, number, string, number, string, number, string] = [1, "a", 2, "b", 3, "c", 4, "d"];
console.log(big);
console.log([p, p]);
console.log({ p });
const u: unknown = JSON.parse('["k", 5]');
const dec = u as [string, number];
console.log(dec, dec[1] + 1);
const nested: [string, [number, boolean]][] = [["a", [1, true]]];
console.log(nested, JSON.stringify(nested));
const wide: [number, string, number, string, number, string, number, string, number, string, boolean] = [0, "one", 2, "three", 4, "five", 6, "seven", 8, "nine", true];
console.log(wide, wide[10], wide[2], wide[9], wide.length);
const [, w1, , , , , , , , w9, w10] = wide;
console.log(w10, w1, w9, JSON.stringify(wide));
const nums: [number, number | undefined, number, number, number, number, number] = [1, 22, 333, 4, 5, 6, 7];
console.log(nums);
const gaps: [number, number | undefined, number, number, number, number, number] = [1, undefined, 333, 4, 5, 6, 7];
console.log(gaps);
