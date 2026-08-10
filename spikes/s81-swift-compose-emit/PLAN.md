# s81 — emitting real SwiftUI + Jetpack Compose from a Clojure UI DSL: plan

**Status: OPEN.** Plan only — no code yet. Written 2026-08-10.
Research this derives from: `docs/mobile-swift-kotlin-research-2026-08.md`.

## The decision this spike exists to inform

Owner call (2026-08-10), after research:

- **UI is emitted at compile time** — cljgo generates real `.swift` / `.kt`
  source, checked in, readable and editable by native developers. Not a
  runtime bridge: every shipping bridge (RN, NativeScript, MAUI, Lynx,
  Redwood-iOS) provably lands on UIKit / `android.view.View`, because SwiftUI
  has no foreign-tree API and Compose's memoization lives in its compiler
  plugin. Emission is also the only shape the zero-cost comptime mandate
  allows.
- **The services/runtime core is C** (owner call, 2026-08-10; supersedes an
  earlier C++20-behind-`extern "C"` recommendation). Rationale accepted: the
  standard argument against C here — manual refcounting leaks — is a *human*
  failure mode, and this code is **machine-generated**; an emitter inserts
  `dec_ref` on every path it constructs, so the risk moves to "the emitter has
  a bug", which is testable once and fixed once for all output. C also drops
  the C++ runtime/stdlib (binary size, one less packaging concern on both
  platforms) and gives unmangled symbols for Swift's direct C interop and JNI.

  **Where the leaks will actually be: the hand-written runtime core**, not the
  generated code. That code needs a written ownership convention (borrowed vs
  owned, who releases) decided once, not improvised per function.

  Rejected, with reasons: **Zig** — measured on this machine, `zig cc` cannot
  provide libc for `aarch64-linux-android` (bionic unsupported until post-1.0)
  and the 16 KB page hazard in its stdlib ships green. **Rust** — owner
  rejected; its real draw was UniFFI's idiomatic Swift+Kotlin binding
  generation, whose value scales with boundary size, and this boundary is
  deliberately tiny (`dispatch` in, state out). **Nim** — the one genuinely
  interesting alternative: its ORC memory model is refcounting *plus a cycle
  collector*, which is exactly issue #3 below, and it compiles to C. Rejected
  for now on moving-part count (cljgo → Nim → C → clang is a third compiler in
  the chain). **Revisit Nim if a spike measures cycles to be a real, expensive
  leak.**

This spike measures **only the UI emission half**. The core is out of scope
and is stubbed (see *Excludes*). The two halves were deliberately separated so
each can be falsified alone.

## The question

Not "can we emit SwiftUI and Compose" — we can; Skip already transpiles
SwiftUI→Compose commercially. The open questions are **cost as the view tree
grows** and **whether the generated source is something Apple's and Google's
compilers, linters, and reconcilers accept as first-class**.

Concretely: does emitted UI stay `AnyView`-free and Compose-skippable as trees
get large, and does emit cost grow linearly in node count?

## The DSL contract: handlers are DATA, not closures

Owner direction (2026-08-10): the DSL must express SwiftUI and Compose
*properly, including event handlers*, with handler bodies executing in the
native core.

The load-bearing form of that is: **`:on-click` takes an event vector, never a
closure.**

```clojure
[:button {:on-click [:todo/save id]} "Save"]
```
```swift
Button("Save") { store.dispatch(.todoSave(id)) }        // emitted
```
```kotlin
Button(onClick = { store.dispatch(TodoSave(id)) }) { Text("Save") }
```

Why this is not a style preference: if handlers were closures, the emitter
would have to render arbitrary Clojure expressions into Swift and Kotlin —
i.e. emit the whole language into both backends, implementing every semantic
three times. That is exactly the fork this architecture exists to avoid, and
it voids the "UI backend touches ~25 widget forms, not the 47-arm switch"
affordability argument. With handlers as data the emitter never renders a
handler *body*, only a constructor call.

It also keeps the native boundary **narrow and stateless** — dispatch in,
state out — the shape every surviving shared-core project converged on
(libsignal, TDLib), and the opposite of the shared-application-logic shape
Dropbox abandoned.

Unidirectional loop:

```
Clojure DSL ──emit──► SwiftUI views ──dispatch(event)──┐
            ──emit──► Compose composables ─────────────┤
                                                       ▼
                            C core: handlers + app state (Clojure)
                                                       │
                        @Observable Store / StateFlow ◄─┘
```

Three DSL questions this spike must answer with evidence, not taste:

1. **High-frequency events.** A tap crossing the FFI is free; `TextField` per
   keystroke and scroll/drag at 60 fps are per-event round-trips. Measured
   below.
2. **Local ephemeral UI state** — focus, in-flight text, animation progress —
   must NOT round-trip to the core. The DSL needs an explicit native-local
   state form.
3. **Two-way bindings.** SwiftUI `TextField($text)` and Compose
   `value`/`onValueChange` do not fit one-way dispatch cleanly. Decide the
   form; do not improvise it.

The precedence principle applies to the DSL itself: event keywords and
modifier names may not shadow or redefine anything in `clojure.core`.

## What it must measure

One screen set — **list + detail + a form** — from ONE Clojure DSL source, to
BOTH backends.

**Tree sizes: 10 / 50 / 200 / 800 nodes.** List rows: **100 / 1k / 10k**.
One data point is an anecdote; state the growth (linear / superlinear / flat).

| # | Measurement | Reported as |
|---|---|---|
| 1 | Emit cost per backend, all four sizes | ns/op, **B/op, allocs/op** — allocation is not optional; state growth |
| 2 | **`AnyView` count in emitted Swift** | An integer. **This is the headline number.** Count *usage*, not textual occurrences — a naive `grep -c AnyView` scores comments and reports a false failure (hit while building the control, 2026-08-10). |
| 3 | Lint/compile acceptance | `swiftlint` + `ktlint` clean; compiles under **Swift 6 strict concurrency**; Compose stability lint clean |
| 4 | Recomposition / redraw | Scroll the 10k list: frame times + skipped-frame count, vs hand-written control |
| 5 | Binary size + cold start | vs an equivalent hand-written app (control), and vs the known **7.1 MB** Go AOT floor |
| 6 | ~~The eject test~~ | **Withdrawn** — there is no ejection (owner, 2026-08-10). See *Fail conditions*. |
| 7 | **Dispatch cost across the boundary** | ns and **B/op, allocs/op** per event at **1 / 60 / 600 / 6000 events per second** — tap, per-keystroke `TextField`, and 60 fps scroll. Both platforms. State where it stops being free. |

Measurement 7 is the one that decides the DSL's handler form. A tap is free at
any design; per-keystroke text and 60 fps scroll are where a
dispatch-everything model either holds or forces a native-local state escape
hatch. Measure before deciding, per spike doctrine.

Measurement 4 exists because **Clojure persistent collections are not
`@Stable` to Compose** — if props reduce to non-stable types every frame
recomposes, and that would be invisible to 1–3.

## Excludes — name them, or the numbers become false claims

- **The C runtime.** Not built. Logic is stubbed as native — so these
  numbers are the UI emitter's cost alone, a **floor**, not the app's cost.
- Networking, persistence, animation, gestures beyond tap.
- Device-farm breadth: one iOS device + one Android device, named in RESULTS.
- Measurement 5's cold start excludes the runtime's own boot (see above).

## Fail conditions — any ONE kills the architecture

1. **`AnyView` count > 0 at 200+ nodes.** SwiftUI diffs on static view type;
   an erased subtree redraws wholesale. Non-negotiable.
2. Swift 6 strict-concurrency errors the DSL cannot express away.
3. **Superlinear** emit cost in node count.
4. The 10k list drops frames the hand-written control does not.
5. **Per-keystroke or 60 fps dispatch cannot hold frame budget on either
   platform even with a native-local state escape hatch.** That would mean the
   handlers-as-data contract cannot express real input, and the DSL design
   collapses back to emitting closures — which is the unaffordable fork.

**Withdrawn (owner, 2026-08-10): the "an iOS dev would not ship this" condition
and the eject test (was measurement 6).** There is **no ejection**. The
generated Swift and Kotlin are build artifacts, not a deliverable, and nobody
maintains them by hand. Generated code must be **correct and fast, not
readable**.

Note carefully which constraints survive that, and *why they changed
justification*:

- **Zero `AnyView` still stands** — on mechanics, not aesthetics. SwiftUI
  diffs on static view type, so an erased subtree redraws wholesale.
- **The stable signature set still stands** — it is what keeps Xcode Previews
  and Live Edit on their body-patch fast paths. Hot reload, not readability.

## Design rules the prototype must honour

These come from the research and exist to keep measurement 2 at zero:

- Control flow emits **literal `if/else` inside the view builder**, never a
  view *value*. `some View` inference is free when emitting source; it is only
  runtime-shaped trees that force `AnyView`.
- `ForEach` / `items` require a **mandatory key in the DSL**. No implicit
  identity.
- Chain `Group` past 10 children (SwiftUI builder arity limit).
- Compose: `remember` only at composable top, never inside a varying branch.
- Reduce props to primitives or `@Immutable` data classes **at the emit
  boundary** — never hand a persistent collection to a composable.
- Modifiers come from a fixed **ordered** table (Compose modifier order is
  semantic).

## Emitter constraint: a STABLE SIGNATURE SET (dev-loop research, 2026-08-10)

Both platforms' fast reload paths patch **function bodies only** — Xcode
Previews via `@_dynamicReplacement`, Android Studio Live Edit via composable
bodies. Any **new or changed declaration** drops to a full rebuild. (JetBrains'
sub-second Compose Hot Reload 1.0 is **JVM/desktop only, not Android**.)

Therefore the emitter must produce **one `View` struct / one `@Composable fun`
per Clojure view var, with fixed names and signatures — only bodies change**
between regenerations. Editing a view then stays on the fast path; adding a
view costs a rebuild. This is a deliberate design constraint, not an
optimisation, and it is the single question separating a ~1 s loop from a
~10 s one.

Measured floors, this machine (Xcode 26.6, kotlinc 2.4.0) — compile of the
generated file is **not** the iOS bottleneck and **is** the Android one:

| Input | `swiftc -c` | `kotlinc` |
|---|---|---|
| 1 view | 0.17 s | 1.8 s |
| 120 views | **0.25 s** (flat) | **1.65 s** (flat) |

Kotlin's ~1.7 s is fixed compiler startup, independent of code volume — and it
independently reproduces Cash App's Zipline floor (hot reload optimised
15–20 s → 2.7 s, residual = Kotlin compile 1.8 s + QuickJS 360 ms + network
110 ms). Treat it as a hard floor, not a tuning target.

Competitive baseline: **Skip has no hot reload at all** — normal
edit-build-run, Android APK assembly 60–79 s.

### What the REPL story actually is

Because handlers are **data** and state lives in the core, a dev-build socket
REPL redefines handler logic and dispatches events through the existing
`@Observable`/`StateFlow` seam **without regenerating any Swift or Kotlin**:

| Change | Live? |
|---|---|
| Handler logic, state transforms, pure fns | ✅ true REPL, instant |
| Inspecting/mutating live app state | ✅ — Liepmann's missing 20% is *interrogation*, and this is it |
| Dispatching events, replaying history | ✅ |
| View structure (new widget, changed tree) | ❌ regenerate + rebuild |

Divergence: this is **not a new second path** — cljgo already runs a tree-walk
evaluator REPL against AOT-emitted Go, with `pkg/coreaot/imports_test.go`
proving zero evaluator links into a binary. Reusing that same evaluator costs
a **third conformance leg**, not new semantics. iOS permits bundled
interpreters (PLA §3.3.2); only *downloaded* code is banned, and JIT is
separately impossible (`MAP_JIT` needs an entitlement only JavaScriptCore
gets). Tree-walk is fine.

**Framing, to be held to:** *"The UI reloads in about two seconds. The program
never stops running."* Never "REPL-driven SwiftUI."

**Do not claim** that view-structure edits are rarer than logic edits — no
study measures it. What is citable is that re-frame's `reg-event-db` is
idempotent-by-key explicitly to enable hot-reloading, and Elm replays event
history through a new `update`. It is a design bet, not a measurement.

## No ejection — what the architecture is FOR (owner, 2026-08-10)

Everything is built **inside** cljgo. The generated Swift and Kotlin are build
artifacts. They exist for exactly one reason: **SwiftUI and Jetpack Compose are
the only way to reach each platform's real declarative UI**, and you cannot
drive either from a foreign runtime. C carries everything else, because it is
fast.

Consequences, all simplifying:

- Generated code is **correct and fast, not readable**. No idiomatic-output
  bar, no human-maintainer bar.
- `cljg.runtime.mobile.swift` / `.kotlin` are **façades over the C ABI,
  permanently** — a few hundred lines each, not runtimes. The sole argument for
  real per-language runtimes was ejection purity; with no ejection it is gone,
  and with it the conformance-leg explosion (5 implementations that must
  agree). **One runtime, in C.**
- The widget vocabulary does **not** need to chase SwiftUI/Compose parity — a
  race Skip is still losing after years of funded work.

### Importing native libraries is now first-class, not an escape hatch

The owner wants to **import libraries from Swift, C and Kotlin**. The mechanism
already in this plan under the name "native-view escape hatch" is promoted to
the **primary extension point**:

| Import | Path |
|---|---|
| **C** libraries | Direct — the core is C (cf. `require-go` today) |
| **Kotlin / Compose** libraries | Emitted Compose calls into AndroidX and third-party composables |
| **Swift / SwiftUI** libraries | Emitted SwiftUI calls into Apple frameworks and packages |

That is what makes a **closed ~25-widget vocabulary viable rather than
limiting**: the vocabulary covers the common case; everything else is an
imported native component registered as a DSL tag.

### The narrative, restated

> **Real SwiftUI on iOS, real Jetpack Compose on Android, from one Clojure
> codebase, over a C-speed core.**

Everyone else compromises exactly there: Flutter and ClojureDart draw on a
Skia canvas; React Native reaches native widgets but only UIKit and
`android.view.View`, behind a JS bridge; Compose Multiplatform ships Compose to
iOS via Skia, so iOS is not native either. **Nobody emits to both platforms'
actual declarative UI frameworks.** Unlike "the code is yours", this claim
cannot be falsified by someone opening the generated file.

## v1 widget vocabulary — closed, ~25 forms

VStack / HStack / ZStack, Text, Button, Image, TextField, Toggle, ScrollView,
List / LazyColumn, Spacer, Divider, NavigationStack + one-level push.
Modifiers: padding, frame/size, background, foreground, font, corner-radius,
onTap.

Anything outside it uses the **native-view escape hatch** — hand-written Swift
/ Kotlin views registered as DSL tags. That is a first-class feature, not an
admission, and it is what makes a closed vocabulary honest.

## Next artifacts, in order (ADR 0027 lifecycle)

1. This spike → `RESULTS.md` with a VERDICT.
2. Close the spike.
3. **ADR 0123** — reserved for the emitted-UI decision. It must decide:
   whether `cljg.runtime.swift` / `cljg.runtime.kotlin` are emitter backends
   rather than runtime ports (they are, in this architecture — one shared C
   runtime, not two); whether the UI backend lives outside `pkg/emit` as a
   separate printer; and whether `cljgo eject` is one-way.
4. `/opsx:propose` → spec deltas → apply.
