export {};
type Circle = { kind: "circle"; r: number };
type Square = { kind: "square"; side: number; label?: string };
type Rect = { kind: "rect"; w: number; h: number };
type Shape = Circle | Square | Rect;

// sub-unions
function round(s: Shape): string {
  if (s.kind === "circle") {
    return "round";
  }
  const rest: Square | Rect = s;
  return rest.kind === "square" ? `sq ${rest.side}` : `rect ${rest.w}`;
}
console.log([round({ kind: "circle", r: 1 }), round({ kind: "square", side: 2 }), round({ kind: "rect", w: 3, h: 4 })]);

// unannotated array and conditional
const a: Circle = { kind: "circle", r: 1 };
const b: Square = { kind: "square", side: 2 };
const mixed = [a, b];
console.log(mixed.map((s) => s.kind));
const pick = (first: boolean) => (first ? a : b);
console.log(pick(true), pick(false));
console.log(mixed.filter((s): boolean => s.kind === "square").length);

// a field holding a union, narrowed through the path
type Holder = { id: number; shape: Shape; last?: Shape };
const h: Holder = { id: 1, shape: a };
if (h.shape.kind === "circle") {
  console.log(h.shape.r);
}
h.shape = b;
h.last = { kind: "rect", w: 1, h: 2 };
console.log(h, JSON.stringify(h));
if (h.last !== undefined && h.last.kind === "rect") {
  console.log(h.last.w + h.last.h);
}

// optional property and in
function label(s: Shape): string {
  if ("label" in s) {
    return s.label ?? "none";
  }
  return "no label";
}
console.log([label(b), label({ kind: "square", side: 1, label: "L" }), label(a)]);

// a maybe of a member into a maybe of the union
function firstCircle(xs: Shape[]): Circle | undefined {
  for (const s of xs) {
    if (s.kind === "circle") {
      return s;
    }
  }
  return undefined;
}
const fc: Shape | undefined = firstCircle([b, a]);
console.log(fc);
let n: Shape | null = null;
console.log(n);
n = a;
console.log(n.kind);

// type guard
function isCircle(s: Shape): s is Circle {
  return s.kind === "circle";
}
for (const s of [a, b] as Shape[]) {
  if (isCircle(s)) {
    console.log(s.r);
  } else {
    console.log(s.kind);
  }
}

// exhaustive with never
function check(s: Shape): number {
  switch (s.kind) {
    case "circle":
      return 1;
    case "square":
      return 2;
    case "rect":
      return 3;
    default:
      throw new Error("no such shape");
  }
}
console.log(check(b));

// numeric tags
type V1 = { v: 1; name: string };
type V2 = { v: 2; first: string; last: string };
function nameOf(x: V1 | V2): string {
  return x.v === 1 ? x.name : `${x.first} ${x.last}`;
}
console.log([nameOf({ v: 1, name: "A" }), nameOf({ v: 2, first: "B", last: "C" })]);

// destructuring a narrowed member, closures, async
async function later(s: Shape): Promise<Shape> {
  await new Promise<void>((resolve) => setTimeout(resolve, 1));
  return s;
}
const got = await later(b);
if (got.kind === "square") {
  const { side, label: l } = got;
  console.log(side, l);
  const f = () => got.side * 2;
  console.log(f());
}
const all = await Promise.all([later(a), later(b)]);
console.log(all);
