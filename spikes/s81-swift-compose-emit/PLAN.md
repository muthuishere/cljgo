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
- **The services/runtime core is C++20 behind a flat `extern "C"` façade** —
  RAII so the compiler writes every `inc_ref`/`dec_ref`; a C ABI so Swift and
  Kotlin never see C++.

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

## What it must measure

One screen set — **list + detail + a form** — from ONE Clojure DSL source, to
BOTH backends.

**Tree sizes: 10 / 50 / 200 / 800 nodes.** List rows: **100 / 1k / 10k**.
One data point is an anecdote; state the growth (linear / superlinear / flat).

| # | Measurement | Reported as |
|---|---|---|
| 1 | Emit cost per backend, all four sizes | ns/op, **B/op, allocs/op** — allocation is not optional; state growth |
| 2 | **`AnyView` count in emitted Swift** | An integer. **This is the headline number.** |
| 3 | Lint/compile acceptance | `swiftlint` + `ktlint` clean; compiles under **Swift 6 strict concurrency**; Compose stability lint clean |
| 4 | Recomposition / redraw | Scroll the 10k list: frame times + skipped-frame count, vs hand-written control |
| 5 | Binary size + cold start | vs an equivalent hand-written app (control), and vs the known **7.1 MB** Go AOT floor |
| 6 | **The eject test** | Delete cljgo; hand-edit one screen in Xcode and Android Studio; ship to a device. **Timed.** |

Measurement 4 exists because **Clojure persistent collections are not
`@Stable` to Compose** — if props reduce to non-stable types every frame
recomposes, and that would be invisible to 1–3.

## Excludes — name them, or the numbers become false claims

- **The C++ runtime.** Not built. Logic is stubbed as native — so these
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
5. An experienced iOS developer, shown generated vs hand-written side by side,
   picks the generated one as *"wouldn't ship this."*

Condition 5 is not softer than the others. The entire narrative is *"cljgo
writes the Swift and the Kotlin — and then it's yours"*; source a native dev
rejects makes that claim false regardless of the timings.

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
   rather than runtime ports (they are, in this architecture — one shared C++
   runtime, not two); whether the UI backend lives outside `pkg/emit` as a
   separate printer; and whether `cljgo eject` is one-way.
4. `/opsx:propose` → spec deltas → apply.
