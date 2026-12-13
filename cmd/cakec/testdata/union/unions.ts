type Circle = { kind: "circle"; r: number };
type Square = { kind: "square"; side: number };
type Rect = { kind: "rect"; w: number; h: number };
type Shape = Circle | Square | Rect;

function area(s: Shape): number {
  switch (s.kind) {
    case "circle":
      return 3 * s.r * s.r;
    case "square":
      return s.side * s.side;
    case "rect":
      return s.w * s.h;
  }
}

function describe(s: Shape): string {
  if (s.kind === "circle") {
    return `circle of ${s.r}`;
  } else if (s.kind !== "square") {
    return `rect ${s.w}x${s.h}`;
  }
  return `square ${s.side}`;
}

const c: Circle = { kind: "circle", r: 2 };
const shapes: Shape[] = [c, { kind: "square", side: 3 }, { kind: "rect", w: 2, h: 5 }];
for (const s of shapes) {
  console.log(area(s), describe(s), s.kind);
  console.log(s);
}
console.log(shapes);
console.log(JSON.stringify(shapes));
let cur: Shape = c;
console.log(cur === c, cur === shapes[0], cur === shapes[1]);
cur = shapes[2];
console.log(cur.kind);

type Ok = { ok: true; value: number };
type Err = { ok: false; error: string };
type Result = Ok | Err;
function show(r: Result): string {
  if (r.ok) {
    return `ok ${r.value}`;
  }
  return "err " + r.error;
}
function half(n: number): Result {
  if (n % 2 === 0) {
    return { ok: true, value: n / 2 };
  }
  return { ok: false, error: `odd ${n}` };
}
console.log([show(half(4)), show(half(3))]);
const r = half(8);
if (!r.ok) {
  console.log(r.error);
} else {
  console.log(r.value);
}

type Cat = { name: string; meow: boolean };
type Dog = { name: string; bark: boolean };
function speak(p: Cat | Dog): string {
  if ("meow" in p) {
    return `${p.name} meows ${p.meow}`;
  }
  return `${p.name} barks ${p.bark}`;
}
console.log([speak({ name: "Tom", meow: true }), speak({ name: "Rex", bark: false })]);

function find(id: number): Shape | undefined {
  return id < shapes.length ? shapes[id] : undefined;
}
const f = find(1);
if (f !== undefined && f.kind === "square") {
  console.log(f.side);
}
console.log(find(9), find(0)?.kind);
const same: { kind: "a"; n: number } | { kind: "b"; n: number } = { kind: "b", n: 4 };
console.log(same.kind === "b" ? same.n : 0, same);

type Noted = { id: number; note?: string };
type Marked = { id: number; mark: boolean };
function noted(x: Noted | Marked): string {
  if ("note" in x) {
    return `note ${x.note}`;
  }
  return "mark" in x ? `mark ${x.mark}` : `bare ${x.id}`;
}
const items: (Noted | Marked)[] = [{ id: 1, note: "n" }, { id: 2 }, { id: 3, mark: true }, { id: 4, note: undefined }];
console.log(items.map(noted), items);
