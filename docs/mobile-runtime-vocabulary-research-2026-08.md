# Mobile runtime + app vocabulary: research

Status: **research only.** Produced 2026-08-10 by a five-agent team, branch
`research/mobile`. Answers two owner questions: *"put a clojure runtime like c
that is already there"* and *"component page route state events ... service
repo"*.

## The answer to "what can we adopt"

**No Clojure runtime in C exists to adopt.** Every candidate was rejected —
see the table in the synthesis. But three adoptions are real and large:

| Piece | What it deletes |
|---|---|
| **BDWGC (Boehm GC)** | The whole memory subsystem **and the cycle problem**. Tracing means closure / metadata / namespace cycles are free. Proven on iOS + Android; chosen independently by both ClojureC and jank. **The single highest-leverage decision here.** |
| **SQLite amalgamation** (bundled per ABI) | Persistence. Android's NDK blocklist *forbids* a native lib touching system `libsqlite.so`, so bundling is forced, not chosen. |
| **Platform HTTP** (URLSession / OkHttp) | A TLS stack, a CVE queue, and background transfer that C cannot replicate. |

## Sizing, with Boehm adopted

| | Full port (measured) | Mobile-only |
|---|---|---|
| Types | 66 | **17** |
| Builtins | 437 | **~120** |
| Hand-written C | ~32 KLOC | **~7.8 KLOC** |

`core/*.clj` (7.2 KLOC, 505 fns) remains **emitted free** by `cmd/gencore`.

## The precedent nobody should ignore

**ClojureC** (schani, ~2013) already did this exact experiment — a
ClojureScript front end emitting C, Boehm GC, iOS target — and was abandoned
for lack of users. It is a **read, not a dependency**, and its two live
lessons are that Boehm works on mobile and that `setjmp`/`longjmp` is a
workable exception model in C.

---

# cljgo Mobile — the runtime call and the form set

## 1. Adopt, fork, or build

**Direct answer: there is no Clojure runtime in C you can adopt. Nothing exists to reuse. You build it — but you do not build the two hardest parts.**

| Candidate | Verdict | Kill reason (one line) |
|---|---|---|
| **Ferret** | Reject | Dead since 2022; no eval/vars/protocols/namespaces, naive refcount that leaks the cycles metadata+namespaces routinely create — forking buys a C++ corpse and you re-add the runtime anyway. |
| **ClojureC** | Read, don't depend | Abandoned ~2013. It *is* the precedent (CLJS front end → C, Boehm GC, iOS) — mine it for architecture and `setjmp` exceptions, nothing more. |
| **jank** | Reject | Object model is welded to a Clang JIT; JIT is categorically illegal on iOS. Its reusable part is immer+Boehm, which jank adopted rather than wrote. |
| **Janet** | Reject | Superb C embed API, wrong semantics — no HAMT, no keyword identity, no vars/protocols; you pay ~full KLOC *plus* a permanent impedance layer. |
| **s7 / chibi / TinyScheme** | Reject | Scheme. Same as Janet, minus the amalgam convenience for s7 (which is genuinely iOS-proven — irrelevant if the semantics are wrong). |
| **ECL / Guile** | Reject | LGPL, 200 KLOC, bit-rotted mobile ports, cross-compile + license audit for two stores. |
| **Carp** | Reject | No dynamic runtime exists to borrow. |

**Reuse piecemeal, and these are real:**

| Piece | What it deletes |
|---|---|
| **BDWGC (Boehm)** | The whole memory subsystem *and* the cycle problem. Tracing = metadata/namespace/closure cycles are free. Proven on iOS and Android; independently chosen by both ClojureC and jank. This is the single highest-leverage adoption. |
| **SQLite amalgamation** (bundled, per-ABI) | Persistence entirely. Android's NDK blocklist forbids a native lib touching system `libsqlite.so`, so bundling is forced anyway — and bundling is what makes `defrepo` conformance-testable. |
| **Platform HTTP (URLSession/OkHttp)** | A TLS stack, a CVE queue, and background transfer you could never replicate in C. |
| **cJSON or hand-rolled** | ~600 LOC. Marginal; take it. |
| **immer** (C++14, HAMT + RRB vector) | ~2.5–3 KLOC of the trickiest code — but violates the C mandate. |

**On the C mandate:** I am not reopening it. Boehm removes the reason immer was attractive (its refcount policy leaks cycles; you'd run it under GC anyway). `libhamt` is maps-only and needs a GC — with Boehm present, writing the vector is the honest cost. **Revisit only if the persistent vector slips past two weeks.** That is the falsifiable trigger, not a taste argument.

## 2. The minimal runtime, sized

**17 types · ~120 builtins**, versus the measured **66 / 437**. That is 26% / 27%. `core/*.clj` (7.2 KLOC, 505 fns) stays **emitted free** by `cmd/gencore`. Hand-written C lands at **~8–10 KLOC**, and Boehm removes ~0.8 of it:

| Component | KLOC |
|---|---|
| Persistent vector / map / set (HAMT) | 3.5 |
| Values, keywords, symbols, strings, i64/f64 | 1.5 |
| LazySeq + seq protocol | 1.0 |
| Protocol vtable + atom | 0.6 |
| JSON + host bridge (fd-based) | 1.0 |
| GC glue over BDWGC | ~0.2 |
| **Total** | **~7.8** |

**Keep (17 types):** nil, bool, int64, double, string, keyword, symbol, PersistentVector, PersistentHashMap, PersistentArrayMap, PersistentHashSet, PersistentList/Cons, LazySeq, Fn, Atom, Record/deftype instance, opaque host handle.

**Cut (all absences):** `eval`/runtime macros · runtime vars & namespaces as objects · reflection · multimethod hierarchies (`derive`/`isa?`) · BigInt/BigDecimal/Ratio · STM · agents · core.async · transients · sorted colls · chunked seqs · `clojure.repl`/`pprint`/`spec`/`test` on device · transducer arities · runtime metadata · Java interop syntax beyond one `host-call`.

**Precedence violations found in the briefs — fix both:**

1. **`Record`/`deftype` cannot be cut while `defprotocol` is kept.** Brief 2 keeps protocols and cuts records; protocols need a dispatch target with a type id. Keep `deftype` minimal (positional fields, no map behaviour) — it is ~150 LOC and it is what the vtable dispatches on. Cutting it would force keyword-tag dispatch, which is *different* behaviour, not absence.
2. **int64 overflow must throw**, matching Clojure's `+`. Wrapping is a semantic change and forbidden. This is the one place a cut becomes a lie if you're careless.

Everything else is a clean absence: the compiler emits `A2xxx: 'ref' is not available in the mobile target` with a `help:` pointer. Squint's keyword-as-string and broken `=` are exactly the forbidden class — rejected.

## 3. The form set — final

**Six forms.** `defroute` and `defcofx` are killed as sugar.

| Form | Declares | iOS emits | Android emits | Why it earns its place |
|---|---|---|---|---|
| `defui` | Reusable component + `local` bindings | `struct: View`, `@State` for `local` | `@Composable fun`, `rememberSaveable` | `local` is the load-bearing part: the emitter must know which bindings never enter the core. Text fields that round-trip through C are the classic killer. |
| `defpage` | Screen **+ its route + url** (route folded into metadata) | `enum Route` case + `.navigationDestination` + `.onOpenURL` parse | `@Serializable data class` + Nav3 `entryProvider` entry + intent filter | Both platforms converged by 2026 on "route = serializable value, stack = list, nav = mutate list". One form; two forms kept in sync is strictly worse. |
| `defevent` | Pure `db × event-vector → {:db … :fx […]}` | static `event-id → fn*` switch in C | same C | One handler shape subsumes re-frame's `-db`/`-fx` split (re-frame admits `-db` is sugar). Keyed registration → static C switch + idempotent replace for REPL reload. |
| `defsub` | Memoised derivation over db | `@Observable` computed on `AppModel` | `StateFlow` on `AppModel` | The state path. Compile-time binding, not a runtime `subscribe` call — no re-render loop to hook on native. |
| `defdb` + `defrepo` | Schema/migrations; named SQL → coeffects (queries) and effects (commands) | prepared `sqlite3_prepare_v2` + column decoders, generated C | same C | **Earns its place only as the compile-time seam**: SQL validated against the replayed schema through the bundled SQLite *in the gate*, recovering Room's compile-time check without Room, with zero runtime string parsing. Without that it is sugar — delete it. |
| `defservice` | Bounded, checkpointed work unit: `:trigger` (a floor), `:needs #{:network :power}`, `:budget`, `:resumable?`, `:on-run [event]` | `BGAppRefreshTask` registration emitted into the launch path | `Worker` + `WorkManager` enqueue | Reversing brief 3's kill: `:budget` + `:resumable?` are the honest fields that force the only shape both schedulers honour. iOS registration must happen before `didFinishLaunching` returns — **the compiler owns that path, a user cannot**. That is a real mechanism, not a name. |

**Killed:** `defroute` (a page *is* its route) · `deffx`/`defcofx` (effects are a fixed platform-owned set: `:http :file :clock :random :navigate :toast`; user-extensible `reg-fx` is an FFI feature, add it in C when someone asks).

**Owner's words → forms:** component→`defui` · page→`defpage` · route→folded into `defpage` · state→`defdb` + the app-db atom · events→`defevent` · service→`defservice` · repo→`defrepo`.

**Shadow check:** core defines `def defn defn- defmacro defmulti defmethod defprotocol defrecord deftype defstruct defonce declare definline definterface`. None of our six collide. `sub`, `local`, `dispatch` live in a mobile ns, never referred into `clojure.core`. `set!` keeps its core meaning — if the `local` place-setter strains it, **the feature renames**.

## 4. Must stay platform-specific (do not abstract)

Background `URLSession` transfers (out-of-process; unreplicable in C at any price) · HTTP transport itself · push notifications · foreground services and `foregroundServiceType` · exact alarms · `BGProcessingTask` (idle+charging, no Android twin) · Android 15 `onTimeout` · permission prompts · SAF / document picker / Photos — **the core only ever sees an already-open fd, never a path** · Keychain / Keystore · biometrics · widgets & app-extension data sharing · app lifecycle entry points · system back (Android hardware/gesture must pop; expose `:on-back` per page and nothing more) · modal presentation (sheet vs bottom-sheet vs dialog — different lifecycles) · state restoration (`rememberSaveable` vs `@SceneStorage`).

## 5. Core issues, ranked

| # | Issue | Cheapest mitigation |
|---|---|---|
| 1 | **Cycles without tracing GC in C.** Refcount leaks closures, metadata, namespace back-refs. | **Adopt BDWGC.** Solved outright. Do not hand-roll refcount + weak refs — that is the mechanism that fails the doctrine test. |
| 2 | **Conformance leg count.** Today 2 legs (REPL, AOT-Go). Mobile adds AOT-C ×2 targets. 4 legs × full suite = CI blowup, and REPL-vs-binary divergence is the unforgivable failure. | Run the **mobile subset suite** on the C leg only (the ~120 builtins), on a host-compiled C binary, not a device. Device runs are a release gate, not a per-push gate. |
| 3 | **Dynamic/static boundary.** No runtime vars means `def` becomes a static global; a stray `resolve` or runtime macro silently changes meaning. | Make it a **compile error with a code**, never a fallback. Absence, loudly. |
| 4 | **Persistent vector in C** is the schedule risk (3.5 KLOC, trickiest code). | Ship **PersistentArrayMap + a naive copying vector** first; HAMT/RRB is a drop-in behind the same API. If it slips two weeks, reopen immer. |
| 5 | **SQLite version skew.** | Already decided: bundle the amalgamation per ABI (~1 MB), pin one version, `SQLITE_DQS=0` + WAL + FTS5/JSON1 on. Android's blocklist makes this forced, not optional. |
| 6 | **Binary size.** Boehm + SQLite×ABI + emitted core. | Measure before optimising. State the number; don't estimate it. |

## 6. Next step — ONE

**New spike s82, not s81.** s81 is proving the *emitter* (SwiftUI + Compose controls build and run); s82 asks the disjoint question, and it is the one that can kill the whole track.

**s82 — "C core: persistent map + vector under BDWGC, sized and timed."** Build the map, vector, keyword table and atom in C under Boehm. Then, per doctrine: measure at **N = 1K / 10K / 100K / 1M** for `assoc`, `get`, `conj`, `reduce` — **time and bytes/op** — plus **binary size and RSS floor** on both targets, and state what the numbers exclude. Falsifies fastest: if Boehm's pause or footprint is unacceptable on a phone, or the vector's cost per element is superlinear, the C-core decision is wrong and you learn it in a week, before any form is designed.

ADR **0123** records the runtime call (build + BDWGC + bundled SQLite + C mandate held, with the immer reopen trigger written down).

## 7. Owner-only questions

1. **immer reopen trigger** — do you accept "C ABI, C++14 for collections only" *if and only if* s82 shows the hand-written vector slipping past two weeks, or is C absolute regardless of cost?
2. **`deftype` is not optional** if protocols stay. Confirm minimal positional `deftype` is in the keep set.
3. **Conformance legs**: is a host-compiled C leg + release-gated device run acceptable, or must every push run on-device?
4. **`defservice` restored** against brief 3's kill — agreed that the iOS pre-`didFinishLaunching` registration is compiler work, not a lifecycle promise?
---

# Appendices — research briefs

---

# Existing embeddable Lisp/Clojure runtimes cljgo could adopt for mobile

| Candidate | Impl lang | License | Size | Alive? (last activity) | Memory model | Cycles? | C ABI / embed API | iOS + Android | Distance from Clojure |
|---|---|---|---|---|---|---|---|---|---|
| **Ferret** | C++11 (compiler written in **Clojure**) | BSD-2 | single generated .cpp, ~2 KB RAM floor | **Dead** — last push 2022-08-31 (README-era claim of 2020 is close enough; nothing since) | naive **refcount** (`shared_ptr`-ish) | **No** — leaks cycles | it *is* the emitted program; no embed API | good (bare metal → iOS/Android trivially) | Closest: seqs, keywords-ish. But **no eval, no runtime var interning, no integer type, no protocols, no real namespaces** |
| **jank** | C++ / LLVM | MPL-2.0 | huge (LLVM+Clang JIT) | **Very alive** (alpha since Jan 2026, own IR May 2026, nREPL) | **Boehm GC** + `immer` refcount | Yes (Boehm traces) | welded to its own Clang-JIT front end | **No** — JIT is impossible on iOS | Nearest to real Clojure of anything native | 
| **Janet** | C99 | MIT | ~1 MB amalgam (`janet.c`+`janet.h`) | Alive, steady | stop-the-world **tracing GC**; cross-thread refcount | Yes | **Excellent** — single-file amalgam, best-in-class | Excellent | Lisp, not Clojure: immutable *structs/tuples* only, no HAMT vectors, no protocols/metadata/namespaces as Clojure means them |
| **s7** | C | BSD-ish | `s7.c` + `s7.h`, ~100 KLOC one file | Alive (CCRMA, continuous) | mark-sweep GC | Yes | Excellent, proven in-app (Max/MSP, iOS/Swift bridging header) | Proven on iOS | Scheme. No immutable colls, no keywords-as-fns, no protocols |
| **chibi-scheme** | C | BSD | ~30 KLOC | Alive | precise GC | Yes | Very good, designed for embedding | fine | Scheme; R7RS |
| **ECL** | C + CL | LGPL | large (~200 KLOC + CL) | Alive (26.5.5, May 2026) | Boehm GC | Yes | good, but LGPL + huge | iOS ports exist but bit-rotted (`ecl-iphone-builder`) | Common Lisp — semantically *far* |
| **TinyScheme / Owl / Guile** | C | var | tiny / tiny / large | TinyScheme moribund; Guile alive but **unsuitable** (libgc, dynamic loading, size) | — | Yes | Guile embeddable but heavyweight | Guile: poor on iOS | far |
| **Carp** | compiler in Haskell → C | Apache-2 | small runtime | Alive (commits Jul–Aug 2026) | **no GC** — borrow checker | N/A | emits C | fine | Statically typed, no dynamic Lisp runtime at all |
| **ClojureC** (schani / stass) | C, ClojureScript-derived compiler | EPL | small | **Dead** ("no longer actively maintained", ~2013) | **Boehm GC** | Yes | generated C + ObjC bindings, setjmp exceptions | it *was* an iOS project | Real Clojure semantics (fork of CLJS front end) — architecturally the closest precedent to cljgo |
| **MAL C impls** | C | MPL | ~5 KLOC | reference/teaching | Boehm or none | varies | none | n/a | toy — read, don't depend |
| **libhamt** (mkirchner) | C99 | MIT | ~2 KLOC | Alive-ish, low volume | caller-supplied allocator; **persistence requires a GC** (Boehm example shipped) | via GC | clean, hash/alloc/cmp pluggable | fine | just the map |
| **immer** | C++14 | BSL-1.0 | header-only | Alive | pluggable: atomic refcount **or** GC | refcount leaks cycles | C++ only | fine | HAMT map/set + **RRB vector** — exactly Clojure's colls |

## Per-candidate notes

**Ferret.** The most seductive and the weakest. Its compiler is written in Clojure and emits a *whole program*; the "runtime" is not a library you link, it's a prelude the compiler splices in. Forking means owning a dead C++ codebase whose semantics are deliberately restricted (no eval, no boxed integer type, no var indirection) and whose refcounting silently leaks any cyclic structure — which Clojure metadata and namespaces produce routinely. Emitting cljgo → Ferret's runtime would mean re-adding vars, namespaces, protocols and a cycle story, i.e. writing the runtime anyway, on top of unmaintained code. **Reject.**

**jank** is the right *design* and the wrong *shape*. Its object model, module loader and GC are entangled with a Clang JIT — and JIT is categorically illegal on iOS (no `MAP_JIT` outside JSC). The reusable part of jank is not jank; it is **immer + Boehm**, which jank itself adopted rather than wrote.

**Janet / s7 / chibi.** Superb hosts, wrong semantics. Mapping Clojure onto Janet means implementing HAMT maps, RRB vectors, keywords with identity, metadata, vars, namespaces and protocols *inside* Janet's object model — you inherit Janet's GC and C API but pay nearly the full 32 KLOC anyway, plus a permanent impedance layer that violates "count the moving parts." s7's virtue (two files, iOS-proven) is real; its semantic distance is the same problem.

**ECL / Guile.** LGPL, large, and their mobile stories are community ports of varying rot. A dependency you must cross-compile and license-audit for both stores is a liability at this size.

**Carp** has no dynamic runtime to borrow — it is a different language philosophy (linear types, no GC). Nothing to adopt.

**ClojureC** is the honest historical answer: someone already did "CLJS front end → C, Boehm GC, iOS target" and abandoned it for lack of users. It is a **read**, not a dependency. Its two live lessons: Boehm GC works on mobile, and `setjmp`/`longjmp` is a workable exception model in C.

**The data structures are the reusable piece — and they are the expensive piece.** `immer` gives you the exact Clojure collection set (HAMT map/set, RRB vector, transients) with a pluggable memory policy, battle-tested, and already validated *by jank for exactly this purpose*. `libhamt` is the C-only alternative but is maps-only, ~2 KLOC, and explicitly needs a GC for persistence — so you'd still write vectors yourself.

## Verdict (ranked)

1. **BUILD the runtime, ADOPT the memory + collection layer.** Write cljgo's mobile runtime yourself — it is the only way to keep Clojure semantics first-class — but do not write the two hardest parts. Adopt **Boehm GC (BDWGC)** for memory (it traces, so cycles in metadata/namespaces are free; proven on iOS and Android; it is what ClojureC *and* jank both chose independently) and **immer** for the persistent collections. That deletes the majority of the 32 KLOC estimate.
2. **The C-only mandate is the one decision worth reopening.** `immer` is C++14. Refusing it costs you HAMT + RRB vector, hand-written, with a cycle-safe refcount story you'd have to invent. C++ compiles under the Android NDK and Xcode natively and exports a clean C ABI; the practical cost of "C++ internals, C boundary" is near zero, and the cost of refusing is thousands of lines of the trickiest code in the system. Recommend: **C ABI, C++14 internals for collections only.**
3. **Piecemeal reads, not dependencies:** ClojureC (architecture of a CLJS front end over Boehm C), Ferret (its emitted refcount runtime as a size floor reference), MAL C (exception/trampoline patterns).
4. **Reject as dependencies:** Ferret, ClojureC, jank, ECL, Guile, TinyScheme, MAL. Ferret and ClojureC are dead — adopting either buys you a codebase to maintain, not a runtime to use.

Sources: [Ferret](https://github.com/nakkaya/ferret) · [Ferret activity](https://awesome.ecosyste.ms/projects/github.com/nakkaya/ferret) · [jank 2026](https://jank-lang.org/blog/2026-03-06-great-start/) · [jank IR](https://jank-lang.org/blog/2026-05-08-optimization/) · [Janet](https://github.com/janet-lang/janet) · [s7](https://ccrma.stanford.edu/software/snd/snd/s7.html) · [s7 on iOS](https://rodschmidt.com/posts/s7-scheme/) · [chibi-scheme](https://github.com/ashinn/chibi-scheme) · [ECL](https://ecl.common-lisp.dev/main.html) · [Carp](https://github.com/carp-lang/Carp) · [ClojureC](https://github.com/schani/clojurec) · [libhamt](https://github.com/mkirchner/hamt) · [immer](https://github.com/arximboldi/immer)

---

# Minimal Clojure subset for mobile ("mobile alone")

## 1. Derived from the architecture, not from clojure.core

| Layer | What the Clojure actually does | Data types touched | Fn families needed |
|---|---|---|---|
| Event handlers (`db -> db`) | assoc-in/update-in on a nested map | map, vector, keyword, string, number, bool, nil | assoc/update/get/dissoc + `-in`, conj, merge |
| Subscriptions / derived state | pure fns over db, memoized by the host | same + seq | map/filter/remove/reduce, sort-by, group-by, count, some, every? |
| View fns (hiccup data) | build vectors of `[:tag {attrs} children]` | vector, map, keyword, string | vector ops, `for`/`map`, `str`, string fmt |
| Effects / service units | return effect maps; host performs them | map, keyword, string, bytes | JSON encode/decode, a few string/date fns |
| Interop edge | call C/host fn | opaque handle type | a single `host-call` primitive |

Nothing in that list needs eval, refs, agents, hierarchies, or arbitrary-precision math.

## 2. What the precedents actually cut

| Impl | Cuts (published) | Reusable for us |
|---|---|---|
| **Ferret** (lisp→C++, embedded) | no `eval`, no runtime var interning/`resolve`, no reflection, no dynamic namespaces, single numeric tower knob (integer type optional at compile), no full seq lib, no STM/agents, GC = refcount or pool | Best structural precedent: whole-program AOT, no runtime symbol table |
| **ClojureDart** `doc/differences.md` | no `clojure.repl`; multimethods without hierarchies (`derive`/`isa?` absent); records take extra ctor args; `def` init is lazy; `dart/is?` needs literal types; macros need `^:macro-support`/host split; no runtime `eval`; refs/agents absent; numeric tower = host num/int/double | Confirms: drop hierarchies, drop eval, host numerics, keep protocols+records |
| **Squint** | native JS collections → breaks `=` value semantics, keywords become strings, no data-as-map-key | **Rejected as a model** — violates precedence principle (different behaviour, not absence) |
| **Babashka/SCI** | opposite direction (keeps eval, cuts AOT/`deftype`, no user-defined `defprotocol` extension in some paths, no primitive type hints) | Only useful as a "what an interpreter costs" datapoint |

## 3. KEEP — types (17)

| # | Type | Why |
|---|---|---|
| 1–4 | nil, bool, int64, double | host-native; matches ClojureDart's tower |
| 5 | string (immutable, UTF-8) | |
| 6 | keyword (interned) | map keys, hiccup tags, event ids |
| 7 | symbol | quoted data, compile-time mostly |
| 8 | PersistentVector (HAMT/RRB-lite) | db, hiccup |
| 9 | PersistentHashMap | the db itself |
| 10 | PersistentArrayMap | small-map fast path (already required for correctness) |
| 11 | PersistentHashSet | |
| 12 | PersistentList / Cons | seq spine |
| 13 | LazySeq | see §5 |
| 14 | Fn/closure object | |
| 15 | Atom | the single mutable cell — db + host state |
| 16 | Record/deftype instance | protocol dispatch target |
| 17 | Opaque host handle (C pointer box) | interop |

MapEntry and chunked buffers are internal representations, not user types.

## 4. CUT list

| Cut | Justification | Precedent |
|---|---|---|
| `eval`, `read-string`-of-code, runtime macros | Apple PLA aside, whole-program AOT has no compiler at runtime | Ferret, ClojureDart |
| Runtime vars / namespaces as objects, `ns-map`, `resolve`, `intern` | vars become static globals | Ferret |
| Reflection / `Class` | no host reflection on either target | Ferret |
| Multimethod **hierarchies** (`derive`/`isa?`/`prefer-method`) | keep plain `defmulti` on a dispatch value only | ClojureDart |
| BigInt, BigDecimal, Ratio | JSON numbers → int64/double; document the limit | ClojureDart |
| STM: `ref`/`dosync`/`alter`/`commute` | single-threaded UI core; atom suffices | ClojureDart, Ferret |
| Agents | ditto | all |
| core.async | effects are data; host owns concurrency | — |
| Transients | perf-only mechanism; fails "would you keep it at same speed?" | — |
| Sorted maps/sets, tree structures | `sort-by` on a seq covers ranking | Ferret |
| Chunked seqs | perf-only; a second code path | doctrine |
| `clojure.repl`, `pprint`, `clojure.spec`, `clojure.test` (device) | dev-time only | ClojureDart |
| Java/Dart interop syntax beyond one `host-call` | keeps C ABI one seam | — |

## 5. Judgement calls

| Question | Against | For | **Verdict** |
|---|---|---|---|
| **Laziness** | ~1 type + thunk machinery; strictness is simpler | `map`/`filter`/`for` semantics, infinite `range`, `take` — removing it *changes* semantics of core fns → forbidden by precedence | **KEEP LazySeq** |
| **Transducers** | extra arity contract on ~15 fns, second code path | perf only on mobile-sized data | **CUT** (fns keep their 1-arg arity absent, not redefined) |
| **Protocols** | machinery cost | needed for host boundary + polymorphic views | **KEEP, minimal**: `defprotocol`/`extend-type`/`satisfies?` as a vtable on type-id. No `extend` map form, no `reify` initially |
| **Records** | duplicates maps | ClojureDart shows they need extra ctor args | **CUT for v1** — plain maps + keyword tags. Absence, not redefinition |
| **Metadata** | pointer per object | `with-meta` used by macros at compile time only | **CUT at runtime**, keep compile-time |
| **Destructuring** | — | pure macroexpansion, zero runtime cost | **KEEP (free)** |
| **varargs / `apply`** | needs a spread path | `str`, `assoc`, `+` are variadic in core | **KEEP** |
| **BigInt for JSON** | 2 types + tower | i64 covers every realistic id; JS itself doesn't have it in JSON | **CUT**, decode oversized ints as string |

## 6. Precedence-principle rule

> **Every cut must be an ABSENCE, never an altered behaviour.**
> A cut fn is not defined → the compiler emits `A2xxx: 'ref' is not available in the mobile target` with a `help:` pointer. Anything that *is* present must be byte-identical to JVM Clojure under the conformance oracle.

Check: eval/refs/agents/transients/sorted/BigInt/records/transducers/metadata — all absences ✅. Squint's `=`-breaking and keyword-as-string are exactly the forbidden kind and are rejected ✅. The one boundary case is the numeric tower: int64 overflow must **throw** (like Clojure's `+`), not wrap — otherwise it is a behaviour change, not an absence.

## 7. Builtin keep list (~120), top 80 named

| Group | Fns |
|---|---|
| Access (12) | `get get-in assoc assoc-in update update-in dissoc contains? find keys vals select-keys` |
| Colls (14) | `conj cons into first rest next last count empty? seq vec vector hash-map set` |
| Seq (18) | `map filter remove reduce reduce-kv mapv filterv keep mapcat take drop take-while drop-while range repeat concat reverse sort sort-by` |
| Predicates (12) | `nil? some? = not= some every? not-any? empty? map? vector? keyword? string?` |
| Logic/num (14) | `+ - * / quot rem inc dec min max < <= > >= not` |
| String (10) | `str subs join split trim lower-case upper-case starts-with? includes? replace` |
| Keyword/name (4) | `keyword name symbol namespace` |
| Atom (4) | `atom deref swap! reset!` |
| Grouping (6) | `group-by frequencies distinct partition partition-by interleave` |
| Fn (6) | `apply partial comp identity constantly complement` |
| JSON/host (6) | `json-encode json-decode host-call now uuid rand` |
| Misc (~14) | `assoc-in!-free helpers, zipmap, merge, merge-with, update-vals, update-keys, nth, second, ffirst, when-let-support, cond->, doall, run!, ex-info` |

Special forms (`if let fn loop recur do quote var-free def defn defmacro try/catch throw case cond when and or ->`) are compiler work, not runtime C.

---

**Headline: 17 types, ~120 builtins, versus 66 types / 437 builtins full.**

That is ~26% of the types and ~27% of the builtins. Against the measured ~32 KLOC/target for a full port, and with `core/*.clj` (7.2 KLOC, 505 fns) still **emitted for free** by `cmd/gencore` on any target the emitter reaches, the hand-written C runtime lands at roughly **8–10 KLOC** — persistent vector/map/set (~3.5 KLOC, the bulk), lazy-seq + seq protocol (~1 KLOC), values/keywords/strings/numbers (~1.5 KLOC), protocol vtable + atom (~0.6 KLOC), refcount/arena GC (~0.8 KLOC), JSON + host bridge (~1 KLOC). One C core, two emitted UI frontends.

---

# cljgo Mobile: the app vocabulary

## 1. re-frame, precisely

Vocabulary: `reg-event-db` (handler `(fn [db event-v] new-db)`), `reg-event-fx` (`(fn [cofx event-v] {:db … :fx [[:http …]]})`), `reg-sub` (derived signal, optionally `:<-` on other subs), `reg-fx` (side-effect performer), `reg-cofx` + `inject-cofx` (inbound world: now, random, localstore), `dispatch`/`dispatch-sync`, `subscribe`. One `app-db` atom. Interceptors (`->interceptor`, `path`, `trim-v`, `after`) wrap handlers as a bidirectional chain.

**Essential** and worth copying: single app-db; handlers are pure `db × event → db`; **effects as data** (a map/vector the runtime performs — this is exactly our "handlers are data" constraint, and it is what makes a C core testable without a device); subs as a memoised derivation graph; registration keyed by keyword so re-registering replaces (hot reload / REPL — we get this free, and it is the whole reason our REPL story survives on-device).

**Do NOT copy**: the interceptor chain (a second control-flow mechanism whose only user is `path`/`trim-v` sugar — pay for it with 5 concepts, get 2), `reg-cofx`/`inject-cofx` (a coeffect is just an effect that dispatches back; one direction is enough), `dispatch-sync`, and the `-db`/`-fx` split (one handler shape returning a map with an optional `:db` key subsumes both — re-frame itself admits `reg-event-db` is `reg-event-fx` plus sugar). Also drop `subscribe` as a *function*: on native there is no re-render loop to hook, so subscription is a compile-time binding, not a runtime call.

## 2. Elm vs re-frame

Elm: `Model`, `update : Msg -> Model -> (Model, Cmd Msg)`, `view : Model -> Html Msg`, `subscriptions : Model -> Sub Msg`. Same architecture; the difference is **one big `update` with a pattern match** versus **many keyed handlers**.

For emission, keyed handlers win decisively. Elm's single `update` is one giant function the compiler must exhaustively match; keyed registration gives us a static table (`event-id → C function pointer`) we emit as a switch in C, and it gives us idempotent-by-key replacement for REPL reload. Elm's `Sub` (a *declarative* subscription to the outside world, re-computed each frame) is elegant on a VM and hostile to a C core with no scheduler — use one-shot effects instead. Take Elm's `Cmd` discipline, take re-frame's keying.

## 3. Routing, 2026

**SwiftUI**: `NavigationStack(path: $path)` where `path` is a `NavigationPath` or a typed `[Route]`; destinations declared via `.navigationDestination(for: Route.self) { route in … }`. Programmatic nav = mutating the array. Deep links via `.onOpenURL`. `.sheet`/`.fullScreenCover` are *not* stack entries — modality is a separate axis.

**Compose**: Navigation 3 (`androidx.navigation3`, stable 2025) is the current recommendation and is a genuine break: the back stack is *your own* `SnapshotStateList<Route>`, rendered by `NavDisplay` with an `entryProvider`. Navigation 2.8's `@Serializable` type-safe routes were the bridge; Nav3 makes routes plain `@Serializable` data objects/classes you push and pop yourself. System back pops the list. Deep links via intent filters → parse to a Route → seed the list.

**The common abstraction is real and small**: a route is a *serializable value*; the stack is a *list of route values*; navigation is *mutating that list*. Both platforms converged on exactly this by 2026, which is why one `defroute` is credible — it emits a Swift `enum Route: Hashable` case + `navigationDestination`, and a Kotlin `@Serializable data class` + `entryProvider` entry.

**Irreconcilable, so keep out of the abstraction**: system back (Android has a hardware/gesture back that must pop; iOS has an edge swipe tied to the stack — expose `:on-back` per page, no more), modal presentation (sheet vs bottom sheet vs dialog — different lifecycles), and state restoration (`rememberSaveable` vs `@SceneStorage`). Deep links are *close* enough to unify at the route level: declare `:url "/order/:id"`, emit `onOpenURL` parsing and an intent-filter respectively.

## 4. Core state vs native-local state

**Core (app-db, in C)**: anything two screens can see, anything that survives navigation, anything a service writes, anything persisted.

**Native-local (never round-trips)**: focus, keyboard state, scroll offset, animation/transition progress, gesture in-flight values, and **uncommitted text field contents**. A text field that dispatches every keystroke into C and reads its value back is the classic cross-language app killer — one frame of latency and the cursor jumps. Text commits on submit/blur.

This *must* be a declared form, not a convention, because the emitter needs to know which bindings become `@State` / `remember { mutableStateOf }` and which become reads off the observed core model. That is `local` inside `defui` — a binding vector, not a new top-level def.

## 5. The proposed set — four forms

`defui` · `defpage` · `defevent` · `defsub`. **Rejected: `defroute`, `deffx`, `defservice`.**

- `defroute` does not earn its place: a page *is* its route. Fold the route into `defpage`'s metadata; two forms that must be kept in sync are worse than one.
- `deffx` does not earn its place *yet*: effects are a fixed, small, platform-owned set (http, db, navigate, toast, camera). Users emit effect *data*; only the cljgo runtime registers performers. A user-extensible `reg-fx` is an FFI feature, not an app-vocabulary feature — add it when someone needs it, in C.
- `defservice` is out: iOS has no background execution, so a "service" is a `defevent` that returns an effect that re-dispatches. Naming it separately promises a lifecycle the platform will not honour.

```clojure
(defsub ::cart-total [db]                 ; derived, memoised
  (reduce + (map :price (:cart db))))

(defevent ::add-item [db [_ item]]        ; pure: db + event vector -> map
  {:db (update db :cart conj item)
   :fx [[:http {:url "/sync" :on-ok [::synced]}]]})

(defui item-row [{:keys [name price]}]
  [:row [:text name] [:spacer] [:text (fmt "$%.2f" price)]])

(defpage cart
  {:route [:cart {:id :string}]           ; the route IS the page
   :url   "/cart/:id"}
  (local [q ""])                          ; native-local: never enters the core
  [:stack
   [:field {:value q :on-change (set! q)}]        ; stays native
   (for [i (sub ::filtered q)] [item-row i])
   [:button {:on-tap [::add-item {:sku 7}]}]])    ; a VECTOR, not a closure
```

**Swift emitted** (sketch):
```swift
enum Route: Hashable { case cart(id: String) }
struct CartPage: View {
  @State private var q: String = ""
  let model: AppModel                      // @Observable, mirrors app-db
  var body: some View {
    VStack {
      TextField("", text: $q)
      ForEach(model.sub_filtered(q)) { ItemRow(item: $0) }
      Button("Add") { Core.dispatch(.addItem(sku: 7)) }
    }
  }
}
// NavigationStack(path: $path).navigationDestination(for: Route.self) { … }
```

**Kotlin emitted**:
```kotlin
@Serializable data class Cart(val id: String)
@Composable fun CartPage(model: AppModel) {
  var q by rememberSaveable { mutableStateOf("") }
  val items by model.subFiltered(q).collectAsStateWithLifecycle()
  Column {
    TextField(q, onValueChange = { q = it })
    items.forEach { ItemRow(it) }
    Button(onClick = { Core.dispatch(Event.AddItem(sku = 7)) }) { Text("Add") }
  }
}
// backStack: SnapshotStateList<Route>; NavDisplay(backStack, entryProvider { entry<Cart> { CartPage(...) } })
```

## 6. Precedence check

clojure.core defines `def defn defn- defmacro defmulti defmethod defprotocol defrecord deftype defstruct defonce declare definline definterface`. **None of `defui`, `defpage`, `defevent`, `defsub` collide** — safe. Note near-misses to avoid: `defstruct` (so never `defstate`-adjacent naming games), and **`defstate` is mount's**, **`defroutes` is compojure's**, **`defui` is UIx's / om.next's** — no core conflict, but if cljgo ever hosts UIx-style code, `defui` is the one to revisit. `sub`, `local`, `dispatch` are plain symbols in a mobile namespace, never referred into `clojure.core`, so `set!` (a real core special form) is the only name above that must keep its Clojure meaning — the sketch uses it as a place-setter consistent with core semantics; if that proves strained, the *feature* renames, not `set!`.

---

# Non-UI mobile vocabulary for cljgo: persistence, repos, services, networking

## 1. Local persistence with a C core

**SQLite is the answer, and it is the only one that doesn't split the model.** It is already C, single-file, and both platforms already depend on it. The core links it directly and owns persistence; Room/SwiftData never enter the picture.

**Bundle it — do not use the system copy.**

| | iOS `libsqlite3.dylib` | Android system libsqlite | Bundled amalgamation |
|---|---|---|---|
| Version | Ships with OS, latest-only track ≈ recent 3.4x | **Skews hard by OEM/API level**: API 28 ≈ 3.22, API 30 ≈ 3.28, API 33+ ≈ 3.39+, and OEMs patch it | You pin exactly one |
| Compile options | Fixed by Apple; no FTS5 guarantee historically, no JSON1 guarantee | Varies per device — the classic Android bug class | You choose: FTS5, JSON1, `SQLITE_DQS=0`, WAL |
| Linking | Public, stable | **`libsqlite.so` is on the NDK blocklist** — a native lib may not `dlopen` it; only the Java layer may | N/A |
| Cost | 0 | 0 | ~1 MB per ABI |

The Android blocklist alone settles it: a C core physically cannot use the platform SQLite. Bundle the amalgamation, compile it once per ABI, get identical SQL semantics on both platforms — which is what makes conformance testing of `defrepo` possible at all.

**What is lost:** Room's compile-time query verification (recoverable — see below), Room migration test scaffolding, SwiftData's `@Query` auto-invalidating SwiftUI views. That last one is real but already surrendered: state reaches the UI via `@Observable`/`StateFlow` from the core, so a repo write must publish a new core state anyway. SwiftData integration would be a second, competing state path.

**Files and the SAF hole.** Yes, it hits C exactly as it hits Go, and for the same reason: SAF hands out a `content://` URI, not a path. The core's app-private dirs (`filesDir`, `cacheDir`, `NSDocumentDirectory`) are ordinary paths and fully open to C — that includes the SQLite file, so persistence is unaffected. Anything the *user* picks (import/export, Photos, Downloads on Android 10+) must be opened on the platform side and passed down as an **already-open file descriptor** (`ParcelFileDescriptor.detachFd()` / `NSFileHandle`). So the portable primitive is *fd in, fd out*, never "path". Same shape works for iOS security-scoped URLs.

Key-value: don't add a second store. `UserDefaults`/`DataStore` are needed only for values the *platform* reads (widget data, launch flags). App state goes in SQLite.

## 2. `defrepo` — does it earn its place?

Handlers are pure `db -> db`, so a query is a **coeffect** and a write is an **effect** — re-frame's split, minus the registry ceremony. Minimal version: an effect handler receives data and returns nothing; a coeffect handler is injected before the handler runs.

`defrepo` earns its place only if it does something `deffx` + a SQL string cannot: **it is the compile-time seam.** Declared statements are prepared at build time, so the emitter can (a) validate SQL against the declared schema by running it through the bundled SQLite at compile time — recovering Room's compile-time check without Room, (b) emit the `sqlite3_prepare_v2` calls and column decoders as generated C with no runtime string parsing, and (c) derive the effect/coeffect registrations. That is the zero-cost-comptime story; without it, `defrepo` is sugar and should be deleted.

```clojure
(defrepo notes
  :schema  [{:v 1 :up "CREATE TABLE note(id TEXT PRIMARY KEY, body TEXT, updated INTEGER)"}
            {:v 2 :up "ALTER TABLE note ADD COLUMN pinned INTEGER DEFAULT 0"}]
  :query   {:recent  "SELECT * FROM note ORDER BY updated DESC LIMIT ?"}
  :command {:upsert! "INSERT INTO note VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET body=?"})
```
Queries become coeffects (`:notes/recent`), commands become effects (`:notes/upsert!`). No ORM, no query DSL — SQL is already the portable, oracle-checkable language.

## 3. `defservice` against the real schedulers

| | Android WorkManager | iOS BGTaskScheduler |
|---|---|---|
| Min period | **15 min** (periodic) | No period — `earliestBeginDate` is a *hint*; system decides |
| Short work | `OneTimeWorkRequest`, expedited (quota-limited, JobScheduler-backed) | `BGAppRefreshTask` ≈ **30 s** wall |
| Long work | Foreground service; `dataSync`/`mediaProcessing` capped at **6 h/24 h on Android 15+**, then `onTimeout` | `BGProcessingTask` — idle **and** (usually) charging |
| Constraints | network / charging / battery-not-low / storage / idle | `requiresNetworkConnectivity`, `requiresExternalPower` only |
| Backoff | Declared, exponential/linear, `Result.retry()` | None — you re-submit a new request |
| Registration | Any time | **All identifiers registered before `didFinishLaunching` returns** |
| Guarantee | Survives reboot, persisted | None; deprioritised if the app is rarely used |

Portable intersection is small and that is the design:

```clojure
(defservice sync-notes
  :trigger    {:every [15 :minutes]}     ; a FLOOR, never a promise
  :needs      #{:network :power}         ; the only portable constraints
  :budget     [25 :seconds]              ; must fit the iOS refresh window
  :resumable? true                       ; MUST checkpoint; may be killed mid-run
  :on-run     [:sync/tick])              ; an event vector, like everything else
```
`:budget` and `:resumable?` are the load-bearing fields: they force every service to be a *bounded, checkpointed step*, which is the only shape both platforms honour. The emitter generates a `Worker` + `WorkManager` enqueue on Android and a `BGAppRefreshTask` registration on iOS (registration emitted into the launch path, which the compiler owns).

**Not portable, must stay platform-specific:** foreground services and their `foregroundServiceType` (a user-visible notification + manifest policy), exact-alarm / user-visible scheduling, `BGProcessingTask` (idle+charging, no equivalent), expedited-work quota tuning, push-triggered wakeups, and Android 15 `onTimeout` handling.

## 4. Networking: delegate, don't port

Put the HTTP client on the platform. A C client (libcurl + a TLS stack) would be portable and would immediately lose: iOS **background `URLSession`** (out-of-process — the system continues transfers after the app is killed and relaunches it; a C client cannot replicate this at any price), ATS compliance, system proxy/VPN/Wi-Fi-assist, per-app HTTP/3, OS cert-pinning APIs, and Android's Network Security Config. It would also add a TLS stack to the binary and an OpenSSL CVE queue to the release process.

So: **`:http` is an effect whose handler is native** (URLSession / OkHttp). The core describes the request as data and receives the response as an event vector — which is exactly the shape already chosen for UI events, so it costs no new mechanism.

## 5. Migrations

The honest minimal story: **a monotonic integer `user_version`, forward-only, one `:up` string per version, applied inside a transaction at open.** No down-migrations (nobody can test them, and a downgraded app is not a supported state), no auto-diffing (silently destructive). Destructive changes use SQLite's documented 12-step table rebuild, written by hand. The compile-time check is that replaying every `:up` from empty must produce a schema all declared queries prepare against — that is the whole verification, and it runs in the gate.

## Proposed minimal form set (non-UI)

- `defdb` — a database handle: filename, pragmas (WAL, foreign_keys), the migration list.
- `defrepo` — named SQL queries (→ coeffects) and commands (→ effects), prepared and validated at compile time.
- `defevent` — pure `db -> db` (plus effect map out). Already implied by the UI decision.
- `deffx` / `defcofx` — the escape hatch: register an effect/coeffect implemented natively.
- `defservice` — bounded, resumable background work unit, as above.

Five forms. `:http`, `:file`, `:clock`, `:random` ship as built-in effects/coeffects, not new forms.

## Must remain platform-specific

HTTP transport (URLSession/OkHttp) and anything needing background transfer · push notifications · foreground services and `foregroundServiceType` · exact alarms · `BGProcessingTask` · permissions prompts · SAF / document-picker / Photos (core only ever sees an fd) · Keychain / Android Keystore · biometrics · widgets and app-extension data sharing · deep links and app lifecycle entry points.
