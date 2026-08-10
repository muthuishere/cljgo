/* s82 — minimal Clojure value + collection core in C, under BDWGC.
 *
 * Scope is the SPIKE's scope, not the runtime's: enough to measure whether a
 * C core can carry Clojure's data model on a phone. See PLAN.md.
 *
 * Value representation: a 16-byte tagged struct. Deliberately the SIMPLE
 * choice — simplicity before performance. NaN boxing (8 bytes) is the known
 * optimisation (jank measured a large win from it) and is exactly the kind of
 * thing this spike exists to price, not to assume.
 */
#ifndef CLJG_H
#define CLJG_H

#include <stdint.h>
#include <stdbool.h>
#include <stddef.h>

typedef enum {
    CLJG_NIL = 0,
    CLJG_BOOL,
    CLJG_INT,      /* int64 — overflow MUST throw, per the precedence rule */
    CLJG_FLOAT,
    CLJG_STRING,
    CLJG_KEYWORD,  /* interned: identity comparison is valid */
    CLJG_SYMBOL,   /* interned */
    CLJG_VECTOR,   /* 32-way persistent trie */
    CLJG_VECTOR_N, /* naive copying vector — the baseline to beat */
    CLJG_MAP,      /* array-map below the threshold, HAMT above */
    CLJG_ATOM
} cljg_tag;

typedef struct cljg_value {
    cljg_tag tag;
    union {
        int64_t i;
        double  d;
        bool    b;
        void   *p;
    } as;
} cljg_value;

/* ---- construction ---- */
extern const cljg_value CLJG_NIL_V;
cljg_value cljg_bool(bool b);
cljg_value cljg_int(int64_t i);
cljg_value cljg_float(double d);
cljg_value cljg_string(const char *s);
cljg_value cljg_keyword(const char *s);   /* interned */
cljg_value cljg_symbol(const char *s);    /* interned */

/* ---- predicates / access ---- */
bool     cljg_truthy(cljg_value v);       /* only nil and false are falsey */
bool     cljg_eq(cljg_value a, cljg_value b);
uint32_t cljg_hash(cljg_value v);
const char *cljg_name(cljg_value v);      /* keyword/symbol/string name */

/* ---- arithmetic (overflow throws — never wraps) ---- */
cljg_value cljg_add(cljg_value a, cljg_value b);

/* ---- vector: 32-way persistent trie ---- */
cljg_value cljg_vec_empty(void);
cljg_value cljg_vec_conj(cljg_value vec, cljg_value item);
cljg_value cljg_vec_nth(cljg_value vec, int64_t i);
cljg_value cljg_vec_assoc(cljg_value vec, int64_t i, cljg_value item);
int64_t    cljg_vec_count(cljg_value vec);

/* ---- vector: naive full-copy baseline (measured against the trie) ---- */
cljg_value cljg_vecn_empty(void);
cljg_value cljg_vecn_conj(cljg_value vec, cljg_value item);
cljg_value cljg_vecn_nth(cljg_value vec, int64_t i);
int64_t    cljg_vecn_count(cljg_value vec);

/* ---- map: array-map under CLJG_ARRAYMAP_MAX, HAMT above ---- */
#define CLJG_ARRAYMAP_MAX 8
cljg_value cljg_map_empty(void);
cljg_value cljg_map_assoc(cljg_value m, cljg_value k, cljg_value v);
cljg_value cljg_map_get(cljg_value m, cljg_value k, cljg_value missing);
int64_t    cljg_map_count(cljg_value m);

/* ---- atom ---- */
cljg_value cljg_atom(cljg_value init);
cljg_value cljg_deref(cljg_value a);
cljg_value cljg_reset(cljg_value a, cljg_value v);

/* ---- reduce (the hot path cljgo currently loses on vs Glojure) ---- */
typedef cljg_value (*cljg_rfn)(cljg_value acc, cljg_value item);
cljg_value cljg_vec_reduce(cljg_value vec, cljg_rfn f, cljg_value init);

/* ---- runtime init + heap introspection for the benchmark ---- */
void   cljg_init(void);
size_t cljg_heap_bytes(void);
void   cljg_collect(void);

#endif /* CLJG_H */
