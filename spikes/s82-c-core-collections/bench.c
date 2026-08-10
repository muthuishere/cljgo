/* s82 benchmark. Correctness first — a benchmark of wrong code is worthless.
 * Then time + bytes/op at 1K / 10K / 100K / 1M, per spike doctrine.
 */
#include "cljg.h"
#include <gc.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

static double now_ns(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (double)t.tv_sec * 1e9 + (double)t.tv_nsec;
}

static int failures = 0;
#define CHECK(cond, msg) do { \
    if (!(cond)) { printf("  FAIL: %s\n", msg); failures++; } \
} while (0)

/* --------------------------------------------------------------- self-test */

static cljg_value add_rf(cljg_value acc, cljg_value item) { return cljg_add(acc, item); }

static void self_test(void) {
    printf("== correctness ==\n");

    /* keywords intern: identity comparison must hold */
    CHECK(cljg_keyword("foo").as.p == cljg_keyword("foo").as.p, "keyword interning");
    CHECK(cljg_keyword("foo").as.p != cljg_keyword("bar").as.p, "distinct keywords");
    CHECK(cljg_eq(cljg_keyword("a"), cljg_keyword("a")), "keyword =");

    /* nil punning: only nil and false are falsey */
    CHECK(!cljg_truthy(CLJG_NIL_V), "nil is falsey");
    CHECK(!cljg_truthy(cljg_bool(false)), "false is falsey");
    CHECK(cljg_truthy(cljg_int(0)), "0 is TRUTHY in Clojure");
    CHECK(cljg_truthy(cljg_string("")), "empty string is truthy");

    /* vector: trie correctness across the 32-boundary and several levels */
    cljg_value v = cljg_vec_empty();
    for (int64_t i = 0; i < 5000; i++) v = cljg_vec_conj(v, cljg_int(i));
    CHECK(cljg_vec_count(v) == 5000, "vector count");
    int ok = 1;
    for (int64_t i = 0; i < 5000; i++)
        if (cljg_vec_nth(v, i).as.i != i) { ok = 0; break; }
    CHECK(ok, "vector nth across trie levels");

    cljg_value v2 = cljg_vec_assoc(v, 100, cljg_int(-1));
    CHECK(cljg_vec_nth(v2, 100).as.i == -1, "vector assoc");
    CHECK(cljg_vec_nth(v, 100).as.i == 100, "vector assoc is PERSISTENT (original intact)");

    /* reduce */
    cljg_value sum = cljg_vec_reduce(v, add_rf, cljg_int(0));
    CHECK(sum.as.i == (4999LL * 5000LL) / 2, "reduce sum");

    /* naive vector agrees with the trie */
    cljg_value n = cljg_vecn_empty();
    for (int64_t i = 0; i < 200; i++) n = cljg_vecn_conj(n, cljg_int(i));
    CHECK(cljg_vecn_count(n) == 200, "naive vector count");
    CHECK(cljg_vecn_nth(n, 199).as.i == 199, "naive vector nth");

    /* map: array-map -> HAMT promotion must be invisible */
    cljg_value m = cljg_map_empty();
    for (int64_t i = 0; i < 2000; i++)
        m = cljg_map_assoc(m, cljg_int(i), cljg_int(i * 2));
    CHECK(cljg_map_count(m) == 2000, "map count after promotion");
    ok = 1;
    for (int64_t i = 0; i < 2000; i++)
        if (cljg_map_get(m, cljg_int(i), CLJG_NIL_V).as.i != i * 2) { ok = 0; break; }
    CHECK(ok, "map get across array-map/HAMT promotion");
    CHECK(cljg_map_get(m, cljg_int(999999), cljg_keyword("missing")).tag == CLJG_KEYWORD,
          "map get missing returns default");

    /* replace must not change count */
    cljg_value m2 = cljg_map_assoc(m, cljg_int(5), cljg_int(42));
    CHECK(cljg_map_count(m2) == 2000, "replace does not grow count");
    CHECK(cljg_map_get(m2, cljg_int(5), CLJG_NIL_V).as.i == 42, "replace value");
    CHECK(cljg_map_get(m, cljg_int(5), CLJG_NIL_V).as.i == 10, "map assoc is PERSISTENT");

    /* keyword-keyed map — the shape a real app uses */
    cljg_value km = cljg_map_empty();
    km = cljg_map_assoc(km, cljg_keyword("id"), cljg_int(7));
    km = cljg_map_assoc(km, cljg_keyword("title"), cljg_string("Task 7"));
    CHECK(cljg_map_get(km, cljg_keyword("id"), CLJG_NIL_V).as.i == 7, "keyword-keyed get");

    /* atom */
    cljg_value a = cljg_atom(cljg_int(1));
    cljg_reset(a, cljg_int(2));
    CHECK(cljg_deref(a).as.i == 2, "atom deref after reset");

    printf("  %s\n", failures ? "CORRECTNESS FAILED" : "all correctness checks passed");
}

/* ------------------------------------------------------------- benchmarks */

static const int64_t SIZES[] = { 1000, 10000, 100000, 1000000 };
#define NSIZES 4

typedef struct { double ns_per_op; double bytes_per_op; } result;

static result measure(void (*fn)(int64_t), int64_t n) {
    GC_gcollect();
    size_t b0 = GC_get_total_bytes();
    double t0 = now_ns();
    fn(n);
    double t1 = now_ns();
    size_t b1 = GC_get_total_bytes();
    result r;
    r.ns_per_op = (t1 - t0) / (double)n;
    r.bytes_per_op = (double)(b1 - b0) / (double)n;
    return r;
}

static void bench_vec_conj(int64_t n) {
    cljg_value v = cljg_vec_empty();
    for (int64_t i = 0; i < n; i++) v = cljg_vec_conj(v, cljg_int(i));
    if (cljg_vec_count(v) != n) abort();
}

static void bench_vecn_conj(int64_t n) {
    cljg_value v = cljg_vecn_empty();
    for (int64_t i = 0; i < n; i++) v = cljg_vecn_conj(v, cljg_int(i));
    if (cljg_vecn_count(v) != n) abort();
}

static cljg_value g_vec;      /* prebuilt for read benchmarks */
static cljg_value g_map;

static void bench_vec_nth(int64_t n) {
    int64_t acc = 0;
    for (int64_t i = 0; i < n; i++) acc += cljg_vec_nth(g_vec, i).as.i;
    if (acc < 0) abort();
}

static void bench_vec_reduce(int64_t n) {
    cljg_value s = cljg_vec_reduce(g_vec, add_rf, cljg_int(0));
    if (s.as.i < 0) abort();
    (void)n;
}

static void bench_map_assoc(int64_t n) {
    cljg_value m = cljg_map_empty();
    for (int64_t i = 0; i < n; i++) m = cljg_map_assoc(m, cljg_int(i), cljg_int(i));
    if (cljg_map_count(m) != n) abort();
}

static void bench_map_get(int64_t n) {
    int64_t acc = 0;
    for (int64_t i = 0; i < n; i++) acc += cljg_map_get(g_map, cljg_int(i), CLJG_NIL_V).as.i;
    if (acc < 0) abort();
}

static void row(const char *name, int64_t n, result r) {
    printf("  %-16s %9lld  %10.1f  %12.1f\n", name, (long long)n, r.ns_per_op, r.bytes_per_op);
}

int main(void) {
    cljg_init();
    /* CLJG_INCREMENTAL=1 turns on Boehm's incremental/generational mode. The
     * first run showed an ~18 ms full-GC pause, which is >2x the 8.3 ms budget
     * at 120 Hz — so whether incremental mode fixes it is THE question this
     * spike exists to answer. */
    const char *inc = getenv("CLJG_INCREMENTAL");
    if (inc && inc[0] == '1') { GC_enable_incremental(); printf("[incremental GC ON]\n"); }
    else                        printf("[incremental GC off]\n");

    /* CLJG_GC_ONLY=<n>: isolated GC measurement in a FRESH process.
     * Measuring GC after the other benchmarks is contaminated — their garbage
     * leaves a ~150 MB heap, and a forced full collect must sweep all of it,
     * so the pause tracked heap size rather than live set (14 ms at live=1000).
     * That was a benchmark artifact and would have been a false alarm. */
    const char *gconly = getenv("CLJG_GC_ONLY");
    if (gconly) {
        int64_t n = atoll(gconly);
        cljg_value v = cljg_vec_empty();
        for (int64_t i = 0; i < n; i++) v = cljg_vec_conj(v, cljg_int(i));
        double worst = 0, first = 0;
        for (int k = 0; k < 5; k++) {
            double p0 = now_ns(); GC_gcollect(); double p1 = now_ns();
            double ms = (p1 - p0) / 1e6;
            if (k == 0) first = ms;
            if (ms > worst) worst = ms;
        }
        printf("live=%-9lld  first %6.2f ms  worst %6.2f ms  heap %7.2f MB  rss-proxy %7.2f MB\n",
               (long long)n, first, worst,
               (double)GC_get_heap_size() / (1024.0 * 1024.0),
               (double)GC_get_memory_use() / (1024.0 * 1024.0));
        if (cljg_vec_count(v) != n) abort();   /* keep v live across the GCs */
        return 0;
    }

    self_test();
    if (failures) { printf("\nAborting: correctness must pass first.\n"); return 1; }

    printf("\n== scaling: ns/op and B/op ==\n");
    printf("  %-16s %9s  %10s  %12s\n", "op", "N", "ns/op", "B/op");

    for (int s = 0; s < NSIZES; s++) row("vec-conj(trie)", SIZES[s], measure(bench_vec_conj, SIZES[s]));
    printf("\n");
    /* naive vector is O(n) per conj -> O(n^2) total; capped so the run ends */
    for (int s = 0; s < 3; s++)    row("vec-conj(naive)", SIZES[s], measure(bench_vecn_conj, SIZES[s]));
    printf("  %-16s %9s  %10s  %12s\n", "vec-conj(naive)", "1000000", "SKIPPED", "quadratic");
    printf("\n");

    for (int s = 0; s < NSIZES; s++) {
        g_vec = cljg_vec_empty();
        for (int64_t i = 0; i < SIZES[s]; i++) g_vec = cljg_vec_conj(g_vec, cljg_int(i));
        row("vec-nth", SIZES[s], measure(bench_vec_nth, SIZES[s]));
    }
    printf("\n");
    for (int s = 0; s < NSIZES; s++) {
        g_vec = cljg_vec_empty();
        for (int64_t i = 0; i < SIZES[s]; i++) g_vec = cljg_vec_conj(g_vec, cljg_int(i));
        result r = measure(bench_vec_reduce, SIZES[s]);
        /* reduce touches N elements in one call; normalise per element */
        r.ns_per_op *= 1.0; row("vec-reduce/elem", SIZES[s], r);
    }
    printf("\n");
    for (int s = 0; s < NSIZES; s++) row("map-assoc", SIZES[s], measure(bench_map_assoc, SIZES[s]));
    printf("\n");
    for (int s = 0; s < NSIZES; s++) {
        g_map = cljg_map_empty();
        for (int64_t i = 0; i < SIZES[s]; i++) g_map = cljg_map_assoc(g_map, cljg_int(i), cljg_int(i));
        row("map-get", SIZES[s], measure(bench_map_get, SIZES[s]));
    }

    /* ---- GC pause: the number that decides C-core viability on a phone ---- */
    printf("\n== GC (CONTAMINATED — do not quote) ==\n");
    printf("  These run after the benchmarks above, so ~150 MB of their garbage\n");
    printf("  is still in the heap and a forced full collect must sweep all of\n");
    printf("  it. The pause below tracks HEAP SIZE, not live set (14 ms even at\n");
    printf("  live=1000). Quote the isolated numbers instead:\n");
    printf("      CLJG_GC_ONLY=<n> ./bench      (fresh process, one size)\n");
    for (int s = 0; s < NSIZES; s++) {
        g_vec = cljg_vec_empty();
        for (int64_t i = 0; i < SIZES[s]; i++) g_vec = cljg_vec_conj(g_vec, cljg_int(i));
        /* three collections; report the worst, since one bad pause is one
         * visible hitch — a mean would hide exactly what we care about */
        double worst = 0;
        for (int k = 0; k < 3; k++) {
            double p0 = now_ns(); GC_gcollect(); double p1 = now_ns();
            double ms = (p1 - p0) / 1e6;
            if (ms > worst) worst = ms;
        }
        printf("  live=%9lld  worst full-GC pause %7.2f ms   heap %7.2f MB\n",
               (long long)SIZES[s], worst,
               (double)GC_get_heap_size() / (1024.0 * 1024.0));
    }

    printf("\nEXCLUDES: host macOS arm64 only (NOT a device number); single-threaded;\n");
    printf("no emitted core/*.clj layer; no FFI boundary; no UI.\n");
    return 0;
}
