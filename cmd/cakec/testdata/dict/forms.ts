let n: number = 0;
function next(label: string): string {
  n++;
  console.log("eval", label, n);
  return label;
}
function make(): Record<string, number> {
  console.log("make");
  return { a: 1 };
}
const d: Record<string, number> = { [next("k1")]: n, [next("k2")]: n, k1: 9 };
console.log(d);
make()[next("w")] = n;
console.log(next("in") in make());
d[next("x")] = d[next("a")] ?? n;
console.log(d);

interface Config { name: string; env: Record<string, string>; tags?: Record<string, boolean> }
const cfg: Config = { name: "svc", env: { HOME: "/root" } };
cfg.env.PATH = "/bin";
cfg.env["A B"] = "c";
console.log(cfg, JSON.stringify(cfg));
console.log(cfg.tags?.["x"], cfg.tags?.x, cfg.env?.HOME);
cfg.tags = {};
cfg.tags.on = true;
console.log(cfg);

const list: Record<string, number>[] = [{ a: 1 }, {}];
list[1].b = 2;
console.log(list, list[0] === list[0], list[0] === list[1]);

function bump(m: Record<string, number>, k: string): void {
  m[k] = (m[k] ?? 0) + 1;
}
const tally: Record<string, number> = {};
bump(tally, "x");
bump(tally, "x");
bump(tally, "y");
console.log(tally);

const maybe: Record<string, string | null> = { a: null, b: "x" };
console.log(1, maybe.a, maybe.b, maybe.c, maybe.a === null, maybe.c === undefined, maybe.c ?? "dflt", maybe.a ?? "dflt");
const opt: Partial<Record<string, number>> = { a: 1 };
console.log(opt.a, opt.b, opt);

const names: Record<string, string> = { a: "Ann" };
const got = names["a"];
const miss = names["zz"];
const f = (): string => (miss ? miss : "none") + ":" + (got || "none");
console.log(2, f(), got === "Ann", miss === "Ann", names["zz"] === "Ann", names["a"] !== "Ann");
console.log(3, names["zz"] || "fallback", names["a"] || "fallback", miss ?? "m");
const len = names["a"]?.length;
console.log(len, names["zz"]?.length, names["zz"]?.length ?? -1);
if (names["a"] && names["zz"] === undefined) console.log("both");
let seen: string | undefined = names["zz"];
console.log(seen);
seen = names["a"];
console.log(seen);

const ro: Readonly<Record<string, number>> = { one: 1 };
console.log(ro.one, ro["two"], "one" in ro);
const empty: Record<string, number> = {};
console.log(empty, JSON.stringify(empty), JSON.stringify({ d: empty, e: [empty] }));
const big: Record<string, string> = { alpha: "aaaaaaaaaaaaaaaaaaaa", beta: "bbbbbbbbbbbbbbbbbbbbbbbb", gamma: "cccccccccccccccccccc", "de-lta": "d" };
console.log(big);
const keyed: Record<string, number> = {};
keyed[""] = 1; keyed["a b"] = 2; keyed["1.5"] = 3; keyed["-1"] = 4; keyed["01"] = 5; keyed["7"] = 6; keyed[1.5] = 7; keyed[-0] = 8; keyed[1e21] = 9;
console.log(keyed);
const fns: Record<string, (x: number) => number> = { double: (x) => x * 2 };
fns.inc = (x) => x + 1;
const h = fns["double"];
const inc = fns.inc;
console.log(h(4), inc(1));
