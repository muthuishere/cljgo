// s81 scaling benchmark: what does emission COST, and how does that cost grow?
//
// Spike doctrine: one data point is an anecdote. Every measurement here runs at
// four sizes so the result is a growth statement, not a number, and every leg
// reports B/op alongside ns/op — allocation is what decides whether this work
// can sit on a hot path (a `cljgo watch` loop regenerating on every keystroke)
// rather than only in a batch build.
//
// EXCLUDED, deliberately, and the exclusion is the headline: this measures the
// emitter ONLY — reader through validation through both printers, all in
// memory. It excludes file I/O, and it excludes `swiftc` and `gradle`, which
// are the dominant cost of the real pipeline by orders of magnitude. These are
// therefore a FLOOR on regeneration latency, never a budget for it.
package main

import (
	"fmt"
	"strings"
	"testing"
)

// benchSizes are the node counts requested. The generator cannot hit them
// exactly (it emits whole views of whole groups), so every result reports the
// ACTUAL node count it built — a nominal size that does not match the tree is
// how a scaling table quietly becomes a false claim.
var benchSizes = []int{10, 50, 200, 800}

// ---------------------------------------------------------------- generator

// genDSL builds a DSL program of approximately `target` UI nodes, using the
// same constructs the real tasks.cljg uses — props, a value-position `if`, an
// event with a payload, ordered modifiers, a scoped `:weight`, a keyed `for`,
// and a typed component call. A generator that emitted only `[:text]` would
// measure a strawman, not the emitter.
//
// Shape: N row views of 4 groups each (group = hstack + icon + spacer + text),
// plus one screen view that lists the first row view through a keyed `for`.
func genDSL(target int) (src string, nodes int) {
	const nodesPerGroup = 4 // hstack, icon, spacer, text
	const groupsPerView = 4

	totalGroups := (target + nodesPerGroup - 1) / nodesPerGroup
	if totalGroups < 1 {
		totalGroups = 1
	}

	var b strings.Builder
	b.WriteString("(ns bench.gen)\n\n")
	b.WriteString("(defevent :row/tapped [db {:keys [id]}] db)\n")
	b.WriteString("(defevent :draft/changed [db {:keys [text]}] db)\n\n")

	group := func(b *strings.Builder) {
		b.WriteString(`   [:hstack {:on-tap [:row/tapped {:id id}]
             :modifiers [[:fill-max-width] [:padding {:h 16 :v 8}]]}
    [:icon {:name (if done :check-circle-fill :circle)}]
    [:spacer]
    [:text {:value title :modifiers [[:weight 1]]}]]
`)
	}

	nView := 0
	for remaining := totalGroups; remaining > 0; nView++ {
		g := groupsPerView
		if remaining < g {
			g = remaining
		}
		remaining -= g

		fmt.Fprintf(&b, "(defui row-%d\n", nView)
		b.WriteString("  {:props {:id :long, :title :string, :done :bool}}\n")
		b.WriteString("  [:vstack {:modifiers [[:fill-max-width]]}\n")
		for i := 0; i < g; i++ {
			group(&b)
		}
		b.WriteString("  ])\n\n")

		nodes += 1 + g*nodesPerGroup // the vstack, plus its groups
	}

	// One screen view, at every size, so the list/keyed-for/component-call path
	// is never absent from the measurement.
	b.WriteString(`(defui screen-0
  {:props {:rows [:vec-of :row], :draft :string}}
  [:screen {:title "Bench"}
   [:list
    (for [r rows]
      ^{:key (:id r)} [row-0 r])]])
`)
	nodes += 3 // screen, list, the component call inside the for

	return b.String(), nodes
}

// countViews is the cheap cross-check that the generator built what it claimed.
func countViews(src string) int { return strings.Count(src, "(defui ") }

// TestGenDSLIsValid guards the benchmark itself: a generator that produces a
// program the validator REJECTS would benchmark the error path and report
// cheerful, meaningless numbers. Assert it validates at every size before
// trusting any timing.
func TestGenDSLIsValid(t *testing.T) {
	for _, n := range benchSizes {
		src, nodes := genDSL(n)
		prog, ds := Analyze(src)
		if len(ds) > 0 {
			t.Fatalf("generated program for target %d (actual %d nodes) failed validation: %v", n, nodes, ds[0])
		}
		if got := len(prog.Views); got != countViews(src) {
			t.Fatalf("target %d: analyzed %d views, source declares %d", n, got, countViews(src))
		}
		// Emission must produce something on both legs, or a benchmark of an
		// empty string would look impressively fast.
		if s := EmitSwift(prog); len(s) < 100 {
			t.Fatalf("target %d: swift output implausibly short (%d bytes)", n, len(s))
		}
		if k := EmitKotlin(prog, "dev.cljgo.bench"); len(k) < 100 {
			t.Fatalf("target %d: kotlin output implausibly short (%d bytes)", n, len(k))
		}
	}
}

// TestReportSizes prints the actual tree size behind each nominal size, so the
// RESULTS table can quote real node counts rather than the targets.
func TestReportSizes(t *testing.T) {
	for _, n := range benchSizes {
		src, nodes := genDSL(n)
		prog, _ := Analyze(src)
		t.Logf("target=%-4d actual-nodes=%-4d views=%-3d dsl-bytes=%-6d swift-bytes=%-6d kotlin-bytes=%d",
			n, nodes, len(prog.Views), len(src),
			len(EmitSwift(prog)), len(EmitKotlin(prog, "dev.cljgo.bench")))
	}
}

// ---------------------------------------------------------------- benchmarks

// The three legs are measured separately because they answer different
// questions. Analyze is read+validate and is the leg a REPL/watch loop pays on
// every keystroke; the two printers are what a build pays per target.

func BenchmarkAnalyze(b *testing.B) {
	for _, n := range benchSizes {
		src, nodes := genDSL(n)
		b.Run(fmt.Sprintf("nodes=%d", nodes), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(src)))
			for i := 0; i < b.N; i++ {
				prog, ds := Analyze(src)
				if len(ds) > 0 || prog == nil {
					b.Fatal("validation failed inside the benchmark")
				}
			}
		})
	}
}

func BenchmarkEmitSwift(b *testing.B) {
	for _, n := range benchSizes {
		src, nodes := genDSL(n)
		prog, ds := Analyze(src)
		if len(ds) > 0 {
			b.Fatal(ds[0])
		}
		b.Run(fmt.Sprintf("nodes=%d", nodes), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if len(EmitSwift(prog)) == 0 {
					b.Fatal("empty output")
				}
			}
		})
	}
}

func BenchmarkEmitKotlin(b *testing.B) {
	for _, n := range benchSizes {
		src, nodes := genDSL(n)
		prog, ds := Analyze(src)
		if len(ds) > 0 {
			b.Fatal(ds[0])
		}
		b.Run(fmt.Sprintf("nodes=%d", nodes), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if len(EmitKotlin(prog, "dev.cljgo.bench")) == 0 {
					b.Fatal("empty output")
				}
			}
		})
	}
}

// BenchmarkEndToEnd is the number a user would feel on a regeneration: source
// text in, both platforms' source text out. It is NOT the sum of the legs
// above — running it as one path is the only way to catch work that only
// appears when they are composed.
func BenchmarkEndToEnd(b *testing.B) {
	for _, n := range benchSizes {
		src, nodes := genDSL(n)
		b.Run(fmt.Sprintf("nodes=%d", nodes), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(src)))
			for i := 0; i < b.N; i++ {
				prog, ds := Analyze(src)
				if len(ds) > 0 {
					b.Fatal(ds[0])
				}
				_ = EmitSwift(prog)
				_ = EmitKotlin(prog, "dev.cljgo.bench")
			}
		})
	}
}
