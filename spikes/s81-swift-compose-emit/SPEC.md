# The cljgo mobile DSL — specification

**Status: DESIGN.** Parts marked ✅ are implemented and gated by `verify.sh`;
parts marked 📋 are specified but not built. Written 2026-08-10.

Companion documents: `PLAN.md` (what the spike measures), `RESULTS.md` (what it
measured), `INPROGRESS.md` (current state and next steps).

## 0. The shape in one screen

```clojure
(deftheme :ocean
  {:colors {:primary {:light "#0F766E" :dark "#2DD4BF"}}
   :fonts  {:family "Inter"}})

(defapp tasks-app
  {:theme :ocean
   :tabs  [[:home "Home" :house] [:tasks "Tasks" :checklist]]})

(defstyle :row ".fill.px-4.py-2.center")

(defevent :task/toggled [db {:keys [id]}]
  (update-in db [:tasks id :done] not))

(defui task-row {:props {:id :long :title :string :done :bool}}
  [:hstack.row {:on-tap [:task/toggled {:id id}]}
   [:icon (if done :check-circle-fill :circle)]
   [:text.grow.body title]])

(defscreen tasks "Tasks" {:props {:tasks [:vec-of :task]}}
  [:list (for [t tasks] ^{:key (:id t)} [task-row t])])
```

Name, classes, events. No modifier vectors, no chrome, no size-class API, no
platform names.

## 1. Non-negotiable invariants

Every one of these is a **mechanical** requirement, not a style preference.
Where an invariant is enforced structurally the DSL has *no expressible form*
that violates it — that is the design, and it is what makes "if it emits, it
compiles" true.

| # | Invariant | Why | Status |
|---|---|---|---|
| 1 | Zero `AnyView` in emitted Swift | SwiftUI diffs on **static view type**; an erased subtree redraws wholesale | ✅ gated |
| 2 | One `struct: View` / one `@Composable` per view var, fixed name and signature | Both platforms' fast reload paths patch **function bodies only**; any new/changed declaration forces a full rebuild | ✅ gated |
| 3 | Every list item carries an explicit key | Without it Compose falls back to position and reuses the wrong slots on insert/remove | ✅ gated |
| 4 | Compose params are primitives or `@Immutable` | A Clojure persistent collection is **not** `@Stable` → every frame recomposes | ✅ structural, 📋 not yet gated by `reportsDestination` |
| 5 | Modifier order is preserved | Compose modifier order is **semantic** — `padding().background()` ≠ `background().padding()` | ✅ |
| 6 | Scope-dependent modifiers are checked at the DSL line | `Modifier.weight()` is a `RowScope`/`ColumnScope` **member**, not a free extension | ✅ gated |
| 7 | Nothing is emitted when validation fails | A generator that emits broken code on bad input is worse than one that refuses | ✅ gated |
| 8 | Chrome lowers to real system containers | Hand-building a nav bar forfeits Liquid Glass, large titles, safe areas, keyboard avoidance and VoiceOver defaults **in one move** | 📋 |
| 9 | Per-frame values never cross the FFI | At 120 Hz the whole main-thread budget is **8.3 ms**; a cross-language hop per sample is the RN bridge failure | 📋 |

## 2. Forms

| Form | Declares | Status |
|---|---|---|
| `defevent` | A handler, `db × payload → db`. Runs in the C core; **never emitted to Swift/Kotlin** | ✅ (id parsed) |
| `defui` | A reusable component | ✅ |
| `defscreen` | A routed screen **plus its route** — chrome included | 📋 |
| `defapp` | App chrome: tabs, theme, root | 📋 |
| `defstyle` | A named class composition | 📋 |
| `deftheme` | Brand tokens: colours, fonts, radius, spacing | 📋 |
| `defnative` | An imported hand-written component | ✅ |
| `defsub` | Memoised derivation over the db | 📋 |
| `defrepo` | Named SQL → effects/coeffects | 📋 |
| `defservice` | Bounded, resumable background work | 📋 |

`defroute` and `deffx` are deliberately **absent**: a screen *is* its route, and
effects are a fixed platform-owned set.

## 3. Events are data, never closures ✅

```clojure
[:button {:on-tap [:task/toggled {:id id}]} "Toggle"]
```
```swift
Button("Toggle", action: { store.dispatch(.taskToggled(id: id)) })
```
```kotlin
Button(onClick = { dispatch(Event.TaskToggled(id = id)) }) { Text("Toggle") }
```

If handlers were closures the emitter would have to render arbitrary Clojure
into both languages — implementing every semantic three times, forever. With
handlers as data the emitter renders a **constructor call**, never a body.

This also keeps the native boundary **narrow and stateless** (dispatch in,
state out) — the shape every surviving shared-core project converged on, and
the opposite of the shared-application-logic shape Dropbox abandoned.

**Payload-free events emit without parens** — a Swift enum case with no
associated values and a Kotlin `data object` both reject them. ✅

## 4. Value-position `if` — prefer it ✅

```clojure
[:icon (if done :check-circle-fill :circle)]   ; ONE node
```
```swift
Image(systemName: done ? "checkmark.circle.fill" : "circle")
```
```kotlin
Icon(if (done) Icons.Filled.CheckCircle else Icons.Outlined.Circle, …)
```

A **view-level** `if` produces two structurally different nodes: both
frameworks tear down and rebuild on switch, no transition is possible, and
Compose loses the slot. A **value-level** `if` keeps one node whose property
changes — the only shape `symbolEffect(.replace)` and `animateContentSize` can
morph.

View-level `if` remains available and emits literal `if`/`else` **inside** the
builder (never a view value assigned to a variable — that is what would force
`AnyView`). ✅

## 5. Classes — Tailwind ergonomics, semantic tokens 📋

```clojure
[:hstack.fill.px-4.py-2.center
 [:text.grow.body title]
 [:text.caption.muted subtitle]]

(defstyle :card ".fill.p-4.rounded-lg.bg-card")
[:vstack.card …]
```

Hiccup's `.class` syntax — already Clojure convention, no new concept.
Composes left to right, **last wins**.

**The deviation from Tailwind, and it is the important one:** typography and
colour classes are **semantic** (`.body` `.title` `.caption`, `.bg-card`
`.muted`), never numeric (`.text-16`, `.bg-gray-100`). Raw point sizes and raw
RGB lose Dynamic Type, dark mode and Material You in one move — the cheapest
beauty available. **Spacing stays numeric** (`p-4`, `px-2`) because dp and pt
are genuinely comparable; colour and type are not.

**Refused:** cascading (a parent must never inject properties into a child —
`.grow` is `Modifier.weight()` and can only be scope-checked at its use site),
and arbitrary values (`p-[13px]`, `bg-[#ff0000]`) — if a value is not in the
scale it belongs in a `defstyle` where it is named and reviewable.

Classes expand and inline **at compile time**: no style object, no lookup,
nothing to diff at runtime.

## 6. Theme — shadcn vocabulary, native semantics 📋

```clojure
(deftheme :ocean
  {:colors  {:primary     {:light "#0F766E" :dark "#2DD4BF"}
             :secondary   {:light "#64748B" :dark "#94A3B8"}
             :destructive {:light "#DC2626" :dark "#F87171"}
             :background  :system
             :card        :system}
   :fonts   {:family  "Inter"
             :title   {:size 28 :weight :bold    :scales :title}
             :body    {:size 17 :weight :regular :scales :body}
             :caption {:size 13 :weight :regular :scales :caption}}
   :radius  {:sm 4 :md 8 :lg 16}
   :spacing 4})
```

| token | iOS | Android |
|---|---|---|
| `background` / `foreground` | `Color(.systemBackground)` / `.primary` | `colorScheme.background` / `.onBackground` |
| `card` | `Color(.secondarySystemBackground)` | `colorScheme.surface` |
| `primary` / `primary-foreground` | `.tint` / `.white` | `colorScheme.primary` / `.onPrimary` |
| `muted` / `muted-foreground` | `Color(.tertiarySystemFill)` / `.secondary` | `surfaceVariant` / `onSurfaceVariant` |
| `destructive` | `.red` | `colorScheme.error` |
| `border` / `input` | `Color(.separator)` | `colorScheme.outline` |

**Two details that are easy to get wrong and expensive to discover late:**

1. **Colours are light/dark pairs, never single values.** A single hex freezes
   the app in one appearance and silently breaks dark mode. `:system` means
   *do not override* — that is how surface tokens keep Material You and Liquid
   Glass while a brand colour still applies.
2. **Custom fonts need `:scales`, or Dynamic Type breaks.** iOS requires
   `.custom("Inter", size: 17, relativeTo: .body)` — **without `relativeTo:`
   the font freezes at one size and ignores the user's accessibility setting
   entirely.** Android needs `.sp`, not `.dp`, for the same reason.

Emitted as `Theme.swift` (dynamic `Color(light:dark:)`, `.custom(_, relativeTo:)`)
and `Theme.kt` (`lightColorScheme`/`darkColorScheme`, `Typography` in `.sp`).

Themes are **values**: the active theme id lives in the app-db, so
`[:theme/set :sunset]` is an ordinary event — no new mechanism.

**Guidance:** override *brand* tokens; leave *surface* tokens on `:system`
unless there is a real reason. Override everything and you have a
cross-platform skin that looks foreign on both — exactly what emitting native
was meant to avoid.

## 7. Variants map to native controls 📋

```clojure
[:button.primary     {:on-tap [:save]}   "Save"]
[:button.destructive {:on-tap [:delete]} "Delete"]
[:button.ghost.sm    {:on-tap [:more]}   "More"]
```

| variant | iOS | Android |
|---|---|---|
| `.primary` | `.buttonStyle(.borderedProminent)` | `Button` |
| `.secondary` | `.buttonStyle(.bordered)` | `FilledTonalButton` |
| `.outline` | `.bordered` + `.tint(.secondary)` | `OutlinedButton` |
| `.ghost` | `.buttonStyle(.plain)` | `TextButton` |
| `.destructive` | `.tint(.red)` | `colors = error` |

Five names people already know from shadcn; five **native** controls underneath.

## 8. Chrome 📋

```clojure
(defapp tasks-app
  {:theme :ocean
   :tabs  [[:home "Home" :house] [:tasks "Tasks" :checklist]]})
```

iOS emits `TabView`. Android emits **`NavigationSuiteScaffold`**, which becomes
a bottom bar on a phone and a nav rail on a tablet or unfolded foldable —
**responsive by construction, with nobody writing a bar.**

`defscreen` lowers to a real `NavigationStack` / `Scaffold`. There is
deliberately **no primitive path to a hand-built nav bar** — invariant 8.

## 9. Responsive 📋

Both platforms converged on **semantic buckets**, not pixel breakpoints, so one
shared vocabulary is honest here (unlike CSS media queries, which would be a
lie).

| | iOS | Android |
|---|---|---|
| Source | `horizontalSizeClass` (`.compact`/`.regular`) | `currentWindowAdaptiveInfo()` (Compact/Medium/Expanded) |
| Adaptive containers | `NavigationSplitView` | `NavigationSuiteScaffold`, `ListDetailPaneScaffold` |

The emitter supplies a built-in `wide` binding, so the author never touches
either API and never sees a pixel:

```clojure
[:vstack {:pad (if wide 32 16)} …]
```

**Refused:** pixel breakpoints (not how either platform thinks; break on
foldables) and orientation as a first-class concept (size class subsumes it;
reading orientation directly is the classic iPad-multitasking bug).

Built in: **list-detail**, because it is the one layout both platforms ship a
first-class scaffold for and the one people most often get wrong by hand.

## 10. Motion 📋

> Motion is **data** when it is a pure function of a value the core already
> owns plus a curve — the runtime owns the clock. Motion is **native-local**
> when the author must own the clock, own a per-frame value, or draw per frame.

Motion enters as **attribute grammar on existing forms, not new widgets** — so
**zero new entries in the stable signature set**. Net addition: one container
form, five attribute keys, one gesture map.

```clojure
[:card {:animate {:spring :snappy} :shared-id "hero-42" :haptic :selection
        :gesture {:bind :drag :follow {:offset-y :drag}
                  :commit [> 120 [:sheet/dismiss]] :release :spring}}]
```

Gesture-local symbols are **unrepresentable inside `:on-*` payloads** except as
a commit-time snapshot, which makes a per-frame FFI read impossible rather than
discouraged — invariant 9.

Deferred to v2: `KeyframeAnimator`, `PhaseAnimator`, `scrollTransition` — they
need a phase-parameterised sub-language, the single most expensive item found.

## 11. Escape hatch — `defnative` ✅

```clojure
(defnative sketch-pad
  {:props   {:strokes [:vec-of :stroke]}
   :ios     "SketchPadView"
   :android "SketchPad"})

[sketch-pad {:strokes strokes}]
```

The built-in vocabulary is **closed on purpose**. Canvas, charts, camera, maps,
Lottie and video arrive as a real SwiftUI `View` and a real `@Composable`
written once per platform. **Both `:ios` and `:android` are required** — a
component that exists on only one platform is a hole the DSL would hide until
an Android build failed.

This is why a ~25-widget vocabulary is a design rather than a limitation, and
why parity with SwiftUI is never a goal — a race Skip is still losing with
funding behind it.

## 12. Types

`:long` `:double` `:string` `:bool` `:vec-of` — declared, never inferred, so
the boundary is statically typed on both sides.

**The same DSL type maps to differently-NAMED host types.** `:long` means
64-bit: Swift **`Int`** (already 64-bit on every Apple platform, and what every
API expects) and Kotlin **`Long`** (Kotlin's `Int` is 32-bit). Uniform *width*
is the contract; uniform *naming* would be wrong. ✅

Component calls **destructure into declared props** — `[task-row t]` becomes
`TaskRow(done: t.done, id: t.id, title: t.title)`. Passing a whole map would
hand Compose an unstable parameter and defeat skipping silently. ✅

**Icons are shared as keywords, never strings** — SF Symbol names do not exist
on Android and Material names do not exist on iOS. ✅

## 13. Expressions in view bodies ✅

Closed set: `not` `empty?` `=` `not=` `<` `>`, keyword access `(:id t)`,
value-position `if`, literals, and declared props. Anything else is rejected at
the DSL line.

View bodies are **shapes, not programs**. Logic lives in `defevent`, runs in
the C core, and is never emitted.

## 14. Diagnostics ✅

Every diagnostic names the thing and its location:

```
tasks.cljg:5: error: :weight is only legal directly inside a stack (it is a stackScope member)
tasks.cljg:7: error: unknown widget :carousel — the vocabulary is closed; import a native component instead
```

The reader annotates **only lists and symbols** — `(meta [1 2])` is `nil` in
JVM Clojure and polluting user `^` metadata with position keys would be wrong.
Since DSL elements *are* vectors, the analyzer threads the **nearest enclosing
form's line** into them and uses a symbol's exact position where one exists.
The reader is not modified.
