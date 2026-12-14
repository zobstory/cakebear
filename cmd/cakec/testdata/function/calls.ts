export {};
// A function a property holds, called through its object.
type Op = { name: string; run: (a: number, b: number) => number };
const add: Op = { name: "add", run: (a, b) => a + b };
console.log(add.run(1, 2), add.name);
const ops: Op[] = [add, { name: "mul", run: (a, b) => a * b }];
for (const op of ops) console.log(op.run(3, 4));
console.log(ops.map((o) => o.run(2, 5)), JSON.stringify(add), JSON.stringify(ops));
const f = add.run;
console.log(f(5, 6));
// Nested, async, and through a call's result.
type Svc = { get: (id: string) => Promise<string>; nested: { deep: { f: () => number } } };
const svc: Svc = { get: async (id) => `got ${id}`, nested: { deep: { f: () => 7 } } };
console.log([await svc.get("a")], svc.nested.deep.f());
function make(): Svc { return svc; }
console.log([await make().get("b")]);
// An element's, a call's result called, and a function literal called.
type H = (n: number) => number;
const arr: H[] = [(n) => n * 3, (n) => n * 4];
function pick(i: number): H { return arr[i]; }
console.log(arr[1](2), arr.map((g) => g(1)), pick(0)(5), ((x: number): number => x + 1)(1));
// The function is read before the arguments run (R24).
type M = { m: (n: number) => number };
const obj: M = { m: (n) => n + 100 };
function swap(): number { obj.m = (n) => n + 200; return 1; }
console.log(obj.m(swap()), obj.m(1));
// A call through a property is a call: a read beside it is made first.
type Ctr = { n: number; bump: () => number };
const ctr: Ctr = { n: 1, bump: () => { ctr.n += 10; return 0; } };
console.log(ctr.n + ctr.bump(), ctr.n);
// A dictionary of functions; a missing one throws after its arguments ran.
const hs: Record<string, H> = { double: (n) => n * 2, neg: (n) => -n };
function arg(): number { console.log("arg evaluated"); return 3; }
const k = "double";
const fn = hs[k];
console.log(hs.double(4), hs["neg"](4), hs[k](5), fn(1));
try { hs.nope(arg()); } catch (e) { if (e instanceof Error) console.log([e.name, e.message]); }
const zz = "zz";
try { hs[zz](arg()); } catch (e) { if (e instanceof Error) console.log(e.message); }
try { hs[zz + "x"](1); } catch (e) { if (e instanceof Error) console.log(e.message); }
type O = { f?: H; d: Record<string, H> };
const o: O = { d: {} };
try { o.f!(1); } catch (e) { if (e instanceof Error) console.log(e.message); }
try { o.d["two words"](1); } catch (e) { if (e instanceof Error) console.log(e.message); }
function tableOf(): Record<string, H> { return hs; }
try { tableOf().absent(1); } catch (e) { if (e instanceof Error) console.log(e.message); }
// Optional calls.
console.log(o.f?.(2), o.d.none?.(2));
o.f = (n) => n + 1;
console.log(o.f?.(2), o.f(5));
type Hooks = { onDone?: (n: number) => void; log: ((s: string) => void) | undefined };
const h: Hooks = { log: undefined };
h.onDone?.(1);
h.log?.("x");
const h2: Hooks = { onDone: (n) => console.log(n), log: (s) => console.log([s]) };
h2.onDone?.(2);
if (h2.log) h2.log("y");
if (h2.onDone !== undefined) h2.onDone(3);
// JSON leaves a function out of an object, and writes null in an array.
console.log([JSON.stringify({ a: 1, f: obj.m, hs }), JSON.stringify(arr), JSON.stringify(o), JSON.stringify(svc, null, 2)]);
