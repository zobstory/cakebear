// A spread into a dictionary, of dictionaries and of objects.
const d: Record<string, number> = { a: 1, b: 2 };
const e: Record<string, number> = { ...d, c: 3, a: 9 };
const f: Record<string, number> = { z: 0, ...d, ...e };
type P = { x: number; y: number };
const p: P = { x: 1, y: 2 };
const g: Record<string, number> = { ...p, w: 4 };
console.log(e, f, g);
