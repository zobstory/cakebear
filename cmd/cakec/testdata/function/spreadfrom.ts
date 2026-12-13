// What a spread's value may be: a choice, a default, a narrowed or asserted maybe.
type P = { x: number; y: number };
type P3 = { x: number; y: number; z: number };
const p: P = { x: 1, y: 2 };
const p2: P = { x: 3, y: 4 };
function pick(c: boolean): P3 { return { ...(c ? p : p2), z: 1 }; }
const a: P3 = { ...(p), z: 1 };
const b: P3 = { ...(p as P), z: 2 };
const c: P3 = { ...(p2 ?? p), z: 3 };
const m: P | undefined = p.x > 0 ? p : undefined;
const d: P3 = { ...p2, ...m, z: 4 };
const e: P3 = { ...(m ? m : p2), z: 5 };
const f: P3 = { ...m!, z: 6 };
console.log(pick(true), pick(false), a, b, c, d, e, f);
