interface A { a: number }
type SameA = { a: number };
type T1 = { k: "one"; n: number };
type T2 = { k: "two"; s: string };
type T3 = { k: "three"; b: boolean };
type U = T1 | T2 | T3;
function first(x: A | undefined): number {
  return (x as A).a;
}
function orNull(x: A | null): A {
  return x as A;
}
const a: A = { a: 1 };
const same = a as SameA;
console.log(first(a), orNull(a) === a, same === a, same);
const one: T1 = { k: "one", n: 1 };
const u = one as U;
const back = u as T1;
const sub = u as T1 | T2;
const wider = sub as U;
console.log(u === one, back === one, sub === one, wider === one, back.n, sub.k);
const maybe = a as A | undefined;
const nul = a as A | null;
console.log(maybe === a, nul === a, maybe, nul?.a);
function pick(x: U | undefined): T2 | undefined {
  return x as T2 | undefined;
}
const two: T2 = { k: "two", s: "s" };
console.log(pick(two), pick(undefined), (pick(two) as T2).s);
function loose(x: U): T2 | undefined {
  return x as T2 | undefined;
}
console.log(loose(two) === two, loose(two)?.s);
function strict(x: U | undefined): T2 {
  return x as T2;
}
console.log(strict(two) === two);
for (const v of [one, two] as U[]) {
  if (v.k !== "one") {
    console.log([(v as T2).s, (v as T2 | T3).k, (v as U as T2).s]);
  }
}
const o = { a: 1, b: "x" } satisfies { a: number; b: string };
const lit = "get" as "get" | "post";
const n = 5 as number;
const xs = [1, 2] as number[];
const empty = [] as string[];
const d = {} as Record<string, number>;
d.k = n;
const t = ["a", 1] as [string, number];
const c = { mode: "dev", ports: [80, 443] } as const;
console.log(o, [lit], n, xs, empty, d, t, c, c.ports[1]);
const ro: Readonly<A> = { a: 2 };
const alsoRo = ro as { readonly a: number };
console.log(alsoRo === ro, (a as Readonly<A>).a);
