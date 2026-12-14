# Milestone history

How each finished milestone was built, step by step: what each step lowers,
the tests that hold it, the bugs it found and the measurements taken. It was
moved out of `CLAUDE.md`'s "Current phase" on 2026-11-18, verbatim, newest
first. Nothing here is loaded into a session by default: read the milestone
you are touching. What the compiler supports today is in
[`language-subset.md`](language-subset.md), and how it runs in
[`semantics.md`](semantics.md); "the language subset", "the accepted
differences" and "the type extensions" in the text below are those files and
`CLAUDE.md`'s section. Plans and spikes named by `~/Desktop/cakebear/` paths
are zob's, outside the repository.

## S2, object types (2026-12-13 to 2026-12-14)

S2's scope is in `CLAUDE.md`, "Current phase".

Step 1, dictionaries, is done (S2 plan D2, D3, D5):
- **The type.** `Record<string, V>`, `Record<number, V>` and an index
  signature are `ir.KindDict` of V (`ir/dict.go`), whatever alias names
  them; `Record<"a" | "b", V>` stays the shape the checker expands it to. A
  dictionary is a reference, `*cakebearrt.Dict[V]` in Go.
- **The value** (`backend/runtime/dict.go`) keeps its keys in V8's order:
  integer-like keys ascending, in a map with a sorted list rebuilt when a
  listing finds it stale, then the other keys as first written, in a slice
  scanned up to 8 entries and mapped past that. A deleted key leaves a
  tombstone, dropped once they outnumber what is left. `TestDict*` replays
  400 scripts of set, overwrite, delete and re-add that Node 24.18 ran
  (`testdata/gen-dict-goldens.mjs` writes `dict-goldens.jsonl`): 21,566
  operations, every listing, read, `in` and print the same.
- **Reads, writes and the rest** (`lower/dict.go`, `backend/emit_dict.go`):
  literals with names, strings, numbers and computed keys; `d[k]` and
  `d.name` read and written, with `++`, `--`, compound assignment and
  `??=`; `k in d`; `delete`. JavaScript evaluates a key before `in`'s
  right operand, so `k() in d()` is emitted through a function literal when
  either holds a call.
- **A missing key (D3 b).** A read's IR type is always `V | undefined`.
  Where the checker types it V, lowering wraps it in an `ir.Unwrap` marked
  `Missing`, and every form that tests a value peels a non-asserted Unwrap
  to see the maybe under it (`tested`, in `toBoolean`, `??`, `?.`, `||`
  and `&&`, comparisons with null and undefined, a template's `${}`,
  console.log's arguments, and a flow into a maybe's slot). An unannotated
  `const v = d[k]` is stored as the maybe, decided from its declaration
  alone (`heldMissing`), and each read of `v` is marked Missing in turn, so
  `if (v !== undefined)` and `v ?? 0` are Node's with no annotation. Used
  as a V, a Missing unwrap is `Maybe.Found`, a panic naming the read; as a
  receiver it is M5's TypeError, Node's own.
  - Peeling any non-asserted Unwrap, not only a Missing one, also fixed a
    narrowing TypeScript does by assignment: `let seen: string | undefined
    = d[k]; console.log(seen)` panicked, since the checker types that read
    of `seen` as string.
  - A const of a dictionary of functions is not held as a maybe: a function
    is called by its name, and a maybe has none. So `const h = fns[k]`
    stops the program at the declaration for a missing key, where Node
    throws at the call (an accepted difference). `fns[k](x)` is refused, as
    any call that isn't by name is, until step 6.
- **Object.prototype's names.** `"toString" in d` is true and
  `d["__proto__"] = v` does nothing, as in Node. A read by an inherited
  name the dictionary doesn't own panics, since Node gives a function no V
  holds; `d.toString` by dot is refused at compile time. The message
  points at `Object.hasOwn`, which isn't lowered yet.
- **The race rule (D5)** treats a dictionary as an object: `deepReadonly`
  asks the index signature whether it is readonly, so a handler shares
  only a frozen `Readonly<Record<…>>` const, and `readonlyFlow` refuses a
  readonly dictionary where a mutable one is wanted.
- **Tests.** `TestDictionariesMatchNode` runs four programs from
  `cmd/cakec/testdata/dict/` against what Node printed for each;
  `TestDictionaryMissingKeyUsedAsAValue` holds the three panics, the
  TypeError's report and the exit codes; `TestDictionariesInHandlersUnderRace`
  serves 200 requests, 8 at a time, from a race build, with a request that
  uses a missing key ending alone; `TestDictionaryRefusals` in `lower/` and
  in `cmd/cakec/` hold the refusals. Ten mutations, one per run, each
  turned its own assertion red: a read never marked Missing, `tested` not
  peeling, a const never held as a maybe, an inherited member allowed by
  dot, `__proto__` allowed in a literal, `Found` not panicking, a Missing
  unwrap emitted as `Must`, `__proto__` written as a key, a mutable
  dictionary passing as frozen, and a readonly one flowing into a mutable
  slot.
- Not in step 1: `Object.keys` and its kin, JSON cast into a dictionary,
  and `Object.hasOwn` (step 2, below); a spread of or into a dictionary
  (step 6);
  `o[k]` on a shape by a key of a literal union (D18). The runtime builds
  a small dictionary at 2 to 4 times Node's cost in the spike, reads level;
  a size hint from the literal is passed, and unmeasured.

Step 2, listing a dictionary and JSON into one, is done (D4, D15, D18):
- **`Object.keys(o)`** of a dictionary or an object, and
  **`Object.values(d)`** of a dictionary, are `ir.ObjectList`: a new array
  each call (R40). The keys are the object's key table, so a dictionary's
  come in V8's order and an object's as its literal wrote them, with a
  decoded object's extra keys in place. `Object.values` of an object that
  isn't a dictionary is refused: its fields have different types, and a
  decoded one may hold values its shape doesn't name.
- **`Object.hasOwn(d, k)`** is `ir.DictHas` with `Own`: the dictionary's
  own keys alone, the dictionary evaluated before the key, where `k in d`
  evaluates the key first and counts Object.prototype's names (R42). It is
  what a program tests before reading by a key that may be an inherited
  name, which step 1's panic names.
- **`for (const [k, v] of Object.entries(d))`** builds no pair
  (`forEntries`). Node's entries are a snapshot (R14), so the keys and the
  values are each listed once before the loop, the dictionary held in a
  temporary, and the loop walks the keys with a counter into the values:
  a body that writes or deletes in `d` sees what Node's sees. `[k]` lists
  no values, and `[, v]` names the key itself. The spike's walk of the
  live dictionary is 11 times cheaper than building pairs, and right only
  while the body doesn't write; this form costs two arrays and is right
  always. The walk is the performance track's.
- **Tuples waited for step 3:** an entry held whole, `Object.entries` as a
  value, and `Object.fromEntries` were each refused by name here. So D18's
  `fromEntries` moved from this step to that one.
- **A checked cast into a dictionary** (S1's D4 over S2's type):
  `ir.Decodable` admits a dictionary of what it admits, and the decoder is
  `DecodeDict`, which keeps one that is a dictionary of that type already,
  and otherwise defines each key of the object it is given, its value
  decoded with the path `$["key"]`. Defining, not assigning, makes
  `__proto__` an own key, as JSON.parse does (R7).
- **Tests.** `listing` joins `TestDictionariesMatchNode`'s programs (45
  lines of Node's output: the statics, a loop whose body deletes, adds and
  overwrites, closures over `k` and `v`, nested loops, and JSON into
  dictionaries alone and in a shape); `TestDictionaryCastChecked` holds
  three mismatches' messages; the server under race lists its frozen
  dictionaries in every request; `TestObjectStatics` and
  `TestObjectStaticRefusals` in `lower/`. Six mutations, one per run, each
  red: `hasOwn` emitted as `in`, and lowered as it; the loop's counter
  never advancing; values listed as keys; decoded keys assigned rather
  than defined; a decode path losing its key.

Step 3, tuples, `as const` and array destructuring, is done (D6, D18):
- **The type.** A tuple whose elements share a type is `ir.ArrayOf` it:
  nothing downstream knows it was a tuple. One of differing types is an
  object of a **tuple shape** (`ir/tuple.go`): a field per position, named
  by the position, so its struct, literal, reads, copy across domains and
  decoder are an object's. The fields are sorted by name, so position 10
  comes before position 2, and `Shape.At` maps a position to its field.
- **At run time it is an array** (`backend/runtime/tuple.go`): its key
  table is a tuple's (`NewTupleLayout`), and the inspector and
  JSON.stringify read one through the interface they read an array by. So
  it prints grouped past six elements, numbers aligned as numbers, and an
  undefined element serialises as null, as Node's array does.
- **What a tuple of differing types does:** a literal in its slot, `t[0]`
  by a literal index, `t.length` on a name, a flow, and patterns. Nothing
  writes one, and every array method, `for…of` and a computed index are
  refused by name, since each would need a value of a union of the
  elements' types (a mixed union's, since step 6b).
  Holding one in an `unknown` is refused too: unboxed, it would have to
  narrow as an array.
- **`as const`** freezes nothing in Node (R16), and needed no lowering of
  its own: the checker types the literal a readonly tuple, and the literal
  fills that type. The race rule reads a tuple type's own `readonly`
  (`tupleReadonly`, `tupleFlow`): before, it took a tuple for an object
  with a mutable `toString`, and refused every `as const` in a handler.
- **Array patterns** (`bindArray`): each name reads its position, in
  order. An array's element is `ir.IndexGet`, plain or `OrUndefined` by
  M4 D8's rule for `xs[i]`: undefined where the pattern gives a default,
  where the checker types the name so, or where the array holds undefined
  itself; a panic otherwise past the end (an accepted difference, now with
  this form in its row). A default is M5's `defaulted` over the element
  held in a temporary; a rest element is `slice(i)`; a nested pattern
  holds its value once. Parameters, `for…of` variables and callbacks'
  parameters take the same path, so step 2's special loop over
  `Object.entries` is now only the fast path of a general one.
- **Destructuring assignment**, `[a, b] = [b, a]`: the right side is held
  whole, then assigned left to right (R19). Variables only: a rest, a
  default and a target like `xs[0]` are refused.
- **`Object.entries(d)` as a value** is `ir.Entries`: an array of fresh
  pairs, `[string, V]` as a tuple, or as a `string[]` where V is a string
  (`Shapes.PairOf`). **`Object.fromEntries(pairs)`** is `ir.FromEntries`,
  by the pairs overload alone, defining each key (R7): `__proto__` is an
  own key, and a key given twice keeps its first place and its last value.
- **A checked cast into a tuple** (`DecodeTuple`): an array of exactly its
  length, each element decoded at `$[i]`; a longer or a shorter one is a
  TypeError saying both lengths.
- **`Promise.all`** over a literal still takes S1's path, now chosen by the
  checker's tuple type, since a tuple literal lowers on its own. Held
  whole with different types it stays refused: the destructured form is
  the one that works, and the whole one comes with `allSettled` in step 4.
- **Tests.** `TestTuplesMatchNode` runs two programs from
  `cmd/cakec/testdata/tuple/` against Node's output (58 lines: an
  11-element tuple, numeric alignment, defaults' order, swaps, entries
  round trips, awaited tuples); `TestTupleCastChecked` holds six casts'
  results; `TestArrayPatternPastTheEnd` and
  `TestArrayPatternUnderUncheckedIndexedAccess` hold the rule for a name
  past the end; `TestTuplesCrossDomains` reads frozen tuples from a spawn
  and writes its result; `TestTuplesInHandlersUnderRace` serves 200
  requests, 8 at a time, from a race build, a request destructuring past
  an array's end ending alone; `TestTupleRefusals` in `lower/` and in
  `cmd/cakec/`; three tests in the runtime. 23 mutations, one per run,
  each turned its own assertion red. One survived first: a readonly tuple
  of a mutable dictionary passed as frozen with no test holding it, and
  has one now.

Step 4, unions of objects, `switch` and `Promise.allSettled`, is done
(D6, D7, D8, D12):
- **The type.** A union of objects is `ir.KindUnion` of an interned
  `ir.Union` (`ir/union.go`): its distinct member shapes, and, when one
  property's literal types tell the members apart, that tag and the shape
  each value means. The IR holds a literal type as its base type, so
  members differing only in literals are one shape, and a union of them
  is that shape: its tag is compared as the value it is. With null or
  undefined beside it, it is a maybe of the union. A union naming itself
  is reserved before its members are lowered and adopted after.
- **The value** is the member's own struct behind `cakebearrt.Object`, the
  interface every shape's struct has. Widening is a conversion to it,
  narrowing to a member a type assertion, to a sub-union nothing; so a
  narrowed value is the same object, and nothing is copied or tagged.
- **Narrowing is the checker's.** A read of a union's name is `ir.Narrow`
  to whatever type TypeScript gives that use, so every form it narrows by
  works at once: tags, truthiness of a boolean tag, `in`, type guards,
  `switch`, early returns. `ir.Widen` is the other way, where a slot
  wants the union (`fit`, `into`, and `===`'s operands). A property every
  member has with one type is `ir.UnionGet`, and `"k" in x` is
  `ir.UnionHas`, each a generated function switching on the member.
- **An object literal in a union's slot** is the one member the checker
  lets it be assigned to. A literal is fresh, so that is already only a
  member declaring every property it writes: a filter written for that
  was dead code, as its mutation showed, and is gone.
- **A checked cast into a union** needs the tag (D12): the decoder reads
  it (`DecodeTag`), calls the decoder of the member it names, and throws
  `$.type is 'tap', where the type Event wants 'click' or 'key'` for a
  missing or unknown one. An untagged union is refused at the cast.
  Decoders were keyed by their Go type, and every union is `Object`, so
  two unions shared one decoder until they were keyed by the union.
- **`switch`** has no IR statement (`lower/switch.go`). The discriminant
  is held once. A switch whose clauses each end by leaving, nearly every
  one written, is an if/else chain; one that falls through holds the
  group it entered in a number, each group running when the switch
  entered at or before it. A `break` inside a clause's own statements
  runs the whole once in a loop, and a `continue` through that loop sets
  a flag the code after it reads. A name declared in one clause and used
  in another is refused: the clauses are one scope in JavaScript.
- **`Promise.allSettled`** (`PromiseAllSettled`) takes the two functions
  that make the library's own `PromiseFulfilledResult` and
  `PromiseRejectedResult`, a union tagged by `status`. `reason`, which the
  library types `any`, is held as the unknown it is.
- **`Promise.all` of different types held whole** (`PromiseAllInto`)
  settles as `Promise.all` does and builds the tuple once all are
  fulfilled.
- **The race rule.** A union is frozen when each member is
  (`deepReadonly` over `objectMembers`), and a flow into a union is
  checked member by member (`unionFlow`).
- **A bug found, older than the step:** a readonly object flowing into a
  slot typed `RW | undefined` was not refused, since `readonlyFlow` gave
  up where the two types' kinds differed. A handler could so write a
  frozen const through the maybe. `unionFlow` now pairs the members under
  the null and undefined, and the flow is refused.
- **Two accepted differences**, in `docs/semantics.md`: `in` asks which
  member an object is, so a key a cast kept beyond its member's isn't
  one; and a type guard that is wrong stops the program at the use it
  licensed (`Member`), where Node reads undefined.
- **Left refused**, each by name: unions with a primitive (mixed
  unions, step 6b's); a property of differing
  types read before narrowing; a value narrowed to `never`; `filter`
  narrowing a union's array by an inferred type guard; destructuring a
  union; `Promise.any`.
- **Tests.** `TestUnionsMatchNode` runs six programs from
  `cmd/cakec/testdata/union/` against Node's output (115 lines);
  `TestUnionCastChecked` holds seven casts' results;
  `TestUnionAcceptedDifferences` the two differences;
  `TestUnionsCrossDomains` reads a frozen array of a union from spawned
  functions and settles two of them; `TestUnionsInHandlersUnderRace`
  serves 200 requests, 8 at a time, from a race build, a request whose
  cast fails ending alone; `TestUnionRefusals` in `lower/` and in
  `cmd/cakec/`; `TestSwitchLowersToIfs`, `TestUnionTypes`,
  `TestUnionNarrowing` and `TestSettledAndAllHeldWhole` in `lower/`; two
  tests in `ir/` and five in the runtime. 29 mutations, one per run, each
  turned its own assertion red; three first failed to build and were
  rewritten, and one survived, the dead filter above.

Step 5, intersections, brands and casts between held types, is done (D8,
D11, D18):
- **An intersection of object types** is `l.objectType` of the
  intersection itself (`lower/intersection.go`): the checker already
  gives the whole its properties, a shared one with the intersection of
  its types, and shapes are interned by their fields, so `Named & Aged`
  and an interface declaring both are one shape with no new IR. Over a
  union TypeScript distributes it, and it is step 4's union. Each member
  must lower to an object: a dictionary, an array, a tuple or a function
  is refused by name.
- **A brand** is an intersection with a primitive member, and lowers to
  that primitive (R37): `string & { readonly __brand: "UserId" }` is a
  string in every slot, in a maybe, an array and a property. A read of
  the brand's own property is refused, saying no value has it; before, it
  was "added to String outside TypeScript's libs".
- **A cast between held types** (`castHeld`) follows what Node does,
  which is erase it (R38), wherever that can't be wrong: the value is the
  type already, a member of the union cast to, or gains null or undefined.
  One dropping null or undefined is `x!`. One from a union to a member or
  to fewer members is `ir.Narrow` with `Cast` set, the type as written:
  the backend emits one function per union and target
  (`ts_unionCastN`), a type switch returning the object for the members
  the target holds and throwing `CastMismatch`'s TypeError for the
  others. `x as Member | undefined` of a bare union is checked as the
  member and wrapped. A narrowing the checker proved stays step 4's
  unchecked one.
- **A cast's operand is not held to a slot.** The checker gives it the
  cast's type as its contextual type, through parentheses, so `(await
  f()) as Ok` was refused as a Result filling an Ok's slot until the
  parentheses were skipped as the bare operand already was.
- **A bug found, older than the step: a cast could unfreeze.** `ro as
  string[]` of a `readonly string[]`, and `ro as RW` of a shape with the
  same fields, were erased since S1, the IR's types being equal, so a
  handler could write a frozen const through the cast. A cast is now a
  flow like any other (`readonlyFlow`), which also learned that a
  readonly array into a mutable one is such a flow: TypeScript refuses it
  everywhere but in a cast, so nothing had asked.
- **A bug found, from step 1:** `{ v }` of `const v = d[k]`, a
  dictionary's read held in an unannotated const, read the const as its
  value where it is stored as a maybe, and failed in `go build`. The
  shorthand now reads it as `{ v: v }` does, used as its value.
- **One accepted difference**, in `docs/semantics.md`: the checked cast
  from a union to a member.
- **Left for step 7,** the race rule over all of S2: a frozen const held
  in an `unknown` and cast back to a mutable type, `(u as string[])`, is
  the same array, and S1's checked cast doesn't refuse it.
- **Left refused**, each by name: an intersection with a dictionary, an
  array, a tuple, a function or a non-object; a cast between differing
  shapes, or between unions neither of which holds the other. An
  intersection reaching a package's type waits for S4.
- **Tests.** `TestIntersectionsMatchNode` runs three programs from
  `cmd/cakec/testdata/intersection/` against Node's output (33 lines);
  `TestMemberCastChecked` holds nine checked casts, caught and uncaught;
  `TestIntersectionsInHandlersUnderRace` serves 200 requests, 8 at a
  time, from a race build, each reply as Node's, with a failed cast
  ending its request alone; `TestIntersectionBuildRefusals`, and in
  `lower/`, `TestIntersectionTypes`, `TestIntersectionRefusals`,
  `TestCastsBetweenHeldTypes`, `TestCastRefusalsBetweenHeldTypes` and
  `TestShorthandOfAHeldDictionaryRead`; `TestCastMismatch` in the runtime
  and two more cases in `ir`'s `TestValidateChecksUnions`. 26 mutations,
  one per run, each turned its own assertion red.

Step 6, functions in properties and object spread, is done (D9, D10, D18):
- **A call of a function value** is `ir.CallValue` (`lower/callvalue.go`,
  `backend/emit_spread.go`): any callee that isn't a name, a property's,
  a dictionary's, an element's, a call's result, a literal. JavaScript
  reads the function, evaluates the arguments, then calls (R24), so the
  read is ordered as a field's is, and a call through a property orders
  the reads beside it as any call does.
- **A function that may be missing** is called as the maybe it is. A
  callee that lowers to an unwrap, a dictionary's read or a narrowed or
  asserted optional property, keeps the maybe and V8's text for it, and
  the backend calls through the runtime's `Callee`, which gives, for an
  empty one, a function that throws `TypeError: h[k] is not a function`
  when called: after the arguments ran, as Node (R23). `calleeText`
  writes the callee as V8's CallPrinter does: names and dots, a string key
  as a property, a call as `(...)`, an operator's operands in
  parentheses, and nothing for what TypeScript adds.
- **`f?.(x)` of a function returning nothing** is a conditional with no
  else, which `ir`'s check allows only typed void.
- **A method is a property holding a function.** A method signature in
  the program's own type is a function-typed field; a method in a literal
  lowers as the function expression it is, with the slot's signature. A
  method of a type declared outside the program stays refused, as a call
  of a library's member lowering has no code for is, by name
  (`Math.random()` was "property access expression is not supported
  yet"). `this` is refused by name everywhere.
- **JSON leaves functions out.** `JSON.stringify` skips a property or a
  dictionary's value that is a function and writes `null` for one in an
  array, in `ir`'s check of what may be serialised and in the runtime.
- **A spread of a value** is `ir.Spread` (`lower/spreadvalue.go`): the
  literal's entries as steps in the order written, a property's set, a
  conditional spread's branches, or a source held once and copied. The
  backend emits a function literal that starts an object with no keys and
  sets each field through its setter, which appends the key where the
  object lacks it: so a key's place is where it was first set and its
  value the last one set, as V8's. A shape's source is copied by walking
  its own key table (`Layout.Fields`), so an optional property it lacks
  sets nothing and the order is the source object's, which no type says;
  a dictionary's by `Dict.Spread`. A source that is a maybe is skipped
  when empty. Lowering and `ir`'s check both prove every required
  property is set on every path.
- **A spread's value fills no slot.** The checker gives it the literal's
  type as its contextual type, through parentheses, `!`, a conditional's
  branches and `??`, so `{ z: 1, ...(p) }` was refused as a P filling a
  P3's slot. `l.contextualType` answers nil there, and every reader of a
  contextual type now goes through it.
- **A function literal's result may come from its slot.** A literal was
  refused wherever its own result type differed from the slot's, so
  `(p) => ({ status: 200, body: p })` could not fill a slot whose result
  has an optional property, older than the step and met by the first
  table of handlers. The body is now lowered with the slot's signature
  and each returned value checked to have come out as the slot's type
  (`returnsFit`): a value held as another type, or typed by the literal's
  own annotation, is refused as before.
- **A bug found in the step's own code:** every method in a literal was
  refused as optional, the test reading a promoted method value where it
  meant the node's `?` token.
- **Four accepted differences**, in `docs/semantics.md`: a spread of an
  optional property holding `undefined` into a required one, and of a
  dictionary's missing read, each stops the program; a spread doesn't
  copy the keys a checked cast kept beyond the type; and the callee's
  text for a template or conditional key.
- **Left for step 7,** the race rule over all of S2: a handler can't use
  a table of functions created outside it, even a readonly one, since a
  function's captures can change, nor spread a shared object that isn't
  frozen.
- **Left refused**, each by name: `this`; a spread of a value with a
  property the literal's type lacks, of a union's value, of `c && v` for a
  v that is no literal, of an array, of a dictionary into an object or
  into one of another type; `console.log` of a value holding a function.
  A function literal whose own result type the backend can't represent,
  such as a union of two literals' shapes, is still refused in a slot it
  would fit.
- **Tests.** `TestFunctionsAndSpreadsMatchNode` runs five programs from
  `cmd/cakec/testdata/function/` against Node's output (59 lines);
  `TestMissingFunctionEndsTheProgram` holds the uncaught TypeError;
  `TestSpreadDifferencesFromNode` the accepted differences;
  `TestFunctionsInHandlersUnderRace` serves 200 requests, 8 at a time,
  from a race build, routed through a table of handlers built per
  request, each reply as Node's, a missing handler ending its request
  alone; `TestFunctionBuildRefusals`; in `lower/`,
  `TestFunctionValuesAreCalled`, `TestCalleeText`,
  `TestMethodsAreProperties`, `TestOwnNamesakesAreValues`,
  `TestFunctionValueRefusals`, `TestOptionalCallOfNothing`,
  `TestSpreadIsBuiltInSteps`, `TestSpreadIntoADictionary`,
  `TestConditionalSpreadAlone` and `TestSpreadValueRefusals`; four tests
  in `ir/` and four in the runtime. 21 mutations, one per run, each
  turned its own assertion red; three survived at first (a call through
  a property not ordering the reads beside it, the required-property
  proof in lowering, and a spread's value taking the literal's slot) and
  each got the test it lacked.

Step 6b, mixed unions, is done (D18). It was added to S2 on 2026-12-13,
at step 6's end, and opened with its own measurement:
- **The measurement** (`~/Desktop/cakebear/spikes/s2-mixed/`) split
  wx-next's server-side mixed unions by form and laid three scopes on a
  ladder, each counted as the server files it frees alone and once
  packages are bound: primitives together, +1 and +1; with a primitive
  and one of the program's own objects, +3 and +4; and with arrays, `T |
  T[]` and null or undefined beside each, +5 and +10. The last was
  chosen. Left out, by what they cost against what they free: a union
  that holds itself in an array (JSON's own type), a function among the
  members, host types, and packages' unions.
- **The representation is the unknown's.** A mixed union is `ir.Type{Kind:
  KindUnknown, Mixed: *ir.Mixed}` (`ir/mixed.go`), a Go `any`: its members
  interned in one order, with flags for null and undefined. `Type.Equal`
  holds between any two unknowns, so every path an unknown takes takes a
  mixed union, and a test for a bare unknown is `Mixed == nil`. A member
  into the union's slot is `ir.Box` (`into`, `lower/cond.go`), and a read
  the checker narrowed is `ir.Unbox`, as an unknown's narrowing is: so
  `typeof`, `Array.isArray`, truthiness, `===` and type guards needed no
  new narrowing.
- **Members:** number, string, boolean, the program's own objects that are
  no tuple, arrays and dictionaries (`mixedMember`). A union of objects
  among them is its members, each one.
- **A union that holds itself.** Through an object's property (`author:
  string | Author`, where an Author's posts hold their author) the union
  is reserved while its members are mapped (`ReserveMixed`,
  `AdoptMixed`), named by its alias so that printing its type ends.
  Straight through an array or a dictionary it is refused: the depth of
  the type being mapped where the union was first met is kept
  (`unionDepth`), dictionaries not counted as a step away.
- **Literals pick a member.** An object or array literal in a union's
  slot is the one member the checker says it is assignable to
  (`mixedMemberFor`), refused where that is more than one; a dictionary
  member's literal is a dictionary's, and an array member's elements are
  held to that member's element type.
- **Where no slot says so.** A function whose result TypeScript inferred
  as a union returns each value boxed: the lowerer now carries the
  function's result type (`returns`), and a return with no contextual
  type is held to it. `x ?? d` with a default of another type is the
  union of both. `JSON.stringify`'s space, which TypeScript types `string
  | number`, is lowered as the value it is.
- **A library's union is no slot.** @types/node types `setHeader`'s value
  `number | string | readonly string[]`, now a union the IR holds, so
  the string passed was boxed into it and the call refused. An argument
  to a function the program doesn't declare, whose declaration types
  the parameter as a union, fills no slot (`libraryMixed`), as one a
  library types unknown doesn't. The gates' tests with @types/node
  found it.
- **A checked cast decides by the value** (`backend/emit_mixed.go`,
  `runtime.DecodeMixed`): a primitive the union holds is the value as it
  is, an array is decoded as the union's array, an object as its object
  or dictionary, null and undefined where the union may be, and anything
  else is the cast's TypeError, naming what the union wants. A union with
  two arrays, or two objects, has no decoder and is refused. An array or
  a dictionary of a mixed union is the Go type JSON.parse makes, so
  being that type says nothing of its elements: `DecodeMixedArray` and
  `DecodeMixedDict` decode each, and give the value itself where nothing
  changed, so identity is kept.
- **The race rule,** until step 7: a const of a union of primitives is
  shared as a primitive's is; one that may hold an object, an array or a
  dictionary is an object to the rule, whatever a use narrowed it to, and
  is frozen when each such member is readonly all the way down.
- **Two bugs found, older than the step.** A checked cast into a shape
  that holds itself overflowed the compiler's stack: `ir.Decodable` now
  carries the shapes it has seen. And a function whose result TypeScript
  inferred as `number | undefined` built invalid IR, the returned value
  never held to the maybe: the same `returns` fixes it.
- **Two accepted differences**, in `docs/semantics.md`: a cast of the
  union to one member is checked, where Node's is erased; and a union
  narrowed, then changed by a call between the test and the use, stops
  the program at the use, saying what it is.
- **Left refused**, each by name: a function, an Error, a promise, a host
  value, a tuple of differing types or an extension type among the
  members; a union that holds itself in an array or a dictionary; a
  member's own property on a value not narrowed (`x.length` of a `string
  | string[]`); `+` with a string and `Number()`; a cast into a union
  with two arrays or two objects; a `number[]` where a `(string |
  number)[]` is wanted; a `filter` narrowing the array's elements.
- **Tests.** `TestMixedUnionsMatchNode` runs seven programs from
  `cmd/cakec/testdata/mixed/` against Node's output (113 lines);
  `TestMixedDifferencesFromNode` holds seven casts and changes that stop
  the program; `TestMixedUnionsInHandlersUnderRace` serves 200 requests,
  8 at a time, from a race build, over a frozen table of posts whose
  author is an id or the author, each reply as Node's;
  `TestMixedBuildRefusals`; in `lower/`, `TestMixedTypes`,
  `TestMixedNarrowing`, `TestMixedFlows`, `TestMixedRefusals` and
  `TestMixedInHandlers`; six tests in `ir/` and three in the runtime.
  41 mutations, one per run: 40 turned their own assertion red, and the
  one that removes `Decodable`'s guard ends its test in the stack
  overflow the guard is there for, a crash and not a failed assertion.
  Eight survived at first. Six got the test they lacked (a boolean
  decoded into a union, an inferred maybe result, the format rule for a
  union with no string, a cast of a value that is no member, JSON
  destructured from `Promise.all` into a union, and two shapes differing
  only in a property's union); the guard got its test; and one showed
  dead code, a rule for a const of primitives that the frozen check
  already gives, which was removed.

Step 7, the race rule over all of S2, is done (D5, done-check 11). It
began as an attack: three batteries of programs (20 that try to change a
frozen const through another name, 26 that share a mutable S2 value with
a handler, 14 a handler should be allowed, then 39 over tables of
functions and 26 over unknowns in every slot), built before and after.
- **Every mutable S2 value was already refused.** A dictionary, a tuple,
  a union of objects, a mixed union and a spread shared with a handler,
  read or written, listed or destructured: all 26 were refused before
  the step, by the rule M4 made for objects.
- **A frozen const could be changed through an unknown: 14 of 20 built.**
  `const u: unknown = cfg.tags; (u as string[]).push("x")` and its forms
  (a parameter, a result, an element, a `throw` caught, a cast, a mixed
  union on the way) each compiled, since an unknown is cast back by what
  the value is. A readonly value is now refused where it would fill a
  bare unknown (`readonlyAsUnknown`, `anyReadonly`), at `box`, at
  `throw`, and at any depth of a slot through `readonlyFlow`
  (`unknownFlow`): a function's result, an array of a mixed union used
  as an `unknown[]`, a spread into a property typed unknown. A mixed
  union's slot is no such box (`boxInto`): its members have types, which
  `mixedFlow` pairs. The cost, accepted: a function of the program's own
  taking an `unknown` can't be given a readonly value.
- **A hole step 6b left:** a const of a mixed union made by a call
  counted as frozen, `fresh` not taking a mixed union for an aggregate.
- **Tables of functions.** `deepReadonly` no longer refuses a function;
  `fresh` holds each function in the initialiser to one the rule sees
  into (`freshFunc`, `seenInto`); and the race checker registers such a
  const as a callable whose body is its initialiser (`collectTable`,
  `bodyOf`), so the existing summary, `scan` and `propagate`, gives what
  using it touches. Reading the table counts as calling it: a function
  taken from it can't be followed. A table naming its own members, or
  another table, needed nothing more.
- **Left refused**, each by name: a table holding a function from a
  call, a parameter, a `let`, a conditional or another table's property;
  an object type with a method signature, which isn't readonly (`readonly
  get: (k: string) => string` is); a readonly value passed to the
  program's own `unknown` parameter.
- **Three bugs found, older than the step.** A dictionary of a union's
  members read into a const and tested, `const page = pages[name]; page ?
  … : …`, stopped the program on a missing key where Node gives
  undefined: the read was a narrowing of the union, which the test
  didn't see under (`narrowedUnion`, step 4's). `Promise.resolve(v)` in
  a `Promise<unknown>`'s slot reached `go build` as a promise of v's own
  type and failed there (S1 step 4's): the emitter now names the
  promise's type. And a function literal returning a readonly value into
  a slot whose result is unknown was boxed unchecked.
- **A limit met, not changed:** a table of handlers read into a const,
  `const h = table[k]; if (h) …`, stops the program on a missing key at
  the declaration (step 6's accepted difference), so the reference
  server tests `k in table` first. It is the idiom for such a table, and
  a candidate for step 8, which lowers it.
- **Tests.** `TestFrozenTablesMatchNode` runs `testdata/race/tables.ts`
  against Node's output; `TestS2ValuesInHandlersUnderRace` serves 200
  requests, 8 at a time, from a race build, a handler reading frozen
  consts of every S2 kind (a dictionary of a union, of numbers and of a
  mixed union, tuples, a table of handlers, an object with a method, an
  array of functions, a spread) and writing a dictionary of its own,
  each reply as Node's and no race; `TestS2RaceBuildRefusals`;
  `TestPromiseResolveIntoUnknown`; in `lower/`,
  `TestFrozenS2ValuesAreShared` (15 forms), `TestSharedS2ValuesAreRefused`
  (26), `TestSpawnSeesIntoATable` and `TestReadonlyAsUnknown` (21
  refused, 9 allowed). 38 mutations stand, one per run: 37 turned their
  own assertion red, and one survives, the spread's own check of a
  property typed unknown, which the flow check over the whole literal
  covers first. Seven survived at first: four showed code that guarded
  nothing (a second check of a mixed union going into an unknown, a
  promise case no value reaches, a test for a const where a let is
  refused before it, and a count of a mixed union's object members no
  result depended on), which was removed; two showed tests TypeScript
  had narrowed out of testing a union at all, rewritten over parameters;
  and one mutation didn't build, and was red once it did.

Step 8, the reference server, is done (D16, done-check 12).
- **`examples/status-board`** asks each of seven services how it is, all
  at once, and answers with what it found. It is written the way S2's
  forms are used: the services and the routes are frozen dictionaries,
  the routes' entries holding each route's settings (a deadline that is a
  number or `"default"`, a mixed union) and the function that answers it;
  a board fans out with `Promise.allSettled` and reads each outcome, and
  each service's status, as a tagged union in a `switch`; a service's
  JSON body is cast into that union; a row is the status spread under
  its name, an intersection over the union; counts are gathered by key
  into a dictionary and listed with `Object.entries`, destructured; the
  slowest is a tuple. Its stub upstream (`upstream/`) is a second
  program over a frozen table of a tagged union: one service answers
  500, one HTML, one after the deadline.
- **It compiled as first written.** Run beside Node, one reply differed:
  a status spread into a row lost a key the cast had kept and its type
  doesn't name, which is the accepted difference of step 6's spread. The
  stub answers no such key.
- **What the example's own first draft got wrong in Node:** `routes[first]`
  tested for undefined, and `name in services`, find `toString` and
  `constructor`, which every object inherits; Node's server died of the
  first. The example tests `Object.hasOwn`, and the requests ask for
  both names.
- **Tests** (`status_board_e2e_test.go`): `TestStatusBoardServes` holds
  37 replies to what Node 24.18 answered running the same sources
  (`testdata/board-replies.json`, recorded by `TestRecordBoardReplies`),
  each with Node's count of upstream calls;
  `TestStatusBoardUnderRace` sends them from 8 clients at once to
  race-detector builds of both programs: every reply Node's, no race. A
  reply changed in the recording turns the first red.
- **A name that may hold a function is called** (the limit step 7 met).
  `const h = table[k]` of a dictionary of functions is held as the maybe
  any other dictionary's read is (`heldMissing` no longer leaves
  functions out), and a call whose callee is a name stored as a maybe is
  a call of a value (`valueCall`), which reads the maybe and throws
  Node's TypeError, `h is not a function`, where it is empty. That
  lowers `if (h) h(x)`, `h ? h(x) : d`, `h?.(x)`, `h!(x)`, an optional
  callback parameter and an optional property read out, each refused
  until now, and takes one row out of the accepted differences. The race
  rule needed nothing: a handler using such a name from outside it was
  already refused, by the name. `testdata/function/named.ts` runs
  against Node's output; two refusal rows became that program; two
  mutations (each change undone) turn it red.

wx-next is re-measured at S2's end (done-check 14;
`~/Desktop/cakebear/agents/s2-remeasure/REPORT.md`, agent s2-remeasure,
with the compiler at step 7's end, `09474d7609`).
- **Both ends on one snapshot.** wx-next's checkout moved during the
  first run, so S1's binary and S2's were both run on the new one: the
  S1 baseline is 4,650 clean `.ts` here, where S1's report had 4,638.
  73 of 74 projects load, 11,631 files; S2 run twice gave the same
  58,972 refusal sites.
- **Clean `.ts` that lower: 346 to 466 of 4,650** (7.4% to 10.0%), none
  lost; with runtime code, 196 to 314 of 4,302. Refusal sites fell from
  67,873 to 58,972. 469 of the 470 lowered files `go build`.
- **Server-side: 23 to 40 of 1,823** (1.3% to 2.2%); without Payload's
  CMS modules, 16 to 29 of 945 (1.7% to 3.1%). What blocked the 17 at
  S1: tuples 5, Record 4, mixed unions 4, spread 3, unions of objects 1.
- **Against the plan's projection** (+18 server files at B+, +21 with
  shape spread): +17 measured, the near match hiding two parts. 13 of
  the 21 projected lower and 8 are still refused, by forms inside S2's
  categories that S2 refuses by name (a readonly value into a mutable
  slot 2, named properties beside an index signature 2, a cast between
  differing types 2) or by forms the projection couldn't see behind a
  first refusal (`Math`, `**`, `{}`); 4 more came from mixed unions,
  which step 6b added after the projection. Over all clean `.ts`: +166
  projected, 100 of them lower, 20 gained unprojected.
- **Where the sites went:** mixed unions 4,143 to 1,481, Record 5,151 to
  2,794, intersections 2,382 to 111, tuples 1,598 to 36, unions of
  objects 837 to 28, methods in object types 724 to 130, `switch` 142 to
  0. `any`, `unknown`, generics, `Map`, `Set` and `Date` rose, as
  lowering now gets further into a declaration before it stops.
- **What blocks server files next** (1,761 refused): package types touch
  68%, and are alone in 26. The form alone in the most is still S2's:
  **an object type with named properties beside its index signature**,
  alone in 66 (11 without Payload). Each milestone taken whole, alone
  next, frees: S2's remaining forms +66 (+11 without Payload), S3 +29
  (+25, RegExp leading with 13), S4 +48 (+19), S5 +9 (+6). All four in
  order reach 263 of 1,823 (14.4%). "Once packages are bound" stays a
  projection.
- **Three bugs it found, fixed here,** each from the agent's reduced
  program:
  - *A panic, new at S2:* a property read of a value a type predicate
    narrowed to an intersection the value isn't held as (`a is A & {
    kind: "u" }` of an `A | null`) reached `fieldGet` with no shape:
    all 39 panics in the run, through one module. It is refused by
    name now, as S1 refused it (`lower/object.go`).
  - *Invalid IR, a regression:* `{ … } satisfies Record<string, S>` in
    no typed slot was lowered against the dictionary, while the const
    is declared as the literal's own shape. S1 built it.
  - *Invalid IR, S1's too:* the same with a type holding an optional
    property; the one lowered file that didn't build.
  - A literal `satisfies` checks, in no typed slot of its own, now
    keeps its own type, as TypeScript declares it (`satisfied`, in
    `lower/adapt.go`). `testdata/intersection/satisfies.ts` runs both
    forms, nested, in arrays and tuples, in a typed slot and through a
    function, against Node's output; a refusal row holds the
    predicate's. Each fix switched off turns its test red (the
    predicate's by the panic itself). The guard's other half, a field
    at a different index in the held shape, has no program that
    reaches it.
- Not done: S1's builds were not re-run on the new snapshot, and the
  plan's survey of forms in source was not repeated.

The Hono binding spike is reported (D17, done-check 13; informational:
`~/Desktop/cakebear/spikes/s4-hono/REPORT.md`, hono 5.0.3 and
@hono/node-server 2.1.12 under Node 24.18, eight probe servers with
Node's replies recorded, 24 feature probes).
- **S4 needs nothing from S5 for a first binding.** Lowering reads the
  checker's instantiated types, so Hono's generics, its interfaces of 23
  overloads and its conditional and template-literal types cost nothing:
  `c.req.param("id")` is a `string` and `c.req.param()` an ordinary shape
  by the time lowering looks (29 exact-type assertions against the real
  declarations; a recursive conditional alias of the program's own builds
  and prints as Node). S5 is only a user's own generic function or class.
- **What a binding is:** the package's own declarations, unchanged, for
  checking, as @types/node's are; a table from a declared member (package,
  file, container, name) to an operation, gated on the package's version,
  since Hono 4 and 5 keep their declarations at different paths; and a
  runtime in Go on the existing server. 44 members across 5 host types.
- **What S2 left missing for a bound handler:** a union with `void`
  (`MiddlewareHandler` is `Promise<Response | void>`), a slot of `Response
  | Promise<Response>`, `Response` and `Request` as values a program
  makes, `x++` as a value, and `Date.now()` (S3).
- **The race rule refuses the todo list every Hono tutorial starts with,**
  module state changed by a handler. That is the rule working, and the
  first thing a Hono user will meet.
- **Hono's measured behaviour, for the runtime:** registration order beats
  specificity; invalid JSON in `c.req.json()` is a 500; a wrong method is
  a 404; a sub-app's `onError` takes its own `HTTPException`; and the
  wire form of headers (case, order, one Content-Type's spacing) depends
  on which internal path answered, so byte-for-byte headers are not a
  sensible target: a decision for S4's plan.
- **Projected, not spiked in Go:** 1,750 to 2,150 lines of runtime and 850
  to 1,100 of lowering, in four stages (a route and a reply; bodies and
  errors; middleware; composition), the first two being the S1 reference
  server on Hono.
- **A bug its probe found, fixed here:** a local named inside a function
  its own value holds, `const app: App = { get() { return app } }`,
  failed in `go build` (`undefined: app`): Go's scope for `var x = …`
  starts after the initialiser. A declaration whose value holds a
  function literal is now declared, then assigned, as a function's own
  always was (`backend/emit_decl.go`); `named.ts` holds it to Node.

## S1, talking to services (2026-11-11 to 2026-12-11)

S1's scope is in `CLAUDE.md`, "Current phase".

Step 0, what the research found in passing, is done (S1 plan D12, D13):
- A type with a member named by a symbol, `[Symbol.iterator]` say, was
  refused naming the checker's internal symbol, ``\xFE@iterator@<id>``,
  unreadable and different on every run. It is named as the source writes
  it.
- **A program with @types/node** (a server project's usual setup) failed to
  build: cakebear's node:http interfaces shadowed the classes @types/node's
  node:http re-exports, so @types/node's own `http2.d.ts` and `https.d.ts`
  got 63 errors (24.19.2) without `skipLibCheck`, and with it the program
  saw cakebear's few members where its author wrote against @types/node's.
  The two can't merge (two classes don't, and an interface merging into
  @types/node's generic `Server` would need its type parameters). So a
  native build whose program has @types/node is made again without
  cakebear's node:http (`cmd/cakec/typesnode.go`), reparsing nothing, and
  lowering recognises @types/node's declarations of the same members
  (`lower/typesnode.go`): createServer, net.Server's listen, setHeader from
  OutgoingMessage, writeHead, end from stream.Writable, `req.url` and
  `req.method`, which are `string | undefined` there. Its looser signatures
  are held to what cakebear's would let through (a port and a callback, a
  string value, a string chunk).
- @types/node's `setTimeout` and `clearTimeout`, which a server's timeout
  needs (374 refused server files in wx-next reach one), with the Timeout
  they take and return as a host value only clearTimeout takes.
- Whether a program has @types/node can't be told before it is built: a
  package's declarations can bring it in with a reference directive.
- ⚠ tsc mode and the language server append cakebear's declarations to a
  lib file, which can't step aside per project, so there a project with
  @types/node still needs `skipLibCheck`: a known limitation until packages
  are bound (S4).
- The tests of it need @types/node's real files, which aren't vendored (2.7
  MB of someone else's declarations): `scripts/fetch-types-node.sh <dir>`
  fetches the pinned versions, CI runs it, and `CAKEBEAR_TYPES_NODE=<dir>`
  points the tests at them. Unset, those tests skip, saying so.
  `TestTypesNodeServerServes`, `TestTypesNodeTimersMatchNode` and
  `TestTypesNodeRefusals` hold it; 8 mutations RED.

Step 1, fetch, is done (S1 plan D2, D7, D11; `runtime/fetch*.go`,
`lower/fetch*.go`, `backend/emit_fetch.go`):
- The runtime's fetch is one process-wide net/http client, set to send and
  read as Node 24.18's fetch: Node's default headers (accept, accept-language,
  sec-fetch-mode, `user-agent: node`, `accept-encoding: gzip, deflate`,
  `connection: keep-alive`), `text/plain;charset=UTF-8` for a string body,
  no Referer on a redirect, at most 20 redirects, and gzip and deflate
  decoded by the runtime so content-encoding and content-length read as
  sent. Go writes the headers sorted and in canonical case: an accepted
  difference.
- `cache` isn't the no-op it looked: under the Fetch Standard no-store and
  reload send `Pragma` and `Cache-Control: no-cache`, and no-cache
  `Cache-Control: max-age=0` (found by the goldens). Next.js's `next`,
  `keepalive` and `credentials` are evaluated and dropped, as Node ignores
  them.
- A fetch runs on a goroutine and posts its completions to its domain as
  I/O, which runs after the timers already due, as Node's poll phase follows
  its timers phase (R18); a spawn's result keeps its place before timers,
  where the shim puts it. A body read whose bytes are in settles when the
  microtask queue drains, before any timer (R19). A fetch in flight is
  pending work, so a program or a request waits for it (R17). The body is
  read whole as it arrives.
- Response: status, ok, statusText (the wire's phrase, R8), url,
  redirected, type, bodyUsed, headers and text() (the Encoding Standard's
  UTF-8 decode: a BOM dropped, one U+FFFD per ill-formed subpart). Headers:
  get (null when missing), has, set, append, delete, getSetCookie, and
  `new Headers()` of an object literal or pairs; a response's are immutable.
- Failures are rejections, at Node's hop: a URL that isn't one, GET or HEAD
  with a body, a bad or forbidden method, a bad header, a scheme but http(s),
  the Fetch Standard's blocked ports, a bad cache mode, and `TypeError: fetch
  failed` for the network's, its cause Node's system error for a refused
  connection and a failed lookup, and the redirect limits'. Printed, and in
  an uncaught report, each is Node's byte for byte, cause and all; the
  report's header points at the program's fetch call.
- The runtime's Errors carry a cause and Node's system-error properties
  (agent s1-errors, `runtime/error.go`, `NewErrorWith`): `[cause]` after
  every own property, an error's block one level deeper than the error, a
  cycle through a cause as Node prints it, and JSON.stringify writing the
  properties and never the cause. The inspect and JSON goldens hold 1,213
  and 311 more outputs recorded from Node, after the old ones, which are
  byte for byte as they were; 23 mutations RED. An Error still never changes
  once made, so a program's own `new Error(m, { cause })` stays refused (S1
  plan D7): its cause could be any object.
- Recognised by the declaring file: lib.dom.d.ts, or @types/node's
  web-globals typed by undici-types (whose `json()` is `Promise<unknown>`).
- Refused by name: `json()` (step 2), bodies as bytes, Blobs, form data or
  streams, `clone()`, a Headers' iteration, a signal (step 5), a URL or a
  Request as the input, an init not written as an object literal, and a
  value of init's that may be undefined.
- `TestFetchMatchesNode` holds 7 programs to what Node 24.18 printed against
  the same in-process server (`testdata/fetch-goldens.json`, recorded by
  `TestRecordFetchGoldens` with `CAKEBEAR_RECORD_FETCH=<node>`), 20 runs
  each, the stderr of an uncaught failure's report too;
  `TestFetchFromHandlersUnderRace` serves 200 requests that each fetch
  upstream from a race build. 16 mutations RED.

Step 2, JSON.parse and a JSON value in an unknown, is done (S1 plan D3,
D4 (b); `runtime/json_parse*.go`, `json_object.go`, `unknown_object.go`,
`lower/unknown_json.go`):
- The runtime's JSON.parse is the spike's, written to V8's json-parser.cc:
  `TestJSONParseGoldens` holds it to what Node 24.18 made of 9,674 inputs
  (`testdata/gen-json-parse-goldens.mjs`): each value printed and
  serialised, and each SyntaxError's message, byte for byte.
- An object it makes is a `JSONObject`, an Object whose key table is
  shared by every object of the same keys in the same order, as V8's
  hidden classes are; its keys in V8's order, array indices first, and
  `__proto__` an own key, printed `['__proto__']`. The goldens found the
  table's cache taking `{}` and `{"": …}` for one.
- **A parse's SyntaxError is reported pointing into the data**, as Node
  reports it (R30): `<anonymous_script>:L`, that line of the data whole, and
  a caret at its column, or none for the end of the input; wherever it was
  thrown, after a catch's `throw e` too. Node's own reports for s1-node's
  cases hold it (`TestJSONParseReportsPointIntoTheData`).
- `JSON.parse(text)` and `res.json()` lower where the result fills an
  unknown's slot, which is how a program reads it: `const v: unknown =
  JSON.parse(s)`, an argument, a return. undici-types already types
  `json()` `Promise<unknown>`. Into anything else it is refused, saying to
  give it the type unknown (the checked cast into a data type is step 3).
  `json()` reads the body as text() does, a BOM dropped, and rejects with
  JSON.parse's own SyntaxError.
- An unknown narrowed to an object or an array is read as it is stored,
  an unknown, where TypeScript narrows it to a type the IR doesn't hold
  (`object & Record<"k", unknown>`, `any[]`): `"k" in u`, which sees what an
  object inherits too, `u.k` and `u["k"]`, `Array.isArray(u)`, `u.length` and
  `u[i]`, each unboxed where the checker narrowed the read further.
- Refused by name: a reviver, a result bound as `any` (in JSON's words, not
  any's), an element of a narrowed array bound as `any` (write `const x:
  unknown = u[i]`), and Array.isArray of a value whose type is known.
- `TestFetchMatchesNode` holds 10 programs more to Node, 20 runs each: every
  kind of value printed, narrowing, V8's messages, `res.json()` of good,
  bad, empty and BOM bodies, and 6 uncaught parse errors whose whole report
  is Node's but for its last line. 9 mutations RED.

Step 3, the checked cast, is done (S1 plan D4 (a), (c); `lower/cast.go`,
`backend/emit_decode.go`, `runtime/decode.go`):
- `u as T` of an unknown, and the `any` of JSON.parse, res.json() or an
  unknown's element filling a data type's slot (`const p: Page =
  JSON.parse(s)`, an argument, a return), decode into T's shape with a
  decoder the emitter generates per type cast to. It checks each value's
  kind, a required property's presence and null only where T admits it,
  as the IR holds T (a literal union as its base type); where a value
  doesn't fit it throws a TypeError at the cast, naming the path, what it
  is and what the type wants there (`$.items[0].id is a string, where the
  type Page wants a number`): Node erases the cast and carries on, an
  accepted difference.
- **Keys the shape doesn't name are kept, in place**: a decoded shape's
  struct holds their values after its fields, and its key table, one per
  key order and shape, lists them where the JSON did, so a program that
  passes the data on prints and serialises what Node would, and a property
  set after lands after them.
- A value that is already the type is itself, so `x as unknown as T` of a T
  is the same object (`===` holds), and an array of the element type the
  same array.
- `e satisfies T` changes nothing; `e as unknown` boxes; a cast between two
  types the IR holds is refused, as is one to a type holding a function,
  a promise or a host value, an extension type (not range-checked yet), an
  index signature or a union of objects (S2). `JSON.parse(s)` as a
  statement of its own, for its throw alone, lowers too.
- ⚠ The plan's decoder reads the text straight into T (the spike's 1.43×
  Node's parse). This one decodes the dynamic value JSON.parse made, which
  is one mechanism for `as` and for JSON alike: 3,000 parses and casts of a
  45 KB response took 1.17–1.27 s against Node's 0.33–0.35 s for the
  parses alone, the parse 1.02–1.15 s of it (measured under a load
  average of 49, so rough). The direct decoder is for the performance
  track.
- Tests: two programs held to Node, 20 runs each (keys kept and printed,
  an optional property written after, the double cast's identity, an
  Error out of a catch, primitives, unknown fields, res.json() typed and
  returned); `TestCastMismatches` holds 7 mismatches' messages and an
  uncaught one's report, pointing at the cast. 7 mutations RED.

Step 4, promises, is done (S1 plan D5; `lower/promise.go`,
`backend/emit_promise.go`, `runtime/promise_all.go`):
- `Promise.all` over an array of promises or of values, `Promise.race`,
  `Promise.resolve` (of a promise, the promise itself, R21; with no value,
  a promise of nothing) and `Promise.reject`, its reason boxed as
  `reject`'s is. They settle on Node's microtask hops, measured on Node
  24.18: all of none at once, a combinator a hop after the input that
  decides it, and the first rejection in time, a later one handled.
- **`const [a, b] = await Promise.all([fa(), fb()])`**: TypeScript types
  the literal a tuple, which the IR doesn't hold, so this form is lowered
  as one. Each element is held, a value as Promise.resolve makes it, the
  promise of them all awaited, and each name bound to its own's value,
  decoded where it is res.json()'s `any` (`const [i, p]: [Item, Page]`).
  `let` too, and holes; a default, a rest or a nested pattern is refused.
  `await Promise.all([…])` of different types as a statement is the same
  wait with nothing bound, and a literal of one type is an array.
- **An async function's `return p` adopts p** (`ir.Await.Adopt`,
  `AwaitAdopt`): V8 calls p's then from a job it queues on the return, so
  the function's promise settles two hops after a settled p, where
  `return await p` takes one, and as soon after a pending one as an await
  would. `return r.json()` decodes into the function's result.
- **So does an executor's `resolve(p)`** (`runtime/promise_adopt.go`): an
  executor calling resolve with a promise, anywhere in it, is given an
  adopt beside resolve and reject (`ir.ExecutorAdoptType`,
  `NewPromise.Adopting`), and each such call is a call of it, with the
  same job and hops. The promise is resolved from then on, though pending,
  so a later resolve, reject or throw does nothing, and resolved with
  itself it rejects with V8's `Chaining cycle detected` TypeError.
  ⚠ Inside a try, or a catch with a finally, it is refused: Node adopts p
  once the function has returned, so the finally runs first and the catch
  never sees p reject (measured), where an await in place would do both.
- Refused by name: `then`, `catch`, `finally`, `allSettled` and `any`
  (D1), a tuple bound to one name
  (`const t = await Promise.all([a(), s()])`, S2), a race of different
  types (a union), and a promise of nothing's value bound or printed.
- Tests: five programs held to Node, 20 runs each: every combinator's hop
  against a ticker logging one line a microtask, results and rejections
  of each form, the reference server's fan-out over fetch with casts,
  resolve(p)'s hops and its lock, and adoption after a try, in a catch and
  in a finally.
  `TestUnhandledThroughPromisesEndAsNode` ends five unhandled rejections
  as Node's, and `TestPromiseFanOutUnderRace` serves 200 requests, 8 at a
  time, each fanning out to three upstream GETs, from a race build.
  15 mutations RED.

Step 5, URL, URLSearchParams and AbortSignal.timeout, is done (S1 plan
D6, D2): the runtime by agent s1-url-rt (`runtime/url*.go`), the rest in
`lower/url.go`, `backend/emit_url.go` and `runtime/abort.go`:
- **The URL Standard's own parser**, not net/url, which differs from Node
  on 20 of s1-node's 37 URLs: the basic URL parser state by state, the
  host parser (IPv4 in every form, IPv6 compressed), the percent-encode
  sets and the serializer; every getter, every setter from its state
  override (bad values ignored), `toString`, `toJSON`, `URL.canParse` and
  `URL.parse`. `searchParams` is one object, live both ways. Where Ada,
  Node's parser, leaves the standard, twice, it is matched (measured).
- **URLSearchParams**: from a string, an object literal of strings or
  another one; its methods, `size`, the form encoding both ways, `sort`
  stable in UTF-16 order, and `forEach` over the live list, as Node's
  reads it. A URL and a URLSearchParams print as Node's custom inspects
  print them, and serialise as Node's toJSON gives them (an href, `{}`),
  in arrays and objects too.
- An invalid URL throws Node's TypeError with its `code`, `input` and
  `base`; the href setter throws Node's own coded one, which differs.
- `String(u)`, a template and fetch's input take a URL's href, and
  `u.pathname += "/x"` goes through the setter. A base that is a URL is
  taken as its href, as Node takes it (`${base}`).
- `fetch(url, { body: params })` sends the form encoding with Node's
  `application/x-www-form-urlencoded;charset=UTF-8`.
- **`AbortSignal.timeout(ms)` as fetch's signal** (R16): it rejects a
  fetch waiting for its headers, or a body read for its body, in the timer
  that fired, with Node's `DOMException [TimeoutError]` (an Error to
  instanceof, `TimeoutError: …` as a string); one signal can end several
  fetches, and one that fired before the call rejects at once. Its timer
  is **unref'd** (`timer.unref`, `Domain.unrefd`), as Node's is, so it
  keeps no program or request alive. A delay that isn't an integer from 0
  to 2^32 − 1 throws Node's `ERR_OUT_OF_RANGE`.
- Each is a host value of its domain: a handler or a spawn can't reach one
  made outside it, and a spawn's result holding one, an unknown holding
  one and throwing one are refused. `===` on one is refused.
- Refused by name: `AbortController`, `AbortSignal.abort` and `any`, a
  signal's members, URLSearchParams' iterators (forEach goes over its
  pairs), pairs as an init (tuples), `URL.createObjectURL`.
- Tests:
  - the runtime's goldens, 18,346 cases recorded from Node (parsing 9,441,
    setters 4,339, the params 2,980, printing 911), all passing outside
    two accepted sections (below);
  - three programs held to Node, 20 runs each: every member, printing,
    the form body, URLs in arrays and objects, a live forEach, and
    aborts before the headers, during the body, shared, fired early, and
    Node's errors for a bad delay;
  - `TestURLsInHandlersUnderRace` serves 200 requests, 8 at a time, each
    parsing its `req.url` and fetching an upstream URL built with
    searchParams under a signal, from a race build;
  - `TestAbortSignalKeepsNothingAlive`, `TestUncaughtAbortEndsAsNode` and
    `TestURLRefusals`;
  - 25 mutations RED (13 in the runtime, 12 in the rest).

Step 6, process.env, is done (S1 plan D8; `lower/env.go`,
`runtime/env.go`, `types/node-globals.d.ts`):
- A variable read by name or by a computed string key is a string or
  undefined, from the environment the program started with, decoded as
  UTF-8 as Node decodes it; `key in process.env` tests presence. A read
  the checker narrowed is the string, which nothing can make unsound.
- **Writes are refused by name**, assignment, compound, `??=` and delete:
  the environment would be state every request shares. With none, the
  table never changes, so a handler or a spawn reads it freely.
  process.env whole and process's other members are refused by name.
- A program without @types/node gets cakebear's own declaration of
  process, `env` alone and read-only (`types/node-globals.d.ts`), so a
  write or another member is a type error in TypeScript's words. A native
  build of a program with @types/node leaves it out with node-http.d.ts
  and lowers @types/node's (globals.d.ts, process.d.ts).
- Tests: `TestEnvMatchesNode` holds a program of every read to Node's
  output under a fixed environment, with cakebear's declaration and with
  @types/node's (`TestTypesNodeEnv`, which also refuses each write);
  `TestEnvInHandlersUnderRace` serves 200 requests reading it from a race
  build; `TestEnvRefusals`. 6 mutations RED.

Step 7, the race rule for I/O, is done (S1 done-check 10). It needed no
new rule: every I/O value is a host value, a promise, an unknown or an
object, which the rule already holds a handler and a spawn to.
- `TestIOServerUnderRace` serves 240 requests, 8 at a time, from a race
  build of one handler using all of S1's I/O: req.url parsed as a URL,
  process.env, a fan-out to four upstream fetches with headers under an
  AbortSignal, `res.json()` cast into a shape and returned, `JSON.parse`
  into an unknown, and an upstream failing on one path (a 502). Every
  reply is Node 24.18's for the same sources (recorded by
  `TestRecordIOReplies`), and no race is found.
- `TestIORaceRefusals` refuses a handler using each I/O value made outside
  it, directly and through a function it calls: a Response, a Headers, a
  URL, a URLSearchParams, an AbortSignal, a fetch's promise, JSON as an
  unknown, JSON cast to a shape that isn't frozen, a let it writes, and a
  spawn's Response. `TestIOSharedFreely` lets through what never changes:
  a string from process.env, a frozen const and process.env itself.
- The rule now names the host value it refuses (`a URL created outside
  it`), where every one was "a node:http value".
- The runtime's package-level state behind S1 is read-only tables or
  synchronised (`sync.Map`, `sync.OnceValue`): audited, and the race build
  holds it. 2 mutations RED: the rule blind to host values, and a decoded
  shape's key tables in a plain map, which the race build catches.

Step 8, S1 end to end, is done (S1 done-checks 11 and 14; 12 and 13 are
open, below):
- **Done-check 11:** `examples/fanout-server` is a JSON API in four modules
  that answers from an upstream. `/city/:id` asks for a city's forecast,
  alerts and air quality at once (`const [f, a, q] = await
  Promise.all([…])`), and `/compare?cities=a,b` for two to five forecasts
  (`Promise.all` over a `map`). Each call is a `URL` with headers under one
  `AbortSignal.timeout` for the request. It checks `ok` and `status`,
  casts `json()` into a typed slot (a forecast, keeping the upstream's
  `station`, which the type doesn't name) or narrows it as an unknown (the
  alerts), and answers JSON: 400 for a bad query, 404 for an unknown city,
  502 for an upstream that failed and 504 for one past the deadline. Its
  settings are `process.env`'s. Its upstream is a stub of its own,
  `upstream/`, which cakebear compiles too. Both built on the first try.
- `TestFanoutServerServes` holds 27 replies, status, `Content-Type` and
  body, and the number of upstream calls each made, to Node 24.18's for
  the same sources (`testdata/fanout-replies.json`, recorded by
  `TestRecordFanoutReplies` with `CAKEBEAR_RECORD_FETCH=<node>`). The
  upstream is reached through a proxy that answers 401 without the
  server's API key and `accept`, and counts calls and connections.
  `TestFanoutServerUnderRace` serves 216 requests, 8 at a time, from race
  builds of the server and the stub, with no race found.
- **Found by it, and fixed: fetch kept two idle connections a host**, Go's
  default (`http.DefaultTransport`'s `MaxIdleConnsPerHost`), and closed the
  rest after each use. A fan-out of five opened three connections a
  request: 60 five-way requests took 182 upstream connections, where Node
  took 5 (undici keeps every connection to an origin, for about four
  seconds idle: after 6 s idle the next request opened 5 new ones). Under
  load the machine ran out of local ports in seconds (`EADDRNOTAVAIL`,
  16,131 sockets in TIME_WAIT). The client now keeps every connection for
  4 s idle (`runtime/fetch.go`), and the same 60 requests take 5.
  `TestFanoutServerKeepsItsUpstreamConnections` holds it.
- 6 mutations RED: the server sending no API key, the runtime's
  TimeoutError named AbortError, the stub answering a day fewer, compare
  asking a city fewer, a decoded shape's key tables in a plain map (the
  race build), and fetch keeping two idle connections.
- **Done-check 14:** every gate is green (see the PR).
- **Done-check 12, CPU per request against Node, is not measured.** A
  bench for the reference server exists (`~/Desktop/cakebear/spikes/s1-cpu/`,
  on `h1load`); its smoke run is what found the connection bug, and it was
  stopped there (Zach, 2026-12-11). It is the performance track's to run.
- **Done-check 13, wx-next re-measured, is not finished:** the run was
  stopped part-way (`~/Desktop/cakebear/agents/s1-remeasure/`). It is the
  first act of planning S2, whose order it checks.

## M7 to M3

M7, decided 2026-11-10 at scope C and done 2026-11-10, was modules:
re-exports (`export … from`, `export * from`, re-exporting an import), the
program's own TypeScript source by any specifier the checker resolves
(tsconfig `paths`, package.json `imports`, a workspace package linked
through node_modules, a self-reference), and default exports and imports.
Its plan is `~/Desktop/cakebear/m7-modules-plan.md`, sized by
a measurement of wx-next with prototypes of each scope
(`spikes/m7-measure/`), Node's module semantics measured case by case
(`spikes/m7-node/`, R1–R26) and a spike of the lowering (`spikes/m7-go/`).
- **cakebear is a back-end server compiler** (zob, 2026-11-10), not a
  compiler for all of wx-next: what comes after M7 is ranked on wx-next's
  server-side code (done-check 11), and M7's stretch, namespaces used as
  `ns.member`, is dropped. It gained 0 files, and a server needs no
  namespace of its own modules, so `import * as ns` and `export * as ns
  from` of the program's own modules stay refused by name. ⚠ If namespaces
  ever land, the race rule's identifier walk (`race.go`, which skips
  `isMemberName`) and the capture walk (`closure.go`) must count
  `ns.member` as a reference first: through a namespace a handler reached a
  mutable object and a let-writing call, and built clean (m7-measure's
  r12).
- **On its own M7 lowers few more files, 9**, where the refusal counts said
  216: `collect` never followed a re-export or a non-relative import, so
  what stood behind one was never lowered, and the counts overstated it
  about 24×. What M7 is for is reach: at scope B the refused files reach
  294,636 module-entries more, against 5,834 at A, which makes every later
  milestone's projection honest. Re-measured on the prototypes' run, M8
  adds 44 files, M9 29, M10 15, M11 5, M12 5 and M13 318, where the counts
  said 978 in all; the order after M7 is decided at its end.
- It is compile-time only: no IR, runtime or backend change, and the
  generated Go of every example stays byte for byte what it was
  (done-check 12, `~/Desktop/cakebear/tools/same-go.sh`).

Step 0, what the research found in passing, is done (M7 plan D3, D11):
- `import { type T } from "./x"`, every name saying `type`, evaluates x, as
  under Node, which strips it to `import {} from "./x"` (R7). Since M3 it was
  erased, as TypeScript's plain emit drops it, so x's top-level code never
  ran: silently wrong. Of a package, or of anything else cakebear doesn't
  compile, it is refused with the fix, `import type { … }`, which evaluates
  nothing (two of wx-next's programs that lowered hold one).
- `export type { … } from`, `export type * from`, an `export { T } from`
  naming types without `type`, and a module's `export { T }` of a type it
  imports are erased, wherever they are from. They were refused, since the
  type-only test came after the checks for a module specifier and an
  import: `export type { … } from` alone was refused in the programs of 130
  of wx-next's clean files.
- A dynamic `import()` is refused in words naming it: its value is a
  promise of a namespace object, which cakebear doesn't build.
- The test against Node, `TestMultiFileMatchesNode`'s type-only program,
  holds which modules run for each form, and `TestTypeOnlyFormsFromAPackage`
  the package's.

Step 1, re-exports, is done (M7 plan D2; `lower/module.go`, `program.go`).
It needed no IR, runtime or backend change:
- `export { a } from`, renamed (`export { b as bee } from`), `export * from`,
  re-exporting an import (`import { f } from "./lib"; export { f }`), and a
  module of re-exports alone. A re-export makes no binding of its own: a
  reference to a name it re-exports refers into the module declaring it,
  through the checker's aliases, however long the chain (R1, R9). A local
  export shadowing a star's (R3) and a star never forwarding default (R4)
  are the checker's too.
- An `export … from` is a module request, as an import is: `collect`
  follows it into the program, and it joins `ir.Module.Imports` at its
  place, so a module's imports and re-exports are evaluated together in
  source order, each before the module's body (R8). A cycle through
  `export *` settles as an import cycle does.
- Refused by name: a re-export from a package, a declaration file or a
  JavaScript module, as an import from one is; `export * as ns from` (see
  below); re-exporting a default, `export { default } from` and
  `export { x as default } from` (step 3); and exporting what a module
  imports from outside the program, such as node:http's `createServer`.
- The race rule and frozen consts see through every re-export, since
  each reference already resolves to its declaration: a handler calling a
  let-writing function through a barrel, `export *` or a re-exported
  import is refused, and one reading a frozen const through a barrel isn't.
- `TestReexportsMatchNode` holds seven programs to Node, 20 runs each: R8's
  three mains, R9's chain, a cycle through `export *`, a re-exported
  import and R3's shadowing star. `TestUncaughtReportsNameTheDeclaringFile`
  holds the report of a throw reached through `export { } from` at the top
  level and through `export *` in a timer to Node's: the declaring file and
  the throw's line, whatever path the call took (R26).

Step 2, the program's boundary, is done (M7 plan D4–D6, D10;
`lower/boundary.go`). It too is lowering alone:
- A module is the program's own when the checker resolves its specifier,
  however it is written, to a TypeScript source file, not a declaration
  file, whose real path isn't under node_modules: a relative path, with an
  extension or without, a tsconfig `paths` alias, a package.json `imports`
  entry, a workspace package linked through node_modules (which TypeScript
  takes at its real path, R22), or a package's own name. One file is one
  module, evaluated once, whatever specifiers reach it (R11), and a reached
  module is checked under the importing project's options, as by `tsc -p`
  (D9).
- Specifiers only TypeScript resolves, an extensionless one, `.js` naming
  a `.ts`, a directory or an alias, are taken as a bundler takes them (D6):
  Node fails to load those, an accepted difference.
- Refused by name, each saying what to do:
  - a package, as before, until M13;
  - a workspace package typed by its built `.d.ts`: point its `types` at
    its source, or list a source condition before `types` (R23);
  - TypeScript source really under node_modules, which Node refuses to
    strip (R22);
  - one file reached by two paths, through a symlinked directory and
    directly, which TypeScript checks as two source files with symbols of
    their own where Node runs one module (D5): every import reaching
    either is refused;
  - a JavaScript module, as before.
- The tests run the same sources under Node (D10): one importing through
  `paths` with `cmd/cakec/testdata/paths-hook.mjs`, a `registerHooks`
  resolve hook passed to `--import` that leaves Node's output byte for byte
  as it is (R24), and a workspace through a node_modules symlink the test
  makes. `TestOwnSourceByAnySpecifierMatchesNode` holds four programs to
  Node, 20 runs each: an `@/` alias and a relative path reaching one
  module, package.json `imports`, a workspace link, and a self-reference.
  `TestBoundaryRefusals` holds the refusals, and
  `TestUncaughtReportsThroughAnAliasAndALink` a throw's report through an
  alias and a link to Node's.

Step 3, default exports and imports, is done (M7 plan D7; `lower/defaults.go`).
Lowering alone again:
- A default export is a top-level binding of its module, named by what it
  declares (R12): `export default function f` is f, a function declaration,
  hoisted and live (R13, R14); an anonymous default function is a function
  declaration named `default`, which the emitter's mangling makes a Go name;
  `export default <name>` of a const or a function is that binding.
- Any other `export default`, of a let's name, a call or any other
  expression, is a hidden const named `default`, evaluated at its place in
  the module's body (R13). That is Node's snapshot (R14): after
  `let v = 1; export default v; v = 2`, an importer reads 1. Resolution stops
  at the hidden const when an alias chain passes through an
  `export default <name>` whose name isn't a top-level const or function.
- `export { x as default }` is x, live, and of a let is refused as exporting
  a let is. `import d`, `import { default as d }`, `import d, { a }`,
  `export { default } from` and `export { default as x } from` all work
  (R15). A default class waits for classes (M12).
- The race rule sees through a default as through a name: an anonymous
  default function and a default arrow are callables it summarises, a
  hidden const holding a function it can't see into (a call's result) is
  refused as opaque, and one holding an object counts as shared, worded as
  the default of an expression; one holding a primitive is shareable.
- `TestDefaultsMatchNode` holds five programs to Node, 20 runs each: every
  default the subset holds through every import form, an expression's place
  in the body, a let's snapshot, a default function read across a cycle
  before its module runs, and re-exported defaults.
  `TestDefaultsUnderTheRaceRule` holds the race rule through each kind.

Step 4, the race rule and frozen consts across modules, is done (M7
done-check 6). It needed no change: every reference the rule and the frozen
check look at already resolves to its declaration, through re-exports,
aliases, workspace links and defaults (steps 1–3). What it adds is the
proof:
- `TestModulesServeUnderRace` serves 200 requests, 8 at a time, from a
  race-detector build, which it checks is one, of a server whose handler
  reads frozen consts and calls functions through a barrel's `export *` and
  `export { } from`, a `paths` alias, a workspace package's node_modules
  link and default imports, one a frozen const exported by name: every
  reply Node 24.18's for the same sources, no race found.
- `TestModulesRaceRefusals` refuses, naming the declaring module, a handler
  calling a let-writing function through an alias to a barrel, reading a
  mutable array through a workspace link, calling a let-writing default
  function through one, and reading a default object through an alias.
- Mutations: the rule not following aliases lets all four through; frozen
  consts refused, or a const's default taken for a hidden const, fails the
  race build's server.
- A default export of an object literal is never frozen: the subset has no
  `as const`, so its type is mutable. The refusal says to declare a frozen
  const and `export default` its name, which is.

Step 5, M7 end to end, is done:
- Done-check 10: `examples/workspace` is a server in a workspace, an app in
  `app/` and a package, `@example/forecast`, in `packages/`, linked into
  `node_modules` by a symlink the repo holds, as a package manager links a
  workspace. The app imports its own modules through an `@/` alias and the
  package by name; the package's barrel re-exports a frozen const and a
  default export, and the app renders a page of HTML from them.
  `TestWorkspaceServerServes` holds six requests' status, `Content-Type`
  and body to Node 24.18's, and `TestWorkspaceServerUnderRace` serves 200 of
  them, 8 at a time, from a race-detector build, with no race found.
- `cmd/cakec/testdata/paths-hook.mjs` reads a tsconfig as TypeScript does,
  comments and trailing commas included, where it took plain JSON.
- Done-check 12: the generated Go of every example M7 began with is byte for
  byte `09a2fbb98d`'s (`~/Desktop/cakebear/tools/same-go.sh`, which builds
  both sides from one path, since sites embed the source's path).
- Done-check 11, wx-next re-measured with the real lowering
  (`~/Desktop/cakebear/agents/m7-remeasure/`, at `dc4fb93649` on the same
  wx-next commit as the plan's measurement):
  - **261 of its 3,466 clean `.ts` files lower (7.5%), from 252 (7.3%)**:
    +9, exactly the plan's projection at scope C, and the same 9 files. 0
    panics, every lowered file builds, a second run identical on all 9,250
    files. `.tsx`: still 0 of 1,985.
  - Reach, what M7 is for: 1,333 refused files reach 300,779 more
    module-entries than before. A program's median size went from 1 module
    to 2, its p90 from 5 to 105, and 291 programs now hold over 1,000
    modules, which lowering handles (the slowest file 1.45 s, builds
    included). Only 40% of refused files are refused in their own code
    alone, so a large program's refusals mostly come from modules it
    reaches (the plan's risk 2).
  - M7's own blockers are gone: `export … from` was the only blocker of
    195 files and non-relative own source of 17; both are 0, and every
    module form still refused blocks 0 files alone.
  - The roadmap behind M7, over the whole codebase: M8 +44, M9 +29, M10
    +15, M11 +5, M12 +5, M13 +299, to 658 (19.0%), M14 +0, an upper bound
    since packages aren't followed. Taken next alone, intersections unlock
    84 files and `Record` 57, against M8's 44, M10's 8, M11's 2 and M12's 5;
    after M14, intersections would still be the only blocker of 230 files.
    The order is decided on wx-next's server-side code instead (above), from
    a roadmap proposal for zob.
- Found by the re-measurement, and fixed:
  - silently wrong: `import { default as d }` and `export { default as x }
    from` of a snapshot default (a let's name, `o.p`) counted as naming
    types alone, so the module request was erased and the module ran out
    of Node's order, or the build was refused in words naming no fault.
    `TestDefaultsMatchNode` holds both forms to Node now; step 3's tests
    reached a snapshot only through `import d`.
  - `declare global { … }`, `declare module "x" { … }` and a namespace of
    types alone were refused as module declarations, though Node strips
    them and TypeScript emits nothing: erased now, as interfaces are
    (`strippedNamespace`). M7's reach had taken the files whose programs
    hold one from 21 to 472. A value one declares, `declare global { var
    BUILD: string }`, has no code, and is refused where it is used: an
    ambient declaration is no part of the program (`inProgram`), where
    before it would have lowered into a reference to nothing. A top-level
    `declare const x: T` is the same: it printed Go's zero value where Node
    throws a ReferenceError (m7-remeasure's Hono-app run), and is refused
    where read now, as a `declare function` is where called; neither is
    refused for being declared. A namespace with code stays refused.
  - wording: a `.json` import said it was a JavaScript module, and an
    import TypeScript resolves to no module, a script's or an untyped
    package's, said it "resolves to no module".

The serving perf step, before M7, is done (`~/Desktop/cakebear/perf-serve-plan.md`,
zob's call on 2026-10-27, from M6's profile of the string builders):
- **Framing and connections as Node's** (`runtime/http.go`, `frame`):
  `res.end(body)` before `writeHead` has a Content-Length, a response after
  it is chunked, in one write, and HTTP/1.0 closes the connection unless the
  program set a length. `TestResponseFramingMatchesNode` (28 cases) and
  `TestConnectionsMatchNode` (48) hold it to Node, where 10 and 33 differed.
- **Integers below 2^53 printed by `strconv.FormatInt`** in `NumberToString`,
  which is what Number::toString gives there.
- **The accumulator's ASCII test is lazy:** an append scans nothing, and a
  `.length` read scans only what was appended since the last.
- **The split-surrogate tests at a seam** are one inlined expression each.
- ⚠ **The CPU bench compared unlike things until now.** `ab -k` speaks
  HTTP/1.0, where Node keeps no connection unless the program set a
  Content-Length, and the route server never does: every run since M5 had
  Node on a connection per request and cakebear on one, which is where
  "0.66× Node's CPU" came from. The bench now takes an HTTP/1.1 client,
  `spikes/m6-cpu/tools/h1load`, which keeps every connection, all three
  servers' alike (`--client`). M5's and M6's numbers below are marked.
- **Like for like, on macOS** (`spikes/m6-cpu/results/perf-serve-mac/`,
  HTTP/1.1, 216 runs, every response byte for byte as Node's), CPU per
  request against Node's, before the step and after it:

  | workload | c=1 before | c=1 after | c=8 before | c=8 after |
  |---|---|---|---|---|
  | route server, 4 routes | 1.30× | 1.30× | 2.86× | 2.95× |
  | string builders, `/concat` | 2.75× | 1.29× | 3.99× | 1.90× |
  | string builders, `/join` | 2.88× | 1.69× | 4.24× | 2.69× |
  | the 15-day page, 92 KB | 3.48× | 1.39× | 3.08× | 2.62× |

  - Throughput: at c=1 the route server and the page serve what Node does
    (0.96–1.01×), `/concat` 1.08×; at c=8, 1.22×, 1.75× and 3.2×, on
    several cores to Node's one, in 20–23 MB against 108–113.
  - At c=8 cakebear's CPU per request rises (the route server's 27 µs to
    40) where Node's falls (20 to 13), its one event loop batching: the
    parallel server pays in scheduling.
  - The route server's 2–3% more at c=8 after the step is probably the
    chunked framing Node's rules call for where net/http sent a length,
    not verified.
  - The 15-day page is the hypermedia survey's (`agents/hypermedia-survey/`,
    its own code); its "matches Node at c=1" was over `ab`, where Node paid
    about 390 µs a request for the connection.
- **Like for like, on Linux** (`spikes/perf-serve/`, Docker, Node 24.18 on
  Alpine, arm64, 252 runs, every connection kept, every body Node's):

  | workload | c=1 before | c=1 after | c=8 before | c=8 after |
  |---|---|---|---|---|
  | route server, `/items` | 1.30× | 1.32× | 3.15× | 3.17× |
  | string builders, `/concat` | 1.71× | 0.99× | 2.31× | 1.34× |
  | string builders, `/join` | 1.82× | 1.25× | 2.83× | 2.39× |
  | the 15-day page | 1.32× | 1.15× | 2.29× | 1.93× |

  - macOS's larger gap in building is mostly macOS: Go's darwin-only
    `madvise` was a third of it in M6's profile.
  - **GOGC=400, measured and not adopted** (the plan's item 5, zob's call):
    against the default it cuts the builders' and the page's CPU by
    22–37% (`/concat` 0.67× Node's at c=1, the page 0.89×) and the route
    server's by 0–6%. On macOS M6's profile measured 17–22% less CPU.
  - **GOGC=200 is every compiled program's default since 2026-11-10**
    (zob's call, `runtime/gc.go`), unless its environment sets GOGC, `off`
    included. Its memory was measured on Linux first
    (`~/Desktop/cakebear/spikes/gogc/`, 144 runs at 1, 8 and 32
    connections, every body Node's): 400 peaked at 1.5× Node's memory with
    32 connections building strings (`/concat` 403 MB, `/join` 434), so
    it wasn't taken; 200 peaks at 0.78× Node's at worst there (234 MB to
    300), and at 0.2–0.3× with one connection. CPU per request against
    Go's default: 0.72–0.98× at 200, 0.62–0.98× at 400. Idle memory is
    8.7 MB at any setting, Node's 80. The tables above, and their memory
    figures, are at Go's default. `TestCompiledProgramsCollectAtGOGC200`
    reads the first collection's heap goal from `GODEBUG=gctrace=1`.

M6, decided 2026-10-20 and done 2026-10-27, was errors: `throw`,
`try`/`catch`/`finally`, `Error` and its built-in kinds as values, rejection
through `async` and `await`, and `unknown`, which is what a `catch` binds.
Its plan, decided at scope B, is
`~/Desktop/cakebear/m6-errors-plan.md`, sized by a measurement of wx-next
(`spikes/m6-measure/`), Node's behaviour measured case by case
(`spikes/m6-node/`) and a spike of the Go it compiles to (`spikes/m6-go/`).
On its own M6 lowers few more files, 7, since error handling lives in the
I/O code packages and imports block first; once M7 to M13 land, scope B is
worth 122 files to scope A's 64. Its stretch, `.catch`, `.then(f, g)`,
`.finally` and `Promise.reject`, was left out when step 7 closed it (zob,
2026-10-27): it is worth 5 files more than B once M13 lands, since packages
and imports block the files using it first. Those methods wait with
`Promise.all`, refused since M2, until packages make them reachable.

Step 0, what the research found in passing, is done (M6 plan D11):
- `res.writeHead` converts its status as Node's `statusCode |= 0` does,
  ToInt32, and refuses only what that leaves outside 100 to 999, naming the
  status as it was passed: `200.5` sends 200, and so does 2^32 + 200, where
  cakebear refused every fraction since M1. `TestWriteHeadStatusMatchesNode`
  holds 18 statuses to what Node 24.18 sent or threw.
- A bad port is refused in Node 24.18's words, `options.port should be >= 0
  and < 65536. Received type number (70000).`, which it wasn't.
- The refusals of `reject` and `JSON.parse` said errors come in M3 and that
  `JSON.parse` waits for M5; they say what is true now, and their tests hold
  the whole message.
- A 1xx status is an accepted difference: Node sends it as the whole
  response, and net/http only as an informational one.

Step 1, the IR, is done, with nothing lowered to it yet (`ir/errors.go`):
- `ir.Unknown` (`KindUnknown`) is `unknown`: a value of any type the subset
  holds, undefined and null included. Anything flows in through a `Box`,
  and out only through an `Unbox`, a narrowing, checked as an `Unwrap` is
  (D5). A `Box`, and a `Throw`, take only data, nothing holding a function,
  a promise or a host value: what an unknown holds is printed and
  serialised as it is at run time, where nothing could refuse it.
- `ir.Error` (`KindError`) is an Error of one of the built-in kinds,
  `Error`, `TypeError`, `RangeError`, `URIError`, `SyntaxError`,
  `ReferenceError` and `EvalError`: one type for all of them, since
  TypeScript's libs declare each as an Error with nothing added, and the
  value carries its kind (D4).
- The nodes: `Throw`; `Try`, a body, a catch binding an unknown (or
  `catch {}`) and a finally; `NewError`; `ErrorGet`, of `message`, `name`,
  `stack` and `cause`, typed as the libs declare them; `Box` and `Unbox`;
  `InstanceOf`, of an unknown, an Error or a maybe of one; and `TypeOf`, of
  an unknown, since anything else's tag is known while compiling.
- `Program.Validate` holds each to its types, looks inside every block of a
  try, and holds a return in any of them to its function's result. The
  backend refuses all of it by name until steps 2 and 3
  (`TestErrorsAreRefusedForNow`), and the order pass knows the new
  expressions' operands, where it would have panicked.

Step 2, the runtime, is done, with nothing lowered to it yet
(`runtime/thrown.go`, `error.go`, `unknown.go`, `uncaught.go`):
- `throw v` is `panic(&Thrown{V: v, Site: site})`, and a try is a literal
  run by `Try` or `TryK`, whose deferred `Catch` takes back only a
  `*Thrown` and raises anything else again inside the deferred call, so a
  Go panic keeps its stack and passes every catch and finally (D2, D3).
  `Rethrow` ends a finally.
- `*Error` is an Error of a built-in kind, with a message and, for one of
  Node's own, its code (D4). It has no frames: its stack is `Name:
  message`, so `console.log` prints `[Error: m]`, with a `{ code: … }`
  block, as Node prints under `--stack-trace-limit=0`. `ErrorToString` is
  R26's, and `JSON.stringify` writes `{}`, or `{"code":…}` (R27). An Error
  never changes, so domains can share one.
- An unknown is a Go `any`: nil is undefined, `Null` null, and anything else
  as the subset holds it; never a Maybe, which `BoxMaybe` makes the value
  its state is, so Go's `==` is `===` (D5). `Unbox` and `UnboxMaybe` are
  checked as `Must` is; `TypeOf`, `InstanceOf`, `TruthyUnknown` and
  `UnknownToString` are typeof, instanceof, truthiness and ToString, and
  inspect, `JSON.stringify` and join take an unknown's values wherever
  they are: an undefined one is left out of an object and null in an
  array, as a maybe's is.
- A `Site` is a place in the source: file, line, UTF-16 column and the
  line with its types blanked, which the emitter makes at package level and
  passes by pointer (`backend/emit_site.go` passes nil until step 3). A
  throw carries its statement's, a `new Error` its own, and a runtime
  function that throws the call's. One with no line gives the report its
  location alone, and one with no file is no site.
- An uncaught throw ends the program as Node's ends (D6): the generated
  main defers `Exit` in place of `Flush`, which writes the output so far,
  then Node's report, then exits 1. The report is `file:///…:LINE`, the
  source line, a caret where Node puts it (a tab copied, the column in code
  units over the line's bytes, as Node reads it), a blank, the error as
  inspect prints it, a blank and `cakebear <version>`; a non-Error has a
  blank line first and none after the caret. It points where R6 says for
  the context the domain was running: an Error's creation at the top level
  and in a microtask, the throw in a timer, the listen callback and a
  handler; where Node points into its own code, at the program's throw or
  call. Three tests hold 15 cases, programs written as the emitter writes
  them, to Node's reports (`testdata/gen-uncaught-goldens.mjs`).
- The runtime's 12 Node-throws sites, `Maybe`'s 10 throwing unwraps and
  listen's bad port throw Node's error, name, message and code, at the
  call's site (D9, R32–R37). A write after `end` fails on the next tick,
  uncatchable, worded as Node's. What Node does something else for, and
  the `i32` zero-divisor checks, stay panics.
- A throw nothing catches in a request handler ends only its request (D8):
  the report goes to stderr, the connection is dropped before `res.end()`
  and the response stands after it, and the server serves on.
- The runtime never calls program code under a lock or midway through
  changing a value, since a throw unwinds through it (D10); `sort` sorts a
  copy (`TestThrowsThroughCallbacksMatchNode`, R23).
- The inspect and JSON goldens hold 836 and 233 more outputs recorded from
  Node with Errors and unknowns, String() of each too, in sections after
  the old ones, which are byte for byte as they were.

Step 3, throw and try lowered and emitted, is done (`lower/errors.go`,
`backend/emit_try.go`, `emit_errors.go`, `emit_site.go`; see "Since M6 step
3" in the language subset):
- `throw` panics a `*Thrown`, its value boxed as an unknown holds it. A try
  block is a literal run by `Try`, or `TryK` when it can leave by `return`,
  `break` or `continue`: it returns a code for how, acted on in the try's
  own place once the finally has run, and a return's value waits in a
  variable the first try it can leave declares, so it is taken before the
  finally runs (R20). The finally, and a catch with none after it, are
  emitted in place, so their own exits replace the pending one (R21), and a
  try inside one uses the outer's variable; a catch before a finally is a
  literal too, so a throw from it still runs the finally. A function
  literal inside a try has its own returns.
- `unknown` is a type everywhere: a value into an unknown's slot is boxed,
  and a read the checker narrowed is unboxed, checked, as a maybe is. A slot
  a library's own declaration types `unknown` where cakebear has a type of
  its own (`some`'s predicate, `Number.isInteger`'s argument) is no slot the
  IR holds, so nothing is boxed into it, as M5's `emptyOutside` does for
  maybes. One only an instantiation makes unknown, `unknown[]`'s push, is a
  slot like any.
- Every place an error's report may point at is one entry of a site
  table, `&ts_sites[N]`, its column converted to UTF-16 units. Its line is
  `ir.Module.Lines`: the source with its types blanked as Node's strip mode
  blanks them (`lower/strip.go`), byte for byte on 703 recorded cases and on
  8,693 of the 8,731 conformance files Node strips (the rest TypeScript
  reports errors in, but one clean file swc parses otherwise).
- A report's caret is where V8 records the operation that threw, not where
  its expression starts (`lower/caret.go`, measured on Node 24.18): a read
  or a method call at the property's name, an element at its `[`, a write
  at its operator, `in` at its operator, `for…of` at the iterable, `delete`
  at the object or, for a name, at the `delete`, and `--x` at x. Lowering
  puts it in `ir.Span.Caret`, a `Pos`, since a call can put the name on a
  line of its own, and an access's failure points where the node making it
  does.
- `never`, which a function ending in a throw returns, is void, and
  `return fail()` of one is the call, which doesn't come back.
- Found and fixed, while lowering: `console.log(u, …)` with an unknown first
  could print a `%` in it as a format, and is refused as a string first is;
  the unsettled-await warning named the file as `file://` and the raw path,
  where Node writes `pathToFileURL`'s href.
- Found and fixed by the end-to-end tests and agent m6-sweep, which held 104
  programs to Node:
  - silently wrong: `x ?? d` and `x ??= d` on an unknown never used d; a
    `const` unknown from a call counted as frozen, so a handler or a spawn
    could read an object another domain wrote, a data race `-race` caught;
  - invalid IR or a failed go build: a bare return in a function returning
    an unknown, `p?: unknown`, an unknown parameter left out, push,
    includes and indexOf on an `unknown[]`, a literal returning its own
    type in a `=> unknown` slot, `return fail()`, a try in a finally or in
    a lone catch of a try that returns, and `res.end(c ? a : b)`, whose
    branches took the maybe of end's optional chunk (since M5);
  - refused though supported, or in words that misled: `await` into an
    unknown's slot, `e?.message`, `String()` of an `Error | null`, join over
    unknowns and Errors, an array literal in an unknown's slot, a
    `number[]` into an `unknown[]` (now refused by name), and `x!.toString()`
    on an empty x, which said Node carries on where it throws reading
    toString;
  - an `unknown[]` read past its end panicked; it is undefined there, as for
    an array of maybes.
- `TestErrorsMatchNode`, `TestNestedTrysMatchNode`, `TestUnknownsMatchNode`
  and `TestUnknownFlowsMatchNode` hold programs to Node, 20 runs each;
  `TestUncaughtThrowsEndAsNode` four uncaught throws' ends, and
  `TestUncaughtReportsQuoteAsNode` 35 whole reports, byte for byte but the
  path and the version.

Step 4, rejection, is done: the runtime by agent m6-async-rt
(`runtime/promise.go`, `rejection.go`, `parked.go`, `spawn.go`), and
`reject` lowered (`lower/async.go`):
- A Promise executor is `(resolve, reject) => void` (`ir.ExecutorType`), and
  `reject` takes its reason as an unknown holds it (`ir.RejectType`): a call
  boxes it, whatever TypeScript's `any` let through, and `reject()` passes
  undefined. An executor declaring only resolve is padded to that.
- A throw out of an async body or an executor rejects its promise, and so
  does `reject`. A throw before the first await rejects, and the caller
  carries on (R15). A promise settles once, and a later resolve, reject or
  executor throw is ignored without a word (R16). `Await` of a rejected
  promise throws the same `*Thrown` again, so a catch binds the very value
  (R18), and a rejection takes a resolution's microtask hops (R17):
  `order-await.ts`, m6-node's c3-02, holds 36 lines of them to Node.
- Each drain ends as Node's `processTicksAndRejections` does, checking the
  promises rejected since the last with nothing awaiting them; one awaited
  later in the same drain is handled (R11). The first still unhandled ends
  the domain with an `*unhandledRejection` no try can catch: main reports it
  and exits 1 after its output (R9, R10), a request ends alone (D8), and a
  spawned domain raises it in its caller. `Exit` drains main once more, so
  a program that never runs the loop is checked too.
- The report of an Error rejection is an uncaught throw's, pointing where
  the error was made, as Node's points at its top frame (R12). Any other
  reason is Node's `UnhandledPromiseRejection` as under
  `--stack-trace-limit=0`, `[UnhandledPromiseRejection: … reason "m".] {
  code: 'ERR_UNHANDLED_REJECTION' }`, the reason named as V8 names it
  (`[object Array]`, `#<Object>`), after the excerpt of the throw that
  rejected the promise, and none for `reject(v)`, which has no site (R13).
- A top-level await's rejection is an uncaught throw, not R13's report
  (R14), five microtasks after it, as Node's loader reports it
  (`moduleHops`, measured on Node 24.18: the awaits in its ESM loader, so a
  later Node may differ, which the tla goldens would show at once).
- `spawn`: a throw out of fn, or a rejection of the promise it returns,
  rejects the spawn's promise in the caller, the reason copied while the
  spawned domain may still run (D10). A failure nothing in the spawned
  domain catches is uncaught in its caller before the result, as under
  Node, and after it is reported, ending the program when main spawned it.
- The parked registry (D7): a domain that will never run again ends the
  async calls still waiting in it, each resuming into `runtime.Goexit`,
  which runs none of the program. That domain is a request that failed, ran
  out of work or finished its work after the response, or a spawned domain
  that is done. 100 requests left 100 goroutines behind without it, on each
  of five ways a domain is abandoned, and none with it; an await costs
  3.8 ns more, 1.5%.
- Fixed: a spawn's result went to its caller uncopied while a call parked in
  the spawned domain could still change it, a data race `-race` reports.
  "May still run" counts queued microtasks and parked calls now, not only
  timers.
- 38 runs recorded from Node (`testdata/gen-async-goldens.mjs`), of 19
  programs written as the emitter writes them, hold stdout, the exit code
  and the report, 20 runs each for main, and a handler's response and
  report. Through cakec, `TestRejectionsMatchNode` holds a program of every
  way a rejection arises to Node, 20 runs, `TestUnhandledRejectionsEndAsNode`
  six unhandled ones' ends, and `TestAsyncHandlerRejectionDropsOnlyItsConnection`
  an async handler's.

Step 5, the race rule for errors, is done (`lower/frozen.go`; plan D10,
amended 2026-10-27 by zob's call):
- An Error is frozen wherever it came from, so a request handler or a
  spawned function may use one made outside it, alone, as a maybe, or in a
  frozen const. The plan's D10 refused it because `message` is writable, but
  since step 3 lowering refuses every write to an Error's fields, it has no
  other field a program can reach, and the runtime sets its own only while
  making one: an Error never changes once made. ⚠ Revisit when an Error
  gains a field that can change, Error's options (a cause) or the program's
  own Error classes (M12).
- An unknown is never frozen (step 3's sweep), since it may hold an object
  that changes. A spawn's rejection reaches its caller copied while the
  spawned domain may still run (step 4).
- Done-check 7: `TestThrowingHandlersUnderRace` serves 200 requests, 50 at a
  time, from a race-detector build, which it checks is one. Its handler
  throws at once, rejects after an await, catches and answers 500, reads an
  Error made outside it, and catches a spawn's throw of that Error: no race,
  every answer as Node's where Node answers, the throwing ones dropped, and
  the server serving on. An Error the runtime wrote to on each read fails
  it with data races (mutation).

Step 6, console's other members, is done (`lower/console.go`,
`runtime.LogError`):
- `console.info` and `console.debug` write where `console.log` does, and
  `console.error` and `console.warn` to stderr, all formatted as `log`
  formats them, as Node 24.18 does (measured). `ir.ConsoleLog.Stderr` marks
  the two.
- stdout is buffered and stderr isn't, so `LogError` writes what stdout
  holds first: where the two streams meet, a terminal or one pipe, the lines
  are in the program's order, as Node's, which writes each at once.
  `errMu` is taken inside `outMu`, the one order the two are held in.
- `console` is recognised as the global no module of the program's own
  declares, not by its spelling, so a program's own `console` is an
  ordinary value. Any other member of console is refused by name.
- `TestConsoleStreamsMatchNode` holds stdout, stderr and the two in one
  pipe to Node's, 20 runs, and `TestConsoleInHandlersUnderRace` logs
  through every member from handlers in a race-detector build.

Step 7, M6's end to end, is done:
- `examples/route-server` grew errors (check 9). A bad query is a
  `RangeError` that query.ts throws (`?limit=abc`) or the `URIError` that
  `decodeURIComponent` throws (`?q=%E0`), and a missing item or route is a
  plain `Error`. `route` catches each at its top, answers 400 or 404 with
  its message, and rethrows anything else. `TestRouteServerServes` holds 29
  replies to Node's, and `TestRouteServerUnderRace` serves them from a race
  build.
- Check 10 re-measured wx-next (`spikes/m6-remeasure/`, agent
  m6-remeasure), M5's end and M6's on the same snapshot:
  - **Clean `.ts` files that lower:** 239 of 3,367 at M5's end (7.1%) and
    244 at M6's (7.2%). Of the 3,059 with runtime code, 108 and then 113.
  - **Clean:** 0 panics and 0 regressions, file by file, and every lowered
    file builds.
  - **The plan projected 7 more.** try, throw and Error alone blocked 8
    files: 3 of them lower, and the other 5 reach `URL`, `Intl`, `fetch` and
    `Date` inside their try blocks. 2 more lower through an unknown narrowed
    by `typeof`.
  - **M6's own refusals:** try, throw and Error went from 820 files to 0,
    and unknown from 704 to 64. Behind them, lowering now reaches `as`, with
    267 files casting an unknown, and `any`.
- Fixed, from what check 10 found. None was any file's only blocker, so
  the count stays:
  - **A regression from M5:** `||`, `&&` or `?:` as what a callback returns,
    where the library types the result unknown (filter's, find's, every's),
    in 74 files. Each operand was boxed, so `||` and `&&` were refused and
    `?:` was invalid IR. An operand of `||` or `&&` now takes the whole's
    slot, and the whole is boxed once.
  - **Shapes M6 meant to lower but refused:**
    - an optional chain whose last link reads an unknown (53 files);
    - a shorthand property into a field typed unknown (37);
    - a `?:` choosing between a value and an unknown (9);
    - an array literal typed `unknown[]` by its own elements (6).
  - **`typeof` of a value whose type isn't unknown** is tested on it boxed.
    A maybe's tag is its state's, which the refusal said was known while
    compiling, and such a check of a known type is common defensive code.
  - `TestUnknownSlotsMatchNode` holds a program of every shape to Node, 20
    runs.
- Done-check 11, CPU per request at M6's end (`spikes/m6-cpu/`,
  2026-10-27), against M5's end in the same run on M5's route sources:
  - **M6 cost nothing.** The route server takes 0.64–0.67× Node's at one
    connection at both commits, and 1.15–1.41× at eight, with 3.3–4× Node's
    throughput, in 22 MB against Node's 170. ⚠ Not like for like: `ab -k`
    speaks HTTP/1.0, where Node keeps no connection the program gave no
    Content-Length, and cakebear kept every one, so Node paid a connection
    per request. The serving perf step has it like for like.
  - **The string builders** take 2.3–2.4× Node's at one connection and
    3.5–3.8× at eight, as at M5's end.
  - **A throw and catch per request**, the grown server's 404, costs
    cakebear about 0.6 µs and Node about 5.4, since an Error here has no
    frames to capture.
  - 480 runs valid, 0 invalid, and 76,344 responses compared with Node's
    byte for byte.
- A profile of the string builders (`spikes/m6-cpu/PROFILE-2026-10-27.md`)
  puts their gap in cakebear's string runtime more than in V8 against Go.
  On Linux, three costs are about a third of building's CPU: number
  formatting with no integer fast path, the ASCII scan on every append, and
  the split-surrogate check on every part.
- Two done-checks are met except for a part left out. Done-check 1 lists
  labelled exits, but a labelled `break` or `continue` has been refused
  since M4. Done-check 2 lists `{ cause }`, which no measured program passes.

M5, decided 2026-10-15 and done 2026-10-20, was `null` and `undefined`:
optional properties, `T | undefined`, `?.` and `??`, narrowing (by
truthiness too), the members that return `T | undefined` (`find`, `at`,
`pop()` as a value), string- and number-literal unions, and optional and
default parameters. Its plan, decided at scope D, is
`~/Desktop/cakebear/m5-nullables-plan.md`, sized by measurements of wx-next
(`spikes/m5-measure/`) and a hand port of two of its paths.

After M6, the roadmap, in a provisional order ranked by how much of wx-next
each unblocks (superseded at M7's end by the roadmap above, ordered for a
back-end server compiler). The shares are of its clean `.ts` files that check 9 found
refused for each (`spikes/m4-remeasure/`, 3,195 files), and for unions,
M5's measurement of their reach (3,372 files):
- **M7, modules:** `export … from` (11.7%), and non-relative imports of the
  program's own source, workspace packages and `@/` path aliases (39.7%).
- **M8, unions of objects:** discriminated (21.4%), untagged (19.6%), and a
  primitive or an object (26.5%).
- **M9, RegExp** (16.8%).
- **M10, `Map` and `Set`** (14.4%).
- **M11, generics** (6.0%).
- **M12, classes** (5.6%).
- **M13, npm packages:** 37.6% import one, and 44.5% use a package's types
  or values (payload, next, @types/node, mongodb). It starts with a design
  decision: compile a package's source, or bind to it.
- **M14, JSX:** none of wx-next's 1,841 `.tsx` files with runtime code
  lowers. It needs React, so it follows packages.

None is planned yet, per the per-phase rule below: each is planned, and its
place in the order checked against a fresh measurement, when it becomes the
active phase.

M6's re-measurement (check 10, `spikes/m6-remeasure/`, at `a751472aa0`)
ranks the categories the roadmap above doesn't have, not yet placed in its
order. Each is the share of wx-next's 3,367 clean `.ts` files it refuses,
and in brackets the files it would still be the only blocker of once M7 to
M14 land:
- index signatures and `Record`: 31.8% (124);
- `as` and `satisfies`: 24.6% (41), 267 files of them casting an unknown;
- intersections: 21.3% (263), the largest gap;
- `fetch`'s types: 17.3% (78);
- `any`: 14.8% (47);
- `Date`: 14.0% (27); tuples: 13.0% (39); `URL`: 12.2% (20); methods in
  object types: 9.0%;
- an unknown inspected as an object, `typeof u === "object"` and then `in`
  or a read: 133 files, and destructuring one 41.

M5's re-measurement (`spikes/m5-remeasure/`) ranked them the same way, but
on an older snapshot, and with `any` and `unknown` counted together.

On that curve, M7 is the largest step before packages. It is the only
blocker of 211 files, which takes the 244 lowering at M6's end to 455
(13.5%). M8 to M12 add 107 more, and M13 takes it to 952 (28.3%).

Step 0, the fixes a port of real code found (D13), is done. `%`, products,
extension-type arithmetic and literals (PR 47; "Numbers" and the type
extensions, below), and linear appends, ASCII-pattern search and `req.url`'s
raw bytes (PR 48; "Strings", below). CPU per request against Node, done-check
11, is measured by `spikes/m5-cpu/`: the route server takes 0.66× Node's at
one connection and 1.25× at eight, with 3.7× its throughput. Step 8 has
the measurement at M5's end. ⚠ Both are over `ab -k`'s HTTP/1.0, where
Node kept no connection and cakebear every one (0 of 1.8 million requests
against all 6 million): see the serving perf step for like for like.

Step 1, the IR, is done, with nothing lowered to it yet (`ir/maybe.go`):
- `KindMaybe` (`ir.MaybeOf(T)`) is `T | null | undefined`: a T, null or
  undefined. The IR doesn't record which of the two a type admits, since the
  value carries its state and the checker holds a program to its types, so
  `T | null` flows into a `T | null | undefined` slot unchanged (D2, amended).
- `ir.Field.Optional` is `p?: T`, a field of a maybe that a literal may leave
  out. `{ a?: string }` and `{ a: string | undefined }` are two shapes, since
  Node prints `{}` for one and `{ a: undefined }` for the other (D3).
- The nodes: `Wrap` (a T into a maybe's slot, D6), `Unwrap` (a maybe the
  checker narrowed to T, checked, D4), `Empty` (null or undefined in a
  maybe's slot), `IsEmpty` (`=== undefined`, `=== null`, `== null`, D12), and
  `Cond` (`?:`, which `??` and `?.` are built from, D5).
- `Program.Validate` holds each to its types. The backend refused all of it
  by name until step 3, and `Cond` until step 4.

Step 2, the runtime, is done, again with nothing lowered to it yet:
- `Maybe[T]` (`backend/runtime/maybe.go`) is a value and a state, zero for
  undefined. An empty one holds T's zero value and nothing else, so Go's `==`
  on two is JavaScript's `===`, NaN and `-0` included. `Must` is an unwrap
  that panics, naming the value, where TypeScript's narrowing was unsound.
- Printing and JSON (D8) write undefined and null as Node does. A string a
  Maybe holds is written raw at `console.log`'s top level. An array of maybe
  numbers groups from the left only when the first 101 elements are all
  numbers, as `groupArrayElements` checks. `JSON.stringify` leaves an
  undefined property out, writes an array's as `null`, and makes `{}` of an
  object left with none. A spawn's result copies what a Maybe holds (D11).
- Optional properties (D3): `Layout.With` is `o.p = v` for a p the object
  lacks, appending the key, where Node puts it, and `Without` is
  `delete o.p`. Objects that take the same steps share the table they reach.
  Tables are package-level, so every request's goroutine steps from them:
  each keeps its steps in a list read with one atomic load and replaced whole
  under a mutex. That measured 2.0 ns a lookup, against 7.4 for `sync.Map`
  and, across 12 cores, 87 for an `RWMutex` (M5 plan D3).
- The inspect and JSON goldens hold 333 and 95 more outputs recorded from
  Node, with null and undefined (`{"e":"undefined"}` in the codec), in
  sections after the old ones, which are byte for byte as they were.

Step 3, maybes lowered and emitted, is done (`lower/maybe.go`,
`backend/emit_maybe.go`; see "Since M5 step 3" in the language subset):
- A union of T with null, undefined or both is a maybe of T, and a union of
  literals of one type is that type (D10, planned for step 6). Any other
  union is refused by name.
- A T, null or undefined into a maybe's slot is wrapped (D6). The slot is
  found by its contextual type, or by the callee's parameter where the
  checker's type for it is no maybe (resolve's `T | PromiseLike<T>`). A
  library parameter its own declaration lets be undefined (setTimeout's
  delay, clearTimeout's id) is left to the call's own lowering.
- A read the checker has narrowed to the element is an `Unwrap` (D4),
  emitted as `Must("box.n")`, which panics naming the value where the
  narrowing was unsound (see the accepted differences).
- `=== undefined`, `=== null`, `== null` and their negations test the state
  (D12): `IsUndefined()`, `IsNull()`, `IsEmpty()`. A value that isn't a maybe
  is wrapped first, so it is still evaluated, and the test is false.
  `m === 5` compares m with 5 wrapped, which is Go's `==` on two `Maybe[T]`.
- A function returning a maybe returns undefined from a bare `return` and
  from its end.
- The race rule (D11): a const maybe of a primitive is shareable, of an
  object or array only when frozen, and of a function not yet.
- `Program.Validate` now holds every declaration's value to its type, as it
  holds returns. That caught a `filter` whose callback is a type predicate
  and a `base64` into a maybe of a string, both of which would have failed
  inside `go build`.
- `TestMaybesMatchNode` holds a program of them to Node, 20 runs, beside the
  emitter's own tests against Node: states, equality, conversions, aggregates
  and array search.

Step 4, the conditional expressions, is done (`lower/cond.go`,
`backend/emit_cond.go`; see "Since M5 step 4" in the language subset):
- `c ? a : b` is an `ir.Cond`, emitted as a function literal called in place,
  since Go has no `?:`, so only the chosen branch runs. A Cond in another's
  else joins the same literal. The condition must be a boolean.
- `x ?? d` is a Cond on x being null or undefined. x is read again when it is
  a binding or a field of one, and held in an `ir.Let` otherwise, a local in
  the same literal, so a call runs once.
- `a?.b.c` is undefined when a is empty, and otherwise the chain read from a's
  value. The receiver is held for the chain's links, which then lower as
  plain ones. The checker types each link inside a chain as one that may be
  undefined, which is the chain's type, so lowering drops it there.
- `x!` is a checked unwrap, asserted. Every failed unwrap now says what Node
  does: carries on with undefined for a value, or throws the TypeError it
  throws reading, writing or iterating one (see the accepted differences).
- `x ??= d` is an if, on a name, a field of one or an element.
- A Cond or Let doesn't count as a call to the order pass: it runs only what
  is under it, and a call there already orders the reads beside it.
- `TestCondsMatchNode` holds a program of them to Node, 20 runs, beside the
  emitter's tests against Node for each position, `??`'s single evaluation,
  chains, awaits in a branch, evaluation order and each failure's message.

Step 5, optional properties, is done (`lower/optional.go`,
`backend/emit_optional.go`; D3):
- `p?: T` is an optional field of a maybe, a shape apart from
  `p: T | undefined`, since Node prints the two differently. A literal may
  leave it out, and listing it, undefined included, makes it present.
- Presence is the object's key table, `ts_layout`. A write to an absent one
  moves the object to the table with the key appended, last, as Node orders
  it, through a setter generated per optional field the program writes,
  `o.ts_set1(v)`, so the object and the value are evaluated before the
  put. `delete o.p` moves it back and resets the value, so an absent field
  always holds undefined and a read needs no check. `"p" in o` asks the
  table.
- The tables are package-level and shared by every request's goroutine, and
  their steps are copy-on-write (D3, step 2): `TestOptionalWritesUnderRace`
  serves a handler giving its own object optional properties from a
  race-detector build, and `With` changing a table in place fails it.
- A destructuring declaration's value is lowered unfitted: the checker types
  its slot by the pattern, `{ a?: number }` for `{ a = 2 }`, which is no
  slot of its own.
- Fixed: a shorthand property into a field of a maybe, or an extension type
  into a number's, was refused since step 3.
- `TestOptionalPropertiesMatchNode` holds a program of them to Node, 20 runs,
  beside the emitter's tests against Node for key order, evaluation order,
  nesting, read-only use and a spawn's copy.

Step 6, the members that may be undefined, is done (D9; `lower/array.go`,
`backend/emit_array.go`, `runtime/str_at.go`). D10's literal unions came
with step 3.
- `find`, `findLast` and `at`, and `pop()` and `shift()` as values, are the
  element or undefined; a string's `at` and `codePointAt` too. As
  statements, `pop` and `shift` stay void. Each runtime member returns its
  value and whether there was one, which `OrUndefined` makes a maybe, or
  `MaybeOrUndefined` for an array of maybes, so there is never a maybe of a
  maybe.
- `xs[i]` follows the checker's type. Under `noUncheckedIndexedAccess` a read
  is `T | undefined` and is undefined past the end, negative or fractional,
  as Node reads it (`IndexGet.OrUndefined`), and so is any read of an array
  of maybes, flag or not. Typed `T`, without the flag or narrowed, it panics
  there, as since M4. `s[i]` is the same, by `StrIndex` and
  `StrIndexOrUndefined`.
- `xs[i] ??= v` tests the element however it is typed: an element is
  undefined past the end, and Node assigns there.
- `shift` reslices, so push and shift are each O(1).
- The string goldens hold `at`, `codePointAt` and `s[i]`, and an array's `at`
  and index, to 6,984 more outputs recorded from Node, in a section after the
  old ones. `TestMembersMatchNode` and `TestUncheckedIndexReadsMatchNode`, a
  project with the flag on, hold programs to Node, 20 runs each.

Step 7, truthiness, is done (D7; `lower/truthy.go`, `lower/spread.go`,
`backend/emit_truthy.go`):
- A condition that isn't a boolean is its truthiness, `ir.Truthy`, in an
  `if`, a `while`, a `for`, a `?:` and under `!`. False, 0, -0, NaN, `""`,
  null and undefined are falsy, a maybe holding a value is that value's
  truthiness, and an object, an array or a function is always truthy, though
  still evaluated. Narrowing by it is the checker's, as for `=== undefined`:
  `if (s)` makes a `string | undefined` a string.
- `&&`, `||` and `!` in a condition are tested part by part, so
  `if (u && u.name)` builds no value of either.
- `x || y` and `x && y` as values, an operand not a boolean, are a Cond on x's
  truthiness, x held where it is a call. A truthy maybe is unwrapped, and a
  falsy maybe of an object keeps its null or undefined:
  `user && user.name` is undefined where user is.
- `filter(Boolean)`, and Boolean for any callback member, is a generated
  function giving its value's truthiness.
- Conditional spread, `...(c && { k: v })` and `...(c ? { … } : { … })`, the
  idiom for an object with optional properties (§2c): a literal for each way
  the spreads go, chosen by Conds, keys in source order, with the values
  before a later test held so they run first. Up to 4 spreads in a literal.
- `TestTruthinessMatchesNode` holds a program to Node, 20 runs, beside the
  emitter's tests against Node for every kind and maybe, a single evaluation,
  evaluation order and conditions over `?.` and `??`.

Step 7b, optional and default parameters and defaults in destructuring, is
done (`lower/params.go`; scope D, which the plan's steps had left out). It
needed no backend change.
- `x?: T`, or `x = d`, is a maybe in the function's signature, since a caller
  may leave it out or pass undefined. `funcType` maps such signatures, and a
  call that leaves arguments out passes undefined for them.
- A default opens the body: the argument, or d where it is undefined (null
  is a value, as in JavaScript), evaluated at the call, after the parameters
  before it, so it may read them.
- The same for an arrow's parameters, a pattern parameter's own default, and
  `{ a = d }` in a parameter's, a declaration's or a `for…of`'s pattern. A
  nested pattern's default is held, so its names read one value.
- `TestParamsMatchNode` holds a program of them to Node, 20 runs.

Step 8, M5's end to end, is done:
- `examples/route-server` grew M5's features: items with optional
  properties, a sale price that may be null, a query parameter that may be
  undefined, `find`, `?.`, `??`, truthiness, a default parameter and
  conditional spread. `TestRouteServerServes` holds 22 replies to Node's, and
  `TestRouteServerUnderRace` serves them from a race build.
- Check 9 re-measured wx-next with the real lowering
  (`spikes/m5-remeasure/`): the clean `.ts` files that lower went from 182
  (5.5%) just before M5 to 232 (7.0%), the plan's conservative projection.
  Of the 2,995 with runtime code, not only types, 104 lower, from 54 (1.8%
  to 3.5%). No lowering panicked, and every file that lowers builds.
- It found five things, fixed: a `let` with no value was refused unless it
  was a maybe (219 files), a shorthand `{ x }` didn't see narrowing (77), an
  async function's returns didn't see their slot (`T | PromiseLike<T>`), an
  async function with no result type, inferred as one the subset can't hold,
  reached Validate as invalid IR, and `t ?? {}` was reported as `error:`.
  None changed the count: every file they touched has another blocker.
- Done-check 11, CPU per request at M5's end (`spikes/m5-cpu/`, 2026-10-20),
  against step 0 in the same run and on the same sources, M4's route server
  and the string builders: M5 cost nothing. The route server takes 0.66×
  Node's at one connection and 1.32× at eight (step 0: 0.66× and 1.31×),
  with 2.8× and 3.7× Node's throughput, in 21 MB against Node's 170
  (⚠ Node on a connection per request, cakebear on one: see step 0). The
  string builders take 2.3× Node's at one connection and 3.5–3.7× at eight,
  as at step 0; neither server kept a connection there.

M4's re-measurement of wx-next (check 9, below) found four lowering bugs,
fixed after M4 closed: a function with no result type was lowered as void
whatever it returned; an extension type in a `number`'s slot reached Go
unconverted; `import type` from a package was refused; and a relative import
of a `.mjs` file was lowered as TypeScript, where it is refused by name now. Three of the four failed inside `go build`,
so `Program.Validate` now holds every `return` to its function's result
(`ir/returns.go`): the next such bug is reported as invalid IR at the return,
before `go build` runs.

M4, decided 2026-10-14 and done 2026-10-15, was objects and arrays, since a
real program is several files of them: exact object types with required
properties, arrays, `for…of`, the common array methods, printing both as Node
does, and `JSON.stringify` (M4 plan D1), then frozen consts and strings. They
extended the race rule before they landed, since a `const` array is still
mutable.

M4's step 1, the prerequisites, is done: `for (;;)`, `break` and `continue`,
`++`, `--` and compound assignment, boolean conditions, and type declarations
erased (see "Since M4" in the language subset). So is step 2, the fail-loud
emitter: a type, a printed value or an operator the backend has no Go for is
reported as `cannot compile yet` at its span. Before, `goType` fell back to
`any`, `console.log` to printing `undefined`, and an unknown unary operator
to `!`, so the IR could gain a kind (as it will with objects) and build into
a program that quietly did the wrong thing.

Step 3, the IR for objects and arrays, is done too, with nothing lowered to
it yet:
- `ir.KindObject` and `ir.KindArray`. An object type is of a **shape**
  (`ir/shape.go`): its fields sorted by name, interned program-wide by
  `ir.Shapes`, so one structure is one `*Shape` and `Equal` is pointer
  identity (D3). `Program.Shapes` lists them by ID. A type that refers to
  itself is reserved first, then defined, and is never merged with another.
- The nodes (`ir/aggregate.go`): `ObjectLit`, whose fields stay in source
  order (the order Node prints and evaluates them in), `ArrayLit`,
  `FieldGet`, `IndexGet`, `ArrayOp` (the D16 methods), and the statements
  `FieldSet`, `IndexSet` and `ForOf`.
- `Program.Validate` (`ir/check.go`) holds them to their shapes and element
  types: every field set exactly once, each field index in range, values of
  the field's type, each method's arguments and result, and every object
  type of one of the program's own shapes.

Step 4, the runtime for them (`backend/runtime/`), is done, again with
nothing lowered to it yet:
- `Array[T]` (`array.go`): a reference to its elements, so every alias sees
  a push. `Get`, `Set` and `SetLength` panic where Node would read
  `undefined` or leave a hole (D8, D9), each message saying what Node does.
- `Object` (`object.go`), the interface each generated struct will
  implement: `Layout`, the key table its literal chose, so `{ y, x }` prints
  `y` first, and `Field`. `Clone` copies a graph of them, sharing and cycles
  kept, for a spawn's result (D11).
- `inspect.go` and `inspect_string.go`: a port of Node 24.18's
  `util.inspect`, function by function, for what the subset builds, and
  `Log(args...)`. `TestInspectGoldens` holds it to 20,000 outputs recorded
  from Node (`testdata/`, made and checked by `gen-inspect-goldens.mjs`,
  deterministic). A function can't be printed: a Go func carries no name for
  `[Function: name]`, so lowering must refuse `console.log` of a value
  holding one.
- `width.go`: display width, which grouping measures. The table is Node's
  own, every code point through `getStringWidth`
  (`scripts/gen-width-table.mjs`). Node measures a string's NFC form, and
  only Hangul jamo and 94 other pairs compose into another width, so
  `displayWidth` composes those rather than carry NFC.

Step 5, objects end to end, is done: objects lower, emit and print as Node
prints them.
- Lowering (`lower/object.go`): shapes, literals in their slot's shape,
  fields, exact flows checked against every expression's contextual type,
  D6's refusals by name, and the race rule for aggregates (D10).
- Emitting (`backend/emit_object.go`): a struct per shape, `ts_shape<ID>`,
  that is a `cakebearrt.Object`, and a package-level key table per shape and
  key order. A literal is a keyed composite literal in source order, so its
  calls run in JavaScript's order. In an ordered expression a field read is
  `ts_read(p.x)` (check 7).
- `TestObjectsMatchNode` and a multi-module case hold it to Node, 20 runs
  each. `TestAggregateSharedStateRefused` holds the race rule through
  `cakec`.

Step 6, arrays end to end, is done (`lower/array.go`,
`backend/emit_array.go`). An array is a `*cakebearrt.Array[T]`, literals take
their slot's element type, and `for…of` re-reads the length every iteration.
A spawned function's array or object result is copied on its way to the
caller when the spawn left work behind (`runtime/spawn.go`, D11). What Node
answers with `undefined` or a hole panics (D8, D9). `TestArraysMatchNode`
holds it to Node.

Step 7, the array methods, is done (D16). Lowering
(`lower/array_methods.go`) gives each callback its slot's full signature,
and `TestArrayMembersAreAccountedFor` fails when TypeScript's libs give
`Array` a member that is neither lowered nor refused by name. The runtime
(`runtime/array_methods.go`, `array_join.go`) follows ECMA-262: length taken
at the start, SameValueZero for `includes`, ToString for `join`,
ToIntegerOrInfinity for `slice`, a stable sort. `TestArrayMethodsMatchNode`
holds it to Node. Two silent bugs from before turned up and are fixed:
- a named function with fewer parameters than the function type it fills
  failed `go build` (`lower/adapt.go` wraps it);
- arithmetic on two literals ran at Go's compile time, exactly, so
  `0.1 + 0.2` printed 0.3 (`backend/emit_const.go`).

Step 8, shorthand properties and object destructuring, is done (D14,
`lower/destructure.go`). `{ x }` is `{ x: x }`. A pattern holds the value it
destructures in a binding of lowering's own, whose name has a space in it so
it meets none of the program's, and reads each name's field from that, so
the value is evaluated once. Patterns work wherever a name is declared:
`const` and `let`, at the top level (exported too) or not, the parameters of
functions and closures, `for…of`, and a `for` loop's first clause. A
destructured `const` is a const to the race rule, and a shorthand reads its
variable there as the bare name does, though the checker resolves the
shorthand's name to the property (`valueSymbol`, `lower/closure.go`). `TestDestructuringMatchesNode`,
its edge cases and a multi-module case hold it to Node. One silent bug from
step 1 turned up and is fixed: a `for` loop declaring two variables emitted
one Go short declaration, which evaluates every value before it declares any
name, so in `for (let i = 0, j = i + 1; …)` the `i` that `j` read was an
outer one. `backend/emit_loops.go` now declares them in order, before the
loop.

Step 9, `JSON.stringify`, is done (D15). Lowering (`lower/json.go`) makes
an `ir.JSONStringify`, and the runtime (`runtime/json.go`, `json_string.go`)
writes it as ECMA-262 does, with V8's two departures matched: a number space
between 0 and 1 breaks lines but indents by nothing, and a string space ends
at its first NUL. That is why the gap is a `JSONGap` value rather than a
string. `TestJSONGoldens` holds the runtime to 10,600 outputs recorded from
Node (`testdata/gen-json-goldens.mjs`, deterministic), cycles included, and
`TestJSONStringifyMatchesNode` holds a program to it end to end. A cycle
panicked with V8's `TypeError` message, verbatim, and since M6 step 2
throws that TypeError.

Step 10, frozen consts, is done (D10b, `lower/frozen.go`). A request handler
or a spawned function may read a `const` object or array declared outside it
when the const is frozen: its type is readonly all the way down, and its
initialiser builds everything it holds from literals or other frozen consts.
That gives a server a route table. To keep it sound, lowering refuses a
readonly value where a mutable one is wanted, which TypeScript allows for
properties. `TestFrozenRouteTableServes` serves a route table as Node does.
Two fixes came with it:
- Since M1, a response the program gave no `Content-Type` went out with one
  net/http sniffed from the body, where Node sends none
  (`runtime/http.go`).
- `TestSpawnsRunInParallel` timed two sleeps against a limit a loaded machine
  could miss. It now waits at a barrier instead.

The strings step, between steps 10 and 11, is done (`m4-strings-plan.md`,
its scope ranked by a measurement of wx-next). Lowering (`lower/strings.go`,
`lower/numbers.go`) makes `ir.BuiltinCall` and `ir.Concat`, and the runtime
gives them JavaScript's semantics in UTF-16 units: the string methods, the
case table generated from Node and comparison (`runtime/str*.go`), and
`toFixed`, the parsers and the URI functions (`num*.go`, `uri.go`).
`TestStrGoldens`, `TestNumGoldens` and `TestURIGoldens` hold them to about
110,000 outputs recorded from Node, and `TestStringsMatchNode` holds a
program to it end to end. Silent bugs found and fixed:
- string `<` compared UTF-8 bytes, so `"\uFFFF" < "😀"` was true (since P4);
- a surrogate pair joined by `+` didn't equal the literal, and printed raw;
- printing a lone surrogate wrote raw bytes, where Node writes U+FFFD;
- `setHeader` silently dropped a header name Node throws for, and sent a
  value Node throws for; both panicked with Node's message, and since M6
  step 2 throw Node's error.

Step 11, M4's end to end, is done. `examples/route-server` is a JSON API in
four modules, a frozen menu, query parsing with the string methods and
`JSON.stringify` replies, built from its `tsconfig.json`. It is check 8,
zob's live test. `TestRouteServerServes` holds its answers to 14 requests to
Node's (status, `Content-Type` and body), and `TestRouteServerUnderRace`
serves 200 requests, 8 at a time, from a race-detector build, which it checks
is one, with no race found. Check 9 re-measured wx-next with the real lowering:
`spikes/m4-remeasure/` (see M4 plan, step 11 results).

M3 made `cakec` a superset of `tsc` that builds real projects:
- the `tsc` passthrough;
- native builds from `tsconfig.json`;
- cakebear's declarations in `tsc` mode and the language server;
- the IR for programs (`ir/program.go`): an `ir.Program` holds the modules
  sorted by file, a reference to a top-level name says which module declares
  it, and `Program.Validate`, which the backend runs before emitting, holds
  lowering to that;
- lowering across files (`lower/program.go`, `lower/module.go`): the entry
  module and every module of the program's own it imports, through one
  checker, under the program-wide race rule;
- emitting across files (`backend/emit_program.go`): one Go package, each
  module's names prefixed, each module's top-level code run in ES order (see
  "Modules" below);
- end to end: `examples/http-project`, a server in three modules built from
  its `tsconfig.json`. Its imports name their `.ts` files, so Node runs the
  same sources, and `TestMultiFileMatchesNode` holds four such programs to
  Node's output, 20 runs each.

- **`cakec` as a superset of `tsc`.** The end goal is tight integration with
  TypeScript: `cakec` behaves exactly as `tsc` (every flag, `tsconfig.json`,
  `--watch`, `--build`) and adds native builds. It cannot be done by adding
  commands to `cmd/tsc`, which is upstream's: a sync replaces it wholesale.
  But upstream's `cmd/tsc/main.go` is a thin wrapper around
  `execute.CommandLine`, so `cakec` makes the same call for anything that is
  not `cakec build`. Only the bare word is cakebear's, one dash from `tsc`'s
  `--build` (M3 plan D2). `TestCakecIsTsc` compares the two, built from this tree,
  over sample projects and flags: stdout, stderr, the exit code and every file
  written, plus `--watch` through an edit and the language server's
  `initialize`. Native settings go in a top-level `"cakebear"`
  block of `tsconfig.json`, which `tsc` ignores. Inside `compilerOptions`, an
  unknown key is TS5023. Both were measured 2026-10-12.
  - **Project builds** (`cmd/cakec/project.go`) read `"cakebear": { "main",
    "output" }` from the config named by `-p`, or else the nearest one at or
    above the working directory, as `tsc` finds it.
  - They type-check every file the config lists, under its own options, and
    compile `main` alone. A file `main` doesn't import is checked but never
    runs, as under Node.
  - They refuse a config that turns off `strictNullChecks` or `noImplicitAny`,
    since cakebear's own options always have both on.
  - Only that config's block is read: `extends` doesn't carry unknown keys, so
    a block in a base config isn't seen, and the error says so.
  - cakebear's declarations join the project's root files. They stay files of
    their own because lowering recognises `spawn`, the conversions and
    `node:http`'s members by the virtual file declaring them.

  `execute` has no plugin
  or emit hook, and its `OnProgram` callback switches upstream into test mode,
  so native builds keep constructing their own Program. This replaces the
  earlier "`tsconfig.json` support" item. The `tsc` passthrough differs from
  `tsc` in one way: a project with a `"cakebear"` block, and every project in
  the language server, sees cakebear's declarations (see the type
  extensions).
- Widen the language subset. `null`/`undefined` need a nullable representation
  in the IR (M5); arrays and objects need an aggregate one (M4). Both are
  prerequisites for most real programs, and aggregates must extend the race
  rule first.
