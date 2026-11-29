#include "config.h"

#include <string.h>

#include "src/looprestoration_tmpl.c"
#include "dsptest.h"
#include "postfilter.h"

#define BYTES(x) ((x) * (ptrdiff_t) sizeof(pixel))

#define CASES 300
#define LR_STRIDE 400

static void lr_case(FILE *const out, const int kernel, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    const int max = (1 << bd) - 1;
    static pixel dst[64 * LR_STRIDE], lpf[8 * LR_STRIDE];
    pixel left[64][4];

    const int w = rng_int(&r, 4) == 0 ? rng_range(&r, 1, 8) : rng_range(&r, 1, 384);
    const int h = rng_int(&r, 4) == 0 ? rng_range(&r, 1, 4) : rng_range(&r, 1, 64);
    const int edges = rng_int(&r, 16);
    const int amp = rng_amp(&r, bd);
    const int base = rng_range(&r, 0, max);
    for (int i = 0; i < 8 * LR_STRIDE; i++) {
        const int noise = rng_range(&r, -amp, amp);
        lpf[i] = clipi(base + noise, 0, max);
    }
    for (int y = 0; y < h; y++)
        for (int x = 0; x < 4; x++) {
            const int noise = rng_range(&r, -amp, amp);
            left[y][x] = clipi(base + noise, 0, max);
        }
    for (int i = 0; i < h * LR_STRIDE; i++) {
        const int noise = rng_range(&r, -amp, amp);
        dst[i] = clipi(base + noise, 0, max);
    }

    LooprestorationParams params;
    memset(&params, 0, sizeof(params));
    if (kernel < 2) {
        for (int k = 0; k < 2; k++) {
            int16_t *const f = params.filter[k];
            const int c0 = kernel == 1 ? 0 : rng_range(&r, -5, 10);
            const int c1 = rng_range(&r, -23, 8);
            const int c2 = rng_range(&r, -17, 46);
            f[0] = f[6] = c0;
            f[1] = f[5] = c1;
            f[2] = f[4] = c2;
            f[3] = (k ? 128 : 0) - (c0 + c1 + c2) * 2;
            if (!k && bd != 8) f[3] += 128;
        }
    } else {
        params.sgr.s0 = kernel == 3 ? 0 : rng_range(&r, 1, 3300);
        params.sgr.s1 = kernel == 2 ? 0 : rng_range(&r, 1, 3300);
        const int w0 = rng_range(&r, -96, 31);
        const int wb = rng_range(&r, -32, 95);
        params.sgr.w0 = w0;
        params.sgr.w1 = 128 - (w0 + wb);
    }

    hash_i32(&in, w);
    hash_i32(&in, h);
    hash_i32(&in, edges);
    hash_pixels(&in, lpf, 8 * LR_STRIDE);
    hash_pixels(&in, &left[0][0], h * 4);
    hash_pixels(&in, dst, h * LR_STRIDE);
    if (kernel < 2) {
        for (int k = 0; k < 2; k++)
            for (int i = 0; i < 8; i++) hash_i32(&in, params.filter[k][i]);
    } else {
        hash_i32(&in, params.sgr.s0);
        hash_i32(&in, params.sgr.s1);
        hash_i32(&in, params.sgr.w0);
        hash_i32(&in, params.sgr.w1);
    }

    const pixel *const lp = lpf + 3;
    const pixel (*const l)[4] = (const pixel (*)[4]) left;
    switch (kernel) {
    case 0: case 1: wiener_c(dst, BYTES(LR_STRIDE), l, lp, w, h, &params, edges HBD((1 << bd) - 1)); break;
    case 2: sgr_5x5_c(dst, BYTES(LR_STRIDE), l, lp, w, h, &params, edges HBD((1 << bd) - 1)); break;
    case 3: sgr_3x3_c(dst, BYTES(LR_STRIDE), l, lp, w, h, &params, edges HBD((1 << bd) - 1)); break;
    case 4: sgr_mix_c(dst, BYTES(LR_STRIDE), l, lp, w, h, &params, edges HBD((1 << bd) - 1)); break;
    }
    hash_pixels(&res, dst, h * LR_STRIDE);
    fprintf(out, "%d %llu %08x %08x\n", kernel, (unsigned long long) seed, fold(in.h), fold(res.h));
}

void bitfn(gen)(FILE *const out[], const int bd) {
    for (int kernel = 0; kernel < 5; kernel++)
        for (int i = 0; i < CASES; i++)
            lr_case(out[0], kernel, bd, (uint64_t) kernel << 32 | (uint64_t) bd << 24 | i);
}
