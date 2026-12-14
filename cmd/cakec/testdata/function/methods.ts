// A method signature is a property holding a function, and a method in a
// literal the function it holds.
interface Shape { area(): number; scale(k: number): Shape; name: string; describe?(): string }
function square(side: number): Shape {
  return { name: "sq", area() { return side * side; }, scale(k) { return square(side * k); } };
}
const s = square(2);
console.log(s.area(), s.scale(3).area(), s.scale(2).scale(2).name, s.describe?.());
const named: Shape = { ...s, describe() { return "a " + s.name; } };
console.log([named.describe?.()], named.area());
// The same shape as one of function properties.
type Same = { area: () => number; scale: (k: number) => Shape; name: string; describe?: () => string };
const same: Same = s;
console.log(same.area(), JSON.stringify(same));
// Methods in a dictionary's literal, and async ones.
const table: Record<string, (n: number) => number> = { double(n) { return n * 2; }, ["half"](n) { return n / 2; } };
console.log(table.double(4), table.half(4), Object.keys(table));
interface Repo { find(id: string): Promise<string | undefined>; count(): number }
function repo(): Repo {
  const rows: Record<string, string> = { a: "Ann" };
  return {
    async find(id): Promise<string | undefined> { return rows[id]; },
    count() { return Object.keys(rows).length; },
  };
}
const r = repo();
console.log([await r.find("a"), await r.find("b")], r.count());
// A counter closing over its own state, where `this` would be.
function counter(): { inc(): number; get(): number } {
  let n = 0;
  return { inc() { n = n + 1; return n; }, get() { return n; } };
}
const c = counter();
c.inc();
console.log(c.inc(), c.get());
export {};
