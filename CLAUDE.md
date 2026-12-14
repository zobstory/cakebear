# cakebear

A compiler that takes **TypeScript** and produces a **single native binary**.

cakebear is a permanent fork of the Go compiler in [microsoft/TypeScript][ts],
the `tsc/` directory of that repository. Their frontend — scanner, parser,
binder, checker — is ours by snapshot. Where upstream emits JavaScript, we lower
to Go and shell out to `go build`.

Upstream was [microsoft/typescript-go][tsgo] until Microsoft archived it in
August 2026 and moved the code into the main TypeScript repository. cakebear
was rebased onto `tsc/` in October 2026. That history was rewritten during the
move, so the two share no commits, and syncs are snapshots rather than merges
(see "Upstream sync").

> The plan and rationale for moving from the original Rust implementation to
> this fork: <https://claude.ai/code/artifact/485fa63c-f984-4648-87a8-bb0b9ddbb4aa>

[ts]: https://github.com/microsoft/TypeScript/tree/main/tsc
[tsgo]: https://github.com/microsoft/typescript-go

## The golden rule

**Never modify an upstream `.go` file.**

A fork's maintenance cost is directly proportional to its diff against
upstream, and upstream is actively developed. Every cakebear behaviour goes in
a new file under a path listed in `scripts/owned-paths`. In particular
`cakec build` constructs its own `Program` from their packages and runs its own
emit — it never routes through `internal/execute`, precisely so that hooking
the pipeline requires no edit inside their tree. Everything else `cakec` does
is `tsc`, unchanged: it calls `execute.CommandLine` exactly as `cmd/tsc` does,
using copies of `cmd/tsc`'s own files (`cmd/cakec/tsc_*.go`), since a
`package main` can't be imported. `scripts/copy-tsc-cmd.sh` writes the copies,
every sync runs it, and `TestTscCopies` fails when one has drifted. The copies
are verbatim but for one line of `lsp.go`, which routes the language server's
filesystem through `lspFS`. The script stops if upstream no longer has that
line, rather than drop the change.

Hold this line and a sync is mechanical: `scripts/sync-upstream.sh` replaces
every upstream file with the new snapshot and rewrites the module path, and
nothing of ours is lost because nothing of ours lives in their files. Break it
once and the next sync silently deletes the change. CI enforces it
(`golden-rule` job); the check is `scripts/check-upstream-untouched.sh`. It
compares committed history only, so it passes vacuously on uncommitted work,
and against a stale local `main` it counts files that are already merged. Run
it after committing, against `origin/main`.

If you genuinely need upstream behaviour to differ, that is a discussion before
it is a diff.

## Locked architectural decisions

- **Relationship to upstream:** hard fork, not a dependency. Forced by Go's
  `internal/` rule — everything we need lives under `internal/`, so it cannot
  be imported across modules, and upstream marks its public API as not ready.
  Inside the module it is all available.
- **Module path:** `github.com/zobstory/cakebear`. Rewritten from upstream's
  (`github.com/microsoft/TypeScript/tsc`) on every sync by
  `scripts/rename-module.sh`.
- **Go version:** whatever upstream's `go.mod` says, currently **1.27**. Go
  1.27 added generic methods and upstream uses them, so older toolchains, and
  older `gofmt` and `golangci-lint` binaries, fail to parse the tree.
- **License:** Apache-2.0, inherited. Keep `LICENSE` and `NOTICE.txt` intact.
- **Backend:** lower IR to **Go source**, then invoke `go build`. This buys GC,
  an M:N scheduler for `async`/`await`, static single-binary output and
  cross-compilation on day one — three roadmap items that would otherwise each
  be a project. The cost is a performance ceiling at roughly Go's, and a
  build-time dependency on the Go toolchain.
- **`ir/` is backend-agnostic.** It must not import `backend/`, and `backend/`
  must import nothing from the fork. That constraint is the escape hatch (swap
  the Go emitter for LLVM if beating Go ever matters) and what keeps a future
  extraction into a separate module a file move. `scripts/check-boundary.sh`
  enforces it and CI runs it.

## Repo layout

Upstream's tree, plus six directories upstream will never create:

```
cakebear/
├── internal/       UPSTREAM  scanner, parser, binder, checker, program, LSP
├── cmd/tsc/        UPSTREAM  their CLI — keep it working, it is a free
│                             regression check that a sync didn't break the frontend
├── testdata/       UPSTREAM  baselines and the conformance corpus (tests/cases/)
├── cmd/cakec/      OURS      the cakebear CLI: `tsc`, plus `cakec build`
├── ir/             OURS      lowered IR: pure data, stdlib imports only
├── lower/          OURS      checked AST → ir; the only package seeing both worlds
├── backend/        OURS      IR → Go source → `go build` → executable
│   └── runtime/    OURS      linked into compiled output; lives here because
│                             go:embed cannot traverse ".."
├── types/          OURS      cakebear type extensions (base64, refined numerics)
├── docs/           OURS      the language subset, semantics and milestone history
└── scripts/        OURS      fork maintenance and CI gates
```

`ir/` and `backend/` sit at top level rather than under `internal/` on purpose:
that is what would make a future extraction into a separate module a file move
rather than a visibility rewrite:

- `ir/` imports only the standard library.
- `backend/` imports only `ir/` and the standard library.
- `lower/` absorbs all the coupling to the fork, and is the only package that
  sees both worlds.

`scripts/check-boundary.sh` enforces this, and CI runs it.

## Pipeline

```
source (.ts)
  → internal/scanner   UPSTREAM   tokens
  → internal/parser    UPSTREAM   ast
  → internal/binder    UPSTREAM   symbols
  → internal/checker   UPSTREAM   types + diagnostics
  → ir                 OURS       lowered, backend-agnostic
  → backend            OURS       Go source
  → go build           OURS       native binary
```

Parallelism comes with the frontend: parse runs a goroutine per file, and the
checker pool runs N checkers (default 4, `--checkers`) over a shared immutable
AST with per-checker type state. We inherit it rather than build it — the work
is exposing the knobs and keeping diagnostic output deterministic across worker
counts.

## Build / test / run

```sh
go build ./...                        # whole fork; ~1.5 min cold
go build -o bin/cakec ./cmd/cakec     # ours — always -o bin/, see below
go run ./cmd/tsc --version            # upstream CLI still works
bin/cakec -p .                        # anything but `cakec build` is tsc, unchanged
bin/cakec build --version             # cakebear's; `cakec --version` is tsc's
scripts/copy-tsc-cmd.sh               # re-copy cmd/tsc into cmd/cakec (syncs run it)
bin/cakec build                       # the project in the nearest tsconfig.json
bin/cakec build examples/basic/main.ts
bin/cakec build -o hello examples/http-hello/main.ts && ./hello   # a node:http server
bin/cakec build -p examples/http-project && examples/http-project/bin/server   # in three modules
bin/cakec build -p examples/workspace && examples/workspace/bin/server   # an app and a linked package
bin/cakec build -p examples/fanout-server && examples/fanout-server/bin/server   # calls an upstream (its stub: upstream/)
bin/cakec build -p examples/status-board && examples/status-board/bin/server   # S2's object types (its stub: upstream/)
bin/cakec build --checkers 8 --files-from list.txt   # large corpora
scripts/bench-checkers.sh <dir> <limit> 1 2 4 8      # scaling baseline

scripts/owned-go-packages.sh          # the packages that are ours
go test $(scripts/owned-go-packages.sh)
scripts/fetch-types-node.sh ~/.cache/cakebear-types-node   # once: the pinned @types/node
CAKEBEAR_TYPES_NODE=~/.cache/cakebear-types-node go test ./cmd/cakec/   # its tests too

python3 scripts/check-line-limit.py           # ≤500 lines per owned .go file
scripts/check-upstream-untouched.sh origin/main  # the golden rule; commit first
scripts/check-upstream-snapshot.sh            # upstream tree == scripts/upstream-ref
scripts/check-boundary.sh                     # ir/ and backend/ stay liftable
scripts/check-workflows.sh                    # our workflow YAML actually parses
# Relative patterns, not owned-go-packages.sh: that prints import paths, which
# golangci-lint cannot resolve -- it reports "0 issues" having linted nothing.
# Needs v2.14.0 or later: a binary built with Go older than go.mod's refuses
# the module outright.
golangci-lint run --config .golangci.cakebear.yml \
  ./cmd/cakec/... ./lower/... ./types/... ./ir/... ./backend/...
```

**Always build binaries into `bin/`.** `/bin` is ignored. A bare
`go build ./cmd/cakec` or `./cmd/tsc` drops an executable at the repo root
instead. `.gitignore` covers `/cakec` and `/tsc` as a backstop, but `-o bin/`
keeps the root clean.

**Go's build cache keys a package on the directory it was built from**, unless
the build is `-trimpath`. Measured 2026-10-16:
- `cakec build` uses `-trimpath` (`backend/backend.go`). Before, each build
  stored the runtime package again, 2.1 MB a build even for the same
  program, so one run of the owned tests added 253 MB, and 9 MB after.
- Building the fork itself from a new directory still adds about 2.1 GB:
  every worktree, and every `git archive` export an agent builds in, is a new
  copy. A cache of 194 GB came from a few days of that. Go deletes entries
  unused for five days; `go clean -cache` clears it at once.

`testdata/tests/cases/` is upstream's conformance corpus: about 12,400 `.ts`
cases across `compiler/` and `conformance/`. It arrives with every sync now.
Under typescript-go it was a submodule that nobody cloned.

## Pull requests

- Assign zob on every PR (`gh pr create --assignee @me`).
- Merges into `main` are squash merges, and the head branch is deleted on
  merge. Both are repository settings, so GitHub enforces them. Upstream syncs
  squash like everything else: a snapshot carries no upstream parent to
  preserve.
- A sync PR carries the `upstream-sync` label. That label switches CI's
  golden-rule job from "no upstream file changed" to "every upstream file
  matches `scripts/upstream-ref`".
- Actions runs `cakebear-ci.yml` on every PR (enabled 2026-10-27; free, since
  the repository is public and the jobs use standard runners). Run the gates
  in "Build / test / run" locally too, and say in the PR what passed.
- Dependabot watches GitHub Actions only (`.github/dependabot.yml`), monthly,
  in one grouped PR. Fold its bumps into whatever PR is open, and close its
  PR once that merges. Never Go modules: `go.mod` is upstream's file.
- A PR the weekly sync opens with the workflow's own token starts no
  workflow, as GitHub runs none for that token's events, so a sync PR gets
  no CI on its own. Running `cakebear-ci` by hand on one takes the "no
  upstream file changed" path, which a sync fails by design: run its gates
  locally until that is fixed.

## Upstream sync

```sh
scripts/sync-upstream.sh [ref]        # snapshot microsoft/TypeScript@ref:tsc/ (default main)
scripts/check-upstream-snapshot.sh    # prove the tree still matches scripts/upstream-ref
```

A sync is a snapshot, not a merge. The script sparse-fetches `tsc/` at the
given ref and deletes every file not listed in `scripts/owned-paths`. It then
copies the snapshot in, plus the monorepo's root `NOTICE.txt`, rewrites the
module path and records the commit in `scripts/upstream-ref`. Finally it builds
and commits. The wholesale replace is correct only because of the golden rule.
If upstream ever ships a file at a path we own, the script stops and lists it
rather than choosing a side.

There is no merge because there is no shared history: typescript-go's commits
were rewritten when they moved under `tsc/`. A side effect is that `git log` on
an upstream file shows cakebear's sync commits, not upstream's authors. To find
when a change landed upstream, look in microsoft/TypeScript.

`check-upstream-snapshot.sh` re-fetches the recorded commit, applies the same
rename, and compares every upstream file by content. It reports missing, extra
and changed files separately, which makes it the review for a sync PR: a diff of
67,000 files cannot be read, but this check can be trusted.

A sync's real cost is upstream API churn in owned code, not conflicts. The
rebase hit three kinds. `ast.Symbol` fields became methods. File paths became
`tspath.RootedFilePath`, which reached the `vfs.FS` interface and
`GetSourceFile`. And the signatures of `NewCompilerHost`,
`NewParsedCommandLine` and `diagnosticwriter.FormattingOptions` changed.
`go build ./...` inside the sync is what surfaces this.

Lint uses `.golangci.cakebear.yml`. Upstream's `.golangci.yml` is at the
monorepo root, outside `tsc/`, and it needs `customlint`, a plugin that only
exists in a binary built from their `.custom-gcl.yml`. Ours is their linter set
minus the rules about their own codebase. The header lists them, and why
`modernize` is still off. CI pins golangci-lint to v2.14.0 so it matches what
gets run locally.

`.gitignore` and `.gitattributes` are cakebear's own and listed in
`scripts/owned-paths`. Upstream's are at the monorepo root, which no sync
copies. The manifest is still extensionless: upstream's old `.gitignore` had a
blanket `*.txt` rule, and when the manifest was `owned-paths.txt` it went
untracked for five phases. Run `git status --ignored` before assuming a new
file is committed.

`.github/workflows/cakebear-sync-upstream.yml` runs weekly. It compares
upstream's `main` to `scripts/upstream-ref`, syncs to that exact commit, and
opens a PR labelled `upstream-sync`. Keep the cadence. A week of API churn is a
small fix, and six months of it is a rebase.

## Parallelism baseline

Measured 16 Aug 2026 on Darwin arm64, 8 cores, via
`scripts/bench-checkers.sh`. Re-run on the same machine and corpus when
comparing; the ratio is the number that matters, not the seconds.

| Workload | 1 | 2 | 4 | 8 |
|---|---|---|---|---|
| A — 3000 real `.d.ts` from a `node_modules` tree | 1.00x | 1.45x | 2.19x | 2.24x |
| B — 491 `.ts` that actually type-check, 1588 errors | 1.00x | 1.09x | 1.44x | 1.55x |

Read these carefully rather than quoting the headline. Workload A is dominated
by parse, bind and module resolution: `SkipLibCheck` is on by default, so
declaration files are parsed but never checked. Workload B is checker-dominated
but small, so a fixed cost that does not parallelise — loading `lib.d.ts`,
building the program — eats a large share of the run.

Neither reaches Microsoft's ~3x, and neither should: their figure comes from
codebases orders of magnitude larger, where the fixed cost is noise. The
honest read is that parallelism is working and scaling stops paying past 4
checkers at these sizes.

The gap in this baseline is a genuinely large corpus of checkable `.ts`.
When this was measured, upstream's corpus was an uncloned submodule. Since the
rebase it is in the tree at `testdata/tests/cases/` (about 12,400 `.ts`), but
it has not been benchmarked yet, and many cases are deliberately erroneous or
multi-file, so it needs filtering first. Copying `.d.ts` files to `.ts` does
not work as a substitute: most of their content (ambient declarations,
bodyless overloads) is not legal in a `.ts` file, which is why workload B is
491 files rather than 3000. The table also predates the rebase onto
`microsoft/TypeScript`, so re-measure before comparing against it.

## Current phase: **S3**, the standard library (not planned yet)

P0–P5, M1–M7, S1 and S2 are done. cakebear is a **back-end server compiler**
(zob, 2026-11-10): the roadmap after M7 is ordered by what a TypeScript
server needs, not by how much of wx-next compiles. **S3 is next, and has
no plan yet:** it starts with one, as S1 and S2 did, sized by S2's
re-measurement (below).

**S2, object types broadly, was done 2026-12-14.** Its plan, decided
2026-12-13 by zob at scope B+, is
`~/Desktop/cakebear/s2-object-types-plan.md`, sized by a re-measurement
of wx-next's server-side code at S1's end (`agents/s1-remeasure/`, and at
form grain `spikes/s2-measure/`), Node's semantics measured case by case
(`spikes/s2-node/`, R1–R46) and a spike of the runtime (`spikes/s2-go/`):
- **Scope B+:** dictionaries (`Record<string, V>` and index signatures)
  with `Object.keys`, `values`, `entries` and `fromEntries`; tuples,
  `as const` and array destructuring; unions of objects narrowed by a tag,
  `in` or a boolean tag's truthiness, and `switch`; `Promise.allSettled`;
  intersections of the program's own shapes and brands on primitives; a
  function in a property called through its object, and method signatures;
  a shape spread into a known shape; `as` and `satisfies` between held
  types; JSON cast into a dictionary, a tuple and a tagged union.
- **A dictionary's read may always be undefined** (D3): tested, defaulted,
  chained, printed or held in an unannotated const, a missing key is
  Node's `undefined`; used as the value TypeScript typed it, it stops the
  program, saying so (an accepted difference).
- Out: flows between differing shapes, `{}` as a type, `this` in a
  literal's method, `enum` (refused, saying why), `for…in`, `Map` and
  `Set` (S3), package types (S4), generics and classes (S5).
- **Mixed unions joined the scope on 2026-12-13** (zob, at step 6's end),
  as step 6b, at the scope a measurement set (`spikes/s2-mixed/`):
  primitives together, and a primitive with an own object, an array or a
  dictionary. Out: a union holding itself in an array (JSON's own type),
  and a function or a host value among the members.
- S2 alone lowers few more of wx-next's server files, as S1 did: +18 of
  1,818 projected at B+, and +17 of 1,823 measured at its end (23 to 40;
  all clean `.ts`, 346 to 466 of 4,650). So the scope was chosen by what
  a server written for cakebear needs to model its data.

What each step lowers and refuses, its tests and its measurements are in
[`docs/milestones.md`](docs/milestones.md), "S2":
- 1: dictionaries: the value in V8's key order, literals, reads and writes
  by bracket and by dot, `in`, `delete`, printing and JSON, the missing-key
  rule, and the race rule over them (`lower/dict.go`, `runtime/dict.go`).
- 2: `Object.keys`, `values` and `hasOwn`, a loop over `Object.entries`
  destructured, with no pair built, and a checked cast of JSON into a
  dictionary (`lower/objectlist.go`, `runtime/dict_list.go`).

- 3: tuples, `as const` and array destructuring: a tuple of one type is
  an array, one of differing types a struct that prints and serialises as
  an array; patterns with defaults, holes and a rest; `[a, b] = [b, a]`;
  `Object.entries` as a value and `Object.fromEntries`; JSON cast into a
  tuple (`lower/tuple.go`, `runtime/tuple.go`).

- 4: unions of objects, narrowed wherever the checker narrows (a tag, a
  boolean tag's truthiness, `in`, a type guard), `switch` with
  fall-through, JSON cast into a tagged union, `Promise.allSettled`, and
  `Promise.all` of different types held whole (`lower/union.go`,
  `lower/switch.go`, `runtime/union.go`).
- 5: intersections of object types, as the one shape they are, brands on
  primitives, and `as` between held types: erased where the value can
  only be that type, and checked from a union to its member
  (`lower/intersection.go`).

- 6: a function called where it is a value (a property's, a dictionary's,
  an element's, a call's result), a missing one throwing Node's TypeError
  when called; method signatures and methods in literals; and a value
  spread into a known shape or a dictionary, built a step at a time
  (`lower/callvalue.go`, `lower/spreadvalue.go`).

- 6b: mixed unions (`string | number`, an id or its document, `T | T[]`),
  held as an unknown is and narrowed by `typeof`, `Array.isArray`,
  truthiness, a literal or a type guard; JSON cast into one by what the
  value is (`lower/mixed.go`, `backend/emit_mixed.go`, `runtime/mixed.go`).

- 7: the race rule over all of it: a frozen table of functions a handler
  calls through, held to what its functions touch; a readonly value
  refused where an `unknown` could cast it back mutable; and a mixed
  union's members paired (`lower/frozenflow.go`, `lower/racetable.go`).

- 8: the reference server, `examples/status-board`, served as Node serves
  it and from a race build; a name that may hold a function, called;
  wx-next re-measured, and the three bugs that found, fixed; and the Hono
  binding spike, reported.

What S2's end leaves for the plans after it:
- **S3's order, from the re-measurement**
  (`~/Desktop/cakebear/agents/s2-remeasure/REPORT.md`): without Payload,
  S3 frees the most server files of any milestone next (+25, RegExp
  leading); with it, one S2 form does, **an object type with named
  properties beside its index signature** (alone in 66 server files),
  which S2 refuses by name. Whether S3's plan takes it is that plan's
  question.
- **The Hono binding spike** (`~/Desktop/cakebear/spikes/s4-hono/REPORT.md`)
  found that a first binding needs nothing from S5: lowering reads the
  checker's instantiated types. S4's plan decides what it left open:
  headers byte for byte, which Hono's own paths don't keep, and a checked
  cast on `c.req.json<T>()`. A bound handler also needs a union with
  `void`, `Response` and `Request` as values, and `Date.now()`.
- The reference servers' CPU per request against Node (S1's done-check 12)
  is not measured: they are the performance track's, with
  `~/Desktop/cakebear/spikes/s1-cpu/` and its HTTP/1.1 client, `h1load`,
  never `ab -k`, which speaks HTTP/1.0.

**S1, talking to services, was done 2026-12-11.** Its plan, decided
2026-11-11 by zob at scope B+, is `~/Desktop/cakebear/s1-services-plan.md`,
sized by a measurement of wx-next's server-side code
(`spikes/s1-measure/`), Node's semantics measured case by case
(`spikes/s1-node/`, R1–R45) and a spike of the runtime (`spikes/s1-go/`):
- **Scope B+:** fetch with a string or a `URL`, its headers, a string or
  JSON body and `AbortSignal.timeout`, Next.js's `next` and `cache` options
  as the no-ops Node makes them; Response's data fields, `text()` and
  `json()`; Headers; JSON.parse; `Promise.all`, its destructured form
  `const [a, b] = await Promise.all([…])`, `race`, `resolve`, `reject`, and
  an async function returning a promise; `URL` and `URLSearchParams`;
  `process.env` reads; and @types/node's declarations beside the libs'.
- **JSON reaches typed code by a checked cast** (D4): `as T`, or a typed
  slot, decodes into T's shape with a decoder generated per shape, keeping
  keys the shape doesn't name, and throws a TypeError naming the path where
  Node would carry on; a JSON value in an `unknown` prints and narrows as
  Node's; `u as T` of an unknown converts under the same check.
- Out: `.then`, `.catch` and `.finally`; `allSettled` (S2's unions); a
  trusted cast (generics, S5); `any` as a value; bodies as bytes or
  streams; `AbortController`; a program's own `new Error(m, { cause })`.
- S1 alone lowers few more of wx-next's server files, 2 to 3 of 1,506 at any
  scope: like M6 and M7, its value is reach, since its forms are in the
  programs of more than half the refused files. So the scope was chosen by
  the reference server: a handler fanning out to 2–5 upstream GETs with
  `Promise.all`, each a `URL` with headers under a deadline, checking `ok`
  and `status`, and casting `json()`.

What each step lowers and refuses, its tests and its measurements are in
[`docs/milestones.md`](docs/milestones.md), "S1" (steps 0–7: PRs 75–82):
- 0: a program with @types/node builds, and symbol-named members are named
  as written (`cmd/cakec/typesnode.go`, `lower/typesnode.go`);
- 1: fetch, Response and Headers, as Node 24.18's (`runtime/fetch*.go`);
- 2: `JSON.parse` and `res.json()` into an unknown, read by narrowing;
- 3: the checked cast, `u as T` and JSON's `any` in a typed slot, decoded
  per shape, keeping keys the shape doesn't name (`lower/cast.go`);
- 4: `Promise.all`, its destructured form, `race`, `resolve`, `reject`, and
  adoption (`lower/promise.go`);
- 5: `URL` and `URLSearchParams` on the URL Standard's own parser, and
  `AbortSignal.timeout` as fetch's signal (`runtime/url*.go`, `abort.go`);
- 6: `process.env`, read-only (`lower/env.go`);
- 7: the race rule for I/O, which needed no new rule.
- 8: the reference server, `examples/fanout-server`, served as Node serves
  it and from a race build, and fetch keeping its connections as Node does
  (60 five-way fan-outs took 182 upstream connections, and take 5).

Parked from S1, to carry forward:
- `TestFetchMatchesNode/order` (step 1) failed once in 20 runs under the
  gates' full parallel load. A body read landed after a 0 ms timer set
  when the fetch resolved, because the body's goroutine had not finished
  when the domain resumed. It is load-dependent and not fixed.
- The direct JSON decoder, which reads the text straight into a shape, is
  for the performance track (step 3). The cast decodes the value
  JSON.parse made, at about 3.5× Node's parse.
- tsc mode and the language server still need `skipLibCheck` for a project
  with @types/node, until packages are bound (S4; step 0).
- The Go build cache grows by about 2 GB for every new worktree, and by
  several GB for each full run of the gates (see "Build / test / run").

The roadmap after M7, decided 2026-11-10 by zob from
`~/Desktop/cakebear/roadmap-server-proposal.md`:
- **S1, talking to services:** `fetch` (Response, Headers, `json()`,
  `text()`), `JSON.parse` into an `unknown` narrowed as M6 narrows one,
  `Promise.all`, `URL` and `URLSearchParams`, and `process.env`. A server
  that can't call an upstream can't run a real service.
- **S2, object types broadly:** M8's unions of objects, `Record` and index
  signatures, tuples, methods in object types, and intersections of
  objects. Whether `as` and `satisfies` cast or check is a decision for S1's
  or S2's plan.
- **S3, the standard library:** `Date`, `Math`, `Map` and `Set` (the old
  M10), RegExp (M9), `Array.isArray` and `from`, and `Object`'s statics.
- **S4, packages by binding,** M13's decision narrowed: a binding mechanism,
  then Hono and @hono/node-server, its design settled by a spike before S2
  ends. **S4b, server-side JSX,** M14 reframed: hono/jsx lowered to direct
  writes into the response, decided on its measured share once Hono is bound.
- **S5, generics and classes** (the old M11 and M12).
- **A performance track** beside each: CPU per request at 1, 8 and 32
  connections against Node on the reference servers, memory and cold start,
  and one step for the concurrency gap: 1.93× Node's CPU per request at
  eight connections, where Node's falls.
- Dropped: JSX for React, which is client code.

Each is measured by **reference servers** written for it in `examples/`, as
`route-server` and `workspace` are, built and served as Node serves the same
sources, from a race build too, with their CPU and latency against Node's.
wx-next's server-side code is the breadth signal, re-measured at each
milestone's end (`~/Desktop/cakebear/agents/m7-remeasure/`, server parts):
1,506 of its 3,466 clean `.ts` files by a stated heuristic (720 without
Payload's CMS modules), of which 19 lower at M7's end (1.3%). No one feature
frees more than a few of them alone: 1,135 of the 1,487 refused have three
or more blockers, and package types touch 73%. Its one Hono server isn't
installed in wx-next's checkout, so it is measured through a stand-in config
instead.

Every earlier milestone's steps, M3 to M7 and the serving perf step, are in
[`docs/milestones.md`](docs/milestones.md) too: what each lowers, the tests
holding it, the bugs it found and its measurements against Node and on
wx-next. Read the milestone you are touching before changing its code.

Completed: **P0** fork established, **P1** guardrails and sync, **P2** `cakec`
type-checks TypeScript, **P3** parallelism exposed and proven deterministic,
**P4** IR, Go emission and native binaries, **P5** cakebear's type extensions,
**M1** a `node:http` server on goroutines: closures, `node:http` lowering, the
runtime and its run loop, and the handler race rule; **M2** `async`/`await`:
promises, `await`, `new Promise`, `setTimeout`/`clearTimeout`, a domain per
request, matching Node's ordering byte for byte within a domain, then
top-level `await` and `spawn`. Upstream then moved, and
cakebear was rebased onto `microsoft/TypeScript`'s `tsc/` with snapshot syncs.
**M3** real projects: `cakec` is `tsc` for everything but `cakec build`,
native builds from `tsconfig.json`, cakebear's declarations in `tsc` mode and
the language server, and programs of several modules, lowered under a
program-wide race rule and run in ES order. **M4** objects and arrays: exact
shapes, arrays and their methods, destructuring, printing and
`JSON.stringify` as Node does, frozen consts a handler may share, and the
strings step's template literals, string methods and number parsers. **M5**
null and undefined: maybes, narrowing, `?.`, `??` and `!`, optional
properties, the members that may give undefined, truthiness and
conditional spread, and optional and default parameters. **M6** errors:
`throw`, `try`/`catch`/`finally`, `Error` and its built-in kinds, `unknown`,
rejection through `async`, `await`, `reject` and `spawn`, the runtime's own
errors catchable with Node's messages, an error nothing catches ending the
program as Node ends it and only its own request in a handler, and console's
other members. **M7** modules: re-exports, the program's own source by any
specifier TypeScript resolves (aliases, package.json `imports`, workspace
links), default exports and imports, the type-only forms as Node runs them,
and a server in a workspace served as Node serves it. **S1** talking to
services: fetch, Response and Headers as Node 24.18's, `JSON.parse`, JSON
read as an unknown or cast into a type, checked, `Promise.all`, `race`,
`resolve` and `reject`, `URL` and `URLSearchParams` on the URL Standard's
parser, `AbortSignal.timeout`, `process.env`, programs with @types/node, and
a server fanning out to an upstream served as Node serves it. **S2** object
types: dictionaries in V8's key order with `Object`'s listing statics,
tuples, `as const` and array destructuring, unions of objects and `switch`,
`Promise.allSettled`, intersections and brands, functions held in
properties and tables, object spread, mixed unions, JSON cast into each,
the race rule over all of it, and a status board served as Node serves it.

The repository is on GitHub, with Actions enabled since 2026-10-27. The only
workflows in the tree are cakebear's own: `cakebear-ci.yml` checks our code
on every PR and `cakebear-sync-upstream.yml` opens the weekly sync, Mondays
at 06:00 UTC. Upstream's workflows live at the monorepo root and are not
synced, so their matrix never fires here.

### On extracting the backend into its own module

An earlier plan made this a phase. It was done, then reverted. Keeping the
reasoning so it is not re-litigated from scratch:

A separate module enforces the `ir`/`backend` boundary structurally. But
`scripts/check-boundary.sh` enforces the same property for a fraction of the
cost, and a split charges a tag in one repo plus a version bump in the other
every time the IR changes shape — which, while the IR is young, is most weeks.
A `replace` directive papers over that precisely while it matters most.

Worth revisiting when there is a second consumer of the IR, or when the IR has
gone a few months without changing shape. Note also that a Go *module* boundary
does not require a separate *repository*: a nested `go.mod` gives the same
guarantee in one repo.

## cakebear's type extensions

Declared in `types/cakebear.d.ts` and injected into every program, so they
resolve with no import or reference directive (`cmd/cakec/declarations.go`):

- **Native builds** add the declarations files as root files at virtual paths.
  Lowering recognises `spawn`, the conversions and `node:http`'s members by
  the virtual file declaring them, so they stay files of their own.
- **The language server** (`cakec --lsp`) always has them. **`tsc` mode** has
  them only for a project with a `"cakebear"` block, so `cakec` on any other
  project is byte for byte `tsc`. Neither can be given extra root files, so
  the declarations are appended to the bundled `lib.es5.d.ts`, which every lib
  chain with an `Array` reaches. Go-to-definition on `spawn` lands there.
- A *script*, a file with no import or export, that declares its own global
  `spawn` or `i32` merges with cakebear's and gets TS2394 inside the lib. A
  module's own declaration shadows cakebear's instead.

| Type | Lowers to | Notes |
|---|---|---|
| `i32` `i64` | `int32` `int64` | native integers, no float64 round-trip |
| `u32` `u64` | `uint32` `uint64` | |
| `f32` | `float32` | |
| `base64` | `string` | compile-time refinement, no runtime representation |

The same file declares one function that isn't a conversion: **`spawn`**
(see `docs/language-subset.md`). It is recognised by that declaration, so a
program's own `spawn`, or one imported from elsewhere, is an ordinary call.

They are **branded types** — an intersection of the primitive with a phantom
property, e.g. `number & { readonly __cakebearBrand: "i32" }`. That is what
makes them possible without a single edit inside `internal/checker`:
TypeScript's own checker does the enforcement, so upstream merges stay
mechanical and retiring an extension is deleting a declaration rather than
unpicking a patch.

Each brand has a conversion function of the same name, and conversion is
deliberately explicit: TypeScript types `i32 + i32` as `number`, because adding
two 32-bit integers can overflow, so widening back is `i32(a + b)` and the
truncation is visible to whoever reads it. The other way, an extension type
filling a `number`'s slot (a variable, an argument, a result), TypeScript
allows, so lowering widens it to a float64; it used to reach `go build`
unconverted and fail there.

**Arithmetic follows the types TypeScript gives it** (`lower/arith.go`):
- Outside a conversion, an extension type's arithmetic is a number's, its
  operands widened: `const x: number = a / b` is 3.5 for 7 and 2, and an
  `i32` with a `number` is a number's sum.
- Inside its own conversion, it is native: `i32(a + b)` adds in Go's `int32`
  and wraps, as JavaScript's `(a + b) | 0` does, and `i32(a * b)` is
  `Math.imul`'s, exactly. That is the escape hatch's speed.
  - For an integer type, every `+`, `-` and `*` below the argument is native,
    and a `/` or `%` only as the argument itself, since truncating
    mid-expression isn't what a number truncated once gives.
  - For `f32`, only the argument's own operator is native: `float32` rounds
    every step, where a number rounds once.
  - A zero divisor there panics, saying what the number would have been.
- Until this was decided, the arithmetic was native everywhere, so a sum of
  two large `i32`s printed wrapped. And from PR 46, every conversion's
  argument went through a `float64`, so `i64(b + b)` lost what a number
  can't hold past 2^53.

**Literal arguments are validated at compile time.** `i32(3000000000)`,
`i32(1.5)`, `u32(-1)` and `base64("!!!")` are all compile errors. So is a
literal no number holds exactly: TypeScript reads the literal in
`i64(9007199254740993)` as the number 9007199254740992 before the conversion
sees it. A literal converts as the number it is, from its exact digits.
This is the part a plain `number` or `string` could never do, and the reason
the extensions earn their place. A non-literal number converted to an
integer type, `i32(n)`, is the machine's problem at runtime, under Go's
conversion rules. A value of another extension type converts as Go converts
integers, so `u32(i32(-1))` is 4294967295, as `>>> 0` gives.

Two failure kinds, reported separately because they mean opposite things:
`error:` is a genuine mistake no later phase will make legal, and
`cannot compile yet:` is a limit of the current phase.

## Where the rest lives

This file is loaded into every session, so it holds only what every change
needs: the golden rule, the architecture, the gates and the current phase.
The rest is in `docs/`, read when the work touches it:

| File | Holds | Read before |
|---|---|---|
| [`docs/language-subset.md`](docs/language-subset.md) | what `cakec build` lowers, milestone by milestone, and what it refuses by name | changing `lower/`, or answering "does cakebear support X" |
| [`docs/semantics.md`](docs/semantics.md) | strings, numbers and `async` on Go; domains; the handler race rule and frozen consts; the table of accepted differences from Node | changing `backend/` or its runtime, the race rule, or anything that could behave differently from Node |
| [`docs/milestones.md`](docs/milestones.md) | each finished milestone step by step: design, tests, bugs found, measurements | touching a milestone's code, or planning the next one |

Keep it that way. A finished step's detail goes into `docs/milestones.md`,
a new form into `docs/language-subset.md`, and a new difference from Node
into the table in `docs/semantics.md`; "Current phase" here says only what
the phase is, what is done in a line each, and what is next. Anything that
behaves differently from Node and isn't in that table is a bug.

## Per-phase planning

cakebear is multi-year and will involve many contributors. Plan only the
**current** phase in detail; defer later phases until they are the active
phase. The roadmap under "Current phase" names them, in order, with the
measurement that ranks them, and no more: don't write speculative plans for
things that aren't being built yet.
