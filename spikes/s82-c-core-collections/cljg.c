/* s82 — see cljg.h. All allocation goes through BDWGC. */
#include "cljg.h"
#include <gc.h>
#include <string.h>
#include <stdio.h>
#include <stdlib.h>

#define ALLOC(n)   GC_MALLOC(n)
#define ALLOC_A(n) GC_MALLOC_ATOMIC(n) /* pointer-free: strings, leaf bytes */

const cljg_value CLJG_NIL_V = { CLJG_NIL, { .i = 0 } };

void cljg_init(void) { GC_INIT(); }
size_t cljg_heap_bytes(void) { return GC_get_heap_size(); }
void cljg_collect(void) { GC_gcollect(); }

static void die(const char *msg) { fprintf(stderr, "cljg: %s\n", msg); abort(); }

/* ------------------------------------------------------------------ values */

cljg_value cljg_bool(bool b)   { cljg_value v = { CLJG_BOOL,  { .b = b } }; return v; }
cljg_value cljg_int(int64_t i) { cljg_value v = { CLJG_INT,   { .i = i } }; return v; }
cljg_value cljg_float(double d){ cljg_value v = { CLJG_FLOAT, { .d = d } }; return v; }

typedef struct { uint32_t hash; uint32_t len; char s[]; } cljg_str;

static cljg_str *str_new(const char *s) {
    size_t n = strlen(s);
    cljg_str *r = ALLOC_A(sizeof(cljg_str) + n + 1);
    memcpy(r->s, s, n + 1);
    r->len = (uint32_t)n;
    /* FNV-1a */
    uint32_t h = 2166136261u;
    for (size_t i = 0; i < n; i++) { h ^= (unsigned char)s[i]; h *= 16777619u; }
    r->hash = h;
    return r;
}

cljg_value cljg_string(const char *s) {
    cljg_value v = { CLJG_STRING, { .p = str_new(s) } };
    return v;
}

const char *cljg_name(cljg_value v) {
    switch (v.tag) {
    case CLJG_STRING: case CLJG_KEYWORD: case CLJG_SYMBOL:
        return ((cljg_str *)v.as.p)->s;
    default: return NULL;
    }
}

/* --------------------------------------------------------- keyword interning
 * Keywords are interned so identity comparison is valid — that is what makes
 * keyword-keyed maps fast, and it is why a Squint-style keyword-as-string
 * would be a semantic change, not an absence.
 */
#define INTERN_CAP 4096
static cljg_str *intern_kw[INTERN_CAP];
static cljg_str *intern_sym[INTERN_CAP];

static cljg_str *intern(cljg_str **table, const char *s) {
    cljg_str *probe = str_new(s);
    uint32_t i = probe->hash & (INTERN_CAP - 1);
    for (uint32_t n = 0; n < INTERN_CAP; n++) {
        uint32_t j = (i + n) & (INTERN_CAP - 1);
        if (!table[j]) { table[j] = probe; return probe; }
        if (table[j]->hash == probe->hash && strcmp(table[j]->s, s) == 0) return table[j];
    }
    die("intern table full");
    return NULL;
}

cljg_value cljg_keyword(const char *s) {
    cljg_value v = { CLJG_KEYWORD, { .p = intern(intern_kw, s) } };
    return v;
}
cljg_value cljg_symbol(const char *s) {
    cljg_value v = { CLJG_SYMBOL, { .p = intern(intern_sym, s) } };
    return v;
}

/* --------------------------------------------------------- equality + hash */

bool cljg_truthy(cljg_value v) {
    return !(v.tag == CLJG_NIL || (v.tag == CLJG_BOOL && !v.as.b));
}

bool cljg_eq(cljg_value a, cljg_value b) {
    if (a.tag != b.tag) return false;
    switch (a.tag) {
    case CLJG_NIL:                       return true;
    case CLJG_BOOL:                      return a.as.b == b.as.b;
    case CLJG_INT:                       return a.as.i == b.as.i;
    case CLJG_FLOAT:                     return a.as.d == b.as.d;
    case CLJG_KEYWORD: case CLJG_SYMBOL: return a.as.p == b.as.p; /* interned */
    case CLJG_STRING:                    return strcmp(cljg_name(a), cljg_name(b)) == 0;
    default:                             return a.as.p == b.as.p;
    }
}

uint32_t cljg_hash(cljg_value v) {
    switch (v.tag) {
    case CLJG_NIL:   return 0;
    case CLJG_BOOL:  return v.as.b ? 1231 : 1237;
    case CLJG_INT:   return (uint32_t)(v.as.i ^ (v.as.i >> 32));
    case CLJG_FLOAT: { uint64_t b; memcpy(&b, &v.as.d, 8); return (uint32_t)(b ^ (b >> 32)); }
    case CLJG_STRING: case CLJG_KEYWORD: case CLJG_SYMBOL:
        return ((cljg_str *)v.as.p)->hash;
    default: return (uint32_t)(uintptr_t)v.as.p;
    }
}

/* ------------------------------------------------------------- arithmetic */

cljg_value cljg_add(cljg_value a, cljg_value b) {
    if (a.tag == CLJG_INT && b.tag == CLJG_INT) {
        int64_t r;
        /* Clojure's + throws on overflow. Wrapping would be a SEMANTIC change
         * and is forbidden by the precedence principle — this is the one place
         * a "minimal" runtime quietly becomes a different language. */
        if (__builtin_add_overflow(a.as.i, b.as.i, &r)) die("integer overflow");
        return cljg_int(r);
    }
    double x = (a.tag == CLJG_INT) ? (double)a.as.i : a.as.d;
    double y = (b.tag == CLJG_INT) ? (double)b.as.i : b.as.d;
    return cljg_float(x + y);
}

/* ------------------------------------------- persistent vector: 32-way trie
 * Clojure's PersistentVector shape: a trie of 32-wide nodes plus a tail.
 */
#define BITS  5
#define WIDTH (1 << BITS)      /* 32 */
#define MASK  (WIDTH - 1)

typedef struct vnode { struct vnode *child[WIDTH]; } vnode;

typedef struct {
    int64_t     count;
    int32_t     shift;         /* bits to shift for the root level */
    vnode      *root;
    cljg_value *tail;          /* up to WIDTH values */
    int32_t     tail_len;
} pvec;

static vnode *vnode_new(void) { return ALLOC(sizeof(vnode)); }

static vnode *vnode_clone(vnode *n) {
    vnode *r = vnode_new();
    if (n) memcpy(r->child, n->child, sizeof(r->child));
    return r;
}

cljg_value cljg_vec_empty(void) {
    pvec *v = ALLOC(sizeof(pvec));
    v->count = 0; v->shift = BITS; v->root = NULL;
    v->tail = ALLOC(sizeof(cljg_value) * WIDTH); v->tail_len = 0;
    cljg_value r = { CLJG_VECTOR, { .p = v } };
    return r;
}

static int64_t tail_off(pvec *v) { return v->count - v->tail_len; }

/* push the full tail into the trie, growing the root if needed */
static vnode *push_tail(pvec *v, int32_t level, vnode *parent, cljg_value *tail) {
    int32_t sub = (int32_t)(((v->count - 1) >> level) & MASK);
    vnode *ret = vnode_clone(parent);
    if (level == BITS) {
        cljg_value *leaf = ALLOC(sizeof(cljg_value) * WIDTH);
        memcpy(leaf, tail, sizeof(cljg_value) * WIDTH);
        ret->child[sub] = (vnode *)leaf;
    } else {
        vnode *child = parent ? parent->child[sub] : NULL;
        ret->child[sub] = push_tail(v, level - BITS, child, tail);
    }
    return ret;
}

cljg_value cljg_vec_conj(cljg_value vec, cljg_value item) {
    pvec *v = vec.as.p;
    pvec *n = ALLOC(sizeof(pvec));
    if (v->tail_len < WIDTH) {                 /* room in tail: copy tail only */
        *n = *v;
        n->tail = ALLOC(sizeof(cljg_value) * WIDTH);
        memcpy(n->tail, v->tail, sizeof(cljg_value) * v->tail_len);
        n->tail[v->tail_len] = item;
        n->tail_len = v->tail_len + 1;
        n->count = v->count + 1;
    } else {                                   /* tail full: push into trie */
        *n = *v;
        int64_t cnt = v->count;
        vnode *newroot;
        int32_t newshift = v->shift;
        if ((cnt >> BITS) > (1LL << v->shift)) {   /* root overflow */
            newroot = vnode_new();
            newroot->child[0] = v->root;
            cljg_value *leaf = ALLOC(sizeof(cljg_value) * WIDTH);
            memcpy(leaf, v->tail, sizeof(cljg_value) * WIDTH);
            /* Clojure's newPath(shift, tailnode): wrap the leaf in shift/BITS
             * levels. `l > 0`, not `l > BITS` — one fewer level leaves a leaf
             * where a node is expected and nth walks into it. */
            vnode *path = (vnode *)leaf;
            for (int32_t l = v->shift; l > 0; l -= BITS) {
                vnode *p = vnode_new(); p->child[0] = path; path = p;
            }
            newroot->child[1] = path;
            newshift = v->shift + BITS;
        } else {
            newroot = push_tail(v, v->shift, v->root, v->tail);
        }
        n->root = newroot; n->shift = newshift;
        n->tail = ALLOC(sizeof(cljg_value) * WIDTH);
        n->tail[0] = item; n->tail_len = 1;
        n->count = cnt + 1;
    }
    cljg_value r = { CLJG_VECTOR, { .p = n } };
    return r;
}

static cljg_value *leaf_for(pvec *v, int64_t i) {
    if (i >= tail_off(v)) return v->tail;
    vnode *node = v->root;
    for (int32_t level = v->shift; level > 0; level -= BITS)
        node = node->child[(i >> level) & MASK];
    return (cljg_value *)node;
}

cljg_value cljg_vec_nth(cljg_value vec, int64_t i) {
    pvec *v = vec.as.p;
    if (i < 0 || i >= v->count) die("index out of bounds");
    return leaf_for(v, i)[i & MASK];
}

int64_t cljg_vec_count(cljg_value vec) { return ((pvec *)vec.as.p)->count; }

static vnode *assoc_node(int32_t level, vnode *node, int64_t i, cljg_value val) {
    if (level == 0) {                 /* leaf: a cljg_value[WIDTH], not a vnode */
        cljg_value *leaf = ALLOC(sizeof(cljg_value) * WIDTH);
        memcpy(leaf, node, sizeof(cljg_value) * WIDTH);
        leaf[i & MASK] = val;
        return (vnode *)leaf;
    }
    /* clone AFTER the leaf case — cloning first allocated a node we discard,
     * which would have shown up as phantom B/op in the measurement. */
    vnode *ret = vnode_clone(node);
    int32_t sub = (int32_t)((i >> level) & MASK);
    ret->child[sub] = assoc_node(level - BITS, node->child[sub], i, val);
    return ret;
}

cljg_value cljg_vec_assoc(cljg_value vec, int64_t i, cljg_value item) {
    pvec *v = vec.as.p;
    if (i < 0 || i > v->count) die("index out of bounds");
    if (i == v->count) return cljg_vec_conj(vec, item);
    pvec *n = ALLOC(sizeof(pvec));
    *n = *v;
    if (i >= tail_off(v)) {
        n->tail = ALLOC(sizeof(cljg_value) * WIDTH);
        memcpy(n->tail, v->tail, sizeof(cljg_value) * v->tail_len);
        n->tail[i & MASK] = item;
    } else {
        n->root = assoc_node(v->shift, v->root, i, item);
    }
    cljg_value r = { CLJG_VECTOR, { .p = n } };
    return r;
}

cljg_value cljg_vec_reduce(cljg_value vec, cljg_rfn f, cljg_value init) {
    pvec *v = vec.as.p;
    cljg_value acc = init;
    /* walk leaf arrays directly — this is the shape `reduce` needs to be fast;
     * cljgo's Go path currently loses ~21x per element to Glojure here. */
    for (int64_t i = 0; i < v->count; ) {
        cljg_value *leaf = leaf_for(v, i);
        int64_t base = i & ~(int64_t)MASK;
        int64_t end  = base + WIDTH;
        if (end > v->count) end = v->count;
        for (int64_t j = i; j < end; j++) acc = f(acc, leaf[j & MASK]);
        i = end;
    }
    return acc;
}

/* --------------------------------- naive copying vector: the baseline arm */

typedef struct { int64_t count; cljg_value *items; } nvec;

cljg_value cljg_vecn_empty(void) {
    nvec *v = ALLOC(sizeof(nvec));
    v->count = 0; v->items = NULL;
    cljg_value r = { CLJG_VECTOR_N, { .p = v } };
    return r;
}

cljg_value cljg_vecn_conj(cljg_value vec, cljg_value item) {
    nvec *v = vec.as.p;
    nvec *n = ALLOC(sizeof(nvec));
    n->count = v->count + 1;
    n->items = ALLOC(sizeof(cljg_value) * n->count);   /* full copy, every time */
    if (v->count) memcpy(n->items, v->items, sizeof(cljg_value) * v->count);
    n->items[v->count] = item;
    cljg_value r = { CLJG_VECTOR_N, { .p = n } };
    return r;
}

cljg_value cljg_vecn_nth(cljg_value vec, int64_t i) {
    nvec *v = vec.as.p;
    if (i < 0 || i >= v->count) die("index out of bounds");
    return v->items[i];
}
int64_t cljg_vecn_count(cljg_value vec) { return ((nvec *)vec.as.p)->count; }

/* ------------------------------------------------ map: array-map then HAMT */

typedef struct {
    int32_t     n;                       /* entries */
    cljg_value  kv[2 * CLJG_ARRAYMAP_MAX];
} amap;

typedef struct hnode {
    uint32_t bitmap;                     /* which of 32 slots are present */
    /* entries[]: for each set bit either (key,val) pair or a child node */
    struct { bool is_node; cljg_value k, v; struct hnode *node; } e[];
} hnode;

typedef struct { int64_t count; bool is_hamt; void *impl; } pmap;

cljg_value cljg_map_empty(void) {
    pmap *m = ALLOC(sizeof(pmap));
    amap *a = ALLOC(sizeof(amap));
    a->n = 0;
    m->count = 0; m->is_hamt = false; m->impl = a;
    cljg_value r = { CLJG_MAP, { .p = m } };
    return r;
}

static int amap_find(amap *a, cljg_value k) {
    for (int i = 0; i < a->n; i++) if (cljg_eq(a->kv[2 * i], k)) return i;
    return -1;
}

static int hnode_idx(uint32_t bitmap, uint32_t bit) {
    return __builtin_popcount(bitmap & (bit - 1));
}

static hnode *hnode_new(int n) {
    hnode *h = ALLOC(sizeof(hnode) + (size_t)n * sizeof(((hnode *)0)->e[0]));
    h->bitmap = 0;
    return h;
}

static hnode *hnode_assoc(hnode *h, uint32_t hash, int shift,
                          cljg_value k, cljg_value v, bool *added) {
    uint32_t bit = 1u << ((hash >> shift) & MASK);
    int n = h ? __builtin_popcount(h->bitmap) : 0;
    int idx = h ? hnode_idx(h->bitmap, bit) : 0;

    if (h && (h->bitmap & bit)) {
        hnode *r = hnode_new(n);
        r->bitmap = h->bitmap;
        memcpy(r->e, h->e, (size_t)n * sizeof(h->e[0]));
        if (r->e[idx].is_node) {
            r->e[idx].node = hnode_assoc(r->e[idx].node, hash, shift + BITS, k, v, added);
        } else if (cljg_eq(r->e[idx].k, k)) {
            r->e[idx].v = v;                       /* replace */
        } else {                                   /* collision: split deeper */
            cljg_value ek = r->e[idx].k, ev = r->e[idx].v;
            hnode *sub = NULL;
            bool ignored = false;
            sub = hnode_assoc(sub, cljg_hash(ek), shift + BITS, ek, ev, &ignored);
            sub = hnode_assoc(sub, hash, shift + BITS, k, v, added);
            r->e[idx].is_node = true; r->e[idx].node = sub;
        }
        return r;
    }
    /* absent: insert */
    hnode *r = hnode_new(n + 1);
    r->bitmap = (h ? h->bitmap : 0) | bit;
    if (h && idx > 0) memcpy(r->e, h->e, (size_t)idx * sizeof(h->e[0]));
    if (h && n - idx > 0)
        memcpy(&r->e[idx + 1], &h->e[idx], (size_t)(n - idx) * sizeof(h->e[0]));
    r->e[idx].is_node = false; r->e[idx].k = k; r->e[idx].v = v; r->e[idx].node = NULL;
    *added = true;
    return r;
}

static bool hnode_get(hnode *h, uint32_t hash, int shift, cljg_value k, cljg_value *out) {
    if (!h) return false;
    uint32_t bit = 1u << ((hash >> shift) & MASK);
    if (!(h->bitmap & bit)) return false;
    int idx = hnode_idx(h->bitmap, bit);
    if (h->e[idx].is_node) return hnode_get(h->e[idx].node, hash, shift + BITS, k, out);
    if (cljg_eq(h->e[idx].k, k)) { *out = h->e[idx].v; return true; }
    return false;
}

cljg_value cljg_map_assoc(cljg_value mv, cljg_value k, cljg_value v) {
    pmap *m = mv.as.p;
    pmap *n = ALLOC(sizeof(pmap));

    if (!m->is_hamt) {
        amap *a = m->impl;
        int at = amap_find(a, k);
        if (at >= 0) {                              /* replace in place (copy) */
            amap *b = ALLOC(sizeof(amap)); *b = *a; b->kv[2 * at + 1] = v;
            n->count = m->count; n->is_hamt = false; n->impl = b;
            cljg_value r = { CLJG_MAP, { .p = n } }; return r;
        }
        if (a->n < CLJG_ARRAYMAP_MAX) {             /* grow array-map */
            amap *b = ALLOC(sizeof(amap)); *b = *a;
            b->kv[2 * b->n] = k; b->kv[2 * b->n + 1] = v; b->n++;
            n->count = m->count + 1; n->is_hamt = false; n->impl = b;
            cljg_value r = { CLJG_MAP, { .p = n } }; return r;
        }
        /* promote array-map -> HAMT */
        hnode *h = NULL; bool ignored = false;
        for (int i = 0; i < a->n; i++)
            h = hnode_assoc(h, cljg_hash(a->kv[2 * i]), 0, a->kv[2 * i], a->kv[2 * i + 1], &ignored);
        bool added = false;
        h = hnode_assoc(h, cljg_hash(k), 0, k, v, &added);
        n->count = m->count + (added ? 1 : 0); n->is_hamt = true; n->impl = h;
        cljg_value r = { CLJG_MAP, { .p = n } }; return r;
    }

    bool added = false;
    hnode *h = hnode_assoc(m->impl, cljg_hash(k), 0, k, v, &added);
    n->count = m->count + (added ? 1 : 0); n->is_hamt = true; n->impl = h;
    cljg_value r = { CLJG_MAP, { .p = n } };
    return r;
}

cljg_value cljg_map_get(cljg_value mv, cljg_value k, cljg_value missing) {
    pmap *m = mv.as.p;
    if (!m->is_hamt) {
        amap *a = m->impl;
        int at = amap_find(a, k);
        return at >= 0 ? a->kv[2 * at + 1] : missing;
    }
    cljg_value out;
    return hnode_get(m->impl, cljg_hash(k), 0, k, &out) ? out : missing;
}

int64_t cljg_map_count(cljg_value mv) { return ((pmap *)mv.as.p)->count; }

/* -------------------------------------------------------------------- atom */

typedef struct { cljg_value v; } atom_box;

cljg_value cljg_atom(cljg_value init) {
    atom_box *a = ALLOC(sizeof(atom_box));
    a->v = init;
    cljg_value r = { CLJG_ATOM, { .p = a } };
    return r;
}
cljg_value cljg_deref(cljg_value a) { return ((atom_box *)a.as.p)->v; }
cljg_value cljg_reset(cljg_value a, cljg_value v) {
    ((atom_box *)a.as.p)->v = v;
    return v;
}
