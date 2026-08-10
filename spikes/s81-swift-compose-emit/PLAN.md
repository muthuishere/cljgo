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
                            C++ core: handlers + app state (Clojure)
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
| 6 | **The eject test** | Delete cljgo; hand-edit one screen in Xcode and Android Studio; ship to a device. **Timed.** |
| 7 | **Dispatch cost across the boundary** | ns and **B/op, allocs/op** per event at **1 / 60 / 600 / 6000 events per second** — tap, per-keystroke `TextField`, and 60 fps scroll. Both platforms. State where it stops being free. |

Measurement 7 is the one that decides the DSL's handler form. A tap is free at
any design; per-keystroke text and 60 fps scroll are where a
dispatch-everything model either holds or forces a native-local state escape
hatch. Measure before deciding, per spike doctrine.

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
6. **Per-keystroke or 60 fps dispatch cannot hold frame budget on either
   platform even with a native-local state escape hatch.** That would mean the
   handlers-as-data contract cannot express real input, and the DSL design
   collapses back to emitting closures — which is the unaffordable fork.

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
