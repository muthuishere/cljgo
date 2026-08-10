# Beautiful, native-performance UI from emitted SwiftUI + Compose: research

Status: **research only.** Produced 2026-08-10 by a five-agent team on branch
`research/mobile`. Answers the owner requirement: *"extreme beautiful UI with
the same performance like native — not React Native or Flutter"*, scoped to
**latest OS only** (no back-compat, no fallbacks).

## The structural answer

Because cljgo emits **real SwiftUI and real Compose source**, the platform's
compositor, text engine, scroll physics, animation curves and *this year's
design language* do the work. **Liquid Glass (iOS 26)** and **Material 3
Expressive (Android)** arrive for cljgo as a **recompile**; for React Native
and Flutter they arrive as a porting project, every year, always a version
behind. That is the whole argument and it is structural.

The risk is not a low ceiling. It is an emitter squandering a ceiling it
already owns — see the ranked failure table in the synthesis.

## What changed from the drafted v1

The v1 vocabulary cut animations, gestures beyond tap, and custom drawing.
**The animation and gesture cut is reversed**; the custom-drawing cut stands.

Motion enters as **attribute grammar on existing forms, not new widgets**, so
there are **zero new entries in the stable signature set** (the property that
keeps Xcode Previews and Live Edit on their fast paths). Net addition: one
container form, five attribute keys, one gesture map.

## The motion rule

> Motion is **data** when it is a pure function of a value the core already
> owns plus a curve — the runtime owns the clock. Motion is **native-local**
> when the author must own the clock, own a per-frame value, or draw per
> frame.

At 120 Hz the whole main-thread budget is **8.3 ms** and both frameworks
evaluate bodies on that thread, so a gesture's continuous value must never
cross the FFI. The DSL declares `:bind` / `:follow` / `:commit` / `:release`
and no closures, which makes a per-frame FFI read **unrepresentable**, not
merely discouraged.

## Two details that are easy to miss and expensive to miss

- **`CADisableMinimumFrameDurationOnPhone`** must be written into `Info.plist`
  or third-party apps are **capped at 60 fps on ProMotion**. One key.
- **Re-implementing system chrome out of stacks** forfeits Liquid Glass, large
  titles, safe areas, keyboard avoidance and VoiceOver defaults in a single
  move. The DSL must offer **no primitive path to a hand-built nav bar**.

---

# cljgo mobile: "extreme beautiful, native performance" — verdict

## 1. Can this actually be beautiful?

**Yes, and by a mechanism no other cross-platform stack has.** Because we emit real SwiftUI/Compose source, the platform's compositor, text engine, scroll physics, animation curves and *this year's design language* are doing the work. RN/Flutter must re-implement or re-skin all of that; Liquid Glass and Material 3 Expressive arrive for them as porting projects and for us as a recompile. That is the whole argument, and it is structural, not aspirational.

The risk is not that the ceiling is too low. It is that an emitter squanders a ceiling it already owns. Ranked by damage:

| # | Failure | Why it kills beauty | Guard |
|---|---|---|---|
| 1 | **Re-implementing system chrome out of stacks** (hand-built nav bar, tab bar, sheet) | Forfeits Liquid Glass, large titles, safe areas, keyboard avoidance, VoiceOver defaults — all in one move | DSL nav/tab/toolbar forms MUST lower to `NavigationStack`/`TabView`/`Scaffold`; no primitive path to a fake one |
| 2 | **Missing the always-on switches** | `MaterialExpressiveTheme` absent → standard motion, no shape morph. `enableEdgeToEdge` + `PredictiveBackHandler` absent → visibly broken on targetSdk 36. `CADisableMinimumFrameDurationOnPhone` absent → capped at 60 fps on ProMotion | Emitted unconditionally by the app scaffold; asserted by a build gate |
| 3 | **Any per-frame value crossing FFI** | Drag/scroll at 120 Hz = 8.3 ms budget; an FFI hop + state publish per sample is exactly the RN bridge failure we exist to avoid | Gesture-local symbols unrepresentable in `:on-*` payloads (§3) |
| 4 | **Emitted props that defeat diffing** | A Clojure persistent collection is not `@Stable` → recompose every frame; any `AnyView` → SwiftUI redraws the subtree | `@Immutable` primitive prop structs; CI grep-gate on `AnyView` |
| 5 | **Raw point sizes / raw RGB as the default path** | Kills Dynamic Type, dark mode, dynamic color — the cheapest beauty there is | Semantic fonts/colors are the default; raw values require an explicit escape form |
| 6 | **Boehm GC pause on the UI thread** | One 12 ms pause = one visible hitch at P99 | Measured in s83; allocation budget per event |

## 2. Revised vocabulary

The ~25 widgets stand. Motion enters as **attribute grammar on existing forms**, not new widgets — zero new entries in the stable signature set. Net addition: **1 container form + 5 attribute keys + 1 gesture map**.

| Capability | iOS | Android | Tier |
|---|---|---|---|
| **Liquid Glass on chrome** | NavigationStack/TabView/toolbar/sheets | — | **(a) free** — *only if* we emit real containers |
| **M3 Expressive look + motion + shape morph** | — | `MaterialExpressiveTheme` + `MotionScheme.expressive()` | **(a) free** — emit the wrapper always, staple `@OptIn` |
| Dynamic Type / dark mode / dynamic color / ripple | semantic font+color | `isSystemInDarkTheme`, `dynamicLightColorScheme` | **(a) free** |
| Safe areas, keyboard avoidance, edge-to-edge | default layout | `enableEdgeToEdge`, `safeDrawing` | **(a) free; mandatory on Android** |
| Predictive back | interactive pop | `PredictiveBackHandler` | **(a) always emitted** |
| 120 Hz | Info.plist key | default | **(a) build config** |
| Tap / long-press | Button, `.onTapGesture` | `detectTapGestures` | **(a) free** — already an event vector |
| **Implicit animation** | `.animation(spring, value:)` | `animate*AsState` | **(b) `:animate {:spring {...}}`** |
| **Enter/exit + content swap** | `.transition`, `.contentTransition` | `AnimatedVisibility`, `AnimatedContent`, `animateContentSize` | **(b) `:transition {:enter :exit}`** |
| **Shared element / hero** | `.matchedGeometryEffect`, `.navigationTransition(.zoom)` | `SharedTransitionLayout` + `sharedElement` | **(b) `:shared-id "k"`** — namespace synthesised; motion *approximate* across platforms, document it |
| **Symbol/number morph** | `.symbolEffect`, `.contentTransition(.numericText)` | icon crossfade | **(b) `:content-transition`** — highest beauty-per-byte |
| **Haptics** | `.sensoryFeedback(_:trigger:)` | `LocalHapticFeedback` | **(b) `:haptic`** — trigger is a value |
| **Continuous gesture** | DragGesture + `@GestureState` | `draggable`/`anchoredDraggable` + `remember` | **(b) `:gesture {:bind :follow :commit :release}`** — emitted body, never a user closure |
| **Glass grouping** | `GlassEffectContainer` + `.glassEffectID` | n/a | **(b) `[:glass-group ...]`** — container-level, a flat modifier cannot express it |
| Scroll snap/paging, swipe actions, context menu, pull-refresh | `.scrollTargetBehavior`, `.swipeActions`, `.refreshable` | `LazyListState`, `PullToRefreshBox` | **(b) existing widget attrs** |
| `scrollTransition`, `PhaseAnimator`, `KeyframeAnimator`, infinite/ambient | phase closures | `rememberInfiniteTransition` | **defer to v2** except ambient repeat (`:repeat :forever`, state-free, both sides) |
| Canvas, shaders, charts, particles, Lottie/Rive, camera/maps/video | `Canvas`, `.visualEffect` | `Canvas`, `drawBehind` | **(c) imported native** — correctly cut |

Custom drawing stays cut. It is the one capability whose absence costs nothing, because native import is already the primary extension point — and Lottie/Rive is exactly the right shape for authored motion: a data asset played by a native player.

## 3. The motion rule

> **Motion is DATA when it is a pure function of a value the core already owns plus a curve — the runtime owns the clock. Motion is NATIVE-LOCAL when the author must own the clock, own a per-frame value, or draw per frame.** At 120 Hz the whole main-thread budget is 8.3 ms and both frameworks evaluate bodies on that thread, so a gesture's continuous value must never cross FFI: it lives in `@GestureState`/`remember`, and only the *committed outcome* dispatches as an event vector. To make that safe by construction the DSL declares four things and no closures — `:bind` (the native-local name), `:follow` (a pure transform into modifier positions only), `:commit` (predicate + event), `:release` (a curve) — and gesture-local symbols are **out of scope inside every `:on-*` payload except as a commit-time snapshot**. A per-frame FFI read is therefore not a discouraged pattern; it is unrepresentable.

## 4. Where the emitter beats hand-written code

This is the strongest quality claim available, and it must be **measured, not asserted** — every row below is a CI assertion, not a belief.

| Human failure | Emitter fix by construction | CI proof |
|---|---|---|
| Unstable params defeat skipping | Never pass a persistent collection; emit `@Immutable data class` of primitives per view | Compose compiler `reportsDestination`: **fail build if any emitted `@Composable` is non-skippable** |
| Missing `key` in `LazyColumn` | The `list` form *requires* a key expression — keyless is not emittable | Grammar; plus recomposition count on a 10 k list |
| `AnyView` erasure | Static view types only | grep-gate: zero `AnyView` in emitted Swift |
| State read too high | Compiler knows the read site; emit deferred lambdas at the leaf | Recomposition counts per subtree |
| Backwards write → recomposition loop | Unidirectional dispatch makes write-after-read in composition unrepresentable | Structural |
| Forgotten insets / predictive back / Info.plist key | Emitted unconditionally | Scaffold assertion |

A human gets these right on a good day. The emitter gets them right on every screen, forever. That is the argument to publish — with the report attached.

## 5. The spike: **s83 — new, not an s81 extension**

s81 measures the emitter (compile-time, code shape); s82 measures the C core under Boehm. s83 asks a question neither apparatus can answer: **does the composed thing hold a frame deadline on real silicon against a hand-written control?** Different hardware (device rack), different control (a hand-written app), different metric family (frame timing). Folding it into s81 would hide a device-dependent result inside a CI-runnable spike. Keep the *static* gates (skippability, `AnyView`, binary size) in s81 where they belong.

**Builds:** one screen set — a 3-tab app with a scrolling list, a hero push transition, a drag-to-dismiss sheet, an animated counter — in three arms: **cljgo-emitted**, **hand-written control (idiomatic SwiftUI / Compose)**, optional **Flutter** third arm.

**Measures, at 3–4 sizes each:**

| Axis | Sizes | Metric |
|---|---|---|
| List scroll | 100 / 1 k / 10 k / 100 k rows | Android P50/P90/**P99 `frameOverrunMs`**; iOS **hitch time ratio (ms/s)** |
| Events per frame | 1 / 10 / 100 / 1000 | ns/event, **allocs + B/op per event** across FFI |
| Animated views | 1 / 10 / 50 | recomposition count / body-eval count, frame overrun |
| State propagation | 1 / 10 / 100 changed fields | views invalidated per change; GC pause count+duration |
| Cold start | — | Macrobenchmark `StartupTimingMetric` (TTID **and** TTFD), `XCTApplicationLaunchMetric`; **C-core + Boehm init isolated as its own signpost** |

**Hardware:** one modern iPhone, one Pixel-class, one low-end Android. Physical, enforced — Macrobenchmark errors on emulator and simulator hitch ratios are fiction. Release builds, airplane mode, fixed brightness, discard warm-up iterations, ≥25 iterations, report P50/P90/P99, never a mean of 3.

**Excludes (state in the verdict):** no network, no cold cache, three device models only, no thermal-throttled arm, release-mode only, no field/MetricKit data.

**Fail conditions:** iOS hitch ratio ≥5 ms/s or outside control noise; Android P99 `frameOverrunMs` > 0 where control is ≤0; cold start >10% over control; any non-skippable emitted `@Composable`; any GC pause >8 ms on the UI thread; per-event allocation growing superlinearly in events/frame.

Any "native-equal" claim published without these device-rack numbers is unsupported — same bar as the competitive-claims discipline.

## 6. Owner questions

1. **Device rack: buy or borrow?** s83 is unrunnable without ~3 physical devices, nightly, self-hosted. Approve the spend or the claim can never be published.
2. **Third arm — do we benchmark Flutter/RN at all?** It converts a spike into a competitive claim with a maintenance burden (rebuildable competitor binaries, per the existing discipline). Recommendation: control-only for s83, competitors later or never.
3. **Shared-element motion differs between the two engines** (SwiftUI geometry-matches; Compose bounds-transforms). Ship "approximate and documented", or hold `:shared-id` until parity?
4. **Does "no ejection" hold when a user imports native?** The import boundary is hand-written Swift/Kotlin. Is *that* file hand-maintained (yes, presumably) and does it get a stability contract?
5. **v2 line:** `KeyframeAnimator`/`PhaseAnimator`/`scrollTransition` need a phase-parameterised sub-language — the single most expensive item. Confirm deferred.
---

# Appendices — research briefs

---

# iOS/SwiftUI 2026: What "Premium & Native" Costs in an Emitted-Source Model

## 1. The 2026 design language: Liquid Glass (iOS 26)

Liquid Glass is a real-time material — dynamic lensing/refraction of content behind it, gyroscope-driven specular highlights, adaptive shadow, and press/hover morphing. It is rendered by the system, not by us.

Two adoption paths, and the split is decisive for an emitter:

- **Free on recompile.** Link against the iOS 26 SDK and *system* controls (`NavigationStack` bars, `TabView`, toolbars, `.searchable`, sheets, standard `Button`) render as Liquid Glass automatically. No source change. ([atelier-socle](https://www.atelier-socle.com/en/articles/swiftui-liquid-glass-guide))
- **Opt-in for custom surfaces**: `.glassEffect(_:in:)`, `.glassEffect(.regular.tint(_).interactive())`, `GlassEffectContainer { }` (shared sampling region so nearby glass shapes merge/morph), `.glassEffectID(_:in:)`, `.buttonStyle(.glass)` / `.glassProminent`. ([dev.to/arshtechpro](https://dev.to/arshtechpro/understanding-glasseffectcontainer-in-ios-26-2n8p), [jorgemrht](https://jorgemrht.dev/2025/09/17/liquid-glass-glassEffect-buttons))

**Implication for the widget-vocabulary cut:** the single highest-leverage "beautiful" win is nearly free — emit real `NavigationStack`/`TabView`/toolbar/`Button`, never re-implement a nav bar out of stacks. The one DSL addition that buys the most is a `:glass` surface attribute plus a container form; `GlassEffectContainer` matters because merging is a *container-level* property, so a flat modifier map cannot express it.

## 2. Motion: almost all of it is declarative data

The critical finding: SwiftUI's motion API is overwhelmingly *value-driven modifiers*, i.e. exactly what a static DSL emits. `.animation(spring, value: x)` + spring presets (`.snappy`, `.bouncy`, `.smooth`), `.transition`, `.contentTransition(.numericText/.interpolate/.symbolEffect(.replace))`, `.symbolEffect(.bounce/.pulse/.wiggle)`, `.scrollTransition { content, phase in … }`, `.matchedGeometryEffect(id:in:)`, `.navigationTransition(.zoom(sourceID:in:))` + `.matchedTransitionSource(id:in:)`. ([swiftcrafted contentTransition](https://swiftcrafted.dev/article/swiftui-contenttransition-ios-26-text-numeric-symbol), [createwithswift zoom](https://www.createwithswift.com/using-the-zoom-navigation-transition-in-swiftui/))

The exceptions that resist pure data:
- `withAnimation { }` is *imperative* — it wraps a mutation. In our model mutations happen in the C core, so the Swift side must wrap the state-application in `withAnimation` driven by an animation spec carried on the event/state channel. That's a mechanism, not a modifier.
- `.scrollTransition`, `PhaseAnimator`, `KeyframeAnimator` take **closures over a phase value**, returning a modified view. Expressible only if the DSL can express "a body parameterised by a phase" — i.e. a small pure-expression sub-language, not a flat attribute map. `KeyframeAnimator` additionally needs a keyframe *track* DSL (`KeyframeTrack(\.scale) { SpringKeyframe… }`), which is the most expensive single item on this list.
- `Namespace.ID` (matched geometry, zoom transitions) is view-local native state — the DSL supplies only the stable ID string; the emitter must synthesise `@Namespace`.

## 3. Gestures: confirmed — must be native-local

Continuous gesture values (drag offset, magnify scale) update per frame; at 120 Hz the whole main-thread budget is **8.3 ms**, and SwiftUI body evaluation/layout/diffing is 100% main-thread. ([dipendrasharma](https://dipendrasharma.com/articles/swiftui-240fps-performance-guide/)) Routing that through an FFI hop into the C core and back through `@Observable` would put a cross-language round trip inside every frame — the classic RN/Flutter bridge failure. So:

**Rule: continuous gesture state lives in `@GestureState`/`@State` in the emitted Swift and never crosses FFI. Only the *discrete outcome* (`onEnded` → an event vector) is dispatched into C.**

What the DSL must therefore express: a gesture *binding* naming (a) a local state variable, (b) a pure transform from gesture value to view attributes (offset/scale/rotation/opacity), and (c) the terminal event to dispatch. That is a small, closed sub-language — and it is unavoidable.

Also: ProMotion 120 Hz requires `CADisableMinimumFrameDurationOnPhone = YES` in Info.plist, or third-party apps are capped at 60 fps. The emitter must write that key. ([dipendrasharma](https://dipendrasharma.com/articles/swiftui-240fps-performance-guide/))

## 4. Classification table

| Capability | API | Class | Notes / cost |
|---|---|---|---|
| Liquid Glass on system chrome | NavigationStack, TabView, toolbar, searchable, sheets | **(a) free** | Requires emitting *real* system containers, not hand-built stacks |
| Glass on custom surfaces | `.glassEffect`, `.buttonStyle(.glass)` | **(b) DSL** | One attribute; cheap |
| Merging/morphing glass groups | `GlassEffectContainer`, `.glassEffectID` | **(b) DSL** | Container form + ID — not a flat modifier |
| Implicit animation | `.animation(.snappy, value:)` | **(b) DSL** | Pure data; spring presets are enum literals |
| Explicit animation on state change | `withAnimation` | **(c) native-local** | Wrap the state-apply site; carry spec on the channel |
| Shared-element morph | `.matchedGeometryEffect` | **(b)+(c)** | ID is data; `@Namespace` synthesised |
| Zoom push/pop | `.navigationTransition(.zoom)` + `.matchedTransitionSource` | **(b)+(c)** | Known iOS 26 interactive-dismiss bugs ([forum](https://developer.apple.com/forums/thread/807208)) |
| Scroll-linked effects | `.scrollTransition` | **(b) DSL, phase closure** | Needs phase-parameterised expression |
| Multi-step / keyframe motion | `PhaseAnimator`, `KeyframeAnimator` | **(b) DSL, expensive** | Keyframe *track* sub-DSL; defer to v2 |
| Text/number/symbol content morph | `.contentTransition(.numericText/.symbolEffect)` | **(a)/(b) trivial** | Highest beauty-per-byte in the whole list |
| SF Symbol effects | `.symbolEffect(.bounce/.pulse/.replace.magic)` | **(b) DSL** | Pure data |
| Tap | `Button`, `.onTapGesture` | **(a) free** | Already dispatches an event vector |
| Drag / magnify | `DragGesture`, `MagnifyGesture`, `@GestureState` | **(c) native-local — mandatory** | Per-frame; never FFI |
| Swipe actions, context menu | `.swipeActions`, `.contextMenu` | **(b) DSL** | Declarative; children are views + events |
| Scroll snapping / paging | `.scrollTargetBehavior(.viewAligned/.paging)`, `.scrollPosition` | **(b) DSL** | Pure data ([swiftcrafted](https://swiftcrafted.dev/article/swiftui-scrollview-ios-26-scrollposition-scrolltransition-scrolltargetbehavior)) |
| Pull to refresh | `.refreshable { }` | **(b)+(c)** | Async closure must await an ack from C |
| Haptics | `.sensoryFeedback(_:trigger:)` | **(b) DSL** | Trigger is a value — pure data |
| Safe areas, keyboard avoidance, edge-to-edge | default layout, `.safeAreaInset`, `.ignoresSafeArea` | **(a) free** | Free *only* if we don't hand-position |
| Large titles | `.navigationTitle` + `.navigationBarTitleDisplayMode(.large)` | **(a) free** | Requires real NavigationStack |
| Dynamic Type, dark mode | semantic fonts (`.font(.body)`), semantic colors | **(a) free** | Free *only* if the DSL forbids raw point sizes and raw RGB as the default path |
| VoiceOver | `.accessibilityLabel/.accessibilityValue` | **(b) DSL** | Label attribute; labels default from Text content |
| Reduce motion | `@Environment(\.accessibilityReduceMotion)` | **(c) native-local** | Emitter should gate emitted animations automatically |
| ProMotion 120 Hz | `CADisableMinimumFrameDurationOnPhone` | **(a) build config** | One Info.plist key — do not miss it |
| Custom drawing / Canvas / Metal shaders | `Canvas`, `.visualEffect`, `.colorEffect` | **(d) imported native** | Correctly stays out of v1 |

## 5. Verdict on the tension

The v1 cut is wrong in *one* place and right in another. **Animations must come back into v1** — they are almost entirely declarative modifier-on-value data, they are zero-cost at comptime, and without `.animation`, `.contentTransition`, `.symbolEffect` and the zoom transition the app cannot look 2026-native at any price. **Gestures beyond tap must also come back**, but as a deliberately narrow form (local state + pure transform + terminal event), justified on mechanics: it is the only design that keeps the 8.3 ms budget. **Custom drawing correctly stays cut** — it is the one capability that genuinely belongs behind native import.

Ranked by beauty-per-moving-part: (1) emit real system containers so Liquid Glass, large titles, safe areas and Dynamic Type arrive free; (2) `.animation` + spring presets; (3) `.contentTransition`/`.symbolEffect`; (4) `.sensoryFeedback`; (5) zoom/matched-geometry; (6) gesture form; (7) `scrollTransition`. `KeyframeAnimator` earns its place last, if ever.

Sources: [atelier-socle Liquid Glass guide](https://www.atelier-socle.com/en/articles/swiftui-liquid-glass-guide) · [GlassEffectContainer](https://dev.to/arshtechpro/understanding-glasseffectcontainer-in-ios-26-2n8p) · [glassEffect & glass buttons](https://jorgemrht.dev/2025/09/17/liquid-glass-glassEffect-buttons) · [zoom navigation transition](https://www.createwithswift.com/using-the-zoom-navigation-transition-in-swiftui/) · [iOS 26 zoom regression](https://developer.apple.com/forums/thread/807208) · [contentTransition iOS 26](https://swiftcrafted.dev/article/swiftui-contenttransition-ios-26-text-numeric-symbol) · [ScrollView iOS 26](https://swiftcrafted.dev/article/swiftui-scrollview-ios-26-scrollposition-scrolltransition-scrolltargetbehavior) · [ProMotion/120 Hz budget](https://dipendrasharma.com/articles/swiftui-240fps-performance-guide/) · [symbol effects](https://blakecrosley.com/blog/symbol-effects-vocabulary)

---

I have enough to write the findings.

# Android / Jetpack Compose premium-feel research (2026) — emitted-source model

## 1. The 2026 design language: Material 3 Expressive

**It is opt-in, and that matters for the emitter.** Depending on the current `androidx.compose.material3` artifact (1.4.x stable / 1.5.0-alphas) gives you the *components* but **not the expressive defaults**. Two switches:

- `MaterialExpressiveTheme(colorScheme, motionScheme, shapes, typography)` — a wrapper that defaults `motionScheme` to `MotionScheme.expressive()`. Plain `MaterialTheme` defaults to `MotionScheme.standard()`.
- Every expressive component still requires `@OptIn(ExperimentalMaterial3ExpressiveApi::class)`.

An emitter gets both for free — it always emits the theme wrapper and can staple the `@OptIn` on every generated file. **This is the single cheapest "extreme beautiful" win available: one emitted wrapper upgrades every stock component's motion, shape and press behaviour.**

What Expressive actually changed:
- **Motion = springs, not duration+easing.** `MotionScheme` supplies the `FiniteAnimationSpec`s (spatial/effects × default/fast/slow) that all M3 components pull from. Tuning is *thematic*, not per-animation — ideal for a DSL with no closures.
- **Shape morphing.** ~35 shapes (squircle, scallop, burst, clover) plus animated morph; buttons morph round→squarer on press automatically.
- **~15 new/updated components**: button groups, split button, FAB menu, floating toolbars, wavy `LinearWavyProgressIndicator`/`ContainedLoadingIndicator`, vertical carousel.

**Android 16 (targetSdk 36, mandatory on Play from Aug 2026):** edge-to-edge is **not opt-out-able** (`windowOptOutEdgeToEdgeEnforcement` disabled), and predictive back system animations are **on by default** — `onBackPressed` is no longer called and `KEYCODE_BACK` is not dispatched. An emitter that doesn't emit insets handling and `PredictiveBackHandler`/nav-2.8+ ships a visibly broken app on day one.

## 2. Motion APIs: what can be static data

The decisive split is **declarative-on-a-value** (composes into a data DSL trivially) vs **suspend/CoroutineScope** (needs a closure the DSL doesn't have).

Declarative, no scope: `animate*AsState`, `AnimatedVisibility`, `AnimatedContent`, `updateTransition`/`Transition`, `Modifier.animateContentSize()`, `rememberInfiniteTransition`, `spring`/`tween` specs, `SharedTransitionLayout` + `Modifier.sharedElement`.
Requires `CoroutineScope`: `Animatable` (`animateTo`/`snapTo` are `suspend`), `detectTapGestures`/`detectDragGestures` (inside `pointerInput` suspend block), `AnchoredDraggable`'s programmatic moves, `PredictiveBackHandler`'s `Flow<BackEventCompat>` collector.

**The DSL answer to the suspend problem:** don't expose coroutines. Emit *fixed-shape* suspend bodies from declarative data — a `(on-drag …)` form emits a whole `pointerInput(Unit) { detectDragGestures { … dispatch(event) } }` block whose closure body is generated, never user-written. The coroutine scope exists in the emitted Kotlin; it never exists in Clojure. Same trick covers predictive back: the DSL says `:predictive-back true`, the emitter writes the collector loop that drives an `Animatable` progress value.

## 3. Gestures must be native-local — confirmed

Drag/scroll/fling state at 120 Hz must live in `remember`/`rememberDraggableState`/`LazyListState` and drive the view *without* a round trip. A frame budget at 120 Hz is 8.3 ms; an FFI hop per pointer move into the C core is a guaranteed jank source. **Rule: the gesture's continuous value never crosses FFI; only the discrete outcome does** (drag *ended* at anchor B → dispatch `[:dismissed id]`). This is the same rule as SwiftUI's `@GestureState`.

## 4. Compose traps an emitter can win structurally

This is the genuine asymmetry versus hand-written Compose:

| Trap | Emitter can fix by construction? |
|---|---|
| Unstable params defeating skipping | **Yes** — never pass a Clojure persistent collection; emit `@Immutable data class` props of primitives per view. Strong skipping (1.7+) then skips everything. |
| Missing `key` in `LazyColumn` | **Yes** — the `list` form *requires* a key expression; there is no way to emit a keyless item. |
| Reading state too high → wide recomposition | **Yes** — emit state reads as deferred lambdas (`{ state.x }`) at the leaf; a compiler knows the read site exactly. |
| `derivedStateOf` misuse | **Yes** — derived values are known statically from the dataflow graph; emit it only where a computed value has fewer distinct outputs than inputs. |
| Backwards writes → infinite recomposition | **Yes** — unidirectional dispatch makes a write-after-read in composition structurally unrepresentable. |
| Overdraw / deep nesting | No — needs design judgement. |

## 5. Classification table

| Capability | API | Class |
|---|---|---|
| M3 Expressive look, shapes, typography | `MaterialExpressiveTheme` | **(a) free** — emit the wrapper always |
| Component motion (press morph, wavy progress) | `MotionScheme.expressive()` | **(a) free** via theme |
| Dynamic color / Material You | `dynamicLightColorScheme()` | **(a) free** |
| Dark theme | `isSystemInDarkTheme()` | **(a) free** |
| Ripple / indication | default `LocalIndication` | **(a) free** |
| Reduce-motion, TalkBack basics, 120 Hz | system + `Modifier.semantics` | **(a) free** if emitted |
| Edge-to-edge + insets | `enableEdgeToEdge()`, `WindowInsets.safeDrawing` | **(a) free** — but *mandatory*, must be emitted |
| Value animation | `animate*AsState`, spring/tween | **(b) DSL form** — pure data |
| Enter/exit, content swap, size | `AnimatedVisibility`, `AnimatedContent`, `animateContentSize` | **(b) DSL form** |
| Coordinated multi-property | `updateTransition` | **(b) DSL form** |
| Looping/ambient motion | `rememberInfiniteTransition` | **(b) DSL form** |
| Shape morph on state | `MaterialShapes` + `Morph` | **(b) DSL form** |
| Shared-element hero transitions | `SharedTransitionLayout` + `sharedElement`, nav 2.8+ | **(b) DSL form** — needs a shared *key* namespace |
| Predictive back | `PredictiveBackHandler` (`Flow` collector) | **(b) form + (c)** — emitted coroutine body |
| Tap / long-press / double-tap | `detectTapGestures` | **(b) + (c)** — emitted `pointerInput` block |
| Drag, swipe-to-dismiss, sheets | `Modifier.draggable`, `anchoredDraggable` | **(c) native-local** `remember`ed state, discrete outcome dispatched |
| Scroll position, lazy state, nested scroll | `rememberLazyListState`, `nestedScroll` | **(c) native-local** |
| Pull-to-refresh | `PullToRefreshBox` | **(b) form** + (c) state |
| Haptics | `LocalHapticFeedback` | **(b) form** (debounce needed on drag) |
| Custom drawing / charts | `Canvas`, `drawBehind` | **(d) imported native** |
| Camera, maps, video, foldable panes | CameraX, Maps Compose, Media3, `NavigableListDetailPaneScaffold` | **(d) imported native** |

## Verdict on the v1 cut

The cut is wrong in one specific place. Animations were treated as a single feature; they are two. The **(a) tier is free and huge** — Expressive theming alone delivers most of "extreme beautiful" with zero DSL surface, and edge-to-edge + predictive back aren't optional anyway under targetSdk 36. The **(b) tier is pure static data** — `animate*AsState`, `AnimatedVisibility`, `AnimatedContent`, `animateContentSize`, shared elements, spring specs are all declarative-on-a-value and cost roughly one DSL form each with no runtime mechanism. Only `Animatable` and raw gesture handling need closures, and those are exactly the **(c)** cases where the state must be native-local regardless — so the DSL should never expose them as closures, only as fixed-shape emitted bodies.

Recommended v1 addition: ~6 forms (`animate`, `animated-visibility`, `animated-content`, `animate-size`, `shared-element`, `on-gesture`) plus mandatory always-on emission of Expressive theme, edge-to-edge and predictive back. Custom drawing stays cut — route it to **(d)** via native import, which is already the declared primary extension point.

Sources:
- [Material Design 3 in Compose](https://developer.android.com/develop/ui/compose/designsystems/material3)
- [MaterialExpressiveTheme reference](https://composables.com/docs/androidx.compose.material3/material3/components/MaterialExpressiveTheme)
- [MotionScheme reference](https://composables.com/docs/androidx.compose.material3/material3/interfaces/MotionScheme)
- [Compose Material 3 releases](https://developer.android.com/jetpack/androidx/releases/compose-material3)
- [Material 3 Expressive: New Components, Motion, Shapes](https://supercharge.design/blog/material-3-expressive)
- [Compose animation introduction](https://developer.android.com/develop/ui/compose/animation/introduction)
- [Shared element transitions in Compose](https://developer.android.com/develop/ui/compose/animation/shared-elements)
- [Navigation with shared elements](https://developer.android.com/develop/ui/compose/animation/shared-elements/navigation)
- [About Predictive back](https://developer.android.com/develop/ui/compose/system/predictive-back)
- [Set up Predictive back](https://developer.android.com/develop/ui/compose/system/predictive-back-setup)
- [Behavior changes: apps targeting Android 16](https://developer.android.com/about/versions/16/behavior-changes-16)
- [Strong skipping mode](https://developer.android.com/develop/ui/compose/performance/stability/strongskipping)
- [Jetpack Compose Performance](https://developer.android.com/develop/ui/compose/performance)
- [Drag, swipe, and fling](https://developer.android.com/develop/ui/compose/touch-input/pointer-input/drag-swipe-fling)
- [Pointer input in Compose](https://developer.android.com/develop/ui/compose/touch-input/pointer-input)
- [anchoredDraggable reference](https://composables.com/foundation/anchoreddraggable)

---

# Motion as data: can animation, gesture and transition survive a closure-free DSL?

## 1. Prior art — what the evidence says

**re-frame/reagent.** Animation is *not in the data model at all*. Hiccup emits DOM; CSS transitions/keyframes do the motion, declared as style data (`{:transition "transform 200ms ease"}`). The lesson is exact and encouraging: a declarative data UI **can** express motion — but only the *implicit* kind, where you declare a target value plus a curve and the host interpolates. When there is no CSS (React Native), the ecosystem immediately reaches for `Animated.Value` + `useNativeDriver` — imperative handles, closures, per-frame JS. That is the failure boundary made visible.

**Flutter.** The implicit/explicit split is the load-bearing idea. `AnimatedContainer`/`TweenAnimationBuilder` = "new value arrived, animate to it over duration+curve" — pure data. `AnimationController` = stateful object, needs a `TickerProvider`, lifecycle (`initState`/`dispose`), `.forward()`/`.repeat()` — irreducibly imperative.

**ClojureDart.** They did *not* functionally wrap controllers. `f/widget` gained `:ticker`/`:tickers` options that bind a name to a TickerProvider so you can construct a real `AnimationController` in `:managed`/`:state` and let the macro handle dispose ([alpha.cljd](https://github.com/Tensegritics/ClojureDart/blob/main/clj/src/cljd/flutter/alpha.cljd)). The lesson for us: **the OO controller is surfaced, not abstracted.** A team that had every incentive to make animation data chose to expose the host object instead.

**Skip.** SkipUI implements `withAnimation`, `.animation`, `.transition`, and `Spring`, mapping SwiftUI animation types onto Compose equivalents ([Skip docs](https://skip.tools/docs/components/animation/)). This is the strongest evidence for our design: **the implicit/value-driven layer genuinely has a cross-platform mapping.** Skip is comparatively quiet on `matchedGeometryEffect` and arbitrary gesture composition — the same boundary again.

**Server-driven UI.** DivKit ships transitions as JSON (`transition_in`, `transition_change`) — declarative, value-driven only. Lottie is the extreme: motion *is* a data file, but note what it actually is — a **pre-authored timeline rendered by a native player** (`lottie-ios` / `lottie-compose`). It is not a general animation language; it's an imported native component fed by an asset. That is the right model to steal for complex motion, and it fits our "import native" extension point exactly.

## 2. Verdict on the hypothesis

**Confirmed, with one amendment.** Implicit, value-driven animation is expressible as data on all three prior-art systems. Explicit, controller-driven animation is not — and every system that tried either exposed the host object (ClojureDart) or punted to a native player (Lottie). Amendment: a small band of *declarative repeating* animation (pulse, shimmer, indeterminate spinner) is state-free and has direct equivalents both sides (`.repeatForever`, `rememberInfiniteTransition`), so it is data too. The boundary is not implicit/explicit; it is **"does the author need a handle to a running clock?"**

## 3. Gesture state — the rule

**Gesture and animation state is native-local. It is declared in the DSL, lives in `@State`/`remember`, and never round-trips to the C core. Only the committed outcome crosses as an event vector.**

Mechanics force this. A drag emits ~120 samples/sec; each crossing is an FFI call plus a state publish plus a recompose. On Compose, publishing a drag offset through StateFlow into a `@Composable` prop recomposes the subtree every frame; on SwiftUI it invalidates the body. The DSL must therefore express: (a) which native-local value the gesture drives, (b) how that value binds into a modifier, (c) the *commit predicate* and the event to fire. If a user writes a gesture whose per-frame value is read from core state, we get FFI-per-frame, jank, and a torn read against the core's own event queue — so the DSL must make it **unrepresentable**: gesture-local symbols are only in scope inside modifier positions, never inside `:on-*` event vectors except via a commit-time snapshot.

## 4. Concrete forms

**Implicit animated value**
```clojure
[:vstack
 [:card {:scale (if (:pressed? s) 0.96 1.0)
         :animate {:spring {:response 0.3 :damping 0.7}}}]]
```
```swift
.scaleEffect(pressed ? 0.96 : 1.0)
.animation(.spring(response:0.3, dampingFraction:0.7), value: pressed)
```
```kotlin
val sc by animateFloatAsState(if (pressed) 0.96f else 1.0f,
      spring(dampingRatio = 0.7f, stiffness = /*from response*/))
Modifier.scale(sc)
```

**Enter/exit transition**
```clojure
[:when (:show? s)
 {:transition {:enter [:fade :slide-up] :exit [:fade] :duration 250}}
 [:banner ...]]
```
SwiftUI: `if show { Banner().transition(.opacity.combined(with:.move(edge:.bottom))) }` inside `withAnimation`. Compose: `AnimatedVisibility(show, enter = fadeIn() + slideInVertically(), exit = fadeOut())`. Clean both sides.

**Shared element / hero**
```clojure
[:image {:src ... :shared-id "cover-42"}]
```
SwiftUI: `.matchedGeometryEffect(id:"cover-42", in: ns)` with a compiler-emitted `@Namespace` per nav graph. Compose: `SharedTransitionLayout` + `Modifier.sharedElement(rememberSharedContentState("cover-42"))`. **Honest gap:** the two engines interpolate differently (SwiftUI geometry-matches an existing view; Compose bounds-transforms with its own clip/overlay rules). Identical IDs, non-identical motion. Ship it, document it as approximate.

**Drag-to-dismiss** — the closure-free shape:
```clojure
[:sheet {:gesture {:drag {:axis :y
                          :bind :offset            ; native-local
                          :follow {:translate-y :offset}
                          :commit {:when [:> :offset 120] :event [:sheet/dismiss]}
                          :release {:animate {:spring {:response 0.35}}}}}}]
```
`:offset` never reaches C. Only `[:sheet/dismiss]` does.

## 5. What cannot be data — import native

- Controller-driven timelines: scrub, pause/resume, seek, chained sequences with mid-flight reversal.
- Physics you drive yourself (custom fling, rubber-banding beyond a preset).
- Per-frame custom drawing: `Canvas`, particles, shaders (`Modifier.graphicsLayer{renderEffect}`, `.visualEffect`), `TimelineView`.
- Complex authored motion → Lottie/Rive as an imported component fed a data asset.
- Multi-pointer composition (rotate+pinch+drag arbitration), `PhaseAnimator`-style multi-stage state machines.
- Interruptible interactive nav transitions (custom `UIViewControllerAnimatedTransitioning`).

## The rule

> **Motion is DATA when it is a pure function of a value the core already owns, plus a curve — the runtime owns the clock. Motion is NATIVE when the author must own the clock, own a per-frame value, or draw per frame.** Gesture and animation intermediates are native-local by construction: they are declared in the DSL, they bind only into modifier positions, and only a commit-time event vector crosses into the C core.

This keeps the v1 vocabulary honest: the ~25 widgets stay, but `:animate`, `:transition`, `:shared-id`, and a `:gesture` map with `{:bind :follow :commit :release}` are added as **attribute grammar, not new widgets** — zero new moving parts in the emitter's signature set, zero runtime wrapper, all expanded at compile time. That is enough for "extreme beautiful"; the remainder is imported native, which was already the primary extension point.

Sources: [Skip animation docs](https://skip.tools/docs/components/animation/) · [skip-ui](https://github.com/skiptools/skip-ui) · [ClojureDart flutter/alpha.cljd](https://github.com/Tensegritics/ClojureDart/blob/main/clj/src/cljd/flutter/alpha.cljd) · [Flutter AnimationController](https://api.flutter.dev/flutter/animation/AnimationController-class.html) · [SingleTickerProviderStateMixin](https://api.flutter.dev/flutter/widgets/SingleTickerProviderStateMixin-mixin.html)

---

# Proving "native performance" for cljgo mobile — measurement methodology

## 1. The metrics that define smoothness (2026)

### Android

| Metric / tool | What it gives | Threshold | Device? |
|---|---|---|---|
| **`FrameMetrics`** (API 24+) | Per-frame nanosecond breakdown (input→draw→sync→GPU) | raw | physical |
| **JankStats** (Jetpack) | Wraps FrameMetrics/`OnPreDrawListener`, adds *UI state* labels; in-app/field telemetry | reports frames over deadline | physical (field) |
| **Macrobenchmark `FrameTimingMetric`** | `frameOverrunMs` (+ = missed deadline by that much; − = headroom) and `frameDurationCpuMs` (API 31+), reported at **P50/P90/P95/P99** | P99 `frameOverrunMs` ≤ 0 is the real bar | **physical, enforced** — emulator raises an `EMULATOR` error |
| **Perfetto / FrameTimeline** | SurfaceFlinger-side ground truth; attributes jank to app vs SF vs GPU | "janky" = actual present ≠ predicted present | physical |
| `adb shell dumpsys gfxinfo <pkg> framestats` | Cheap CI-scrapable histogram | 16.67 ms bucket | physical |

Deadline = 1/refresh: **16.67 ms @60 Hz, 11.1 @90, 8.33 @120**. Note Android's deadline is not simply the refresh period — FrameTimeline compares against the *scheduler's predicted present time*, so use `frameOverrunMs`, not a hand-computed 16.67.

### iOS

| Metric / tool | What it gives | Threshold | Device? |
|---|---|---|---|
| **Instruments → Animation Hitches** | Hitch events + **hitch time ratio** | — | physical |
| **Hitch time ratio** | total hitch ms ÷ interval seconds → "hitch ms per second" | **<5 ms/s = good/unnoticeable; 5–10 = user notices; >10 = bad**. Goal 0. | — |
| `XCTOSSignpostMetric.animationHitches` + `XCTest measure` | Automatable hitch ratio in a UI test | same | **physical** |
| `XCTApplicationLaunchMetric` | Cold-launch duration, OS-sourced (launchd/SpringBoard) | Apple guidance ≈400 ms cold | physical |
| **MetricKit** `MXAnimationMetric.scrollHitchTimeRatio`, `MXAppLaunchMetric` | Field percentiles from real users | same | physical only (no simulator) |
| `os_signpost` | Custom intervals (FFI dispatch, state propagation) | — | both |

**Headless/simulator verdict:** correctness, unit-level FFI microbenchmarks and `os_signpost` interval timing run fine on simulator/emulator and in CI. **All frame-timing and launch numbers require physical devices** — Google states plainly that emulators "do not produce performance numbers representative of end-user experience" and Macrobenchmark errors out; the iOS Simulator has no real GPU pipeline or thermal/DVFS behaviour, so hitch ratios there are fiction.

## 2. Published evidence: what RN and Flutter actually lose

- **Flutter / Impeller** — Impeller's specific target was **shader-compilation jank**: Skia compiled shaders at first use, on-frame. Impeller precompiles at build time, so that class is gone. Default on iOS (Metal) and Android API 29+ (Vulkan) since 3.27. Flutter's own reported wins are on average/P90/P99 frame times. What remains: OpenGL-fallback devices, platform-view interop, and the fact that Flutter still draws its *own* widgets — text/scroll physics/accessibility are re-implementations, not the platform's.
- **React Native / Fabric+JSI+TurboModules** — the bridge serialization cost is genuinely gone; Meta's *own* published figures (TV emulator ~500 ms, Fire HD ~900 ms faster startup) are the best-sourced. **Treat the widely-circulated "44% faster startup, 180→120 MB, 48→59 fps, 95% fewer scroll drops" numbers as unsourced blog folklore** — they name no device, no build, no method, and recur verbatim across SEO sites. Do not cite them.
- Structural residue for both: a second heap and GC, a JS/Dart thread that can be the critical path, and larger binaries.

**cljgo's asymmetry is real and should be stated exactly:** since we emit SwiftUI/Compose, rendering, text, scroll physics and animation are the platform's own — so the only honest question is *what we add on top*.

## 3. Candidate overheads to measure (our actual risk list)

1. **FFI dispatch per event** — Swift/Kotlin → C core: ns/event, allocations/event, at 1/10/100/1000 events per frame.
2. **State propagation core→UI** — C struct → `@Observable` / `StateFlow` emission: cost per changed field, and *how many views invalidate* per change.
3. **Allocation on the state path** — Boehm GC pause distribution; a GC pause on the UI thread is the single most likely source of a P99 hitch.
4. **Emitted shape defeating the framework's diffing** — Compose **skippability** (`@Immutable`/primitive props; a non-`@Stable` Clojure collection prop recomposes every frame) and SwiftUI's static-view-type diffing (any `AnyView` erases and redraws the subtree). Measure with Compose compiler metrics (`reportsDestination` → skippable/restartable counts) and recomposition counts, not vibes.
5. **Binary size → cold start** — dyld/linker work on iOS, dex/class-load + AOT init on Android, plus **Boehm GC init**.

## 4. Harness design

- **Control = a hand-written app**, same screens, same data, same assets, written idiomatically. Third arm optional: RN and Flutter builds of the same screens.
- **Fairness rules:** identical release build settings, same physical device, same OS build, airplane mode, fixed brightness, screen recording off, battery >80 % and on charger only if stated (charging changes DVFS), **discard the first N iterations for thermal warm-up**, and report **P50/P90/P99 across ≥25 iterations**, never a mean of 3.
- **Sizes (per the spike doctrine — 3–4 scales):** list of 100 / 1 k / 10 k / 100 k rows; 1 / 10 / 100 events per frame; 1 / 10 / 50 animated views.
- **Report allocation, not just time**: allocs and bytes per event, GC pause count/duration per scroll.
- **Disclose exclusions:** no network, no cold cache, single device model, no low-end/thermally-throttled arm unless run, release-mode only.
- **Pass bar for "native-equal":** iOS hitch time ratio **<5 ms/s** and within noise of the control; Android **P99 `frameOverrunMs` ≤ 0**; cold start within ~10 % of control.

## 5. Cold start

| | Tool | Notes |
|---|---|---|
| Android | `adb shell am start -W` (crude); **Macrobenchmark `StartupTimingMetric`** with `StartupMode.COLD` | **TTID** = `reportFullyDrawn`-independent first frame; **TTFD** = you call `Activity.reportFullyDrawn()`. Report both; TTID alone hides deferred work. Baseline Profiles materially change these — state whether one is used. |
| iOS | `XCTApplicationLaunchMetric` (lab) + `MXAppLaunchMetric` (field); Instruments App Launch template; `DYLD_PRINT_STATISTICS` for pre-main | No official TTFD; emit your own `os_signpost` "fully drawn" interval as the equivalent. |

Isolate **C-core + Boehm init** as its own signpost interval on both platforms — that is the one number that is purely ours.

## Automatable plan

1. **CI, simulator/emulator, every PR:** Compose compiler skippability report (fail build if any emitted `@Composable` is non-skippable), a grep-gate for `AnyView` in emitted Swift, FFI microbenchmarks at 4 sizes with allocation counts, binary-size budget.
2. **Nightly, self-hosted physical devices** (one modern iPhone, one Pixel-class + one low-end Android): Macrobenchmark `StartupTimingMetric` + `FrameTimingMetric` (P50/P90/P99), XCTest `measure` with `XCTOSSignpostMetric.animationHitches`, Perfetto trace archived per run; cljgo vs hand-written control, same commit, regression thresholds on P99.
3. **Field, post-ship:** JankStats + MetricKit percentiles from the sample apps.

**Cannot be measured without physical devices:** every frame-timing number, every hitch ratio, all cold-start timings, GPU/Metal-Vulkan behaviour, thermal throttling and DVFS effects, and memory pressure/jetsam. CI can prove *code shape* (skippability, no `AnyView`, allocation counts, binary size); only a device rack can prove *smoothness*. Any "native-equal" claim published without device-rack numbers is unsupported.

Sources: [Macrobenchmark metrics](https://developer.android.com/topic/performance/benchmarking/macrobenchmark-metrics) · [Macrobenchmark overview](https://developer.android.com/topic/performance/benchmarking/macrobenchmark-overview) · [Benchmarking in CI](https://developer.android.com/topic/performance/benchmarking/benchmarking-in-ci) · [JankStats](https://developer.android.com/topic/performance/jankstats) · [UI jank detection](https://developer.android.com/studio/profile/jank-detection) · [Perfetto FrameTimeline](https://perfetto.dev/docs/data-sources/frametimeline) · [Apple: Explore UI animation hitches and the render loop](https://developer.apple.com/videos/play/tech-talks/10855/) · [Apple: Eliminate animation hitches with XCTest (WWDC20)](https://developer.apple.com/videos/play/wwdc2020/10077/) · [MXAppLaunchMetric](https://developer.apple.com/documentation/metrickit/mxapplaunchmetric) · [Flutter Impeller wiki](https://github.com/flutter/flutter/wiki/Impeller/ffbc9fd551cf9913ebc1fc3a47ed2a8d9dad815e) · [What's new in Flutter 3.22](https://blog.flutter.dev/whats-new-in-flutter-3-22-fbde6c164fe3)
