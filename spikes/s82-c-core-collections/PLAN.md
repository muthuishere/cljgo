# s82 — the C core: persistent map + vector under BDWGC, sized and timed

**Status: OPEN.** Plan only. Written 2026-08-10.
Research: `docs/mobile-runtime-vocabulary-research-2026-08.md`.
Sibling spike: `../s81-swift-compose-emit/` (the UI emitter — disjoint).

## Why this is separate from s81

s81 proves the **emitter** (SwiftUI + Compose controls already build and run).
s82 asks the disjoint question — **can the C core carry Clojure's data model on
a phone at all** — and it is the one that can kill the whole track. Splitting
them was deliberate: each half must be falsifiable alone.

If s82 fails, s81's result is irrelevant. Run s82 first.

## The question

Not "can a persistent map be written in C" — it can. The open questions are
**cost per operation as N grows**, **the memory floor Boehm imposes on a
phone**, and **binary size**. Per spike doctrine: numbers at multiple sizes,
allocation as well as time, growth stated.

## What gets built

The minimum that can answer the question — not the runtime:

- `PersistentHashMap` (HAMT) + `PersistentArrayMap` with the small-map promotion
- `PersistentVector` — **ship a naive copying vector first**; HAMT/RRB is a
  drop-in behind the same API. This ordering is deliberate (see risk 4 below).
- Interned keyword + symbol table
- `Atom`
- All of it allocated under **BDWGC (Boehm)** — adopted precisely because
  tracing makes closure / metadata / namespace cycles free, which refcounting
  in C does not.

## What it must measure

**N = 1K / 10K / 100K / 1M** for `assoc`, `get`, `conj`, `reduce`.

| # | Measurement | Reported as |
|---|---|---|
| 1 | Per-op cost at all four N | ns/op **and B/op, allocs/op**; state the growth (linear / superlinear / flat) |
| 2 | **Boehm pause time** | max and p99 GC pause at each N — this is the phone-viability number |
| 3 | **RSS floor** | idle resident set of the core alone, both targets. *Note: no published Ferret RSS exists; the 2 KB figure is a minimum-RAM claim, not measured RSS. This number has no prior art — measure it.* |
| 4 | Binary size | the C core alone, per ABI, stripped; and Boehm's contribution separately |
| 5 | Cross-check vs Go | same ops through cljgo's existing `pkg/lang` — is the C core in the same order of magnitude? |

## Excludes — name them or the numbers become false claims

- No emitter, no UI, no SQLite, no FFI boundary. Pure data-structure cost.
- Host-compiled first (macOS arm64) for iteration; **the reported numbers must
  come from the two mobile targets**, since Boehm's behaviour differs.
- Excludes the emitted `core/*.clj` layer entirely.

## Fail conditions — any one kills the C-core decision

1. **Boehm pause is unacceptable on a phone** at realistic N (a dropped frame
   from GC in a scroll).
2. **RSS floor too high** to sit under a normal app — and app extensions are
   far tighter (community jetsam figures: NSE ~24 MB, widget ~30 MB).
3. **Superlinear** per-element cost on any of the four operations.
4. Binary size per ABI that swamps the app.

## Risks, and the pre-agreed triggers

| # | Risk | Trigger / mitigation |
|---|---|---|
| 1 | **Persistent vector is the schedule risk** (~3.5 KLOC, trickiest code) | Naive copying vector first, HAMT/RRB behind the same API. **If the real vector slips past two weeks, reopen `immer`** (C++14, HAMT + RRB, already validated by jank) as "C ABI, C++14 for collections only". That is the falsifiable trigger — not a taste argument. Owner call required; see below. |
| 2 | Boehm on iOS/Android drift | Both ClojureC and jank shipped it; verify on-device early, not at the end. |

## Precedence rules this spike must not break

- **int64 overflow throws**, matching Clojure. Wrapping is a *semantic change*
  and is forbidden — this is the one place a cut quietly becomes a lie.
- **Minimal positional `deftype` stays in the keep set.** Protocols need a
  dispatch target with a type id; cutting it forces keyword-tag dispatch, which
  is different behaviour rather than absence.
- Every other cut is an **absence**: a compile error with a registered code
  (`A2xxx: 'ref' is not available in the mobile target`) plus a `help:`
  pointer. Never a silent fallback, never Squint-style changed semantics.

## Open owner questions this spike feeds

1. **The `immer` reopen trigger** — is "C ABI, C++14 for collections only"
   acceptable *if and only if* the hand-written vector slips two weeks, or is C
   absolute regardless of cost?
2. **Conformance legs.** Today there are 2 (REPL, AOT-Go); mobile adds AOT-C ×2
   targets. Proposal: run the mobile-subset suite on a **host-compiled C leg**
   per push, with device runs as a release gate. Acceptable?

## Next artifacts

s82 → `RESULTS.md` + VERDICT → close → **ADR 0123** (records the runtime call:
build, BDWGC, bundled SQLite, the C mandate and its written reopen trigger) →
`/opsx:propose` → apply.
