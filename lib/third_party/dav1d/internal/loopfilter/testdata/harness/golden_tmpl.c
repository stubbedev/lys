#include "config.h"

#include <string.h>

#include "src/loopfilter_tmpl.c"
#include "dsptest.h"
#include "postfilter.h"

#define BYTES(x) ((x) * (ptrdiff_t) sizeof(pixel))

#define CASES 600

static void lf_case(FILE *const out, const int kernel, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    const int dir = kernel & 1, uv = kernel >> 1;
    const int max = (1 << bd) - 1;
    const int span = dir ? 14 : 16, edge = dir ? 7 : 8;
    const int stride = dir ? 128 : 16;
    const int n = dir ? 14 * 128 : 128 * 16;
    static pixel buf[128 * 16];

    uint32_t mask[3];
    const int nb = rng_range(&r, 1, 32);
    for (int j = 0; j < 3; j++) {
        mask[j] = (uint32_t) rng_next(&r);
        mask[j] &= (uint32_t) rng_next(&r);
        if (nb < 32) mask[j] &= (1U << nb) - 1;
    }
    if (uv) mask[2] = 0;

    uint8_t lvl[64][4];
    for (int j = 0; j < 64; j++)
        for (int c = 0; c < 4; c++)
            lvl[j][c] = rng_int(&r, 4) == 0 ? 0 : rng_range(&r, 1, 63);
    const int comp = rng_range(&r, 0, 3);
    const int b4_stride = dir ? 32 : 2;
    const int lvl_off = (dir ? 32 : 1) * 4 + comp;

    Av1FilterLUT lut;
    const int sharp = rng_range(&r, 0, 7);
    for (int level = 0; level < 64; level++) {
        int limit = level;
        if (sharp > 0) {
            limit >>= (sharp + 3) >> 2;
            limit = imin(limit, 9 - sharp);
        }
        limit = imax(limit, 1);
        lut.i[level] = limit;
        lut.e[level] = 2 * (level + 2) + limit;
    }

    memset(buf, 0, sizeof(buf));
    for (int seg = 0; seg < 32; seg++) {
        const int amp = rng_amp(&r, bd);
        const int base = rng_range(&r, 0, max);
        const int step = rng_int(&r, 2) ? 0 : rng_range(&r, -3 * amp - 1, 3 * amp + 1);
        for (int a = 0; a < 4; a++)
            for (int b = 0; b < span; b++) {
                const int i = dir ? b * stride + 4 * seg + a : (4 * seg + a) * stride + b;
                const int noise = rng_range(&r, -amp, amp);
                buf[i] = clipi(base + (b >= edge ? step : 0) + noise, 0, max);
            }
    }

    for (int j = 0; j < 3; j++) hash_i32(&in, mask[j]);
    for (int j = 0; j < 64; j++)
        for (int c = 0; c < 4; c++) hash_u16(&in, lvl[j][c]);
    hash_i32(&in, comp);
    hash_i32(&in, sharp);
    hash_pixels(&in, buf, n);

    const uint8_t (*l)[4] = (const uint8_t (*)[4]) &((uint8_t *) lvl)[lvl_off];
    pixel *const dst = buf + (dir ? 7 * stride : 8);
    switch (kernel) {
    case 0: loop_filter_h_sb128y_c(dst, BYTES(stride), mask, l, b4_stride, &lut, 32 HBD((1 << bd) - 1)); break;
    case 1: loop_filter_v_sb128y_c(dst, BYTES(stride), mask, l, b4_stride, &lut, 32 HBD((1 << bd) - 1)); break;
    case 2: loop_filter_h_sb128uv_c(dst, BYTES(stride), mask, l, b4_stride, &lut, 32 HBD((1 << bd) - 1)); break;
    case 3: loop_filter_v_sb128uv_c(dst, BYTES(stride), mask, l, b4_stride, &lut, 32 HBD((1 << bd) - 1)); break;
    }
    hash_pixels(&res, buf, n);
    fprintf(out, "%d %llu %08x %08x\n", kernel, (unsigned long long) seed, fold(in.h), fold(res.h));
}

void bitfn(gen)(FILE *const out[], const int bd) {
    for (int kernel = 0; kernel < 4; kernel++)
        for (int i = 0; i < CASES; i++)
            lf_case(out[0], kernel, bd, (uint64_t) kernel << 32 | (uint64_t) bd << 24 | i);
}
