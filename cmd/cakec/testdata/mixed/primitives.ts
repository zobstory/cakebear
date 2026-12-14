// S2 step 6b, mixed unions: primitives with primitives, held, printed, compared and passed on.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
function key(slug: string, id: string | number): string { return slug + ":" + String(id); }
console.log([key("a", 1), key("b", "x")]);
function show(v: string | number | boolean): string {
  if (typeof v === "string") return "s:" + v;
  if (typeof v === "number") return `n:${v + 1}`;
  return `b:${v}`;
}
console.log([show("a"), show(2), show(true)]);
const w: number | string = 3;
console.log(w, [w], `${w}px`);
let z: string | number = "a";
z = 5;
console.log(z);
type Opt = { width?: number | string; id: string | number };
const o: Opt = { id: 7 };
const o2: Opt = { id: "k", width: "100%" };
console.log(o, o2, JSON.stringify([o, o2]));
console.log(o.id === 7, o2.id === "k", o.width === undefined, o2.width ?? "none", o.width ?? "none");
const ids: (string | number)[] = [1, "two", 3];
console.log(ids, ids.length, ids.map((i) => typeof i === "number" ? i * 2 : i.length));
