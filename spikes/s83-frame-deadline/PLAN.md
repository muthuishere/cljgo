# s83 — does the composed thing hold a frame deadline on real silicon?

**Status: DEFERRED (owner, 2026-08-10).** Not now. Plan retained so the design
is not re-derived later. Written 2026-08-10.

**The deferred shape, per the owner:** measure *later*, from **real shipping
artifacts** (a working `.apk` and `.app`/`.ipa`), using **native benchmark
tools**, across **five arms**:

| # | Arm | Status today |
|---|---|---|
| 1 | React Native | not built |
| 2 | Flutter | not built |
| 3 | **original Kotlin** (hand-written Compose) | ✅ **exists** — `../s81-swift-compose-emit/control/android`, builds + runs |
| 4 | **original Swift** (hand-written SwiftUI) | ✅ **exists** — `../s81-swift-compose-emit/control/ios`, builds + runs |
| 5 | cljgo | pending the emitter (s81) |

Arms 3 and 4 were built as s81's measurement controls and carry over unchanged.

**This is a COMPETITIVE claim, so it inherits the repo's competitive-claims
discipline** (CLAUDE.md, owner 2026-07-25) — and that discipline is what will
decide whether the numbers are publishable:

- Verify against **actual measured binaries**, never READMEs, never memory.
- Competitor arms must be **rebuildable and version-pinned**, the way
  `benchmark/.build/aotcmp/` already handles Glojure and let-go. An RN or
  Flutter arm that cannot be rebuilt is a number that rots.
- **One corpus per table**; each table carries its own date and versions.
- **Never diff a timing across two sessions** — quote within-table ratios.
- Nothing published without naming what the measurement excludes.

Deferring costs nothing structural: **s81 and s82 never depended on this**, and
the hardware question below is now also deferred.

---

*Original plan follows, retained for when this is picked up.*
Research: `docs/mobile-beautiful-ui-research-2026-08.md`.
Siblings: `../s81-swift-compose-emit/` (emitter, compile-time) ·
`../s82-c-core-collections/` (C core under Boehm).

## Why a third spike and not an s81 extension

s81 measures **code shape at compile time**; s82 measures the **C core**. s83
asks what neither apparatus can answer: **does the composed thing hold a frame
deadline on real hardware, against a hand-written control?** Different
hardware, different control, different metric family.

Folding it into s81 would hide a **device-dependent** result inside a
CI-runnable spike. The *static* gates (skippability, `AnyView` count, binary
size) stay in s81 where they belong.

## BLOCKER: this spike cannot run on simulators or emulators

**Macrobenchmark errors out on an emulator, and simulator hitch ratios are
fiction.** Frame timing on virtualised hardware does not represent a device.
This is not a preference — it is why the spike is currently blocked.

Needs ~3 physical devices, nightly, self-hosted: one modern iPhone (ProMotion,
so 120 Hz is exercised), one Pixel-class Android, one low-end Android.

**Owner decision required before s83 can start.** Until then s81 and s82 both
proceed; neither depends on this.

## What it builds

One screen set, three arms. The screen set exercises exactly the things that
break: a scrolling list, a hero push transition, a drag-to-dismiss sheet, an
animated counter, across 3 tabs.

| Arm | What |
|---|---|
| **cljgo-emitted** | Generated SwiftUI + Compose over the C core |
| **hand-written control** | Idiomatic SwiftUI / Compose, same screens |
| Flutter (optional) | Third arm — see owner question 2; **recommended NO** |

## What it measures — sizes on every axis

| Axis | Sizes | Metric |
|---|---|---|
| List scroll | 100 / 1k / 10k / 100k rows | Android P50/P90/**P99 `frameOverrunMs`**; iOS **hitch time ratio (ms/s)** |
| Events per frame | 1 / 10 / 100 / 1000 | ns/event **and allocs + B/op per event** across the FFI |
| Animated views | 1 / 10 / 50 | recomposition / body-eval count; frame overrun |
| State propagation | 1 / 10 / 100 changed fields | views invalidated per change; **GC pause count + duration** |
| Cold start | — | Macrobenchmark `StartupTimingMetric` (**TTID and TTFD**), `XCTApplicationLaunchMetric`; **C-core + Boehm init isolated as its own signpost** |

**Protocol:** release builds, airplane mode, fixed brightness, warm-up
iterations discarded, **≥25 iterations**, report **P50/P90/P99**. Never a mean
of three runs.

## Excludes — state these in the verdict

No network. No cold-cache arm. Three device models only. No thermally
throttled arm. Release mode only. No field/MetricKit data. These numbers are a
**controlled-bench floor**, not field performance.

## Fail conditions

1. iOS **hitch time ratio ≥ 5 ms/s**, or outside the control's noise band.
2. Android **P99 `frameOverrunMs` > 0** where the control is ≤ 0.
3. Cold start **>10% over control**.
4. **Any** non-skippable emitted `@Composable` (also gated statically in s81).
5. **Any GC pause > 8 ms on the UI thread** — one such pause is one visible
   hitch at P99, and it is the failure mode that would send us back to Nim/ORC.
6. Per-event allocation growing **superlinearly** in events per frame.

## The claim this exists to license

Per the repo's competitive-claims discipline: **any "native-equal" statement
published without these device-rack numbers is unsupported.** No estimate, no
simulator figure, and no cross-session timing comparison may stand in for it.

## What s83 also proves — the emitter-beats-humans claim

Each row is a CI assertion, not a belief. Measured here, gated in s81:

| Human failure | Emitter fix by construction | Proof |
|---|---|---|
| Unstable params defeat skipping | Never pass a persistent collection; emit `@Immutable` primitive structs | Compose compiler `reportsDestination` — **fail build on any non-skippable emitted `@Composable`** |
| Missing `key` in `LazyColumn` | Keyless lists are **ungrammatical** | Grammar + recomposition count on 10k rows |
| `AnyView` erasure | Static view types only | grep-gate: zero in emitted Swift |
| State read too high in the tree | Compiler knows the read site; deferred lambdas at the leaf | Recomposition counts per subtree |
| Backwards write → recomposition loop | Unidirectional dispatch makes it unrepresentable | Structural |
| Forgotten insets / predictive back / `CADisableMinimumFrameDurationOnPhone` | Emitted unconditionally by the scaffold | Scaffold assertion |

## Owner questions

1. **Device rack — buy or borrow?** s83 is unrunnable without ~3 physical
   devices. Without them the "native-equal" claim can never be published.
2. **Third arm — benchmark Flutter/RN at all?** It converts a spike into a
   competitive claim carrying a maintenance burden (rebuildable competitor
   binaries, per existing discipline). **Recommendation: control-only.**
3. **Shared-element motion differs** between the engines (SwiftUI
   geometry-matches; Compose bounds-transforms). Ship `:shared-id` as
   "approximate and documented", or hold it until parity?
4. **Does "no ejection" hold at the native-import boundary?** That file is
   hand-written Swift/Kotlin. Presumably hand-maintained — does it get a
   stability contract?
5. **v2 line confirmed?** `KeyframeAnimator` / `PhaseAnimator` /
   `scrollTransition` need a phase-parameterised sub-language — the single
   most expensive item found. Deferred.
