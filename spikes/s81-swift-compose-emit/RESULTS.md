# s81 — emitting real SwiftUI + Compose from a Clojure DSL: results

**Measured 2026-08-10**, macOS arm64. Swift 6.3.3 / iOS SDK 26.5, AGP 9.3.1 /
Kotlin 2.4.0 / compose-bom 2025.09.00 / compileSdk 36 on JDK 17.
Reproduce: `./verify.sh` (seven assertions, all must pass) and
`cd emitter && go test -bench . -benchmem` (the scaling table).

**Verdict: emission works and the output is first-class to both toolchains.**
One Clojure source produces SwiftUI that compiles under Swift 6 strict
concurrency with **zero `AnyView`**, and Compose that compiles clean — against
the *same* `Store` the hand-written control uses.

## What was built

| Piece | What |
|---|---|
| `dsl/tasks.cljg` | The DSL source: 3 `defevent`, 3 `defui` |
| `emitter/` | Go, ~900 lines: reader → validate → two printers |
| `emitted/Views.swift` | Generated SwiftUI |
| `emitted/Views.kt` | Generated Compose |
| `verify.sh` | The gate |

The emitter reads through **cljgo's production `pkg/reader`**, not a bespoke
parser, so `^{:key ...}` metadata, keyword namespacing and number parsing
behave exactly as they do everywhere else in the toolchain.

## The gate — seven assertions

| # | Check | Result |
|---|---|---|
| 1 | Emitter validates the DSL and emits | PASS |
| 2 | **`AnyView` usage in emitted Swift = 0** | **PASS (0)** |
| 3 | One `struct: View` and one `@Composable` per `defui` | PASS (3 / 3 / 3) |
| 4 | Every `ForEach` has `id:`; every `items()` has `key =` | PASS |
| 5 | `swiftc -swift-version 6 -strict-concurrency=complete` | **PASS** |
| 6 | `gradle :emitted:assembleDebug` | **PASS** |
| 7 | **Every emitted `@Composable` is `skippable`** (Compose compiler report) | **PASS (3/3)** |

Checks 3 and 4 are the "emitter beats hand-written code" claim made
*checkable*: keyless lists and unstable signatures are not merely discouraged,
they are **ungrammatical** — the emitter has no code path that produces them.

Check 7 is what makes that claim a **measurement rather than a proxy**: it is
the Compose compiler's own per-function verdict, not our grep.

## The validator says NO — seven distinct rejections

A gate that only ever passes is not a gate. Negative test, all rejected with
locations:

```
bad.cljg:4:  items inside :list need ^{:key ...}
bad.cljg:4:  for: every item needs ^{:key ...} — keyless lists are not emittable
bad.cljg:5:  :weight is only legal directly inside a stack (it is a stackScope member)
bad.cljg:7:  unknown widget :carousel — the vocabulary is closed; import a native component instead
bad.cljg:9:  unknown event :no/such-event — no matching defevent
bad.cljg:12: call to 'upper-case' is not allowed in a view body; only < = > empty? not not= are (logic belongs in defevent)
bad.cljg:14: unknown binding: nope (declare it in :props)
7 error(s); nothing emitted
```

Nothing is emitted when validation fails. **A generator that emits broken code
on bad input is worse than one that refuses.**

## Findings

### 1. Scope-awareness is mandatory, and it is a compile-time check

`Modifier.weight()` is a **`RowScope`/`ColumnScope` member**, not a free
extension. Emitted outside a stack it does not compile — and importing the
top-level name resolves to an internal `RowColumnParentData` overload and fails
confusingly. The analyzer therefore tracks the enclosing scope and rejects
`:weight` outside a stack **at the DSL line**, rather than letting Kotlin
report it later against generated code nobody wrote.

This is the general shape: *the emitter must know a node's parent to know which
modifiers are legal.* A flat modifier map cannot express it.

### 2. The same DSL type maps to differently-NAMED host types

`:long` means 64-bit. It emits as **Swift `Int`** (already 64-bit on every
Apple platform we target, and what every SwiftUI/stdlib API expects) and
**Kotlin `Long`** (because Kotlin's `Int` is 32-bit).

Uniform *width* is the contract; uniform *naming* would be wrong. Emitting
`Int64` on Swift compiled but forced a conversion at every call site — the
type-checker found it immediately, in both directions. The hand-written control
was itself off-contract here (it used Kotlin `Int`) and was corrected.

### 3. Component calls must destructure into declared props

`[task-row t]` cannot pass `t` through untyped. It expands into the target's
**declared** props — `TaskRow(done: t.done, id: t.id, title: t.title)` — which
is what keeps the boundary statically typed on both sides and, on Compose,
keeps params primitive so the composable stays **skippable**. Passing a whole
map would hand Compose an unstable parameter and defeat skipping silently.

### 4. Icons cannot be shared as strings

The DSL uses a keyword (`:check-circle-fill`) mapped per platform to
`checkmark.circle.fill` / `Icons.Filled.CheckCircle`. SF Symbol names do not
exist on Android and Material names do not exist on iOS, so a shared *string*
would be a leak; a shared *keyword* is the only honest form.

### 5. Diagnostics: vectors carry no position, by design

The reader annotates **only lists and symbols** — `(meta [1 2])` is `nil` in
JVM Clojure, and polluting user `^` metadata with position keys would be wrong
(`pkg/reader/reader.go` `annotate()`, oracle-verified against 1.12.5).

Since DSL elements *are* vectors, they have no line of their own. Reporting `0`
would have been a weak diagnostic against the repo's own error doctrine
("location when known"). The analyzer instead threads the **nearest enclosing
form's line** down into elements, and uses a symbol's own exact position where
one exists. Every diagnostic above now names a real line — without changing the
reader.

### 6. Skippability is measured — and strong skipping makes it a weak bar

Assertion 7 reads the Compose compiler's own report
(`composeCompiler.reportsDestination`), which classifies each function:

```
restartable skippable fun dev.cljgo.s81.TaskRow(
  stable done: Boolean · stable id: Long · stable title: String
  stable dispatch: Function1<Event, Unit>
)
restartable skippable fun dev.cljgo.s81.DraftForm(...)
restartable skippable fun dev.cljgo.s81.TaskList(
  unused stable draft: String
  tasks: List<Task>              ← no `stable` prefix
  stable dispatch: Function1<Event, Unit>
)
```

All 3/3 are `restartable skippable`. **But read `TaskList` carefully.**
`List<Task>` is an interface, so it is *unstable*, and before Kotlin 2.0.20
that alone would have made `TaskList` non-skippable. It passes only because
**strong skipping is on by default** (confirmed in the emitted
`emitted-module.json`: `"StrongSkipping": true`), which falls back to
*instance equality* for unstable parameters. That is a real skip, but it means
a freshly-allocated list defeats it **at the call site** — the emitter cannot
see that from inside the function. So the gate prints the unstable parameters
as a `NOTE` rather than hiding them behind a PASS.

Three consequences worth carrying into the design:

- **The gate must assert per named function, not on the module totals.**
  `emitted-module.json` reports 7 skippable of 11 composables; the 4 missing
  are composable *lambdas*, which are never `restartable skippable` by
  construction. A count-based gate would fail permanently for a non-defect.
- **`clean` before asserting.** The report is a compiler side effect, not a
  declared Gradle output, so an `UP-TO-DATE` compile task leaves the previous
  run's report on disk — a gate that can pass on stale data is not a gate.
  Same class of trap as s82's flat-GC false alarm and the `sdkmanager` exit-0.
- **StrongSkipping can no longer be turned off to test the gate.** The Gradle
  DSL flag is deprecated in Kotlin 2.4.0 (*"will be removed with Kotlin
  2.5.0"*) and the Kotlin DSL script compiles warnings as errors, so the
  negative test had to be run by doctoring the report instead. It **does**
  fail: stripping `skippable` from the `TaskList` line produces
  `FAIL  TaskList is NOT skippable`. A gate that only ever says yes is not a
  gate.

The report also caught a real emitter defect for free: `unused stable draft`
— `TaskList` declares a `draft` prop it never reads. Harmless today, but it is
an over-wide signature, which is exactly what causes needless recomposition
once the parent starts changing that value. Left unfixed; logged here.

## Measured — emit cost and how it grows

**Apple M5 Pro, go1.26.3 darwin/arm64.** `go test -bench . -benchmem -benchtime
300x -count 5` in `emitter/`; medians of 5. Four sizes, because one data point
is an anecdote. Node counts are the **actual** trees the generator built, not
the nominal targets — a size label that does not match the tree is how a
scaling table quietly becomes a false claim.

The generated programs use the same constructs `tasks.cljg` does (declared
props, value-position `if`, an event with a payload, ordered modifiers, a
scoped `:weight`, a keyed `for`, a typed component call), and
`TestGenDSLIsValid` asserts they pass validation at every size — benchmarking
the error path would have produced cheerfully meaningless numbers.

| leg | 16 nodes | 59 | 216 | 853 | ns/node | growth |
|---|---|---|---|---|---|---|
| `Analyze` (read + validate) | 0.092 ms | 0.295 | 1.050 | **4.609** | ~5,000 | 53.3× nodes → **49.9×** |
| `EmitSwift` | 0.007 ms | 0.027 | 0.096 | **0.380** | ~446 | 53.3× → **52.7×** |
| `EmitKotlin` | 0.007 ms | 0.022 | 0.081 | **0.341** | ~400 | 53.3× → **47.7×** |
| **end-to-end** | 0.107 ms | 0.354 | 1.299 | **5.664** | ~6,300 | 53.3× → **52.7×** |

| leg | B/op @853 | B/node | allocs/node |
|---|---|---|---|
| `Analyze` | 6.13 MB | 7,182 | 125.5 |
| `EmitSwift` | 0.59 MB | 696 | 16.3 |
| `EmitKotlin` | 0.66 MB | 769 | 14.6 |
| **end-to-end** | **7.42 MB** | 8,696 | 156.4 |

### 1. Everything is linear. That is the result.

53.3× the nodes costs 47.7–52.7× the time on every leg, and **B/node is flat or
mildly falling** across the range (Analyze 9,242 → 7,182; end-to-end 10,952 →
8,696). Nothing here grows superlinearly, so the simple design — walk the tree,
print it twice — is still affordable at 100×. Per spike doctrine that is a
finding in its own right, and it is the one that licenses keeping the design
simple rather than adding a layer.

### 2. Parsing is ~81% of the cost; both printers together are ~13%.

At 853 nodes: `Analyze` 4.61 ms, `EmitSwift` + `EmitKotlin` 0.72 ms combined
(composing them costs a further ~6%, which is why end-to-end is measured as one
path rather than summed from the legs).

That ratio is an **architectural** statement, not a performance one: the front
half is shared and the back half is per-target, so **a third backend costs
about 6% more end-to-end** (the Kotlin printer is 6.0% of the total). Whatever
the argument for or against another platform turns out to be, emit cost is not
it. It also says where the only optimisation worth having would live — the
reader is 125 allocs/node against the printers' ~15 — and equally that
**nothing should be done about it yet**, since the absolute numbers make the
question moot (below).

### 3. The absolute numbers retire the emit-latency question entirely.

853 nodes is a large application's *whole* UI, not a screen (a screen is tens).
Regenerating **both** platforms' source for it takes **5.7 ms**. `swiftc` and
`gradle` take seconds.

This lands directly on open question 3, the live-REPL UI trade (~1–3 s iOS,
~2–10 s Android, Kotlin's ~1.7 s a hard floor): **the emitter contributes
~0.006 s of that.** The trade is bounded entirely by the platform toolchains,
and no amount of emitter work moves it. The question is real; the emitter is
not a term in it.

### Excluded from these timings — and the exclusion is the headline

These measure the emitter **only**: read → validate → both printers, all in
memory. They exclude file I/O, and they exclude `swiftc` and `gradle`, which
dominate the real pipeline by three orders of magnitude. They are therefore a
**floor on regeneration latency, never a budget for it.** Quoting 5.7 ms as
"the cost of regenerating a mobile UI" would be a false claim.

This is compile-time cost only; see *Excludes* below for what the spike as a
whole still does not know. The benchmark is deliberately **not** wired
into `verify.sh`: timings are machine-dependent and would make the gate flaky,
which is exactly the trade the main repo already makes for the Windows CI leg.

## Excludes — name them or the numbers become false claims

- **No frame timing, and no runtime cost of the emitted code.** Emit cost is
  measured (above); what the emitted UI costs *on a device* is not, and is the
  remaining unknown of consequence.
- No C core: props are supplied by the hand-written control `Store`. The FFI
  boundary does not exist yet.
- Compose skippability is now measured (assertion 7), but **skippability is
  not the same as cheap recomposition** — see the strong-skipping caveat under
  *Finding 6*. Nothing here measures actual recomposition counts at runtime.
- iOS check is `-typecheck` against the simulator SDK, not a device build.

## Next

1. Wire `emitted/Views.swift` into the runnable simulator app (`build-sim.sh`)
   so the generated UI is seen running, not only compiling.
