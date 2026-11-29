#include "config.h"

#include <string.h>

#include "src/filmgrain_tmpl.c"
#include "dsptest.h"
#include "postfilter.h"

#define BYTES(x) ((x) * (ptrdiff_t) sizeof(pixel))
#define CASES 200
#define FG_STRIDE 256
#define FG_LUMA_STRIDE 512

static void gen_data(Rng *const r, Hash *const in, Dav1dFilmGrainData *const d) {
    memset(d, 0, sizeof(*d));
    d->seed = rng_int(r, 65536);
    d->num_y_points = rng_int(r, 3) == 0 ? 0 : rng_range(r, 1, 14);
    d->chroma_scaling_from_luma = rng_int(r, 4) == 0;
    for (int k = 0; k < 2; k++)
        d->num_uv_points[k] = rng_int(r, 3) == 0 ? 0 : rng_range(r, 1, 10);
    d->scaling_shift = rng_range(r, 8, 11);
    d->ar_coeff_lag = rng_range(r, 0, 3);
    for (int i = 0; i < 24; i++)
        d->ar_coeffs_y[i] = rng_range(r, -128, 127);
    for (int k = 0; k < 2; k++)
        for (int i = 0; i < 28; i++)
            d->ar_coeffs_uv[k][i] = rng_range(r, -128, 127);
    d->ar_coeff_shift = rng_range(r, 6, 9);
    d->grain_scale_shift = rng_range(r, 0, 3);
    for (int k = 0; k < 2; k++) {
        d->uv_mult[k] = rng_range(r, -128, 127);
        d->uv_luma_mult[k] = rng_range(r, -128, 127);
        d->uv_offset[k] = rng_range(r, -256, 255);
    }
    d->overlap_flag = rng_int(r, 2);
    d->clip_to_restricted_range = rng_int(r, 2);

    hash_i32(in, d->seed);
    hash_i32(in, d->num_y_points);
    hash_i32(in, d->chroma_scaling_from_luma);
    for (int k = 0; k < 2; k++) hash_i32(in, d->num_uv_points[k]);
    hash_i32(in, d->scaling_shift);
    hash_i32(in, d->ar_coeff_lag);
    for (int i = 0; i < 24; i++) hash_i32(in, d->ar_coeffs_y[i]);
    for (int k = 0; k < 2; k++)
        for (int i = 0; i < 28; i++) hash_i32(in, d->ar_coeffs_uv[k][i]);
    hash_i32(in, (int32_t) d->ar_coeff_shift);
    hash_i32(in, d->grain_scale_shift);
    for (int k = 0; k < 2; k++) {
        hash_i32(in, d->uv_mult[k]);
        hash_i32(in, d->uv_luma_mult[k]);
        hash_i32(in, d->uv_offset[k]);
    }
    hash_i32(in, d->overlap_flag);
    hash_i32(in, d->clip_to_restricted_range);
}

static void hash_grain(Hash *const h, const entry buf[][GRAIN_WIDTH]) {
    for (int y = 0; y < GRAIN_HEIGHT; y++)
        for (int x = 0; x < GRAIN_WIDTH; x++)
            hash_i32(h, buf[y][x]);
}

static void gen_lut(Rng *const r, Hash *const in, entry lut[][GRAIN_WIDTH], const int bd) {
    const int ctr = 128 << (bd - 8);
    for (int y = 0; y < GRAIN_HEIGHT + 1; y++)
        for (int x = 0; x < GRAIN_WIDTH; x++)
            lut[y][x] = rng_range(r, -ctr, ctr - 1);
    hash_grain(in, lut);
}

static void gen_scaling(Rng *const r, Hash *const in, uint8_t scaling[SCALING_SIZE]) {
    for (int i = 0; i < SCALING_SIZE; i++) {
        scaling[i] = rng_int(r, 256);
        hash_i32(in, scaling[i]);
    }
}

static void gen_pixels(Rng *const r, Hash *const in, pixel *const p, const int n, const int bd) {
    const int max = (1 << bd) - 1;
    const int amp = rng_amp(r, bd);
    const int base = rng_range(r, 0, max);
    for (int i = 0; i < n; i++) {
        const int noise = rng_range(r, -amp, amp);
        p[i] = clipi(base + noise, 0, max);
    }
    hash_pixels(in, p, n);
}

static void gy_case(FILE *const out, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    Dav1dFilmGrainData data;
    gen_data(&r, &in, &data);
    entry buf[GRAIN_HEIGHT + 1][GRAIN_WIDTH];
    memset(buf, 0, sizeof(buf));
    generate_grain_y_c(buf, &data HBD((1 << bd) - 1));
    hash_grain(&res, buf);
    fprintf(out, "%llu %08x %08x\n", (unsigned long long) seed, fold(in.h), fold(res.h));
}

static void guv_case(FILE *const out, const int layout, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    Dav1dFilmGrainData data;
    gen_data(&r, &in, &data);
    const int uv = rng_int(&r, 2);
    hash_i32(&in, uv);
    entry buf_y[GRAIN_HEIGHT + 1][GRAIN_WIDTH], buf[GRAIN_HEIGHT + 1][GRAIN_WIDTH];
    memset(buf_y, 0, sizeof(buf_y));
    memset(buf, 0, sizeof(buf));
    generate_grain_y_c(buf_y, &data HBD((1 << bd) - 1));
    const int subx = layout < 2, suby = layout == 0;
    generate_grain_uv_c(buf, (const entry (*)[GRAIN_WIDTH]) buf_y, &data, uv, subx, suby HBD((1 << bd) - 1));
    hash_grain(&res, buf);
    fprintf(out, "%d %llu %08x %08x\n", layout, (unsigned long long) seed, fold(in.h), fold(res.h));
}

static void fgy_case(FILE *const out, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    static pixel src[32 * FG_STRIDE], dst[32 * FG_STRIDE];
    static entry lut[GRAIN_HEIGHT + 1][GRAIN_WIDTH];
    static uint8_t scaling[SCALING_SIZE];
    Dav1dFilmGrainData data;
    gen_data(&r, &in, &data);
    const int bh = rng_range(&r, 1, 32);
    const int pw = rng_int(&r, 4) == 0 ? rng_range(&r, 1, 40) : rng_range(&r, 1, 256);
    const int row_num = rng_range(&r, 0, 3);
    hash_i32(&in, bh);
    hash_i32(&in, pw);
    hash_i32(&in, row_num);
    gen_lut(&r, &in, lut, bd);
    gen_scaling(&r, &in, scaling);
    gen_pixels(&r, &in, src, bh * FG_STRIDE, bd);
    memset(dst, 0, sizeof(dst));
    fgy_32x32xn_c(dst, src, BYTES(FG_STRIDE), &data, pw, scaling, (const entry (*)[GRAIN_WIDTH]) lut,
                  bh, row_num HBD((1 << bd) - 1));
    hash_pixels(&res, dst, bh * FG_STRIDE);
    fprintf(out, "%llu %08x %08x\n", (unsigned long long) seed, fold(in.h), fold(res.h));
}

static void fguv_case(FILE *const out, const int layout, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    static pixel src[32 * FG_STRIDE], dst[32 * FG_STRIDE], luma[32 * FG_LUMA_STRIDE];
    static entry lut[GRAIN_HEIGHT + 1][GRAIN_WIDTH];
    static uint8_t scaling[SCALING_SIZE];
    const int sx = layout < 2, sy = layout == 0;
    Dav1dFilmGrainData data;
    gen_data(&r, &in, &data);
    const int uv_pl = rng_int(&r, 2);
    const int is_id = rng_int(&r, 2);
    const int bh = rng_range(&r, 1, 32 >> sy);
    const int pw = rng_int(&r, 4) == 0 ? rng_range(&r, 1, 40 >> sx) : rng_range(&r, 1, 256 >> sx);
    const int row_num = rng_range(&r, 0, 3);
    hash_i32(&in, uv_pl);
    hash_i32(&in, is_id);
    hash_i32(&in, bh);
    hash_i32(&in, pw);
    hash_i32(&in, row_num);
    gen_lut(&r, &in, lut, bd);
    gen_scaling(&r, &in, scaling);
    gen_pixels(&r, &in, src, bh * FG_STRIDE, bd);
    gen_pixels(&r, &in, luma, (bh << sy) * FG_LUMA_STRIDE, bd);
    memset(dst, 0, sizeof(dst));
    fguv_32x32xn_c(dst, src, BYTES(FG_STRIDE), &data, pw, scaling, (const entry (*)[GRAIN_WIDTH]) lut,
                   bh, row_num, luma, BYTES(FG_LUMA_STRIDE), uv_pl, is_id, sx, sy HBD((1 << bd) - 1));
    hash_pixels(&res, dst, bh * FG_STRIDE);
    fprintf(out, "%d %llu %08x %08x\n", layout, (unsigned long long) seed, fold(in.h), fold(res.h));
}

void bitfn(gen)(FILE *const out[], const int bd) {
    for (int i = 0; i < CASES; i++)
        gy_case(out[0], bd, (uint64_t) 1 << 32 | (uint64_t) bd << 24 | i);
    for (int layout = 0; layout < 3; layout++)
        for (int i = 0; i < CASES; i++)
            guv_case(out[1], layout, bd, (uint64_t) (2 + layout) << 32 | (uint64_t) bd << 24 | i);
    for (int i = 0; i < CASES; i++)
        fgy_case(out[2], bd, (uint64_t) 5 << 32 | (uint64_t) bd << 24 | i);
    for (int layout = 0; layout < 3; layout++)
        for (int i = 0; i < CASES; i++)
            fguv_case(out[3], layout, bd, (uint64_t) (6 + layout) << 32 | (uint64_t) bd << 24 | i);
}
