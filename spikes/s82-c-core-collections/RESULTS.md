# s82 — C core collections under BDWGC: results

**Measured 2026-08-10**, macOS arm64 (Apple M-series), clang 21.0.0,
BDWGC 8.2.12, `-O2`. Code: this directory (`cljg.h`, `cljg.c`, `bench.c`).
Reproduce: `./build.sh && ./.build/bench`.

**Verdict: the C core is viable. No fail condition tripped.**

## The question

Not "can a persistent map be written in C" — it can. The open questions were
**cost per operation as N grows**, **the GC pause on a phone-sized heap**, and
**the RSS floor**, which had no published prior art anywhere.

## 1. GC pause and memory floor — the numbers that decided it

Isolated process per size (`CLJG_GC_ONLY=<n>`), 5 forced full collections,
worst reported:

| live elements | worst full-GC pause | heap | RSS proxy |
|---|---|---|---|
| 1,000 | **0.02 ms** | 0.50 MB | **0.12 MB** |
| 10,000 | 0.03 ms | 0.75 MB | 0.62 MB |
| 100,000 | 0.20 ms | 3.28 MB | 3.08 MB |
| 1,000,000 | **3.71 ms** | 33.11 MB | 29.74 MB |

**Against the 8.3 ms frame budget at 120 Hz**: at realistic app sizes
(1k–100k live values) the pause is **0.02–0.2 ms — effectively free**. Even at
one million live values a *forced full* collection is 3.7 ms, still inside a
120 Hz frame. Incremental mode (`GC_enable_incremental`) measured slightly
better at 1M (2.38 ms) and is not needed at smaller sizes.

**The RSS floor is 0.12 MB at 1k elements.** No published figure existed for
this — Ferret's famous "2 KB" is a minimum-RAM claim, not a measured resident
set. This is the first real number, and it is small enough that iOS app
extensions (NSE ~24 MB, widgets ~30 MB) are not threatened at app-realistic
sizes.

### Methodology note — a false alarm caught, and how

The first GC run reported **14–19 ms pauses and looked like a hard fail**,
which would have redirected the architecture toward Nim/ORC. It was wrong.

The tell: the pause was ~14 ms **even with only 1,000 live elements**, and the
heap read ~148 MB at every size. The GC section ran *after* the other
benchmarks, so their garbage was still resident and a forced full collect had
to sweep all of it — **the pause tracked heap size, not live set.**

Two lessons, both now enforced in the code: measure GC in a **fresh process**,
and treat any measurement whose result is flat across a 1000× input change as
suspect — flatness where growth is expected means you are measuring something
else. The in-process GC section is retained but printed under a
`CONTAMINATED — do not quote` banner.

`GC_gcollect()` also forces a stop-the-world collection regardless of
incremental mode, so the first incremental comparison was measuring the wrong
thing too.

## 2. Vector — 32-way persistent trie vs naive copying

| N | trie ns/op | trie B/op | naive ns/op | naive B/op |
|---|---|---|---|---|
| 1,000 | 29.0 | 651.5 | 866.0 | 8,079.9 |
| 10,000 | 44.2 | 658.1 | 3,761.2 | 80,058.5 |
| 100,000 | 69.2 | 664.6 | 74,239.6 | 800,056.2 |
| 1,000,000 | 122.4 | 667.2 | *(quadratic — skipped)* | |

**Growth:** the trie is **4.2× slower over a 1000× larger input** — sub-linear,
dominated by trie depth and allocation pressure. **B/op is flat at ~651–667
across all four sizes**, which is the result that matters: allocation per
`conj` does not grow with N.

The naive arm grows **linearly in B/op** (8 KB → 800 KB per op) and
**quadratically in total**, and is skipped at 1M. That settles the ordering
question in the plan: the trie is not an optimisation to defer, it is the only
viable implementation. **The naive-first staging in PLAN.md is withdrawn.**

The flat ~660 B/op is the 32-wide tail being copied on every `conj` — the same
cost Clojure pays, and precisely what transients exist to remove. Transients
are currently cut from the mobile subset; this is the number that would justify
reopening that, if a real workload shows conj-heavy loops.

## 3. Reads — free, and the `reduce` hole closes

| N | vec-nth ns/op | vec-reduce ns/element | map-get ns/op |
|---|---|---|---|
| 1,000 | 1.0 | 1.0 | 6.0 |
| 10,000 | 1.1 | 1.0 | 8.0 |
| 100,000 | 1.4 | 0.9 | 12.7 |
| 1,000,000 | 2.2 | 2.3 | 29.1 |

All three allocate **zero bytes per op**.

**The `reduce` result is the notable one.** CLAUDE.md records cljgo's worst
competitive hole: `reduce` at **~21.8 ns per element against Glojure's ~1.0**,
a ~21× per-element loss called out as "a roadmap gap, never a deliberate
trade-off". This C core reduces at **0.9–2.3 ns per element** by walking leaf
arrays directly.

State that carefully: this is **not** a fixed cljgo benchmark — different
language, different process, no interpreter, and it is not comparable to the
Go-hosted figure across sessions. What it does show is that **the shape of the
loop is not the problem**, so the gap is not intrinsic to the data structure.

## 4. Map — HAMT with array-map promotion

| N | assoc ns/op | assoc B/op |
|---|---|---|
| 1,000 | 213.0 | 2,979.1 |
| 10,000 | 1,342.8 | 4,299.5 |
| 100,000 | 2,471.8 | 5,921.2 |
| 1,000,000 | 2,844.4 | 7,044.7 |

Growth is **13× over 1000×** — sub-linear, but the weakest result here, and
**B/op grows** (3.0 KB → 7.0 KB) where the vector's is flat.

**Known cause, not a mystery:** the HAMT node layout is fat. Each entry is
`{bool is_node; cljg_value k, v; hnode *node}` ≈ 48 bytes, so a full 32-entry
node is ~1.5 KB and every assoc copies one per level. Clojure's
`BitmapIndexedNode` packs a single compact key/value array instead. A compact
layout is the obvious next step and is **independently justified by memory, not
only speed** — which by the owner's own test is the kind of optimisation worth
taking.

## 5. Portability

Same `cljg.c`, three targets, compile-only (`build.sh cross`):

| target | result | object size |
|---|---|---|
| `aarch64-linux-android29` (NDK r29 clang 21) | ✅ | 12,872 B |
| `arm64-apple-ios18.0` | ✅ | 10,336 B |
| `arm64-apple-ios18.0-simulator` | ✅ | 10,336 B |

## 6. Correctness

All checks pass before any timing runs; the harness refuses to benchmark if
they fail. Covered: keyword interning identity, `nil`/`false` as the only
falsey values (**`0` and `""` are truthy**), trie `nth` across level
boundaries, persistence of `assoc` (originals unchanged), array-map → HAMT
promotion being invisible, replace not changing count, keyword-keyed maps,
`reduce` sum, atom deref.

**One bug found and fixed, worth recording** because it is the class of error
this structure invites: the root-overflow path wrapped the tail leaf in one
level too few (`l > BITS` instead of `l > 0`, versus Clojure's `newPath`),
leaving a leaf where a node was expected. It segfaulted at ~1,100 elements —
i.e. **only after the trie grew past two levels**, which a small smoke test
would never reach.

## Excludes — these numbers are a floor, not a cost

- **Host macOS arm64 only. These are NOT device numbers.** Phone GC behaviour,
  thermal state and memory pressure are unmeasured.
- Single-threaded. No FFI boundary. No UI. No emitted `core/*.clj` layer.
- Boehm is linked on host only; the cross-compile checks are **compile-only**
  and do **not** prove the GC links or runs on either mobile target.
- Object sizes are unstripped single-translation-unit objects, not a shipped
  binary.

## Consequences

1. **The C-core decision stands.** No fail condition tripped.
2. **Nim/ORC is not triggered.** The reopen condition was Boehm pauses dropping
   frames; at app-realistic sizes the pause is 0.02–0.2 ms. Nim remains the
   recorded fallback, now with a measured reason not to take it.
3. **Naive-first vector staging is withdrawn** — build the trie.
4. **Next**: compact the HAMT node layout; link and run Boehm **on device**,
   which is the only remaining unknown of consequence.
