export {};
// recursive unions
type Leaf = { kind: "leaf"; value: number };
type Node = { kind: "node"; left: Tree; right: Tree };
type Tree = Leaf | Node;
function sum(t: Tree): number {
  return t.kind === "leaf" ? t.value : sum(t.left) + sum(t.right);
}
const tree: Tree = { kind: "node", left: { kind: "leaf", value: 1 }, right: { kind: "node", left: { kind: "leaf", value: 2 }, right: { kind: "leaf", value: 3 } } };
console.log(sum(tree), tree);
console.log(JSON.stringify(tree));

// JSON cast into a tagged union
type Event = { type: "click"; x: number; y: number } | { type: "key"; key: string } | { type: "scroll" | "wheel"; dy: number };
const events = JSON.parse('[{"type":"click","x":1,"y":2},{"type":"key","key":"a","extra":true},{"type":"wheel","dy":-3}]') as Event[];
for (const e of events) {
  switch (e.type) {
    case "click":
      console.log(e.x + e.y);
      break;
    case "key":
      console.log(e, e.key);
      break;
    default:
      console.log([e.type], e.dy);
  }
}
console.log(events);
type R = { ok: true; value: number } | { ok: false; error: string };
const rs: R[] = JSON.parse('[{"ok":true,"value":1},{"ok":false,"error":"e"}]');
console.log(rs.map((r) => (r.ok ? `${r.value}` : r.error)));
const u: unknown = JSON.parse('{"type":"key","key":"z"}');
const ev = u as Event;
console.log(ev.type === "key" ? ev.key : "?");
