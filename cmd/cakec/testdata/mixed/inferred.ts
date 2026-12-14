// S2 step 6b, mixed unions: unions TypeScript infers, a switch, ?? and a union that holds itself.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
function sw(v: string | number): number {
  switch (v) {
    case 1:
      return 1;
    case "two":
      return 2;
  }
  return 0;
}
console.log([sw(1), sw("two"), sw("1"), sw(3)]);
function either(b: boolean) {
  if (b) {
    return 1;
  }
  return "a";
}
console.log([either(true), either(false)]);
const c: boolean = sw(1) === 1;
console.log(c ? 1 : "a");
console.log([!c ? 1 : "a"]);
function num(): number | undefined { return sw(9) === 0 ? undefined : 4; }
const m = num();
console.log([m ?? "none"]);
const k = num() ?? "none";
console.log([k, typeof k === "string"]);
interface A { a: number }
const x: A | string = { a: 1 };
console.log([x]);
const u: { a: number } | string = "s";
console.log([u]);
type J = string | { k: J };
const j: J = { k: { k: "deep" } };
console.log([j]);
console.log(JSON.stringify(j));
function depth(v: J): number {
  return typeof v === "string" ? 0 : 1 + depth(v.k);
}
console.log(depth(j));
const xs: (string | number)[] = [1, "a", 2];
console.log(xs);
console.log(xs.map((e) => (typeof e === "number" ? e * 2 : e.length)));
console.log(xs.filter((e) => e !== 1));
console.log(xs.includes("a"), xs.indexOf(2), xs.join("-"));
function sp(s: string | number): string {
  return typeof s === "number" ? JSON.stringify([1], null, s) : JSON.stringify([1], null, s);
}
console.log([sp(2), sp("\t")]);
interface B { d: D; bad: string | number }
interface D { b: B | null }
const b: B = { d: { b: null }, bad: 3 };
console.log(b);
b.bad = "now";
console.log([b.bad, b.bad === "now"]);
function orNothing(b: boolean) {
  if (b) {
    return 1;
  }
  return undefined;
}
console.log([orNothing(true), orNothing(false)]);
const arrow = (b: boolean) => { if (b) { return 1; } return undefined; };
console.log([arrow(true)]);
