# s81 control — the hand-written target

These are **hand-written, idiomatic** SwiftUI and Jetpack Compose apps for the
same screen set (list + detail + form). They serve two purposes:

1. **The measurement control.** Emitted code is compared against these for
   binary size, cold start, frame times and lint/compile acceptance. A
   generated app that loses badly to its hand-written twin has failed.
2. **The emitter's target.** These are written the way we want emitted output
   to look. The DSL is then designed *backwards* from here — decide what good
   output is, then find the source form that produces it. Designing the DSL
   first and hoping the output is idiomatic is how generators end up producing
   goo.

## Shape — same on both platforms, matching the decided architecture

```
events (data) ──dispatch──►  Store  ──state──►  views
                              │
                    (control: plain Swift/Kotlin;
                     later: the C++ core via extern "C")
```

- **Events are data**, never closures — `.taskToggled(id)`, not `{ ... }`.
  This mirrors the DSL contract in `../PLAN.md`.
- **State flows one way**: `@Observable` on iOS, `StateFlow` on Android.
- **The Store is a seam.** In the control it is plain Swift/Kotlin. In the
  real system the same surface is backed by the C++ core through a flat C
  ABI — so the views never change when the core lands.

## Rules these files must obey (they are what the spike measures)

- **Zero `AnyView`.** SwiftUI diffs on static view type; erasure makes a
  subtree redraw wholesale.
- Conditionals are literal `if`/`else` **inside** the view builder, never a
  view value assigned to a variable.
- Every list has an **explicit stable key** (`ForEach(_, id:)`,
  `items(key =)`).
- Compose receives **primitives or `@Immutable` types only** — never a
  persistent collection, or every frame recomposes.
- `remember` only at composable top, never inside a varying branch.

## Scaling knob

Both apps read a row count so the spike can measure at **100 / 1k / 10k**
rows, and a nesting depth for the **10 / 50 / 200 / 800** node tree sizes.
