# cakebear

A compiler that takes **TypeScript** and produces a **single native binary**.

```console
$ cat main.ts
function add(a: number, b: number): number {
  return a + b;
}
const x: number = add(2, 3);
console.log(x);

$ cakec build main.ts
cakec: main.ts type-checks clean
cakec: built main

$ ./main
5
```

No Node, no V8, no bundler. The output is a statically linked executable.

> **Status: early.** The compiler type-checks all of TypeScript but can only
> *lower* a small subset of it — see [The language subset](#the-language-subset).
> Anything outside that subset is refused with a diagnostic naming the
> construct, not miscompiled.

## Why

TypeScript is one of the easiest mainstream languages to pick up and one of the
most widely known. Go and Rust offer dramatically better runtime performance and
a far simpler deployment story: one binary, no runtime install. cakebear aims to
give TypeScript developers that deployment and performance story without asking
them to learn a second language first.

If that lowers the barrier for people entering the field without a systems
background, the project has done its job.

## How it works

cakebear is a **fork of [Microsoft's Go TypeScript compiler][tsc]**, the
`tsc/` directory of microsoft/TypeScript (formerly microsoft/typescript-go). The
scanner, parser, binder and type checker are
theirs — a complete, conformance-tested implementation of a type system that
would otherwise take years to write. Where upstream emits JavaScript, cakebear
lowers to Go source and invokes the Go toolchain:

```
source (.ts)
  → scanner → parser → binder → checker     upstream
  → ir                                      lowered, backend-agnostic
  → backend  → Go source → `go build`       native binary
```

Emitting Go rather than machine code is a deliberate trade. It hands the project
a production-hardened garbage collector, an M:N scheduler ready for
`async`/`await`, static linking and cross-compilation on day one — and caps
performance at roughly Go's rather than beating it. The IR is kept
backend-agnostic so a native backend can replace the emitter later without the
frontend noticing.

Type checking inherits upstream's parallelism: a goroutine per file for parsing,
and a pool of checkers (`--checkers`, default 4) over a shared immutable AST.

[tsc]: https://github.com/microsoft/TypeScript/tree/main/tsc

## Usage

```console
cakec build main.ts                  # type-check, compile, link
cakec build --check main.ts          # type-check only
cakec build --emit-go main.ts        # also write the generated Go
cakec build --target linux/amd64 main.ts
cakec build --checkers 8 --files-from list.txt
cakec build                          # the project in the nearest tsconfig.json
cakec build -p app/                  # the project in app/tsconfig.json
cakec build --help                   # cakebear's flags
cakec -p .                           # anything but `cakec build` is tsc, unchanged
```

Building requires the Go toolchain on `PATH`; cakebear shells out to it.

### `cakec` is `tsc`

Anything but `cakec build` is upstream's `tsc`, unchanged: every flag,
`tsconfig.json`, `--watch`, `--build` and the rest. A test holds the two
byte for byte over sample projects: output, exit codes and every file
written. So `cakec --help` and `cakec --version` are `tsc`'s, and cakebear's
own are `cakec build --help` and `cakec build --version`. Mind the dash:
`cakec build` makes a native binary, while `cakec --build` (or `-b`) is
TypeScript's build of project references.

`cakec --lsp --stdio` is TypeScript's language server, with cakebear's own
names (`spawn`, `i32`, `node:http`) known in every project, so an editor that
runs it stops reporting them as unknown.

### Projects

A project build uses the `tsconfig.json`'s files and compiler options. The
module the binary runs goes in a top-level `"cakebear"` block, which `tsc`
ignores. Paths in it are relative to the config, and `output` defaults to
`main`'s basename:

```jsonc
{
  "compilerOptions": { "strict": true },
  "include": ["src"],
  "cakebear": { "main": "src/server.ts", "output": "bin/server" }
}
```

The program is `main` and every module it imports or re-exports from,
compiled into one binary. A module is reached by any specifier TypeScript
resolves to the program's own source: a relative path, a tsconfig `paths`
alias such as `@/…`, package.json `imports`, or a workspace package linked
through `node_modules`. Each module's top-level code runs in the order Node
runs an ES module graph, cycles included.
[`examples/http-project`](examples/http-project) is a server in three
modules. Its imports name their `.ts` files, so Node runs the same sources:

```console
$ cakec build -p examples/http-project && examples/http-project/bin/server
$ node examples/http-project/src/main.ts      # the same server, under Node
```

With a `"cakebear"` block, `cakec` in `tsc` mode (`cakec -p .`, `--watch`,
`--build`) knows cakebear's own names too. On a project without one, it is
exactly `tsc`.

## Types cakebear adds

TypeScript's `number` is a float64, so integer-heavy code pays for it. cakebear
adds machine-width numeric types, plus a validated `base64`:

```ts
const small: i32 = i32(42);              // lowers to Go's int32
const big: i64 = i64(9007199254740991);  // int64, exact past 2^53
const sum: i32 = i32(small + small);     // int32 arithmetic, wrapping as `| 0` does
const half: number = small / i32(4);     // outside a conversion, a number's: 10.5
const enc: base64 = base64("Y2FrZWJlYXI=");

const bad: i32 = i32(3000000000);        // compile error: outside the range of i32
const nope: base64 = base64("!!!");      // compile error: not valid base64
```

These are branded types — an intersection of the primitive with a phantom
property — so TypeScript's own checker enforces them and cakebear needed no
change to the type checker to add them. Literal arguments are validated when the
program is compiled, which is the part a plain `number` or `string` could not do.

Per the project's own rule, any of these is retired the moment TypeScript ships
an equivalent.

## A server

```ts
import { createServer } from "node:http";

const server = createServer((req, res) => {
  res.setHeader("Content-Type", "text/plain");
  if (req.url === "/health") {
    res.end("ok\n");
  } else {
    res.end("hello from cakebear\n");
  }
});

server.listen(3000, () => {
  console.log("listening on http://localhost:3000");
});
```

`cakec build` turns this into one binary that serves HTTP, and the same file
runs unmodified under Node (it is
[`examples/http-hello/main.ts`](examples/http-hello/main.ts)). `node:http`'s
declarations ship with `cakec`, so there is no npm install and no
`@types/node`. They declare only what the runtime implements, so a missing API
such as `res.flushHeaders()` is a type error at the call site.

The difference from Node: every request runs on its own goroutine, genuinely in
parallel, so a CPU-heavy handler doesn't hold up the others. Eight requests to
a handler computing `fib(38)` take about 1.3× as long as one; under Node they
take about 7.7×, because its handlers share one thread.

Handlers can be `async`. Each request is its own *domain*: the awaits inside
one request run in exactly Node's order, while separate requests still run in
parallel. Eight requests to a handler that awaits a timer and then computes
`fib(38)` take about 1.2× as long as one; under Node they take about 7.2×.

```ts
createServer(async (req, res) => {
  await sleep(10); // a promise resolved by setTimeout
  res.end(`fib: ${fib(38)}\n`);
});
```

Because handlers overlap, one that changes shared state would be a data race.
`cakec` refuses it at compile time, including after an `await`:

```console
server.ts:10:3: cannot compile yet: this handler runs on many requests at once, so it can't change `hits`, which they all share
server.ts:11:3: cannot compile yet: this handler runs on many requests at once, so it can't call `bump()`, which changes `hits`, shared by them all
```

## A JSON API

[`examples/route-server`](examples/route-server) is a small JSON API in four
modules: a menu, query parsing, routes and the server. Every handler reads
one route table, declared once at the top level. An item may have a note, and
a sale price:

```ts
export interface Item {
  readonly id: number;
  readonly name: string;
  readonly price: number;
  readonly tags: readonly string[];
  readonly note?: string;
  readonly sale?: number | null;
}

export const items: readonly Item[] = [
  { id: 1, name: "Green tea", price: 4.5, tags: ["hot", "tea"], note: "loose leaf" },
  { id: 2, name: "Straße cake", price: 2.25, tags: ["sweet"], sale: 1.75 },
  // …
];
```

The API shows an item at its sale price, with the full one as `was`, and its
note only where it has one:

```ts
function summary(it: Item): Summary {
  const sale: number | null | undefined = it.sale;
  return {
    id: it.id,
    name: it.name,
    price: sale ?? it.price,
    ...(it.note ? { note: it.note } : {}),
    ...(sale != null && { was: it.price }),
  };
}
```

```console
$ cakec build -p examples/route-server && examples/route-server/bin/server
listening on http://localhost:3000
$ curl 'localhost:3000/items?tag=hot'
[{"id":1,"name":"Green tea","price":4.5,"note":"loose leaf"},{"id":4,"name":"Chai 😀","price":4}]
$ curl localhost:3000/items/2
{
  "id": 2,
  "name": "Straße cake",
  "price": 1.75,
  "was": 2.25
}
$ curl localhost:3000/menu
Green tea      $4.50 (loose leaf)
Straße cake    $1.75
…
```

What a request gets wrong is thrown, and `route` catches it at its top.
Without classes yet, an error's kind says what went wrong: a bad query is a
`RangeError` the program throws, or the `URIError` that `decodeURIComponent`
throws, and a missing item is a plain `Error`:

```ts
  try {
    return answer(url);
  } catch (e) {
    if (e instanceof RangeError || e instanceof URIError) {
      return json(400, JSON.stringify({ error: e.message }));
    }
    if (e instanceof Error && e.name === "Error") {
      return json(404, JSON.stringify({ error: e.message }));
    }
    throw e;
  }
```

```console
$ curl 'localhost:3000/items?limit=abc'
{"error":"limit must be a whole number, not \"abc\""}
$ curl 'localhost:3000/items?q=%E0'
{"error":"URI malformed"}
$ curl localhost:3000/items/9
{"error":"no item 9"}
```

The same sources run unmodified under Node, and answer every request the same
way, byte for byte: status, `Content-Type` and body
(`TestRouteServerServes`, 29 requests).

Requests run in parallel, so a handler may only read state nothing can
change. A `const` whose type is `readonly` all the way down, and which is built
from literals, qualifies: it is *frozen*. Make `items` a plain `Item[]` and
the build is refused, through the function the handler calls, with the fix:

```console
src/main.ts:30:24: cannot compile yet: this handler runs on many requests at once, so it can't call `route()`, which uses `items` in data.ts, an array created outside the handler, which isn't frozen: its type isn't readonly all the way down: an Item[] is mutable; write `readonly Item[]`
```

## A workspace

[`examples/workspace`](examples/workspace) is a server in a workspace: an app
in `app/`, and a package, `@example/forecast`, in `packages/`, linked into
`node_modules` as a package manager links a workspace. The app imports its
own modules through an `@/` alias, and the package through its name. The
package's barrel re-exports a frozen const and a default export:

```ts
// packages/forecast/src/index.ts
export * from "./days.ts";
export { default as describe } from "./describe.ts";

// app/main.ts
import { days, describe, type Day } from "@example/forecast";
import page from "@/page.ts";
```

```console
$ cakec build -p examples/workspace && examples/workspace/bin/server
listening on http://localhost:3000
$ curl localhost:3000/tue
Tue: rain & wind, 18° / 11°
$ curl localhost:3000/
<!doctype html>
<title>Three days</title>
<ul>
  <li><a href="/mon">Mon: sun, 21° / 12°</a></li>
…
```

Node reads no tsconfig, so it can't resolve `@/` by itself. The resolve hook
in [`cmd/cakec/testdata/paths-hook.mjs`](cmd/cakec/testdata/paths-hook.mjs)
maps it as TypeScript does, and leaves Node's output as it is:

```console
$ cd examples/workspace && node --import ../../cmd/cakec/testdata/paths-hook.mjs app/main.ts
```

Every module runs once, in the order Node runs them, however many specifiers
reach it. The race rule follows every re-export and alias to the declaration,
so a handler reaching a `let` through the barrel is refused as directly.

## Calling other services

[`examples/fanout-server`](examples/fanout-server) is a JSON API that answers
from other services. `/city/:id` asks an upstream for a city's forecast, its
alerts and its air quality at once, and `/compare?cities=a,b` asks for two to
five forecasts. Each call is a `URL` with headers, under one deadline for the
request:

```ts
// src/weather.ts
function get(u: URL, signal: AbortSignal): Promise<Response> {
  return fetch(u, { headers: { accept: "application/json", "x-api-key": apiKey }, signal: signal });
}

export async function forecast(city: string, days: number, signal: AbortSignal): Promise<Forecast | null> {
  const u = endpoint("/v1/forecast", city);
  u.searchParams.set("days", String(days));
  const r = await get(u, signal);
  if (r.status === 404) {
    return null;
  }
  if (!r.ok) {
    throw new Error(`the forecast for ${city} answered ${r.status}`);
  }
  const found: Forecast = await r.json();
  return found;
}

// src/routes.ts
const signal = AbortSignal.timeout(deadlineMs);
const [f, a, q] = await Promise.all([forecast(id, days, signal), alerts(id, signal), air(id, signal)]);
```

`await r.json()` into a `Forecast` is a checked cast: a body that doesn't fit
the type throws a `TypeError` naming where, such as `$.days[0].high is a
string, where the type Forecast wants a number`. Node erases the type and
carries on with whatever arrived. Keys the type doesn't name are kept, so the
reply passes the upstream's `station` on, as under Node.

The example brings its own upstream, a stub in `upstream/`, which cakebear
compiles too:

```console
$ cakec build -p examples/fanout-server/upstream && examples/fanout-server/upstream/bin/upstream &
$ cakec build -p examples/fanout-server && examples/fanout-server/bin/server
listening on http://localhost:3000
$ curl 'localhost:3000/compare?cities=oslo,lima,atlantis'
{"warmest":"Lima","cities":[{"city":"Oslo","high":4,"low":-2},{"city":"Lima","high":24,"low":19}],"unknown":["atlantis"]}
$ curl -i localhost:3000/city/glacier        # an upstream slower than the deadline
HTTP/1.1 504 Gateway Timeout
…
{"error":"the upstream took too long: The operation was aborted due to timeout"}
```

`PORT`, `UPSTREAM`, `API_KEY` and `DEADLINE_MS` set it up, read from
`process.env`. Node runs the same sources (`node src/main.ts`), and
cakebear's tests hold 27 replies to Node's, from a race-detector build too.

## Modelling data

[`examples/status-board`](examples/status-board) asks each of a company's
services how it is, all at once, and answers with what it found. It is
written with the types a server models its data in: lookup tables, tagged
unions, tuples.

```ts
// src/services.ts: a frozen table, which every request may read
export const services: Readonly<Record<string, Service>> = {
  auth: { path: "/svc/auth", owner: "identity", critical: true },
  billing: { path: "/svc/billing", owner: "payments", critical: true },
  // …
};

export type Status = Up | Degraded | Down; // told apart by `state`

export async function check(name: string, signal: AbortSignal): Promise<Status> {
  const r = await fetch(new URL(services[name].path, upstream), { headers: { accept: "application/json" }, signal: signal });
  if (!r.ok) {
    throw new Error(`${name} answered ${r.status}`);
  }
  const status: Status = await r.json(); // checked: `state` names the member
  return status;
}

// src/board.ts
const outcomes = await Promise.allSettled(names.map((name: string): Promise<Status> => check(name, signal)));
const counts: Record<string, number> = {};
// …
switch (outcome.status) {
  case "fulfilled": // … switch (outcome.value.state) { case "up": …
  case "rejected":
    return { name: name, state: "unknown", detail: why(outcome.reason) };
}
// …
counts[r.state] = (counts[r.state] ?? 0) + 1;
for (const [state, n] of Object.entries(counts)) {
  summary.push(`${n} ${state}`);
}
```

The routes are a table too, a readonly dictionary whose entries hold each
route's settings and the function that answers it. A handler may call
through it because the table is frozen and its functions are written in it,
so the race rule sees what each one touches.

```console
$ cakec build -p examples/status-board/upstream && examples/status-board/upstream/bin/upstream &
$ cakec build -p examples/status-board && examples/status-board/bin/server
listening on http://localhost:3000
$ curl 'localhost:3000/board?owner=growth'
{"overall":"up","summary":"1 unknown, 1 up","counts":{"unknown":1,"up":1},"slowest":["export",3],"services":[{"name":"mail","state":"unknown","detail":"mail answered 500"},{"state":"up","latencyMs":3,"version":"0.9.0-β","name":"export"}],"notes":["mail is unknown: mail answered 500","export is up (0.9.0-β, 3 ms)"]}
```

One service of the stub answers 500, one answers HTML, one takes longer than
the deadline, and the board still answers. Node runs the same sources, and
cakebear's tests hold 37 replies to Node's, from a race-detector build too.

## Parallel work: `spawn`

`spawn` is Go's `go` for TypeScript. It runs a function on its own goroutine,
in parallel with the caller, and returns a promise of its result. It is a
global, like `setTimeout`, so there is nothing to import:

```ts
const a: Promise<number> = spawn(() => fib(38));
const b: Promise<number> = spawn(() => fib(38));
console.log((await a) + (await b));
```

Four spawned `fib(38)` calls take about 1.1× as long as one. Node has no
equivalent short of worker threads. The spawned function is held to the same
rule as a request handler: it can't touch a `let`, a promise or a request from
outside it, so the two can't race. `spawn` is cakebear's, not TypeScript's, so
plain `tsc` reports it as an unknown name.

## The language subset

Supported today:
- `number`, `string`, `boolean` and the extension types above; `const` and
  `let`; function declarations with typed parameters and return; arithmetic
  (`%` included),
  comparisons, `===` and `!==`, `&&`, `||`, `!`, unary minus; `if`/`else`,
  `while`, `for (;;)`, `for…of`, `break` and `continue`; `++`, `--` and the
  compound assignments as statements; `interface` and `type` declarations;
- `console.log` of any number of values, printed as Node prints them; calls
  to a function by name, or to one a property or a dictionary holds; arrow functions and function expressions as values;
- **objects** of interfaces and object types with required properties, and
  **arrays**: literals, fields, `xs[i]`, `length`, `push`, `pop`, and `map`,
  `filter`, `join`, `includes`, `indexOf`, `slice`, `sort`, `some`, `every`,
  `forEach`, `reduce` and `findIndex`; shorthand properties and object
  destructuring; `JSON.stringify`, byte for byte as Node writes it; frozen
  consts a request handler may read;
- **strings**: template literals, `String()`, `toString()`, `toFixed()`,
  `length`, and the common methods (`includes`, `startsWith`, `split`,
  `slice`, `replace` with a string pattern, `toUpperCase`, `trim`, `padStart`,
  …), all counting in UTF-16 units as JavaScript does; `Number()`,
  `parseInt`, `parseFloat`, `isNaN` and the URI functions;
- **`null` and `undefined`**: `T | undefined` and `T | null` of any of the
  above, optional properties, `?:`, `??` and `??=`, optional chains, `!`,
  narrowing wherever the checker narrows, any value tested for truthiness,
  `||` and `&&` on values, conditional spread, `delete` and `in`, `find`,
  `at` and `pop()` as values, optional and default parameters, and unions of
  literals such as `"get" | "post"`;
- `import` from `node:http`, and the members its bundled declarations list;
  `async` functions and arrows, `await`, including at the top level of a
  module, `Promise<T>`, `new Promise((resolve, reject) => …)`, `setTimeout`
  / `clearTimeout`, and `spawn`;
- **errors**: `throw`, and `try`/`catch`/`finally` with every way out;
  `Error` and its built-in kinds (`TypeError`, `RangeError`, …) as values,
  printed and serialised as Node writes them; `unknown`, which a `catch`
  binds, narrowed by `instanceof`, `typeof`, `===` and truthiness; rejection
  through `async`, `await`, `reject` and `spawn`; the errors the runtime
  throws where Node throws, catchable, with Node's messages; an error nothing
  catches ending the program with Node's exit code and report; and
  `console.error`, `.warn`, `.info` and `.debug`;
- programs of several modules: named imports and exports of top-level
  functions and `const`s, renamed or not; re-exports (`export … from`,
  `export *`, re-exporting an import); default exports and imports; imports
  by any specifier TypeScript resolves to the program's own source (aliases,
  package.json `imports`, workspace links); `import { type T }` and the
  type-only forms; and import cycles;
- **talking to services**: `fetch` with a string or a `URL`, headers, a
  string or form body and `AbortSignal.timeout`; a Response's `status`, `ok`,
  `headers`, `text()` and `json()`; `Headers`; `JSON.parse`; a JSON value
  read as an `unknown` by narrowing, or cast into a type, checked (`as T`, or
  a typed slot); `Promise.all`, also as `const [a, b] = await
  Promise.all([…])`, `race`, `resolve` and `reject`; `URL` and
  `URLSearchParams`, on the URL Standard's parser; `process.env`, read-only;
  and a project with `@types/node`;
- **object types**: dictionaries (`Record<string, V>` and index
  signatures) with keys in V8's order, `Object.keys`, `values`, `entries`,
  `fromEntries` and `hasOwn`; tuples, `as const` and array destructuring;
  unions of objects narrowed by a tag, `in` or a type guard, and `switch`;
  mixed unions such as `string | number` and `string | string[]`, narrowed
  by `typeof` and `Array.isArray`; intersections of your own object types
  and brands on primitives; `as` and `satisfies` between types; a function
  in a property, a dictionary or an array, called through it, and method
  signatures; an object spread into a known shape; `Promise.allSettled`;
  JSON cast into any of them, checked; and frozen tables of them, functions
  included, which a request handler may read and call through.

Not yet: classes (an Error class of your own too), generics, `enum`, `this`,
RegExp, `Map` and `Set`, `any`, mixed-type `+` (a template literal does it),
`var`, `for…in`, loose equality but `== null`, imports from anything but
`node:http` and the program's own modules, `import * as` a module of your
own, exporting a `let`, a dynamic `import()`, rest parameters, bitwise
operators, `.then`, `.catch`, `.finally`, `Promise.any`, `AbortController`,
request and response bodies as bytes or streams, and the standard library's
other globals (`Math`, `Date`, `setInterval`, …).

Programs are compared against Node for behavioural equivalence, down to
`console.log(-0)` and `1e-7`, with one deliberate exception: request handlers
run in parallel, where Node runs them one at a time. Async code within one
request, or within the main program, keeps Node's order exactly. The compiler refuses
shared mutable state in a handler, so that difference cannot become a data
race. [`docs/semantics.md`](docs/semantics.md) lists the other accepted differences, such as log
lines interleaving across requests, response header names being
canonicalised, and a throw a handler doesn't catch ending only its own
request, where Node's server would crash.

## Contributing

The repository is 99% Microsoft's code. **Never modify an upstream `.go` file** —
every cakebear behaviour goes in a new file under a path listed in
[`scripts/owned-paths`](scripts/owned-paths), and CI enforces it. A fork's
maintenance cost is proportional to its diff against upstream, and upstream is
actively developed.

[`CLAUDE.md`](CLAUDE.md) is the working source of truth: architecture,
decisions, guardrails, and what phase the project is in. [`docs/`](docs/) holds
the language subset, the semantics decisions and each milestone's history.

## License

Apache-2.0, inherited from `microsoft/TypeScript`. See [`LICENSE`](LICENSE)
and [`NOTICE.txt`](NOTICE.txt).
