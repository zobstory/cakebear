const d: Record<string, number> = { z: 1, 10: 2, 9: 3, a: 4 };
console.log(Object.keys(d), Object.values(d));
console.log(Object.keys(d).length, Object.keys(d) === Object.keys(d));
for (const k of Object.keys(d)) { d[k + "!"] = 0; }
console.log(d);
for (const [k, v] of Object.entries(d)) { console.log(1, k, v); if (k === "9") { delete d["a"]; d["new"] = 7; d["z"] = 100; } }
console.log(d);
for (const [k] of Object.entries(d)) { if (k === "z") continue; if (k === "a!") break; console.log(2, k); }
for (const [, v] of Object.entries(d)) { if (v > 50) console.log(3, v); }
let total = 0;
for (let [k, v] of Object.entries(d)) { v = v * 2; k = k + "?"; total += v + k.length; }
console.log(total);
const fs: (() => string)[] = [];
for (const [k, v] of Object.entries(d)) fs.push(() => k + "=" + String(v));
console.log(fs.map((f) => f()).join(","));
console.log(Object.hasOwn(d, "z"), Object.hasOwn(d, "toString"), Object.hasOwn(d, "nope"), Object.hasOwn(d, 9), "toString" in d);
function mk(): Record<string, string> { console.log("mk"); return { a: "x", b: "y" }; }
for (const [k, v] of Object.entries(mk())) console.log(4, k, v);
interface P { y: number; x: number; label?: string }
const p: P = { y: 1, x: 2 };
console.log(Object.keys(p));
p.label = "l";
console.log(Object.keys(p), Object.values({} as Record<string, number>));
const nested: Record<string, Record<string, number>> = { a: { x: 1 }, b: {} };
for (const [k, inner] of Object.entries(nested)) for (const [k2, v2] of Object.entries(inner)) console.log(5, k, k2, v2);
const none: Record<string, number> = {};
console.log(Object.keys(nested).map((k) => Object.keys(nested[k] ?? none).length));
const parsed: Record<string, number> = JSON.parse('{"b":1,"2":2,"a":3,"__proto__":4}');
console.log(parsed, Object.keys(parsed), parsed["a"], Object.hasOwn(parsed, "__proto__"));
interface Resp { counts: Record<string, number>; tags: Record<string, string[]>; maybe?: Record<string, boolean | null> }
const r = JSON.parse('{"counts":{"x":1},"tags":{"t":["a","b"]},"maybe":{"k":null,"j":true},"extra":1}') as Resp;
console.log(r, r.counts["x"], r.tags["t"]?.length, JSON.stringify(r));
const u: unknown = JSON.parse('{"a":{"b":"c"}}');
const dd = u as Record<string, Record<string, string>>;
console.log(6, dd["a"]?.["b"], Object.values(dd));
