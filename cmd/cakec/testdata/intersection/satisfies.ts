// `satisfies` checks a literal against a type and leaves it the type it
// has: the const is declared as the literal's own type, not the one it
// satisfies.
type Theme = { light: string; dark?: string };
type Palette = Record<string, Theme>;

// An optional property the literal gives is required in the const.
const both = { light: "a", dark: "b" } satisfies Theme;
console.log(`${both.light} ${both.dark.toUpperCase()}`);

// One it leaves out is not there.
const one = { light: "c" } satisfies Theme;
console.log(one, JSON.stringify(one));

// A dictionary type satisfied by a shape: the const has the shape's keys.
const palette = { ar: { light: "d" }, en: { light: "e", dark: "f" } } satisfies Palette;
console.log(`${palette.ar.light} ${palette.en.dark.length} ${Object.keys(palette).join()}`);

// Nested, in an array and in parentheses.
const list = [{ light: "g", dark: "h" }, { light: "i", dark: "j" }] satisfies Theme[];
console.log(list.map((t) => t.dark).join());
const wrapped = ({ inner: { light: "k", dark: "l" } }) satisfies { inner: Theme };
console.log(wrapped.inner.dark);

// A tuple and a union of literals.
const pair = ["x", 1] satisfies [string, number];
console.log(`${pair[0]} ${pair[1] + 1}`);
const mode = "dark" satisfies "light" | "dark";
console.log(mode);

// In a slot of its own, the slot's type is the value's.
const typed: Theme = { light: "m" } satisfies Theme;
console.log(typed.dark === undefined, typed);
function theme(): Theme {
  return { light: "n" } satisfies Theme;
}
console.log(theme());
const dict: Palette = { ar: { light: "o" } } satisfies Palette;
dict.fr = { light: "p", dark: "q" };
console.log(dict);

// Functions in one.
const handlers = { up: (n: number): number => n + 1, down: (n: number): number => n - 1 } satisfies Record<string, (n: number) => number>;
console.log(handlers.up(1), handlers.down(1));

export {};
