#ifndef DSPTEST_H
#define DSPTEST_H

#include <stdint.h>
#include <stdio.h>

typedef struct { uint64_t s; } Rng;

static inline Rng rng_new(const uint64_t seed) {
    const Rng r = { seed * 0x9E3779B97F4A7C15ULL ^ 0xD1B54A32D192ED03ULL };
    return r;
}

static inline uint64_t rng_next(Rng *const r) {
    uint64_t z = (r->s += 0x9E3779B97F4A7C15ULL);
    z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9ULL;
    z = (z ^ (z >> 27)) * 0x94D049BB133111EBULL;
    return z ^ (z >> 31);
}

static inline int rng_int(Rng *const r, const int n) {
    return (int)(rng_next(r) % (uint64_t)n);
}

typedef struct { uint64_t h; } Hash;

static inline Hash hash_new(void) {
    const Hash h = { 0xcbf29ce484222325ULL };
    return h;
}

static inline void hash_byte(Hash *const h, const uint8_t b) {
    h->h ^= b;
    h->h *= 0x100000001b3ULL;
}

static inline void hash_u16(Hash *const h, const unsigned v) {
    hash_byte(h, v & 0xff);
    hash_byte(h, (v >> 8) & 0xff);
}

static inline void hash_i32(Hash *const h, const int32_t v) {
    const uint32_t u = (uint32_t)v;
    for (int i = 0; i < 4; i++)
        hash_byte(h, (u >> (8 * i)) & 0xff);
}

static inline unsigned fold(const uint64_t h) {
    return (unsigned)(h ^ (h >> 32));
}

#ifdef BITDEPTH
static inline void hash_pixels(Hash *const h, const pixel *const p, const int n) {
    for (int i = 0; i < n; i++)
        hash_u16(h, p[i]);
}

#if BITDEPTH == 8
#define HBD(x)
#else
#define HBD(x) , x
#endif
#endif

typedef void (*dsptest_gen_fn)(FILE *const out[], int bd);

static inline int dsptest_run(const char *const dir, const char *const *const names,
                              const int n, const dsptest_gen_fn gen, const int bd)
{
    FILE *out[16];
    char path[16][4096];
    if (n > 16)
        return 1;
    for (int i = 0; i < n; i++) {
        snprintf(path[i], sizeof(path[i]), "%s/%s%d.txt", dir, names[i], bd);
        out[i] = fopen(path[i], "w");
        if (!out[i]) {
            perror(path[i]);
            return 1;
        }
    }
    gen(out, bd);
    int ret = 0;
    for (int i = 0; i < n; i++)
        if (fclose(out[i])) {
            perror(path[i]);
            ret = 1;
        }
    return ret;
}

static inline int dsptest_main(const int argc, char **const argv,
                               const char *const *const names, const int n,
                               const dsptest_gen_fn gen8, const dsptest_gen_fn gen16)
{
    if (argc != 2) {
        fprintf(stderr, "usage: %s outdir\n", argv[0]);
        return 2;
    }
    return dsptest_run(argv[1], names, n, gen8, 8) ||
           dsptest_run(argv[1], names, n, gen16, 10) ||
           dsptest_run(argv[1], names, n, gen16, 12);
}

#endif
