#include "config.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "common/bitdepth.h"
#include "common/intops.h"
#include "src/ipred.h"
#include "src/ipred_prepare.h"
#include "src/levels.h"

#include "dsptest.h"

static int rand_pixel(Rng *r, int pmode, int bdmax) {
    return pmode == 0 ? 0 : pmode == 1 ? bdmax : rng_int(r, bdmax + 1);
}

#define EDGE_OFF 144
#define EDGE_LEN (2 * EDGE_OFF + 1)
#define DST_STRIDE 80

static void fill_edge(Rng *r, pixel *edge, int bdmax) {
    const int pmode = rng_int(r, 8);
    for (int i = 0; i < EDGE_LEN; i++)
        edge[i] = rand_pixel(r, pmode == 0 ? 0 : pmode == 1 ? 1 : 2, bdmax);
}

static void ipred_case(FILE *f, const Dav1dIntraPredDSPContext *c, int bd,
                       int mode, int w, int h, int angle, uint64_t seed)
{
    static pixel edge[EDGE_LEN];
    static pixel dst[64 * DST_STRIDE];
    const int bdmax = (1 << bd) - 1;
    Rng r = rng_new(seed);
    fill_edge(&r, edge, bdmax);
    for (int i = 0; i < h * DST_STRIDE; i++)
        dst[i] = rng_int(&r, bdmax + 1);
    const int maxw = 4 * (1 + rng_int(&r, w / 2));
    const int maxh = 4 * (1 + rng_int(&r, h / 2));

    Hash in = hash_new();
    hash_pixels(&in, edge, EDGE_LEN);
    hash_pixels(&in, dst, h * DST_STRIDE);

    c->intra_pred[mode](dst, DST_STRIDE * sizeof(pixel), &edge[EDGE_OFF], w, h,
                        angle, maxw, maxh HBD(bdmax));

    Hash out = hash_new();
    hash_pixels(&out, dst, h * DST_STRIDE);
    fprintf(f, "ipred %d %d %d %d %d %d %d %llu %08x %08x\n", bd, mode, w,
            h, angle, maxw, maxh, (unsigned long long)seed,
            fold(in.h), fold(out.h));
}

static void cfl_pred_case(FILE *f, const Dav1dIntraPredDSPContext *c, int bd,
                          int mode, int w, int h, int alpha, uint64_t seed)
{
    static pixel edge[EDGE_LEN];
    static pixel dst[32 * DST_STRIDE];
    static int16_t ac[32 * 32];
    const int bdmax = (1 << bd) - 1;
    Rng r = rng_new(seed);
    fill_edge(&r, edge, bdmax);
    for (int i = 0; i < h * DST_STRIDE; i++)
        dst[i] = rng_int(&r, bdmax + 1);
    const int acmax = (bdmax + 1) << 3;
    for (int i = 0; i < w * h; i++)
        ac[i] = rng_int(&r, 2 * acmax) - acmax;

    Hash in = hash_new();
    hash_pixels(&in, edge, EDGE_LEN);
    hash_pixels(&in, dst, h * DST_STRIDE);
    for (int i = 0; i < w * h; i++)
        hash_i32(&in, ac[i]);

    c->cfl_pred[mode](dst, DST_STRIDE * sizeof(pixel), &edge[EDGE_OFF], w, h,
                      ac, alpha HBD(bdmax));

    Hash out = hash_new();
    hash_pixels(&out, dst, h * DST_STRIDE);
    fprintf(f, "cflpred %d %d %d %d %d %llu %08x %08x\n", bd, mode, w, h,
            alpha, (unsigned long long)seed, fold(in.h),
            fold(out.h));
}

static int valid_dims(int w, int h) {
    return w <= 4 * h && h <= 4 * w;
}

static void gen_ipred(FILE *f, FILE *fcfl, int bd, uint64_t *seed) {
    Dav1dIntraPredDSPContext c;
    memset(&c, 0, sizeof(c));
    bitfn(dav1d_intra_pred_dsp_init)(&c);

    static const int plain[] = {
        DC_PRED, VERT_PRED, HOR_PRED, LEFT_DC_PRED, TOP_DC_PRED, DC_128_PRED,
        SMOOTH_PRED, SMOOTH_V_PRED, SMOOTH_H_PRED, PAETH_PRED,
    };
    static const int bases[8] = { 90, 180, 45, 135, 113, 157, 203, 67 };
    static const int flags[4] = { 0, 1024, 1024 | 512, 512 };

    for (int w = 4; w <= 64; w <<= 1) {
        for (int h = 4; h <= 64; h <<= 1) {
            if (!valid_dims(w, h))
                continue;
            for (unsigned m = 0; m < sizeof(plain) / sizeof(*plain); m++)
                for (int rep = 0; rep < 2; rep++)
                    ipred_case(f, &c, bd, plain[m], w, h, 0, (*seed)++);
            for (int b = 0; b < 8; b++) {
                for (int d = -3; d <= 3; d++) {
                    const int angle = bases[b] + 3 * d;
                    if (angle == 90 || angle == 180)
                        continue;
                    const int mode = angle < 90 ? Z1_PRED :
                                     angle < 180 ? Z2_PRED : Z3_PRED;
                    for (int fl = 0; fl < 4; fl++)
                        ipred_case(f, &c, bd, mode, w, h, angle | flags[fl],
                                   (*seed)++);
                }
            }
            if (w <= 32 && h <= 32) {
                for (int idx = 0; idx < 5; idx++) {
                    ipred_case(f, &c, bd, FILTER_PRED, w, h, idx, (*seed)++);
                    ipred_case(f, &c, bd, FILTER_PRED, w, h, idx | 1024,
                               (*seed)++);
                }
                static const int cflmodes[4] = {
                    DC_PRED, DC_128_PRED, TOP_DC_PRED, LEFT_DC_PRED,
                };
                for (int m = 0; m < 4; m++)
                    for (int alpha = -16; alpha <= 16; alpha += 4)
                        cfl_pred_case(fcfl, &c, bd, cflmodes[m], w, h,
                                      alpha + ((m & 1) && alpha < 16), (*seed)++);
            }
        }
    }
}

static void cfl_ac_case(FILE *f, const Dav1dIntraPredDSPContext *c, int bd,
                        int layout, int cw, int ch, int wpad, int hpad,
                        uint64_t seed)
{
    static pixel y[64 * DST_STRIDE];
    static int16_t ac[32 * 32];
    const int bdmax = (1 << bd) - 1;
    Rng r = rng_new(seed);
    const int pmode = rng_int(&r, 6);
    for (int i = 0; i < 64 * DST_STRIDE; i++)
        y[i] = rand_pixel(&r, pmode == 0 ? 0 : pmode == 1 ? 1 : 2, bdmax);
    for (int i = 0; i < 32 * 32; i++)
        ac[i] = (int16_t)rng_next(&r);

    Hash in = hash_new();
    hash_pixels(&in, y, 64 * DST_STRIDE);
    for (int i = 0; i < 32 * 32; i++)
        hash_i32(&in, ac[i]);

    c->cfl_ac[layout - 1](ac, y, DST_STRIDE * sizeof(pixel), wpad, hpad, cw, ch);

    Hash out = hash_new();
    for (int i = 0; i < 32 * 32; i++)
        hash_i32(&out, ac[i]);
    fprintf(f, "cflac %d %d %d %d %d %d %llu %08x %08x\n", bd, layout, cw,
            ch, wpad, hpad, (unsigned long long)seed, fold(in.h),
            fold(out.h));
}

static void gen_cfl_ac(FILE *f, int bd, uint64_t *seed) {
    Dav1dIntraPredDSPContext c;
    memset(&c, 0, sizeof(c));
    bitfn(dav1d_intra_pred_dsp_init)(&c);
    for (int layout = 1; layout <= 3; layout++)
        for (int cw = 4; cw <= 32; cw <<= 1)
            for (int ch = 4; ch <= 32; ch <<= 1) {
                if (!valid_dims(cw, ch))
                    continue;
                for (int rep = 0; rep < 3; rep++) {
                    Rng r = rng_new(*seed ^ 0xcf1);
                    const int wpad = rep == 0 ? 0 : rng_int(&r, cw / 4);
                    const int hpad = rep == 0 ? 0 : rep == 1 ? ch / 4 - 1 :
                                     rng_int(&r, ch / 4);
                    cfl_ac_case(f, &c, bd, layout, cw, ch, wpad, hpad,
                                (*seed)++);
                }
            }
}

static void gen_pal(FILE *f, int bd, uint64_t *seed) {
    Dav1dIntraPredDSPContext c;
    memset(&c, 0, sizeof(c));
    bitfn(dav1d_intra_pred_dsp_init)(&c);
    static pixel dst[64 * DST_STRIDE];
    static uint8_t idx[64 * 32];
    pixel pal[8];
    const int bdmax = (1 << bd) - 1;
    for (int w = 4; w <= 64; w <<= 1)
        for (int h = 4; h <= 64; h <<= 1) {
            if (!valid_dims(w, h))
                continue;
            for (int rep = 0; rep < 2; rep++) {
                const uint64_t s = (*seed)++;
                Rng r = rng_new(s);
                for (int i = 0; i < 8; i++)
                    pal[i] = rng_int(&r, bdmax + 1);
                for (int i = 0; i < w / 2 * h; i++) {
                    const int lo = rng_int(&r, 8);
                    idx[i] = lo | (rng_int(&r, 8) << 4);
                }
                for (int i = 0; i < h * DST_STRIDE; i++)
                    dst[i] = rng_int(&r, bdmax + 1);

                Hash in = hash_new();
                hash_pixels(&in, pal, 8);
                for (int i = 0; i < w / 2 * h; i++)
                    hash_byte(&in, idx[i]);
                hash_pixels(&in, dst, h * DST_STRIDE);

                c.pal_pred(dst, DST_STRIDE * sizeof(pixel), pal, idx, w, h);

                Hash out = hash_new();
                hash_pixels(&out, dst, h * DST_STRIDE);
                fprintf(f, "pal %d %d %d %llu %08x %08x\n", bd, w, h,
                        (unsigned long long)s, fold(in.h),
                        fold(out.h));
            }
        }
}

#define PLANE_MARGIN 8
#define TOPLEFT_OFF 128
#define TOPLEFT_LEN (2 * TOPLEFT_OFF + 1)

static void gen_edge(FILE *f, int bd, uint64_t *seed) {
    static const int tdims[N_RECT_TX_SIZES][2] = {
        { 1, 1 }, { 2, 2 }, { 4, 4 }, { 8, 8 }, { 16, 16 }, { 1, 2 }, { 2, 1 },
        { 2, 4 }, { 4, 2 }, { 4, 8 }, { 8, 4 }, { 8, 16 }, { 16, 8 }, { 1, 4 },
        { 4, 1 }, { 2, 8 }, { 8, 2 }, { 4, 16 }, { 16, 4 },
    };
    const int bdmax = (1 << bd) - 1;
    for (int n = 0; n < 3000; n++) {
        const uint64_t s = (*seed)++;
        Rng r = rng_new(s);
        const int t = rng_int(&r, N_RECT_TX_SIZES);
        const int tw = tdims[t][0], th = tdims[t][1];
        const int x = rng_int(&r, 24), y = rng_int(&r, 24);
        const int w = x + 1 + rng_int(&r, 2 * tw + 4);
        const int h = y + 1 + rng_int(&r, 2 * th + 4);
        const int have_left = x > 0 && rng_int(&r, 4) != 0;
        const int have_top = y > 0 && rng_int(&r, 4) != 0;
        const int edge_flags = rng_int(&r, 64);
        const int use_prefilter = rng_int(&r, 3) == 0;
        const int mode = rng_int(&r, N_INTRA_PRED_MODES + 1);
        const int angle_in = rng_int(&r, 7) - 3;
        const int filter_edge = rng_int(&r, 2);
        const int pw = PLANE_MARGIN + 4 * w + PLANE_MARGIN;
        const int ph = PLANE_MARGIN + 4 * h + PLANE_MARGIN;
        pixel *const plane = malloc(sizeof(pixel) * pw * ph);
        pixel *const pre = malloc(sizeof(pixel) * pw);
        pixel topleft[TOPLEFT_LEN];
        for (int i = 0; i < pw * ph; i++)
            plane[i] = rng_int(&r, bdmax + 1);
        for (int i = 0; i < pw; i++)
            pre[i] = rng_int(&r, bdmax + 1);
        for (int i = 0; i < TOPLEFT_LEN; i++)
            topleft[i] = rng_int(&r, bdmax + 1);

        Hash in = hash_new();
        hash_pixels(&in, plane, pw * ph);
        hash_pixels(&in, pre, pw);
        hash_pixels(&in, topleft, TOPLEFT_LEN);

        const int dst_off = (PLANE_MARGIN + 4 * y) * pw + PLANE_MARGIN + 4 * x;
        int angle = angle_in;
        const enum IntraPredMode m =
            bytefn(dav1d_prepare_intra_edges)(x, have_left, y, have_top, w, h,
                                              edge_flags, &plane[dst_off],
                                              pw * sizeof(pixel),
                                              use_prefilter ? &pre[PLANE_MARGIN] : NULL,
                                              mode, &angle, tw, th, filter_edge,
                                              &topleft[TOPLEFT_OFF] HBD(bdmax));

        Hash out = hash_new();
        hash_pixels(&out, topleft, TOPLEFT_LEN);
        hash_i32(&out, m);
        hash_i32(&out, angle);
        fprintf(f, "edge %d %llu %08x %08x\n", bd, (unsigned long long)s,
                fold(in.h), fold(out.h));
        free(plane);
        free(pre);
    }
}


void bitfn(gen)(FILE *const out[], const int bd) {
    uint64_t seed = (uint64_t)bd << 32;
    gen_ipred(out[0], out[1], bd, &seed);
    gen_cfl_ac(out[1], bd, &seed);
    gen_pal(out[2], bd, &seed);
    gen_edge(out[3], bd, &seed);
}
