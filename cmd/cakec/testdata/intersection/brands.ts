type UserId = string & { readonly __brand: "UserId" };
type Cm = number & { readonly __unit: "cm" };
type Flag = boolean & { readonly __flag: true };
function uid(s: string): UserId {
  return s as UserId;
}
const u = uid("u-1");
const names: Record<string, string> = {};
names[u] = "Ann";
const len: Cm = 5 as Cm;
const twice = (len * 2) as Cm;
const on = true as Flag;
const plain: string = u;
const num: number = twice;
console.log([u, plain, u.toUpperCase(), `${u}!`], u.length, u === "u-1", names, len, twice, num + 1, on, !on, [len, twice]);
console.log([JSON.stringify({ u, len, on })]);
const ids: UserId[] = ["b" as UserId, "a" as UserId];
ids.sort((x, y) => (x < y ? -1 : 1));
console.log(ids, ids.includes(u), ids.map((i) => i.length));
function maybeId(s: string): UserId | undefined {
  return s === "" ? undefined : uid(s);
}
console.log([maybeId(""), maybeId("z") ?? "none"]);
const jid = JSON.parse('{"id":"u-9","n":2}') as { id: UserId; n: Cm };
console.log(jid, jid.id.length);
type Email = string & { readonly __brand: "Email" };
function parseEmail(s: string): Email | undefined {
  return s.includes("@") ? (s as Email) : undefined;
}
function domain(e: Email): string {
  return e.slice(e.indexOf("@") + 1);
}
for (const s of ["a@b.c", "nope"]) {
  const e = parseEmail(s);
  console.log([e === undefined ? "invalid" : domain(e)]);
}
const total = [1 as Cm, 2 as Cm].reduce((sum, c) => sum + c, 0);
console.log(total, (len + len) as Cm, len > twice, `${len}cm`);
