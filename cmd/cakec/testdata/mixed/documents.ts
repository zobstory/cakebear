// S2 step 6b, mixed unions: an id or its document, recursive, with arrays and dictionaries.
// What Node 24.18 prints for it is beside it (cmd/cakec/mixed_e2e_test.go).
export {};
interface Author { name: string; posts?: (string | Post)[] | null }
interface Post { title: string; author: string | Author }
const a: Author = { name: "ann" };
const p1: Post = { title: "t1", author: "id-1" };
const p2: Post = { title: "t2", author: a };
const p3: Post = { title: "t3", author: { name: "lit", posts: ["p9", p1] } };
a.posts = [p2, "p7"];
function authorName(p: Post): string {
  if (typeof p.author === "string") return "#" + p.author;
  return p.author.name;
}
console.log([authorName(p1), authorName(p2), authorName(p3)]);
function count(x: Author): number {
  let n = 0;
  for (const q of x.posts ?? []) { if (typeof q === "object") n += q.title.length; else n += 100; }
  return n;
}
console.log(count(a), p1, p3);
console.log([JSON.stringify(p3), JSON.stringify(p1)]);
const au = p2.author;
if (typeof au !== "string") { au.name = "changed"; }
console.log([a.name], p2.author === a, p1.author === "id-1");
function tags(t: string | string[]): string[] { return Array.isArray(t) ? t : [t]; }
console.log(tags("x"), tags(["y", "z"]));
function len(t: string | string[] | undefined): number { if (!t) return -1; return typeof t === "string" ? 1 : t.length; }
console.log(len("x"), len(["y", "z"]), len(undefined), len(""));
type Ttl = number | { seconds: number } | null;
function secs(t: Ttl): number { if (t === null) return 0; if (typeof t === "number") return t; return t.seconds; }
console.log(secs(null), secs(5), secs({ seconds: 9 }));
const d: Record<string, string | number> = { a: 1, b: "two" };
console.log(d, Object.keys(d), d.a, d["b"]);
