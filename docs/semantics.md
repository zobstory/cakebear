# Semantics decisions

Where TypeScript's runtime semantics and Go's disagree, what cakebear does,
the race rule, and the accepted differences from Node. Moved out of
`CLAUDE.md` on 2026-11-18, verbatim.


Recorded before the emitter was written, per the rule above. Emitting Go means
TypeScript's runtime semantics get expressed in Go's, and these are the three
places they disagree.

**1. Strings are UTF-8, with access mediated by the runtime.** JS strings are
UTF-16 code units (`"日本".length` is 2); Go strings are UTF-8 bytes
(`len("日本")` is 6). We keep Go's representation and route `.length`,
indexing and `slice` through runtime helpers that carry an ASCII fast path,
rather than paying UTF-16 conversion on every string. The overwhelming majority
of strings are ASCII, where the two agree exactly.

*Live in Phase 1:* only that string literals emit as Go string literals. The
helpers land with `.length`.

*Live since the M4 strings step:* the helpers (`backend/runtime/str*.go`),
with an ASCII fast path: 2% of wx-next's string literals hold anything else,
and that is mostly dashes, arrows and emoji. A lone surrogate is WTF-8, as the
scanner stores `"\uD800"`, and printing one writes U+FFFD, as Node's stdout
does. Comparison is in UTF-16 order, which differs from Go's byte order only
where a character outside the BMP meets one from U+E000 up: `"\uFFFF" < "😀"`
is false, as in JavaScript.

*Since M5 step 0:* appends are linear (M5 plan D13, `lower/append.go`,
`backend/emit_append.go`, `runtime/str_acc.go`). A Go string is immutable,
so `s += x` copied the whole string every time, where V8's ropes don't: a
10k-append page builder took 331 ms against Node's 0.8 ms.
- A string `let` of its own statement, or a parameter, that the program
  appends to (`s += x`, `s = s + …`, or a template starting with `${s}`)
  gets a `cakebearrt.StrAcc` beside it, `ts_acc_s`, in the same Go scope. A
  closure capturing s captures its accumulator too.
- An append writes in place while s is still the accumulator's newest
  string, and copies otherwise: another write to s, `s = ""` say, just
  leaves the accumulator behind.
- `s.length` on the binding reads its length from the accumulator while
  every byte so far is ASCII. Otherwise it scans, as `StrLength` does.
- The bytes of a string the accumulator handed out are never written again.
  So any prefix of it held elsewhere keeps its value, even a `const` copied
  from s and read by a spawn as s grows (`TestAppendedPrefixSharedWithASpawn`,
  under `-race`).
- It needs no atomics only because the race rule keeps a `let` in one
  domain. Shared-state tools would have to revisit it.
- A field (`o.f += x`), an element, a let in a `for` loop's first clause (a
  binding per iteration), a destructured one, and a prepend still copy. On
  wx-next that leaves 1 of 148 append sites
  (`spikes/m5-measure/reports/append_sites.md`).
- A chain of string `+` is one `StrConcat` of all its pieces, not one per
  `+`.

**2. Numbers are `float64`, printed by JS rules.** TS `number` is IEEE-754
double, so it lowers to Go `float64` directly. Bitwise operators will need
int32/uint32 coercion (`a | b` becomes `float64(int32(a) | int32(b))`), and
`>>>` the unsigned form; neither is in the subset yet.

*Live in Phase 1:* printing. `console.log(5)` must print `5`, not `5e+00` or
`5.000000`. Go's `%v` on a float64 is not JS's Number-to-String algorithm, so
the runtime implements it. This is why `console.log` is a runtime call rather
than a direct `fmt.Println`.

*Since M4 step 7:* arithmetic. Go evaluates an expression of constants
exactly, at compile time, so `0.1 + 0.2` emitted as is gives 0.3 and
`1e308 * 10` won't compile. Arithmetic on two literals passes one through the
identity function `ts_read`, which makes it a run-time float64 operation,
rounded as JavaScript rounds it (`backend/emit_const.go`).

*Since M5 step 0:* products. Go may fuse `a * b + c` into one multiply-add
that rounds once, where JavaScript rounds the product and then the sum, and
on arm64 it does. Every product was emitted bare from P4 on, so
`0.6764556596678251 * 0.4613862177205994 - 0.5085473976760264` printed
`-0.1964400794061956` where Node prints `-0.19644007940619557`. A product is
now emitted as `float64(a * b)`: an explicit conversion is the one thing the
Go spec says a fusion can't cross (`unfused`, `backend/emit_arith.go`).
`TestArithmeticMatchesNode` holds all four fusable forms to Node.

**3. `async`/`await` maps to goroutines: parallel across requests, in Node's
order within one.** JS async is concurrent but never parallel, so correct
TypeScript cannot race; goroutines can. We keep the goroutines, which is what
the M:N scheduler note always implied, and pretending to be one event loop for
the whole process would throw away most of the performance that justifies
compiling TypeScript at all.

*Amended for M2 (decided 2026-10-12).* The original wording, "genuinely in
parallel", is narrowed by **domains**: the main program is one, and each
request handler invocation is another. Every `async` call gets its own
goroutine, but within a domain only one runs at a time, handed a token in the
order Node's microtask and timer queues would run them. So async code inside
one request, or inside main, keeps Node's ordering exactly and cannot race with
itself, while separate requests still run in parallel. An `async` call runs
synchronously up to its first `await`, as in JavaScript. Fully free goroutines
were rejected because `sleep.ts`-style ordering would race. State machines on a
loop were rejected for now because they need a whole-IR transform: `await`
stays an IR expression (`ir.Await`), so they remain a possible backend-only
change later. The cost is roughly 224 ns per `await`, against Node's 32 ns.

This makes cakebear a language that differs from TypeScript at runtime. The
README's compatibility promise ("compared against Node for behavioural
equivalence") was amended in M1 to say so, and to point at the differences
listed below.

*Live since M1:* `node:http` request handlers, the first place cakebear
observably differs from Node: each request runs on its own goroutine, so a
CPU-heavy handler no longer holds up the others. The IR must not assume
single-threaded execution anywhere.

*Live since M2:* the domains. The runtime (`backend/runtime/domain.go`,
`promise.go`) gives each domain a microtask queue, a timer heap and a token.
Only the goroutine holding a domain's token touches that domain, so it needs
no lock.
- An async call (`cakebearrt.Async`) runs on its own goroutine, and its caller
  waits for the token to come back.
- `await` (`cakebearrt.Await`) hands the token back and resumes in the
  microtask the promise's settling queues.
- Main's loop (`Run`) runs in the order an ES module sees under Node: the
  microtasks, then queued callbacks such as `listen`'s, then timers. This was
  measured on Node 24.18; CommonJS puts the `listen` callback first.
- A request's domain is driven by its `net/http` goroutine until `res.end()`.
  Anything still pending then carries on on its own goroutine, and keeps the
  process alive, because Go finishes a response when its handler returns.
- With a top-level `await`, main's top-level code is itself an async body
  (`ts_module`). `RunModule` exits 13 if it never settles, as Node does.
- `spawn` (`backend/runtime/spawn.go`) starts a domain on a goroutine of its
  own. Its promise is the one promise another domain settles: the spawned
  domain posts the result to the caller's **inbox**, a mutex-guarded queue
  with a wake channel. That queue is the only part of a domain other
  goroutines touch. The caller's driver runs posted work as tasks, and counts
  outstanding spawns as pending work. A panic in a spawned function is
  re-raised in the caller.

Go has no goroutine-local storage, so every compiled function and function
value takes the domain it runs in as its first parameter (`ts_domain`), and
every call passes its own. `main` declares one only when its own code uses it.
`ts_domain` and `ts_co` can't collide with user identifiers: `mangle` produces
a `ts_` name only from a Go keyword or a name already starting with `ts_`.

**The handler race rule** (`lower/race.go`) is what keeps that safe. Correct
TypeScript relies on handlers never overlapping, so `hits = hits + 1` in a
handler is fine under Node and a data race here. Rather than add locks,
lowering refuses what could race, as `cannot compile yet`:

- a request handler may not touch a mutable binding declared outside it: a
  `let`, or an enclosing function's parameter. Reading is refused as well as
  writing, because the rest of the program can change the binding while
  handlers run;
- nor may it call, or pass on, a function that touches one, directly or through
  the functions it calls (a summary over the whole program's call graph,
  through imports, recursion included);
- a handler the rule cannot see into, such as a parameter or a call's result,
  is refused rather than trusted;
- so is using a function value it can't see into, a `const` holding what a
  call returned, say, called or passed on. A counter a factory returned
  compiled clean until this was added, and `go build -race` caught the race it
  ran: what the function touches lives in the factory, where no summary looks.
  A function declaration, or a `const` bound to an arrow function, is seen
  into and fine.

Reading a `const` is allowed only when it holds a primitive, an extension
type or a function: the rule's test is an allowlist (`shareableConst`), so a
`const` of any other kind counts as shared, and a kind added later is refused
until the rule names it. ⚠ **Carry-forward invariant:** a `const` object or
array is still mutable (`o.f = …`, `xs.push(…)`), so it must stay off that
list unless the rule learns to prove it unchanged. Frozen consts (M4 step 10,
below) are the one proof it has so far. Explicit shared-state tools (an atomic
counter type in `types/`, say) are how a later milestone widens it.

M4 holds objects to it (plan D10): a request handler or a spawned function
may use only the objects it creates itself, or that a function it calls
returns. One declared outside it, a `const` or a `let`, is refused, read or
written, directly or through what it calls: "use `home`, an object created
outside it; an object can be shared between requests only if it is frozen
(…), and this one isn't: property `path` isn't readonly. Freeze it, or
create it inside the handler, or in a function that returns a new one".

A **frozen** const is the exception (M4 plan D10b, `lower/frozen.go`): its
type is readonly all the way down, and its initialiser builds what it holds
from literals or other frozen consts, so nothing anywhere holds a mutable
reference to any of it. TypeScript refuses writes through it. TypeScript
does let a readonly property flow into a mutable one, though, which would
make such a reference, so lowering refuses that flow (`readonlyFlow`),
wherever a value fills a slot. A promise or a host value inside makes a
const not frozen: what it stands for can change. An unknown doesn't
either, since it may hold an object that can. An Error does, since it
never changes once made (M6 step 5).

S2's values are held to the same rule (S2 step 7, `lower/frozenflow.go`,
`lower/racetable.go`): a dictionary, a tuple, a union of objects and a
mixed union that may hold an object are each an object to it, shared only
frozen. Three things were added for them:
- **A table of functions can be frozen.** A const whose type is readonly
  all the way down may hold functions, where each is one the rule sees
  into: an arrow function, a function expression or a method written in
  the initialiser, or the name of a function declaration or of a const
  bound to a function literal. To the rule such a const is a callable
  whose body is its whole initialiser, so using it, calling through it or
  only reading it, counts as calling every function in it: "can't use
  `routes`, which changes `hits`, shared by them all". A function from a
  call, a parameter, a `let`, a conditional or another table's property is
  one it can't see into, and the const isn't frozen, saying which.
- **A readonly value can't be held as an unknown.** An unknown is cast
  back by what the value is, to any type that fits it, a mutable one
  included, so `const u: unknown = cfg.tags; (u as string[]).push("x")`
  would change a frozen const. A value whose type is readonly anywhere, a
  `ReadonlyArray`, a readonly tuple or dictionary, or an object with a
  readonly property at any depth, is refused where it would fill a bare
  unknown: a variable, a parameter, a result, an element, a property, a
  cast, a `throw` or a rejection, and at any depth of a slot, such as a
  function's result or an array's elements. Printing it, `JSON.stringify`
  of it and passing it to a library's `any` are no such slot. The cost is
  that a function of the program's own taking an `unknown` can't be given
  a readonly value: give the parameter the value's type, or pass a copy.
- **A mixed union's members are paired.** `readonlyFlow` holds each thing
  a mixed union may be to the member of its type on the other side, in a
  slot and in a cast between two unions, so a readonly member can't become
  a mutable one. And a const of a mixed union that may hold an object is
  frozen only when its initialiser is built from literals, as an object's
  is: step 6b counted one made by a call as frozen.

M2 hit this invariant first, with promises. A `Promise` settles, so it is
mutable state like any object. Lowering therefore refuses a handler that
reaches a promise declared outside it, such as a top-level
`const ready: Promise<void> = …` awaited in a handler, directly or through what
it calls. The runtime assumes a promise never leaves the domain that created
it, and panics if one does rather than race. A promise a handler creates
itself is its own.

`spawn` widened it again. A `const` holding a **host value** (a request, a
response, a server) is shared state too, because the runtime's host types
aren't goroutine-safe. That is refused for handlers as well: a handler
reaching an outer `const server` was a latent M1 race. A spawned function is
held to the same rule as a handler, with its caller in place of the other
requests, so the inbox is the only thing the two domains share. Use
`const url: string = req.url` to hand a spawn what it needs.

**Accepted differences from Node** (M1 plan D5, M2 plan D6). Each is deliberate. Anything
not listed here that behaves differently is a bug.

| Behaviour | Node | cakebear |
|---|---|---|
| A CPU-heavy request handler | blocks every other request | the others are still served (8 `fib(38)` requests: ~1.3× one, vs Node's ~7.7×) |
| `console.log` order across requests | one at a time, per event-loop turn | interleaved, nondeterministic (each line whole) |
| A handler returns without `res.end()` | the request hangs until it times out | an empty 200, plus a one-line warning on stderr |
| A throw nothing catches in a request handler, the program's own or one of node:http's (headers after they were sent, a bad status code, a header name that isn't a token, a header value with a character past U+00FF or a control), a rejection nothing handles in its domain (an async handler's, before or after an await), or a write after `end` (M6 D8) | the uncaught exception kills the server | only that request ends: its connection is dropped before `res.end()`, the response stands after it, the report goes to stderr as Node's would, and the server serves on |
| A header value with spaces at either end | sent as written | trimmed, as `net/http` writes every header |
| The headers a `fetch` sends (S1 plan D9) | the program's in its order and case, then Node's defaults, content-length last (R6) | the same names and values, in Go's order (sorted) and canonical case: header names are case-insensitive and order-free |
| The cause of a `fetch` failure other than a refused connection, a failed lookup or a redirect limit (D9) | Node's own error for each (a reset socket, a TLS failure, a timeout) | an Error in Go's words |
| `fetch` of `localhost` refused on every address (R10) | the cause is an AggregateError of each address's | the last address's error |
| A request line holding raw bytes from 0x80 up | a 400 | served: each such byte is one U+FFFD in `req.url` |
| Response header names | sent as written | canonicalised (`content-type` → `Content-Type`) |
| `writeHead` with a status from 100 to 199 | that status line as the whole response, with no body | an informational response with that status, then `200` with the body: net/http sends a 1xx only as informational |
| `req.url`, `req.method` | `string \| undefined` (`@types/node`) | `string`: a server request always has both |
| Reading a top-level variable before its declaration runs | `ReferenceError` | Go's zero value; for an object, a nil-pointer panic on its first field read |
| Reading a `let` declared with no value before it is assigned, from a closure called first (M5 step 8; TypeScript refuses it anywhere else) | `undefined` | Go's zero value, as above |
| Reading an imported binding across an import cycle, before its module has run | `ReferenceError` | Go's zero value |
| A specifier only TypeScript resolves: extensionless (`./lib`), `.js` naming a `.ts`, a directory, or a tsconfig `paths` alias (M7 plan D6) | fails to load the program: `ERR_MODULE_NOT_FOUND`, or `ERR_UNSUPPORTED_DIR_IMPORT` | runs the module TypeScript resolved, as a bundler does. cakebear's tests write `.ts` specifiers, and run aliases under Node with `cmd/cakec/testdata/paths-hook.mjs` |
| An import, export or re-export naming a type without `type`: `import { T } from`, `export { T }`, `export { T } from` (M7 plan D3; tsc says nothing without `isolatedModules` or `verbatimModuleSyntax`) | fails before running: `SyntaxError: The requested module './t.ts' does not provide an export named 'T'`, or `Export 'T' is not defined in module` | erased, as TypeScript's emit drops it, and the program runs |
| A top-level `await` in a module other than the entry | the modules importing it wait for it | refused at compile time (M3 plan D8) |
| Port already in use | `EADDRINUSE` crash, exit 1 | the same message, exit 1 |
| Ctrl-C / SIGTERM | exit 130 / 143 | exit 130 / 143, after flushing output |
| The listen callback and the first request | the callback runs first | the same: serving starts after the callback |
| Async ordering within one request, or within main | synchronous code, microtasks, then timers | identical, byte for byte (`ordering.ts`, 20 of 20 runs) |
| Async code in *different* requests after an `await` | interleaved on one thread | in parallel (8 requests that await then compute `fib(38)`: ~1.2× one, vs Node's ~7.2×) |
| `setTimeout`'s return value | a `Timeout` object | a `number`, as the DOM's declaration types it |
| A host with non-ASCII characters UTS 46 maps or refuses (S1 plan D6): a compatibility character (`ﬁ`, `Ⅻ`, `ⓐ`), a combining mark NFC would compose, a label mixing right-to-left and Latin, an `xn--` label that decodes to an invalid one | mapped, normalised or refused, as UTS 46 says | lowercased and punycoded as written: the runtime takes no Unicode tables from outside the standard library. Everyday IDNs (`exämple`, `münchen`, `пример.рф`, `日本語.jp`, fullwidth ASCII) match; 202 of the goldens' 664 deliberately hostile hosts differ |
| A URL setter whose result Ada, Node's parser, writes as an href that parses back to another URL (11 measured, `host = "b:99"` on `sc:/.//p`) | Ada's href | the URL Standard's |
| The cost of one `await` | ~32 ns | ~224 ns: a goroutine handoff |
| A throw, or a rejection nothing handles, in work that runs after the response (a timer set after `res.end()`) | the uncaught exception kills the process | reported on stderr as an uncaught throw is, and the process stays up; a Go panic there as `cakebear: after a response was sent: …` |
| A delay over 2^31−1 ms | 1 ms, plus a `TimeoutOverflowWarning` | 1 ms, without the warning |
| A top-level `await` that never settles | exit 13, with a warning naming the file, the line and the source line | exit 13, with a warning naming only the file |
| Top-level `await` in a file with no import or export | runs: Node detects the module syntax | TS1375, as from `tsc`: add `export {}` |
| `spawn(fn)` | no such global: `ReferenceError` (and TS2304 from `tsc`) | runs `fn` in parallel (4 spawned `fib(38)` calls: ~1.1× one); a shim `spawn = fn => Promise.resolve().then(fn)` runs the same program under Node, without the parallelism |
| Reading past an array's end, or a negative or fractional index, where the read is typed as the element (M4 D8; under `noUncheckedIndexedAccess`, or for an array of maybes, it is undefined, as in Node). An array pattern's name is that read, `const [a, b] = xs` past the end of `xs`, unless it has a default (S2 step 3) | `undefined` | a panic saying so: `cakebear: index 9 is out of range for an array of length 3 (Node reads undefined)`, exit 2. A string's `s[i]` typed `string` the same: `cakebear: index 5 is out of range for a string of length 2 (Node reads undefined)` |
| Writing past `length`, leaving a hole, or a negative or fractional index (D9) | a hole, or a property of that name | a panic saying so |
| Growing `length` (D9) | holes | a panic; shrinking is allowed |
| A callback that shrinks its array during `map`, `filter`, `forEach`, `some`, `every`, `reduce`, `findIndex`, `find` or `findLast` (D9) | skips the indices it removed (`findIndex`, `find` and `findLast` read them as `undefined`) | a panic saying so: `cakebear: the array shrank to 2 elements while forEach ran over 4 (Node skips the rest)` |
| A dictionary read by a key it doesn't have, where TypeScript types the read as the value and the program uses it as one: `const n: number = d[k] + 1`, an argument, a `let` (S2 D3; tested, defaulted, optionally chained, printed or held in an unannotated const it is `undefined`, as in Node, and a member read on it is Node's TypeError) | carries on with `undefined`: `NaN`, the text `undefined`, an empty reply | a panic naming the read: `cakebear: d[k] is undefined: the key isn't there, and the program uses the value as one that is (Node carries on with undefined)`, exit 2; in a request handler it ends that request alone |
| A spread of an object whose optional property is there holding `undefined`, into a literal whose type requires it: `const q: { port: number } = { port: 80, ...o }` with `o.port` set to `undefined` (S2 step 6, D10) | copies the `undefined`: `q.port` is `undefined` where the type says number | a panic naming the read: `cakebear: o.port is undefined where TypeScript had narrowed it to a value (Node carries on with undefined)`, exit 2. A property the source lacks sets nothing, as in Node |
| A spread of a dictionary's read by a key it doesn't have, `{ ...d[k] }`, where TypeScript types the read as the value (S2 step 6) | spreads nothing: `{}` | the missing-key panic above, at the spread. A source typed as possibly undefined spreads nothing, as in Node |
| A spread of an object a checked cast of JSON made, which keeps the keys its type doesn't name (S1 D4) | copies those keys too | copies the properties the type names: a spread builds an object of the literal's type, which has exactly its properties |
| The callee named by `… is not a function`, for a function read by a template or a conditional key, ``o[`${k}`](x)``, `o[c ? "a" : "b"](x)` (S2 step 6, D9) | V8's own text, `o[k]` for the template and `o[(intermediate value)(intermediate value)(intermediate value)]` for the conditional | `o[(intermediate value)]`. Names, dots, string and number keys, calls and operators are as V8 writes them |
| A dictionary of functions read by a missing key into a const, `const h = fns[k]` | `h` is `undefined`, and `h(x)` throws `TypeError: h is not a function` | the same panic, at the declaration: a function is called by its name, so the const holds one |
| A dictionary read by a name every object inherits that isn't its own key: `d["toString"]`, `d["constructor"]`, `d["__proto__"]` with the key computed | Object.prototype's member, a function or an object where the type says V | a panic saying so: `cakebear: toString is what every object inherits from Object.prototype, which a dictionary's value can't hold`. `k in d` is true for them and `d["__proto__"] = v` does nothing, both as in Node |
| The calls `sort`'s comparator gets | V8's TimSort pairs | a Go stable sort's: the same result for any consistent comparator, but a comparator that logs or counts sees other calls (`[3, 1, 2]`: Node calls it 4 times, cakebear 3) |
| A `spawn`'s object or array result, or what it rejects with, while the spawned domain may still run: a timer, a microtask queued or a call parked (D11, M6 D10) | the same object | a copy, aliasing and cycles kept, so the spawn's leftover work can't change it in parallel |
| A checked cast, `u as T`, or JSON.parse's or res.json()'s `any` in a slot of type T, whose value doesn't fit T (S1 plan D4) | carries on with the value, whatever it is | a TypeError thrown at the cast, naming the path: `$.items[0].id is a string, where the type Page wants a number`. A tuple wants an array of exactly its length: `$ is an array of length 1, where the type [string, number] wants an array of length 2`. A tagged union wants its tag: `$.type is 'tap', where the type Event wants 'click' or 'key'` (S2 step 4). A mixed union wants one of its members, decided by what the value is: `$.id is a boolean, where the type P wants a number or a string` (S2 step 6b) |
| A cast of a mixed union's value to one member, `v as string` where v is a `string \| number` holding a number (S2 step 6b) | carries on with the number: the cast is erased | a TypeError thrown at the cast: `$ is a number, where the type string wants a string`. A cast of a member to its union checks nothing |
| `"k" in x` of a union's value that a checked cast decoded, where the data has the key `k` beyond what its own member declares (S2 step 4) | `true`: the object has the key | `false`: `in` over a union asks which member the object is, and the tag said which. The key is kept, and prints |
| A type guard that returns true for a value that isn't what it says, `function isCat(p: Cat \| Dog): p is Cat`, and the value then used as one (S2 step 4) | carries on with the object it is: a missing property reads `undefined` | a panic at the use: `cakebear: p is not the Cat TypeScript had narrowed it to: a type guard said it is one (Node carries on with the object it is)`, exit 2 |
| The program's own cast of a union's value to a member it isn't, `shape as Circle` of a Square, or to fewer members (S2 step 5, plan D11) | erases the cast and carries on with the object it is: a missing property reads `undefined` | a TypeError thrown at the cast, which a program can catch: `cast to Circle of a Square, which isn't one`. Where the value is one, it is the same object |
| A value TypeScript narrowed, used after something emptied it, such as a call between the check and the use (M5 D4) | carries on with `undefined` or `null` (`box.n + 1` is `NaN`) | a panic naming the value: `cakebear: box.n is undefined where TypeScript had narrowed it to a value (Node carries on with undefined)`, exit 2. A mixed union narrowed by `typeof` and then changed says what it is: `cakebear: v is a string where TypeScript had narrowed it to a number (Node carries on with it)` (S2 step 6b) |
| A write to a property of a value that is null or undefined, `u!.p = f()` | runs `f()`, then throws | throws Node's TypeError before `f()` runs (M5 step 4) |
| `x!` on a value that is null or undefined, used as a value (M5 step 4), and `x as T` dropping null or undefined, which is `x!` (S2 step 5) | carries on with it | a panic: `cakebear: m is undefined, though a ! asserted it isn't (Node carries on with undefined)`, exit 2. Reading, writing, deleting or iterating it, or `in`, throws the TypeError Node throws (M6 D9) |
| `xs![i]` read or written with `xs` null or undefined and `i` not a literal (M5 step 6) | evaluates `i`, then throws `Cannot read properties of undefined (reading '3')` | throws before `i` is evaluated, the same TypeError with `(reading an index)` |
| `i32(a / b)` or `i32(a % b)` with `b` zero, and the same for the other integer types | no such conversion; the shim `i32 = x => x \| 0` gives 0 | a panic saying so: `cakebear: i32(a / b) with b zero: as a number it is Infinity, or NaN for 0 / 0, which i32 can't hold`, exit 2 |
| An Error's stack (M6 D4) | `Name: message`, then V8's frames | `Name: message` alone: no frames are kept, so `console.log(err)` prints `[Error: m]`, as Node prints under `--stack-trace-limit=0` |
| The report of an uncaught throw (M6 D6) | ends `Node.js v24.18.0`; names the file as it runs, by its bare path for a file with no import or export, which it runs as CommonJS; prints the error with its frames; advises `node --trace-uncaught` for a non-Error; points into its own code (`node:internal/…`) for node:http's errors and fetch's rejections (S1), and at an ES module's top level for a non-Error, for an error a builtin throws, and for an Error whose stack was read before the throw | ends `cakebear <version>`; names the source's path at build time, always as a `file://` URL; prints the error with none (above); gives no advice; points at the program's throw, its call or the Error's creation, the caret where V8 would record it. A string made too long by `+`, a pad or a replace has no source excerpt |
| A recursion that never ends (M6 D3) | a `RangeError: Maximum call stack size exceeded` a try can catch | Go's `fatal error: stack overflow`, past every catch, exit 2 |
| The report of a rejection nothing handles whose reason isn't an Error (R13) | `node:internal/process/promises:392` and its line, then `UnhandledPromiseRejection: …` with Node's frames and a `code` block | the same error as Node prints it under `--stack-trace-limit=0`, `[UnhandledPromiseRejection: …] { code: 'ERR_UNHANDLED_REJECTION' }`, after the excerpt of the throw that rejected the promise; none for `reject(v)` |
| A failure nothing catches in a spawned function's own work, its timer's throw or a rejection nothing there handles, from a request's spawn or after the spawn's result (M6 D7) | under the shim, an uncaught exception: the process dies | before the result, uncaught in the caller: a request's spawn ends only that request (D8), and main's ends main as Node's does. After the result, reported on stderr, and it ends the program only when main spawned it |
| A spawn's promise rejected before anything awaits it | under the shim fn runs in the first microtask, so the rejection comes in the first drain, and is unhandled unless awaited in it | it comes when the spawned function fails, in parallel, and is unhandled only if nothing awaits it by then: `const p = spawn(f); await sleep(10); await p` may catch what Node dies of |

Not observable to the M1 programs and not yet compared: keep-alive timeouts,
the `Connection: keep-alive` and `Keep-Alive: timeout=5` Node sends over
HTTP/1.1, where net/http leaves them implicit, and the `Date` header. Add a
row when one matters. A response's framing, and whether its connection is
kept, are Node's since the serving perf step, before M7
(`TestResponseFramingMatchesNode`, 28 cases, and `TestConnectionsMatchNode`,
48):
- `res.end(body)` before `writeHead` has a `Content-Length`, a response
  after it is chunked, and a HEAD, a 204 and a 304 have neither;
- HTTP/1.0 has no chunks, so there a body the program gave no length runs
  to the connection's end, which closes: Node keeps an HTTP/1.0 connection
  only for a length the program set and a request asking for it.

Related: because `number` is `float64`, integer-heavy TypeScript will run
slower than equivalent Go. The refined numeric types (`i32`, `u64`) lowering
straight to Go's are the escape hatch, which makes them a performance feature
rather than an ergonomic one.
