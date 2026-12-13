const scores: Record<string, number> = { ann: 3, bob: 5 };
scores["cy"] = 7;
scores.dee = 9;
scores[10] = 1;
scores[2] = 2;
console.log(scores);
console.log(JSON.stringify(scores));
console.log(scores.ann, scores["bob"], scores["nobody"]);
const k: string = "ann";
scores[k] += 1;
scores[k]++;
console.log(scores[k]);
console.log("ann" in scores, "zed" in scores, k in scores, "toString" in scores);
delete scores.bob;
delete scores[k];
console.log(scores);
const v = scores["nobody"];
if (v === undefined) {
  console.log("no such key");
}
if (!v) console.log("falsy");
const w = scores["cy"];
if (w) console.log(w + 1);
console.log(scores["nope"] ?? -1, scores["cy"] ?? -1);
scores["n"] ??= 40;
scores["n"] ??= 41;
console.log(scores.n);
const counts: { [word: string]: number } = {};
for (const word of ["a", "b", "a", "c", "a"]) {
  counts[word] = (counts[word] ?? 0) + 1;
}
console.log(counts);
type User = { name: string; age: number };
const users: Record<string, User> = {};
users["u1"] = { name: "Ann", age: 30 };
console.log(1, users["u1"].name, users["u2"]?.name);
const u = users["u1"];
if (u) console.log(u.age);
console.log(`${scores["zzz"]} ${scores["cy"]}`);
const nested: Record<string, Record<string, string>> = { a: { b: "c" } };
console.log(2, nested.a.b, nested["a"]["x"], nested);
const byNum: Record<number, string> = { 1: "one", 2: "two" };
byNum[3] = "three";
console.log(3, byNum[1], byNum, 3 in byNum);
const key = "computed";
const lit: Record<string, boolean> = { [key]: true, ["__proto__"]: false, plain: true };
console.log(lit);
function lookup(d: Record<string, string>, k: string): string | undefined {
  return d[k];
}
console.log(4, lookup({ a: "x" }, "a"), lookup({ a: "x" }, "b"));
