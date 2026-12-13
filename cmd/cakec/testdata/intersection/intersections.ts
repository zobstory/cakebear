interface Named { name: string }
interface Aged { age: number }
type Person = Named & Aged;
type Both = { name: string; age: number };
const p: Person = { name: "Ann", age: 3 };
const q: Both = p;
console.log(p, p.name, p.age, q === p, JSON.stringify(p));
function older(x: Named & Aged, by: number): Person {
  return { name: x.name, age: x.age + by };
}
console.log(older(p, 2), older({ age: 1, name: "Bo" }, 1).age);
type Timestamps = { created: number; updated?: number };
type Post = { title: string } & Timestamps & { tags: string[] };
const posts: Post[] = [{ title: "a", created: 1, tags: [] }, { title: "b", created: 2, updated: 3, tags: ["x"] }];
for (const { title, created, updated, tags } of posts) {
  console.log([title], created, updated ?? -1, tags.length);
}
console.log(posts);
type Nested = { inner: { a: number } } & { inner: { b: string } };
const n: Nested = { inner: { a: 1, b: "s" } };
console.log(n.inner.a, n.inner.b, n);
type Circle = { kind: "circle"; r: number };
type Square = { kind: "square"; side: number };
type Tagged = (Circle | Square) & { id: number };
const shapes: Tagged[] = [{ kind: "circle", r: 1, id: 7 }, { kind: "square", side: 2, id: 8 }];
for (const s of shapes) {
  console.log(s.id, s.kind === "circle" ? s.r : s.side, s);
}
const parsed = JSON.parse('{"name":"Cy","age":9,"extra":true}') as Person;
console.log(parsed, parsed.age + 1);
const tagged = JSON.parse('[{"kind":"square","side":4,"id":1}]') as Tagged[];
console.log(tagged[0].id, tagged);
function describe(x: Readonly<Named> & { readonly tags: readonly string[] }): string {
  return `${x.name}:${x.tags.join(",")}`;
}
console.log([describe({ name: "Di", tags: ["a", "b"] })]);
const frozen: Readonly<Named> & Readonly<Aged> = { name: "Ed", age: 4 };
const copy = { name: frozen.name, age: frozen.age + 1 };
const maybe: (Named & Aged) | undefined = copy.age > 4 ? copy : undefined;
console.log(frozen, maybe?.age, maybe ?? frozen);
async function load(): Promise<Named & Aged> {
  return { name: "Flo", age: 6 };
}
const all: Record<string, Named & Aged> = { flo: await load() };
all.ann = p;
console.log(all, Object.keys(all));
export {};
