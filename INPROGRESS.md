# cljgo mobile — in progress

**Branch:** `research/mobile` · **Updated:** 2026-08-10 · **Not pushed.**

Clojure → real SwiftUI + real Jetpack Compose (emitted source) over a C core.
Nothing here is an ADR yet; **ADR 0123 is reserved** and unwritten, correctly,
because the spikes run first (ADR 0027 lifecycle: spike → close → ADR → spec →
apply).

## Where it stands

| Piece | State |
|---|---|
| **s82 — C core under BDWGC** | ✅ **measured, viable.** No fail condition tripped |
| **s81 — the emitter** | ✅ **works.** Emitted UI compiles on both platforms; gate green at **7 assertions** (skippability now measured) |
| **s83 — five-arm benchmark** | ⏸ deferred (owner) — later, from real `.apk`/`.app` |
| DSL surface (theme/classes/chrome/responsive) | 📋 specified in `spikes/s81-swift-compose-emit/SPEC.md`, not built |
| ADR 0123 | 📋 reserved, unwritten |

## Decisions made (with the reason, so they are not re-litigated)

| Decision | Why |
|---|---|
| **UI is emitted at compile time**, not a runtime bridge | RN, NativeScript, MAUI, Lynx and Redwood-iOS all independently land on UIKit / `android.view.View`. SwiftUI has no foreign-tree API; Compose's memoization lives in its compiler plugin |
| **Core is C**, clang directly | NDK and Xcode are *both* clang — one language, two sysroots. Manual refcounting is a *human* failure mode and this code is machine-generated |
| **BDWGC (Boehm) for memory** | Tracing makes cycles free. Chosen independently by both ClojureC and jank. A library you link, not a language that owns your build |
| **Handlers are data, never closures** | Closures would mean emitting the whole language into both backends — the unaffordable fork |
| **One runtime, in C** — not per-language | `cljg.runtime.mobile.swift`/`.kotlin` are **façades**. Ejection purity was the only argument for real per-language runtimes |
| **No ejection** | Generated code is a build artifact. Correct and fast, not readable |
| **No Dart, no Rust, no Zig** | Zig measured: cannot provide libc for `aarch64-linux-android`; bionic unsupported until post-1.0 |
| **Nim = named fallback** | Its ORC has no stop-the-world pause. **Reopen only if Boehm pauses drop frames** — s82 says they do not |

## Measured — s82 (C core)

Isolated process per size, worst of 5 forced full collections:

| live | GC pause | RSS |
|---|---|---|
| 1,000 | **0.02 ms** | **0.12 MB** |
| 100,000 | 0.20 ms | 3.08 MB |
| 1,000,000 | 3.71 ms | 29.74 MB |

Against 8.3 ms at 120 Hz, app-realistic sizes are effectively free. The RSS
floor had **no published prior art** — Ferret's "2 KB" is a minimum-RAM claim,
not a measured resident set.

Trie vector `B/op` is **flat at ~660** across 1k→1M; the naive arm grows
linearly per-op and quadratically in total. `reduce` runs at 0.9–2.3 ns/element
with zero allocation.

**A false alarm was caught before it redirected the architecture.** The first GC
run showed 14–19 ms and looked like a hard fail. The tell was **flatness** —
14 ms even at 1,000 live elements, heap ~148 MB at every size: the GC section
ran after the other benchmarks, so a forced full collect swept their garbage and
the pause tracked *heap size*, not live set. Lesson now in the code: **a result
flat across a 1000× input change means you are measuring something else.**

## Verified — s81 (emitter)

`./spikes/s81-swift-compose-emit/verify.sh` — seven assertions, all passing:

1. Emitter validates and emits
2. **`AnyView` usage = 0**
3. One struct / one `@Composable` per `defui` (3/3/3)
4. Every `ForEach` has `id:`, every `items()` has `key =`
5. `swiftc -swift-version 6 -strict-concurrency=complete`
6. `gradle :emitted:assembleDebug`
7. **Every emitted `@Composable` is `skippable`** — the Compose compiler's own
   per-function report, 3/3

And it **says no**: 7 distinct rejections with real line numbers; nothing is
emitted when validation fails.

## Measured — s81 (emit cost)

Apple M5 Pro, go1.26.3, medians of 5 at four sizes. Node counts are the actual
trees built, not nominal targets.

| leg | 16 nodes | 59 | 216 | 853 | growth |
|---|---|---|---|---|---|
| `Analyze` (read + validate) | 0.09 ms | 0.30 | 1.05 | **4.61** | 53.3× nodes → **49.9×** |
| `EmitSwift` | 0.007 ms | 0.027 | 0.096 | **0.380** | → **52.7×** |
| `EmitKotlin` | 0.007 ms | 0.022 | 0.081 | **0.341** | → **47.7×** |
| **end-to-end** | 0.11 ms | 0.35 | 1.30 | **5.66** | → **52.7×** |

End-to-end allocation is **7.42 MB / 156 allocs per node** at 853, and B/node
**falls** across the range (10,952 → 8,696).

- **Everything is linear** — 53.3× the nodes costs 47.7–52.7× the time on every
  leg. The simple design (walk the tree, print it twice) is still affordable at
  100×; nothing here licenses adding a layer.
- **Parsing is ~81% of the cost; both printers together are ~13%.** That is an
  architectural statement, not a performance one: the front half is shared, so
  **a third backend costs ~6% more end-to-end**. Emit cost is not an argument
  for or against another platform.
- **The absolute numbers retire the emit-latency question.** 853 nodes is a
  large app's *whole* UI; both platforms regenerate in **5.7 ms** while
  `swiftc`/`gradle` take seconds. This answers open question 3 (live-REPL UI
  trade): the emitter contributes ~0.006 s, so the trade is bounded entirely by
  the platform toolchains.
- **Excluded, and it is the headline:** emitter only, in memory. No file I/O,
  no `swiftc`, no `gradle` — which dominate by three orders of magnitude. A
  **floor on regeneration latency, never a budget for it.**

## Toolchain (verified on this machine)

| | Status |
|---|---|
| Xcode 26.6 / iOS SDK 26.5, Swift 6.3.3, simulators | ✅ control app builds **without an `.xcodeproj`** and runs |
| Android SDK, emulator (`Pixel_API34`), AGP 9.3.1, Kotlin 2.4.0 | ✅ control app builds and runs |
| **NDK r29** clang 21 | ✅ installed; same `t.c` → android aarch64 + ios + simulator |
| BDWGC 8.2.12 | ✅ host only — cross-compile checks are **compile-only** |

**16 KB page alignment is free with the NDK** — every LOAD came out `align 2**14`
with no flags. Two of Zig's three disqualifiers came from *not* using the NDK.

⚠️ **`sdkmanager` returned exit code 0 three times while installing nothing.**
Any CI provisioning must assert on the artifact, not the exit code.

⚠️ **`verify.sh` needs an unsandboxed shell.** The Gradle daemon starts fine
inside a sandbox but cannot be reconnected to, and the failure surfaces as
`Could not connect to the Gradle daemon` — reads like a build break, is not one.

⚠️ **The Compose report is a compiler side effect, not a declared Gradle
output**, so an `UP-TO-DATE` compile leaves the previous run's report on disk.
Step 7 `clean`s first; a gate that can pass on stale data is not a gate.

## Not claimed

- **No frame timing, and no runtime cost of the emitted code.** Emit cost is
  now measured (below); what the emitted UI costs *on a device* is not.
- **No device numbers anywhere.** s82 is host-only; Boehm is linked on host
  only. Running it on-device is the remaining unknown of consequence.
- **Skippability is measured, but recomposition is not.** All 3 emitted
  composables are `restartable skippable` — yet `TaskList` clears the bar only
  because **strong skipping** (default-on since Kotlin 2.0.20) falls back to
  *instance equality* for its unstable `List<Task>` param. A freshly-allocated
  list defeats the skip **at the call site**, which the emitter cannot see from
  inside the function. Nothing counts real recompositions at runtime.
- **No FFI boundary exists yet** — s81's props come from the hand-written
  control `Store`, not the C core.

## Next, in order

1. **Build the DSL surface** in `SPEC.md` order — `defstyle` + classes, then
   `deftheme`, then `defapp`/`defscreen` chrome, then responsive. All are
   **surface changes**: they desugar into the existing `Mod` list before
   anything else runs, so the seven passing assertions keep passing.
2. **Wire emitted Swift into `build-sim.sh`** so generated UI is seen running,
   not only compiling.
3. **Link Boehm on-device** and re-measure GC pause + RSS.
4. Then **ADR 0123**.

## Open — owner only

1. **`immer` reopen trigger** — is "C ABI, C++14 for collections only"
   acceptable *iff* the hand-written vector slips two weeks, or is C absolute?
2. **Conformance legs** — today 2 (REPL, AOT-Go); mobile adds AOT-C ×2. Is a
   host-compiled C leg per push with device runs as a release gate acceptable?
3. **Live-REPL UI trade** — real REPL for logic/state, ~1–3 s (iOS) / ~2–10 s
   (Android) for UI structure. Kotlin's ~1.7 s is a hard floor.
4. **Shared-element motion differs** between engines (SwiftUI geometry-matches;
   Compose bounds-transforms). Ship `:shared-id` "approximate and documented",
   or hold for parity?
5. **s83 competitor arms** — RN and Flutter arms rot. Build them rebuildable
   and version-pinned from day one (as `benchmark/.build/aotcmp/` already does),
   or skip competitors entirely?

## Map

```
docs/mobile-swift-kotlin-research-2026-08.md      architecture research
docs/mobile-runtime-vocabulary-research-2026-08.md runtime + form vocabulary
docs/mobile-beautiful-ui-research-2026-08.md      premium UI + measurement
docs/ai-landscape-research-2026-08.md             parked, branch research/ai

spikes/s81-swift-compose-emit/
  SPEC.md        the DSL specification
  PLAN.md        what the spike measures
  RESULTS.md     what it measured
  verify.sh      the gate — seven assertions
  dsl/           DSL sources
  emitter/       Go: reader → validate → two printers (+ bench_test.go)
  emitted/       generated Views.swift / Views.kt
  control/       hand-written SwiftUI + Compose (also s83 arms 3 and 4)

spikes/s82-c-core-collections/
  PLAN.md RESULTS.md cljg.h cljg.c bench.c build.sh

spikes/s83-frame-deadline/PLAN.md                 deferred
```
