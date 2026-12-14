# The language subset

What `cakec build` lowers today, and what it refuses by name. Moved out of
`CLAUDE.md` on 2026-11-18, verbatim. "The accepted differences" are in
[`semantics.md`](semantics.md), the type extensions in `CLAUDE.md`, and each
milestone's step-by-step history in [`milestones.md`](milestones.md).


`cakec` type-checks all of TypeScript but can only *lower* this much. Anything
else is refused by `lower/` with a span and the construct's name — the refusal
is a limit of the current phase, and the diagnostics say so rather than implying
the user made a mistake.

Supported: `number`, `string`, `boolean`, and cakebear's extensions
(`i32`, `i64`, `u32`, `u64`, `f32`, `base64`); `const`/`let` with explicit type
annotations; function declarations with typed parameters and return; arithmetic
(`+`, `-`, `*`, `/` and `%`, which is `math.Mod`, Node's to the bit);
string concatenation with `+` when both operands are strings; comparisons;
`===`/`!==`; `&&`/`||`/`!`; unary minus; `if`/`else`; `while`; `return`;
`console.log` on one primitive argument; calls to a function by name (and of a
function a property or a dictionary holds since S2 step 6, below);
arrow functions and anonymous function expressions as values, with
function-typed parameters, variables and results; `import` from `node:http`
or `http` (named, renamed or namespace), and the members its bundled
declarations list (`createServer`, `listen`, `setHeader`, `writeHead`, `end`,
`req.url`, `req.method`). Those lower to host operations and run on the
runtime's `node:http` (`backend/runtime/http.go`), where each request is handled
on its own goroutine.

Since M2 (`lower/async.go`):
- `async` functions and arrows, including an async request handler;
- `await` of a promise;
- `Promise<T>` as a type, recognised only when every declaration of it is in a
  bundled lib;
- `new Promise((resolve, reject) => …)` with the executor written inline.
  `resolve` is a plain function: `(value: T) => void`, or `() => void` for
  `Promise<void>`; `reject`, since M6 step 4, takes any data value as its
  reason, an unknown;
- `setTimeout(callback, delay)` and `clearTimeout(id)`, the DOM's, recognised
  by being declared only in `lib.dom.d.ts`. The callback must be `() => void`,
  and the id is a `number`;
- top-level `await`. TypeScript allows it only in an ES module, a file with an
  import or an export, so an empty `export {}` is accepted, as a no-op;
- `spawn(fn)`, cakebear's own global (`types/cakebear.d.ts`, so it needs no
  import). It runs `fn`, a function taking nothing, in a new domain, in
  parallel with its caller, and returns a promise of its result. An async `fn`
  runs until its own promise settles. `fn` is held to the race rule below, and
  the program waits for every spawn before it exits.

Since M3 (`lower/module.go`), across the program's own modules:
- named imports, renamed or not (`import { a, b as c } from "./x"`), of the
  functions and `const`s a module declares at its top level;
- `import "./x"` for its effects alone, and type-only imports and exports,
  from a package too (`import type { NextRequest } from "next/server"`,
  `export type { T } from "pkg"`, `export type * from`), since they evaluate
  nothing; so does an import or export naming types without `type`, which
  TypeScript's emit drops (see the accepted differences);
- `import { type T } from "./x"`, which evaluates x, as under Node (M7 step 0);
- `export function`, `export const` and `export { x }`;
- since M7 step 1, re-exports: `export { a } from`, renamed, `export * from`,
  and re-exporting an import, `export { f }` of an imported `f`, each name
  referring into the module that declares it;
- since M7 step 3, default exports and imports: `export default` of a
  function, named or not, of a const's name (the binding itself), and of
  any other expression (a hidden const, Node's snapshot); `export { x as
  default }`; and `import d`, `import { default as d }`, `import d, { a }`;
- import cycles, through re-exports too.

The program is the entry module and everything it imports or re-exports
from, directly or not, by any specifier the checker resolves to the
program's own TypeScript source (since M7 step 2: an alias, package.json
`imports`, a workspace link or a self-reference too). A file nothing
imports is checked but is no part of it.

Refused by name: a JavaScript module (`./helper.mjs`), a default class (M12), `export =`, `import * as` (except
`node:http`), `export * as ns from`, re-exporting a default, exporting what
a module imports from outside the program, exporting a `let`
(every importer would share a binding that can change), a top-level
`await` outside the entry module (M3 plan D8), `import { type T }` of a
package or anything else cakebear doesn't compile (write `import type`), a
dynamic `import()`, a workspace package typed by its built `.d.ts`,
TypeScript source under node_modules, and one file reached by two paths.

Since M4 (`lower/loops.go`):
- `for (init; cond; post)`, with any clause empty. A `let` in the first clause
  is a binding per iteration, as in JavaScript, and so is a Go 1.22 loop
  variable, so a closure made in the body keeps its own iteration's value;
- unlabelled `break` and `continue`;
- `++`, `--`, `+=`, `-=`, `*=`, `/=` and `%=` on a `number` variable, and `+=` of a
  `string` onto a `string`, as statements. They lower to `x = x op v`. On an
  extension type they are refused, so the narrowing stays visible:
  `n = i32(n + 1)`;
- `interface` and `type` declarations, which are erased, and since M7 step 5
  `declare global { … }`, `declare module "x" { … }` and namespaces of types
  alone, erased too (a namespace with code is refused);
- a condition (of an `if`, a `while` or a `for`) is a `boolean`, or, since
  M5 step 7, any value's truthiness.

A function whose end TypeScript knows can't be reached, such as one ending in
`while (true)`, gets a panic after its last statement: Go's rule for where a
function may end is narrower (`backend/emit_loops.go`).

Refused by name: labelled statements, a comma expression in a `for` clause,
`++` or `--` as a value (`f(i++)`), and an update of anything but a
variable's name or a field of one.

Since M4 step 5 (`lower/object.go`), objects:
- interfaces and object type aliases whose properties are of types the
  subset holds (optional ones since M5 step 5), and object literals of them. A type is a
  **shape**, its fields sorted by name, so `interface Point` and
  `type Vec = { y: number; x: number }` are one type, and a value flows
  between them unchanged. A literal takes its slot's shape, from the
  checker's contextual type.
- a literal keeps the order it writes its keys in, which is the order Node
  prints them (`{ y, x }` prints `y` first), and is evaluated in that order;
- field reads, writes, and `++`, `--` and compound assignment on `name.f`;
- `===` and `!==` on objects, which compare identity, as in JavaScript;
- `console.log` of several values, objects included, printed through the
  runtime's port of `util.inspect`. A string first, before other values, must
  be a literal with no `%`: Node would treat it as a format.

Flows are exact (M4 plan D5): a value of one shape can't fill a slot of
another, even where TypeScript allows an object with more fields. Refused by
name: an index signature beside named properties (a dictionary since S2
step 1, below), unions (but for
M5's maybes, of objects since S2 step 4 and mixed ones since step 6b,
below), intersections (but of
object types and brands since S2 step 5, below), classes, accessors (a method is a property holding a function since S2
step 6, below), computed, numeric and
integer-like keys, `__proto__`, spread (but for M5's conditional spread,
and a value's since S2 step 6),
and `console.log` of a value holding a function (a Go
func has no name to print).

Since M4 step 6 (`lower/array.go`), arrays:
- `T[]` and `readonly T[]` of any type the subset holds, and array literals.
  A literal's element type is its slot's, so `[]` is typed by where it goes.
- `xs[i]` read and written, `xs.length`, `xs.length = n` to shrink,
  `xs.push(a, …)`, and `xs.pop()` as a statement. `++`, `--` and compound
  assignment on `xs[i]`, with a name or a number for `i`, and on
  `xs.length`;
- `for (const x of xs)` and `let`, over an array: evaluated once, its length
  read every iteration, so it visits what the loop pushes (D13), with a
  binding per iteration;
- `===` and `!==`, identity, and arrays in objects, objects in arrays, and
  arrays of arrays.

Refused by name: holes, spread, a member a program adds to `Array`, an
element access on anything but an array, an index that isn't a number, and
`for…of` over a string, with `await`, or over an existing variable. Tuples
and array patterns are S2 step 3's, below.

Since M4 step 7 (`lower/array_methods.go`), the array methods: `map`,
`filter`, `join`, `includes`, `indexOf`, `slice`, `sort(compare)`, `some`,
`every`, `forEach`, `reduce(fn, initial)` and `findIndex`. A callback may be
written in place or named. A named function taking fewer parameters than its
slot passes is adapted to it, here and wherever a function flows
(`lower/adapt.go`). Since M5 step 6, `find`, `findLast`, `at`, and `pop()`
and `shift()` as values, too. Refused by name: every other `Array` member,
`sort()` with no
comparator, `reduce()` with no initial value, a `thisArg`, `fromIndex`, a
callback testing truthiness, `map` returning nothing, `includes` or
`indexOf` over functions, and `join` over functions, promises, host values
or objects with their own `toString` or `valueOf`.

Since M4 step 8 (`lower/destructure.go`):
- shorthand properties, `{ x }`;
- object destructuring: `const { a, b: renamed, c: { d } } = value`, and
  `let`, in a declaration, a parameter (`({ x, y }: Point) => …`), a
  `for…of` loop's variable, and a `for` loop's first clause. The value is
  evaluated once, and each name reads its field from it.

Refused by name: an object pattern's rest element, computed keys, an
object's destructuring assignment (`({ a } = o)`), and destructuring
anything but an object, an array or a tuple (a string, a `node:http` value:
read `req.url` instead). Array destructuring is S2 step 3's, below.

Since M4 step 9 (`lower/json.go`), `JSON.stringify(value)` and
`JSON.stringify(value, null, space)`, byte for byte as Node writes it:
objects in their literal's key order, `-0` as `0`, NaN and the infinities as
`null`, and a space as a number of spaces (at most 10) or a string's first
10 characters. V8 has a quirk of its own, matched too: a number strictly
between 0 and 1 gives lines and `": "` with no indent, where the
specification says compact. `JSON` is recognised as the global TypeScript's libs declare,
so a program's own `JSON` is an ordinary binding.

Refused by name: a replacer (`null` or `undefined` in its place is how a call
reaches the space), `JSON.parse` but into an unknown (it returns `any`,
which cakebear doesn't lower; S1 step 2 lowers it there), JSON's other
members, and
serialising a function, a promise or a host value, or an object or array
holding one: Node leaves the first out, or gives `undefined` for one alone,
and serialises the others as objects of its own.

Since M4 step 10 (`lower/frozen.go`), **frozen consts**: a `const` whose type
is readonly all the way down (`readonly` properties, `readonly T[]` or
`ReadonlyArray<T>`, `Readonly<T>`, of primitives or more of the same) and
whose initialiser builds every object and array it holds from literals, or
other frozen consts, may be read by a request handler or a spawned function.
A name destructured from one is frozen too. A refusal for a const that isn't
says why, such as ``property `path` isn't readonly``.

Refused by name, since step 10: **a readonly value where a mutable one is
wanted**, which TypeScript allows for properties (`const m: Route = frozen`,
where `Route` has `path` and the frozen value's type `readonly path`), in a
variable, an argument, a result, a field, an element, or a callback's
parameter. It is the one way a mutable alias of a frozen const could be
made. The other way round, mutable into readonly, is fine.

Since the M4 strings step (`lower/strings.go`, `lower/numbers.go`; plan
`m4-strings-plan.md`, its scope ranked by a measurement of wx-next):
- template literals, `` `a${x}b` ``, whose substitutions are strings,
  numbers, booleans or extension types, converted as JavaScript's ToString
  converts them;
- `String(x)`, `x.toString()` and `n.toFixed(digits)`, with JavaScript's
  rounding, a tie up (`(2.5).toFixed(0)` is `"3"`, where Go's `FormatFloat`
  gives `"2"`);
- a string's `length`, `charAt`, `charCodeAt`, `includes`, `startsWith`,
  `endsWith`, `indexOf`, `lastIndexOf`, `slice`, `substring`, `split` with
  a string separator, `replace` and `replaceAll` with a string pattern and
  replacement (`$&` and the rest expanded), `toLowerCase` and `toUpperCase`
  (full case mapping: `"ß"` → `"SS"`), `trim`, `trimStart`, `trimEnd`
  (JavaScript's whitespace, not Go's), `padStart`, `padEnd` and `repeat`.
  Every index and length is in UTF-16 code units, through the runtime;
- `Number(s)`, `parseInt`, `parseFloat`, `Number.isFinite`, `Number.isNaN`,
  `Number.isInteger`, `isNaN` and `isFinite` of a number, and
  `encodeURIComponent` and `decodeURIComponent`;
- `<`, `>`, `<=` and `>=` on strings compare in UTF-16 order, and `+` on two
  strings joins a surrogate pair split between them, as JavaScript's UTF-16
  strings do. Both are through the runtime (`StrCompare`, `StrConcat`).

The globals are recognised by where their value is declared, in TypeScript's
libs, so a program's own `String` or `parseInt` is an ordinary binding. Every
member the libs give a string is lowered or refused by name, and a test
fails when they gain one.

Refused by name: anything taking a RegExp, and `match`, `matchAll` and
`search` (RegExp is a step of its own: in 12% of wx-next's files, and
`match` returns `null`, M5's); a function replacement; `localeCompare`
(ICU collation) and the `toLocale*` forms; `normalize`; `toString(radix)`; `toPrecision`; a template, `String()` or
`Number()` of anything but a primitive; and `+` between a string and
anything else (measured at 10 uses in wx-next: write a template literal).

Since M5 step 3 (`lower/maybe.go`), null, undefined and the values that
may be either, a **maybe** (`cakebearrt.Maybe[T]`):
- `T | undefined`, `T | null` and `T | null | undefined` of any type the
  subset holds, as variables, parameters, results, fields and elements, with
  `null` and `undefined` themselves where one is wanted, and a `let` of one
  declared with no value;
- a union of literals of one type, such as `"get" | "post"`, which is that
  type;
- narrowing, of a binding or a field, wherever the checker narrows, by
  `=== undefined`, `!== null`, `== null` and the rest;
- `===` and `!==` between a maybe and a value or another maybe, and
  `== null` and `!= null`, the only loose equality;
- printing, templates, `String()` and `JSON.stringify`, objects and arrays
  holding maybes included, as Node writes them;
- `push`, `includes`, `indexOf` and the callback methods over arrays of
  them.

Since M5 step 4 (`lower/cond.go`), the conditional expressions:
- `c ? a : b`, with a boolean condition, its branches in any slot;
- `x ?? d`, chained too, d evaluated only when x is null or undefined;
- optional chains, `a?.b.c`, through fields, elements, `length` and the
  string and array methods, and `a?.b?.c`;
- `x!`;
- `x ??= d` as a statement, on a name, a field of one or an element of one.

Since M5 step 5 (`lower/optional.go`), optional properties: `p?: T` in
interfaces and type aliases, `Partial<T>`, literals leaving them out, reads,
writes, `??=` and the compound assignments, `delete o.p` as a statement, and
`"p" in o` for a key written as a string naming one of o's properties.

Since M5 step 6, the members that may be undefined: `find`, `findLast` and
`at` on arrays, `pop()` and `shift()` as values and statements, a string's
`at`, `codePointAt` and `s[i]`, and `xs[i]` undefined past the end where the
checker types it so (`noUncheckedIndexedAccess`) or the array holds maybes.

Since M5 step 7 (`lower/truthy.go`, `lower/spread.go`), truthiness: any
value as a condition and under `!`, `||` and `&&` on values that aren't
booleans, `filter(Boolean)` and Boolean as any callback, and conditional
spread of object literals, `...(c && { k: v })` and `...(c ? { … } : { … })`.
Refused by name: a callback testing its result's truthiness,
`xs.filter((x) => x)` (write `!!x`, or pass Boolean), any other spread (a value's lowers since S2 step 6, below), a
key a spread and the literal both set, more than 4 conditional spreads in
one literal, and a spread whose test TypeScript knows always holds.

Since M5 step 7b (`lower/params.go`), optional and default parameters of
functions and arrows, a call leaving them out, and defaults in destructuring
patterns. Refused by name: rest parameters, and a function with optional
parameters where a slot passes required ones (`xs.map((x, i?) => …)`).

Since M5 step 8, a `let` of any type declared with no value (a maybe is
undefined until assigned, anything else Go's zero), but for a `for` loop's
first clause.

Since M6 step 3 (`lower/errors.go`), errors:
- `throw` of a value holding only data, and `try`/`catch`/`finally`, with
  `catch {}` and every way out of each block;
- `Error` and its built-in kinds (`TypeError`, `RangeError`, `URIError`,
  `SyntaxError`, `ReferenceError`, `EvalError`), recognised by their
  declarations in TypeScript's libs, as values and types (`Error | null`
  too): `new K(message)`, `K(message)`, `.message`, `.name`, `.stack`,
  `.cause`, `.toString()`, `String()`, templates, printing and
  `JSON.stringify`;
- `unknown`, which a catch binds, as a type everywhere (an optional
  property or parameter, and an `unknown[]`, which reads undefined past its
  end), narrowed by `instanceof` a kind, `typeof v === "tag"` (and `!==`,
  `==`, `!=`), `===` and `== null`, and truthiness, tested by `??` and
  `??=`, and converted, printed, joined and serialised as what it holds;
  since step 7, reached by an optional chain, and filling an unknown's
  field by a shorthand;
- since step 7, `typeof v === "tag"` of any value holding only data, a maybe
  too, tested on it boxed, as an unknown holds it;
- `e?.message` and the rest through an `Error | null`, and `String()` and
  templates of one;
- a function returning `never`, which is void, and `return fail()` of one;
- since step 6, `console.info` and `console.debug`, which write where
  `console.log` does, and `console.error` and `console.warn`, which write
  to stderr, each printing as `console.log` prints.

Refused by name: throwing a function, a promise or a host value, or
anything holding one (a catch would print it); a destructured catch
binding, and one typed `any`; `any` itself; Error's options (a cause); a
message that may be undefined; `instanceof` anything but an Error kind, and
on anything but an unknown, an Error or a maybe of one; `typeof` of a
function, a promise or a host value, or compared with anything but a string
literal; `in`, destructuring or a read on an unknown narrowed to an object,
and an unknown narrowed to an array; a function, a promise or a host value
as an unknown; `JSON.stringify` of a
bare unknown, which may be undefined; a callback returning nothing where
`() => unknown` is wanted; `console.log` with an unknown first among
several arguments; an array of another type where an `unknown[]` is wanted;
`||` and `&&` on an unknown as a value, which TypeScript types `{} | …`;
`typeof` as a value; assigning an Error's `message` or `name`; a call
returning never as the default of `??` or a branch of `?:`; and a request
handler or a spawned function using an unknown created outside it, which
may hold an object that can change.

Refused by name: other unions (of objects since S2 step 4 and mixed ones
since step 6b, below), a type
that is only null or undefined, `??=` as a
value, `||=` and `&&=` (truthiness, step 7), `delete` as a value or of
anything but an object's property, `in` with a key not written as a string
or not one of the object's properties, `join` and `sort` over maybes, a `filter` that narrows its elements' type, `===` on maybes of functions (a name that may hold a function
is called since S2 step 8, below),
`JSON.stringify` of a value that may be undefined or with a space that may
be, and a request handler reading a const maybe of a function.

Since S2 step 1 (`lower/dict.go`, `backend/runtime/dict.go`), dictionaries:
- `Record<string, V>`, `Record<number, V>` and an index signature
  `{ [k: string]: V }` or `{ [k: number]: V }`, of any V the subset holds,
  other dictionaries included, and `Readonly<…>` of one. All are one type, a
  dictionary of V. `Record<"a" | "b", V>` is still the shape it expands to.
- a literal in a dictionary's slot, `{}` included, with names, strings,
  numbers and computed keys (`[k]: v`, and `["__proto__"]: v`, an own key);
  `{} as Record<string, V>`;
- `d[k]` and `d.name` read and written, with `++`, `--`, compound
  assignment and `??=`; `k in d`; `delete d[k]` as a statement. A number
  used as a key is the string JavaScript makes of it;
- keys kept in V8's order: integer-like ones ascending, then the rest as
  first written. `console.log` and `JSON.stringify` print one as Node does.
- **a read may always be undefined.** Typed `V | undefined`
  (`noUncheckedIndexedAccess`, or an optional or maybe V), it is M5's maybe.
  Typed V, it is still Node's wherever the program tests it:
  `=== undefined`, truthiness, `??`, `?.`, `||`, a template's `${}`,
  `console.log`, a slot typed `V | undefined`, and a `const v = d[k]` with no
  annotation, which holds the maybe so that testing `v` works as in Node. A
  member read or called on a missing value throws Node's TypeError. Used as
  a V anywhere else, a missing key stops the program, saying so (the
  accepted differences).
- since step 2 (`lower/objectlist.go`): `Object.keys(o)` of a dictionary
  or an object, `Object.values(d)` and `Object.hasOwn(d, k)` of a
  dictionary, each list a new array in the order Node lists it; and
  `for (const [k, v] of Object.entries(d))`, with `[k]` and `[, v]`, over
  a snapshot of the entries, as Node's is, so the body may write `d`;
- since step 2: a checked cast into a dictionary, `JSON.parse(s) as
  Record<string, T>` or a typed slot, and a dictionary inside any type a
  cast decodes. Every value is checked against T, the keys are kept in
  V8's order, and `__proto__` is a key like any other, as JSON.parse
  makes it.
- the race rule: a dictionary is an object. A handler shares one only when
  it is frozen, a const typed `Readonly<Record<…>>` (or a `readonly` index
  signature) down to its values and built from literals; and a readonly
  dictionary can't fill a mutable slot.

Refused by name: named properties beside an index signature, two index
signatures, a symbol or template-pattern key type, a dictionary type that
holds itself, `__proto__: v` in a dictionary's literal (a spread into one
lowers since S2 step 6, below), `d.toString` and every object's other
members read by dot, and `join` over dictionaries (`d[k](x)` is a call
since S2 step 6). Of Object's statics: `Object.values`,
`entries` and `hasOwn` of an object that isn't a dictionary, and every
other static (`assign`, `freeze`, …).

Since S2 step 3 (`lower/tuple.go`, `backend/runtime/tuple.go`), tuples and
array destructuring:
- a tuple type, `[string, number]`, `readonly` or not, of any types the
  subset holds, other tuples included. A tuple whose elements share a type,
  `[number, number]`, is the array of them in every respect. One of
  differing types is made by an array literal in its slot, read by a
  literal index (`t[0]`), has its `length`, and prints and serialises as
  the array Node has;
- `as const` on an array literal, alone or inside an object's, typing it as
  the tuple its elements are, and `satisfies` a tuple type;
- array patterns, `const [a, b = d, , ...rest] = xs`, and `let`: in a
  declaration, a parameter, a `for…of` loop's variable and a callback's
  parameter (`pairs.map(([k, v]) => …)`), over an array or a tuple, nested
  in each other and in object patterns. A default applies where the
  element is undefined, and reads the names before it. An array's element
  is the read `xs[i]`, under that read's rule: past the end it is
  undefined where the name has a default or TypeScript types it so
  (`noUncheckedIndexedAccess`), and stops the program otherwise (the
  accepted differences);
- destructuring assignment to variables, `[a, b] = [b, a]`, with holes: the
  right side is built whole first, so it swaps;
- `Object.entries(d)` of a dictionary as a value, an array of fresh
  `[key, value]` pairs in V8's order, with a loop over it holding the entry
  whole, or destructuring it with a nested pattern or a default; and
  `Object.fromEntries(pairs)` of an array of such pairs, defining each key
  in order, so a later pair replaces an earlier one's value in its place;
- a checked cast into a tuple, `JSON.parse(s) as [string, number]`, and a
  tuple inside any type a cast decodes: an array of exactly its length,
  each element checked;
- the race rule: a tuple is an object. A handler shares one only when it is
  frozen: a const typed `readonly […]` down to its elements, or made `as
  const`; and a readonly tuple can't fill a mutable slot.

Refused by name: a tuple with an optional or a rest element, and an empty
one; of a tuple of differing types, a write to an element, an index that
isn't a literal, every array method, `for…of`, a rest element over it, a
spread or a hole in its literal, a template's `${t}` or `"" + t`, and
holding it in an `unknown`; destructuring a string; a default of another
type than the array's elements, past its literal's end (`const [a, b = 4]
= [o]`); a destructuring
assignment with a rest element, a default, or a target that isn't a
variable (`[xs[0], xs[1]] = …`); `Object.fromEntries` of anything but an
array of pairs with string keys. (`Promise.all` of promises of different
types held whole was refused until step 4.)

Since S2 step 4 (`lower/union.go`, `lower/switch.go`,
`backend/runtime/union.go`), unions of objects and `switch`:
- a union of object types, `Circle | Square`, of interfaces, aliases and
  object types written in place, with `null` or `undefined` beside them,
  in any slot: a variable, a parameter, a result, a property, an array's
  or a dictionary's element, and through `async` and `spawn`. A union may
  name itself (`type Tree = Leaf | { left: Tree; right: Tree }`). Members
  that differ only in their literal types, `{ kind: "a"; n: number } |
  { kind: "b"; n: number }`, are one shape, and the union is that shape;
- an object literal in a union's slot is the member TypeScript lets it be
  that declares every property it writes, and a value of a member, or of
  a union of some members, fills the union's slot;
- narrowing, wherever TypeScript's checker narrows: a tag compared with
  `===`, `!==` or a `switch`, a boolean tag's truthiness (`if (r.ok)`),
  `"key" in x`, a type guard (`x is Circle`), `=== undefined` on a maybe
  of one, and the `else` of each. A narrowed value is the same object: no
  copy, and `===` is identity;
- a property every member has, with one type, read with no narrowing
  (`shape.kind`), and `?.` on a maybe of a union;
- printing, `JSON.stringify`, and a checked cast, `JSON.parse(s) as
  Event` or a typed slot: of a **tagged** union, one with a property every
  member requires whose literal types tell the members apart. The cast
  reads the tag, checks the member it names, and throws a TypeError where
  the tag is missing or no member's (an accepted difference);
- `switch`, over any type `===` compares: `case`s tested in order, each
  expression evaluated only until one matches, `default` wherever it is
  written, fall-through, `break`, and `return`, `throw` and `continue`
  from inside one. The discriminant is evaluated once;
- `Promise.allSettled(ps)` of an array of promises of one type, or of a
  literal of them: every outcome in order, as the library's
  `PromiseSettledResult<T>`, narrowed by `status`. A rejection's `reason`
  is an `unknown` (the library says `any`), so `r.reason instanceof Error`
  narrows it;
- `Promise.all([pa, pb])` of promises of different types held whole,
  `const t = await Promise.all([…])`, as the tuple it is;
- the race rule: a union is its members. A handler shares one only when
  every member is frozen, and a readonly member can't fill a slot of a
  union whose member can be written.

Refused by name (a union with a primitive is a mixed union's, since step
6b, below): a property whose type
differs between members, read before narrowing; a value narrowed to
`never` (`const _: never = x`: throw an Error in its place); an object
literal that could be more than one member; a cast into a union with no
tag; `in` with a key no member declares; destructuring a union; `filter`
with a callback TypeScript infers as a type guard, narrowing `(A | B)[]`
to `B[]` (annotate the callback `: boolean`, and narrow each element
where it is used); a name declared in one `case` and used in another
(declare it before the `switch`); and `Promise.any`.

Since S2 step 5 (`lower/intersection.go`), intersections, brands and
casts between held types:
- an intersection of the program's own object types, `Named & Aged`, of
  interfaces, aliases and object types written in place, in any slot. It
  is the one object with the properties of all of them, the same shape as
  an object type declaring them, so a value of either fills the other's
  slot; a property two members declare has the intersection of their
  types; and an intersection over a union, `(Circle | Square) & { id:
  number }`, is the union of each member with the rest;
- a brand on a primitive, `type UserId = string & { readonly __brand:
  "UserId" }`, over `string`, `number` and `boolean`: its primitive, with
  every member the primitive has, made by a cast (`s as UserId`), which is
  erased, and usable wherever the primitive is. It prints, compares and
  serialises as the primitive, and a checked cast of JSON decodes it as one;
- `x as T` where x's type is held (a cast from an `unknown` is S1's
  checked cast):
  - erased, as Node erases it, where the value can only be a T: the same
    shape under another name, a literal as its union of literals, a member
    as its union (`circle as Shape`), a T as `T | undefined`, a mutable
    value as its readonly type, and a primitive as its brand;
  - `x as T` that drops null or undefined is `x!`, and stops the program
    as `!` does where the value is empty (M5's accepted difference);
  - a union's value as one member, or as fewer members, `shape as Circle`,
    is **checked**: the same object where it is one, and a TypeError,
    `cast to Circle of a Square, which isn't one`, where it isn't (an
    accepted difference: Node carries on with the object it is);
- `satisfies` and `as const`, as before.

Refused by name: an intersection with a dictionary, an array, a tuple, a
function or any type that is no object (`bigint & { … }`); a read of a
brand's own property (`id.__brand`: no value has it); a cast between
differing shapes (`wide as Narrow`: an object has exactly the fields of
its type) or between unions neither of which holds the other; and a cast
that would name a readonly value as a mutable one, an object's property,
an array or a tuple: a cast is the one flow where TypeScript lets an
array's `readonly` go, and it would make a frozen const writable.

Since S2 step 6 (`lower/callvalue.go`, `lower/spreadvalue.go`), functions
in properties and object spread:
- a call of any function that is a value where the call is: a property's,
  `o.f(x)`, a dictionary's, `handlers[k](x)`, an element's, `fs[i](x)`, a
  call's result, `make()(x)`, and a function literal's, `((x) => x + 1)(1)`.
  The function is read before the arguments are evaluated, as in Node;
- a call of a function that may be missing, where TypeScript lets the
  program call it: a dictionary's read, an optional property narrowed or
  asserted. One that turns out null or undefined throws Node's TypeError
  once the arguments have run, `handlers[k] is not a function`, which a
  `try` catches; `o.f?.(x)` calls f where there is one, as a value or as a
  statement of a function that returns nothing;
- a method signature in the program's own type, `interface Svc { get(k:
  string): string }`, which is a property holding a function, and a method
  written in a literal, `{ get(k) { … } }`, which is that function;
- `JSON.stringify` of an object or a dictionary holding a function, which
  leaves the property out, and of an array holding one, which writes
  `null`, both as Node;
- a function literal filling a slot whose result its returned expressions
  take from context: `(p) => ({ status: 200, body: p })` where the result
  has an optional property the literal leaves out;
- a literal spreading a value, `{ ...a, x: 1, ...b }`, into a known shape:
  the properties in the order Node gives them, a key's place where it was
  first set and its value the last set; the source's own properties, so an
  optional one it lacks sets nothing; a source that is null or undefined
  spreads nothing; the source may be any expression, read once, and
  `...(c ? v : undefined)`, `...(v ?? w)` and conditional spreads of
  literals beside it;
- a literal spreading dictionaries of its own type, with entries around
  them, and an object's properties into a dictionary whose value type
  they have.

Refused by name: `this`, anywhere (nothing has a receiver until S5's
classes: name the object instead); a method of a type declared outside
the program, and a call of a library's member lowering has no code for; an
optional method in a literal; `JSON.stringify` of a function alone, and
`console.log` of a value holding one; a spread of a value with a property
the literal's type lacks (`{ ...p3 }` as a P: list the properties to
copy), since an object has exactly the properties of its type; a literal
whose spreads may leave a required property unset, where TypeScript knows
more than the types say; a spread of a union's value (narrow it first), of
`c && v` for a v that is no literal (write `...(c ? v : undefined)`), of an
array, of a dictionary into an object or into a dictionary of another
type, and one that would name a readonly value mutable. In a request
handler, a table of functions created outside it that isn't frozen (step
7, below), and a spread of a shared object that isn't frozen.

Since S2 step 6b (`lower/mixed.go`, `backend/emit_mixed.go`,
`backend/runtime/mixed.go`), mixed unions, a union whose members are of
different kinds:
- primitives together, `string | number`, `boolean | string`, and literals
  of different primitives, `"auto" | 0`; a primitive with one of the
  program's own objects, `string | Author`, an id or the document; with an
  array, `string | string[]`, an array of the union included, `T | T[]`;
  with a dictionary; and any of them with `null` and `undefined` too, an
  optional property and an optional parameter included;
- one that holds itself through an object's property, `interface Doc {
  author: string | Doc }`;
- a union TypeScript infers: a function's result where its returns differ,
  `x ?? "none"` with a default of another type, and an array literal of
  mixed elements, `[1, "a"]`, a `(string | number)[]`;
- narrowing wherever the checker narrows: `typeof x === "string"`,
  `"number"`, `"boolean"` and `"object"`, `==` and `!=` forms too,
  `Array.isArray(x)`, truthiness, `=== null`, `=== undefined` and `===` a
  literal, a `switch` over its literals, a type-guard function `v is
  string`, and `??`. Narrowed, the value is its member, with everything
  that member has;
- not narrowed: passing it on to a slot of the same union, of a wider one
  or of an `unknown`; returning it; `String(x)` and a template literal;
  `===` and `!==` with a value or another union; `console.log` and
  `JSON.stringify`, as Node prints and writes each member; a literal
  filling it, an object or array literal taking the one member it can be;
- a checked cast into one, and JSON's `any` in a slot of one: the value
  decides the member, a primitive the union holds as it is, an array
  decoded as its array member and an object as its object or dictionary,
  and anything else is the cast's TypeError (see the accepted
  differences). A cast of a member to its union, `"s" as string | number`,
  checks nothing; a cast of the union to one member, `v as string`, is
  checked;
- the race rule: a const of a union of primitives is shared with a handler
  as a primitive's is. One that may hold an object, an array or a
  dictionary is an object to the rule: shared only frozen, each such
  member readonly all the way down and the value built from literals.

Refused by name: a function among the members (it is called by what it
is); an Error, a promise, `Date`, `URL` and every other host value; a
tuple of differing types; an extension type (`string | i32`); an object
holding a function; a union that holds itself in an array or a
dictionary, JSON's own type, `type J = string | J[]`; a member's own
property or method on a value not narrowed, `x.length` of a `string |
string[]` (narrow it first, with `typeof` or `Array.isArray`); `+` with
a string and `Number()` (write a template literal, or narrow); a
literal that could be more than one member; a cast into a union with more
than one array, or more than one object or dictionary, which a value
doesn't tell apart; an array of one member where an array of the union
is wanted (`number[]` as `(string | number)[]`: an array holds values of
one type); `JSON.stringify`'s space as a `string | number` not narrowed;
a union with a string member first among `console.log`'s several
arguments (Node would treat a string as a format); and a `filter` that
narrows the array's elements.

Since S2 step 7 (`lower/frozenflow.go`, `lower/racetable.go`), the race
rule over S2's values (`docs/semantics.md`, "the handler race rule"):
- a request handler or a spawned function reads a frozen const of any S2
  kind: a dictionary (`Readonly<Record<string, V>>`), a tuple (`as const`
  or `readonly [A, B]`), a union of objects with readonly members, a mixed
  union, and loops over `Object.entries` of one, lists its keys, tests
  `in`, destructures it and spreads it into an object of its own;
- a frozen table of functions: a readonly dictionary, object, array or
  tuple holding functions written in its initialiser (arrow functions,
  function expressions, methods) or named there (a function declaration,
  a const bound to a function literal), nested to any depth, `as const`
  included. A handler calls through it, and is held to everything any
  function in it touches.

Refused by name: a dictionary, tuple, union or mixed union a handler
would share that isn't frozen, read or written; a table whose function
changes a `let` or uses an object that isn't frozen (the use of the
table is refused, naming what it reaches); a table holding a function
cakebear can't see into, one from a call, a parameter, a `let`, a
conditional or another table's property; an object type with a method
signature, `interface Svc { get(k: string): string }`, which isn't
readonly (write `readonly get: (k: string) => string`); and a readonly
value where a bare `unknown` is wanted, a variable, a parameter, a
result, an element, a `throw`, at any depth of the slot (give the slot
the value's type, or pass a copy).

Since S2 step 8, a function a name may hold, or nothing, is called by that
name wherever TypeScript lets the program call it:
- a dictionary's read kept in a const, `const h = table[k]`, which holds
  the read's undefined as any other dictionary's does, so `if (h)`, `h ===
  undefined`, `h ? h(x) : d` and `h?.(x)` test it as Node does;
- an optional parameter, `cb?: (x: number) => void`, an optional property
  read into a const, a call's result typed `F | undefined`, and a `let`;
  narrowed, asserted (`h!(x)`) or called with `?.`;
- one that turns out missing where the program asserted it throws Node's
  TypeError once the arguments have run, `h is not a function`.

Also since step 8: a literal checked by `satisfies` that fills no typed
slot keeps its own type, as TypeScript declares the const: `{ ar: … }
satisfies Record<string, T>` is a shape with the key `ar`, and `{ light,
dark } satisfies { light: string; dark?: string }` has a required `dark`.
Refused by name: a property read of a value a type predicate narrowed to
a shape it isn't held as (`a is A & { kind: "u" }` of an `A | null`).

In a request handler such a name must be the handler's own: one declared
outside it is refused, as any function value the race rule can't see
into is. A frozen table read inside the handler is the way.

Names TypeScript allows and Go doesn't are escaped (`backend/mangle.go`):
`$`, combining marks (an `é` written as `e` and U+0301), the joiners U+200C
and U+200D, and letter-numbers such as `Ⅻ`. A name holding any of them
becomes `ts_x_` and the name with `_` doubled, `$` as `_D`, and anything else
as `_u` and its hex code point, closed by `_`: `$count` is `ts_x__Dcount`.
The escape reads back to exactly one name, so two names never meet. Before,
each reached `go build` and failed there.

Not yet: mixed-type `+`, RegExp, `var`, loose equality, classes,
generics, imports from anything but `node:http` and the program's own
modules, `for…in`, `do…while`, bitwise operators, `**` (it waits
for `Math`, since Go's `math.Pow` differs from V8's in the last bit);
calling a library's member lowering has no code for (`Math.random()`); named function
expressions; rest parameters; overloaded or
generic function types; `===` or `console.log` on a function, a host value or
a promise; the standard library's other globals (`NaN`, `Math`,
`setInterval`, …), which lowering refuses by name because only TypeScript's
libs declare them. A program's own function of the same name is unaffected.

Not yet, from M2, each refused by name:
- an async `return p` of a promise inside a try (S1 step 4);
- `.then`, `.catch`, `.finally` and `Promise.any` (`all`, `race`,
  `resolve` and `reject` since S1 step 4, `allSettled` since S2 step 4);
- an async executor;
- a string timer handler, extra timer arguments, or a missing delay;
- a request handler that reaches a promise declared outside it (the race
  rule, below).

**Host members** are recognised by where their symbol is declared, never by
name and never by the receiver's type. A user's own `createServer` or `end` is
an ordinary function, and a member a program adds to `ServerResponse` through
module augmentation is refused: the receiver's type merges across files, but
the added member has nothing behind it at runtime. The tables in `lower/host.go`
must list exactly what `types/node-http.d.ts` declares, and a test fails when
they drift apart.

**Closures** lower to Go function literals, and Go closures capture by
reference exactly as JavaScript's do, so a captured `let` is read when the
closure runs. A literal takes the signature its slot expects rather than its
own: TypeScript accepts `() => 5` where `() => void` is wanted, and a callback
that declares fewer parameters than its type passes, but Go function types must
match exactly, so lowering pads the parameters and drops the returned value.
Each literal records what it captures and whether that binding is mutable,
which the handler race rule (M1 step 8) builds on.

**Evaluation order** (`backend/order.go`). JavaScript evaluates operands left
to right, reads included, so in `a + f()` with `f` changing `a`, `a` is read
first. Go orders an expression's calls but not its plain reads against them,
and gc reads after the calls: `a + f()` gave `f`'s new `a`, silently, until M3
closed. Now, in an expression with a call below its root, a read of a binding
that some code writes to (`ir.Ident.Stable` false) goes through a generated
identity function, `ts_read(a)`, and Go's left-to-right order of calls puts it
where JavaScript reads it. A binding nothing writes after its declaration
needs nothing, which keeps the generated Go readable. `TestEvaluationOrderMatchesNode`
holds eight such expressions to Node's output.

**Top-level variables** are declared at Go package level and assigned in `main`
at their place in the source, so top-level functions can use them and side
effects keep their order (a package-level initialiser would run before any of
`main`). One difference from JavaScript: reading one before its declaration has
run, from a function called earlier, gives Go's zero value where JavaScript
throws a `ReferenceError`.

**Modules** (M3, `backend/emit_program.go`) all go into one Go package. A Go
package per module fails: Go forbids the import cycles ES allows.
- Each module's top-level names are prefixed `ts_m<i>_`, with its index in
  `ir.Program.Modules`, which lowering sorts by file. That keeps two modules'
  `helper`s apart, and `ts_` is the namespace `mangle` keeps for itself, so a
  prefixed name never meets a local's. A program of one module has no
  prefixes, and its Go is what it always was.
- Each module but the entry has its top-level code in `ts_m<i>_init`. `main`
  calls them in `ir.Program.EvaluationOrder`, then runs the entry's own:
  depth first from the entry, each module after what it imports or
  re-exports from, in source order (its module requests, M7 R8), with a
  module already on the way not entered again, which settles a cycle. That
  is an ES module graph's order, checked against Node 24.18.
- An import evaluates its module whether or not what it names is used, as
  under Node, and so does `import { type T }`, whose every name says `type`:
  Node strips it to `import {} from`, a module request (M7 R7). `import type`
  and `export type { … } from` are erased and bring in nothing, and so is an
  import or export naming types without `type`, as in TypeScript's emit
  (Node refuses one: a type has no export to bind). A module that only types
  reach never runs.
- Reading another module's binding across a cycle, before that module has
  run, gives Go's zero value where JavaScript throws a `ReferenceError`. It's
  the same difference as for a top-level variable read early.
