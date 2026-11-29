#include "config.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#include "common/bitdepth.h"
#include "common/intops.h"
#include "src/mc.h"

#include "dsptest.h"

#include "mc.h"

#define BDMAX(bd) ((1 << (bd)) - 1)
#define PXB ((ptrdiff_t) sizeof(pixel))

static Dav1dMCDSPContext c;

static void fill_pixels(Rng *const r, Hash *const in, pixel *const p, const size_t n,
                        const int pat, const int max)
{
    for (size_t i = 0; i < n; i++) {
        const uint64_t v = rng_next(r);
        switch (pat) {
        case PAT_UNIFORM: p[i] = v % (max + 1); break;
        case PAT_EXTREMES: p[i] = (v & 1) ? max : 0; break;
        default: p[i] = max - v % 4; break;
        }
    }
    hash_pixels(in, p, n);
}

static void hash_i16(Hash *const h, const int16_t *const p, const size_t n) {
    for (size_t i = 0; i < n; i++) hash_u16(h, (uint16_t) p[i]);
}

static void hash_u8(Hash *const h, const uint8_t *const p, const size_t n) {
    for (size_t i = 0; i < n; i++) hash_byte(h, p[i]);
}

static void fill_i16(Rng *const r, Hash *const in, int16_t *const p, const size_t n,
                     const int pat, const int bd)
{
    const int lo = prep_lo(bd), hi = prep_hi(bd);
    for (size_t i = 0; i < n; i++) {
        const uint64_t v = rng_next(r);
        switch (pat) {
        case PAT_UNIFORM: p[i] = lo + (int) (v % (uint64_t) (hi - lo + 1)); break;
        case PAT_EXTREMES: p[i] = (v & 1) ? hi : lo; break;
        default: p[i] = (int16_t) (uint16_t) v; break;
        }
    }
    hash_i16(in, p, n);
}

static void fill_u8(Rng *const r, Hash *const in, uint8_t *const p, const size_t n,
                    const unsigned mod)
{
    for (size_t i = 0; i < n; i++) p[i] = rng_next(r) % mod;
    hash_u8(in, p, n);
}

static void gen_mc(FILE *const out, const int bd, const int prep) {
    uint64_t seed = prep ? 1000000 : 0;
    int rot = 0;
    for (int f = 0; f < N_2D_FILTERS; f++)
    for (int wi = 0; wi < N_SIZES; wi++) for (int hi = 0; hi < N_SIZES; hi++)
    for (int combo = 0; combo < 4; combo++) {
        const int w = sizes[wi], h = sizes[hi];
        const int m1 = 1 + rot % 15, m2 = 1 + (rot * 4 + 3) % 15;
        rot++;
        const int mx = (combo & 1) ? m1 : 0, my = (combo & 2) ? m2 : 0;
        seed++;
        const int pat = (int) (seed % 3);
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const ptrdiff_t ss = w + 16;
        const size_t sn = ss * (h + 7);
        pixel *const src = malloc(sn * PXB);
        fill_pixels(&r, &in, src, sn, pat, BDMAX(bd));
        if (!prep) {
            const ptrdiff_t ds = w + 5;
            pixel *const dst = malloc(ds * h * PXB);
            fill_pixels(&r, &in, dst, ds * h, PAT_UNIFORM, BDMAX(bd));
            c.mc[f](dst, ds * PXB, src + 3 * ss + 3, ss * PXB, w, h, mx, my HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * h);
            free(dst);
        } else {
            const size_t tn = w * h + 16;
            int16_t *const tmp = malloc(tn * 2);
            fill_i16(&r, &in, tmp, tn, PAT_NEAR_MAX, bd);
            c.mct[f](tmp, src + 3 * ss + 3, ss * PXB, w, h, mx, my HBD(BDMAX(bd)));
            hash_i16(&res, tmp, tn);
            free(tmp);
        }
        free(src);
        fprintf(out, "%s %d %d %d %d %d %d %d %llu %08x %08x\n", prep ? "prep" : "put",
                bd, f, w, h, mx, my, pat, (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

static int pick_step(const uint64_t v) {
    static const int steps[] = { 64, 512, 1024, 2048 };
    if ((v & 7) < 4) return steps[v & 3];
    return 64 + (int) ((v >> 3) % (2048 - 64 + 1));
}

static void gen_mc_scaled(FILE *const out, const int bd, const int prep) {
    uint64_t seed = prep ? 3000000 : 2000000;
    for (int f = 0; f < N_2D_FILTERS; f++)
    for (int wi = 0; wi < N_SIZES; wi++) for (int hi = 0; hi < N_SIZES; hi++)
    for (int rep = 0; rep < 2; rep++) {
        const int w = sizes[wi], h = sizes[hi];
        seed++;
        Rng pr = rng_new(seed);
        const int dx = pick_step(rng_next(&pr));
        const int dy = pick_step(rng_next(&pr));
        const int mx = rng_next(&pr) & 0x3ff;
        const int my = rng_next(&pr) & 0x3ff;
        const int pat = (int) (seed % 3);
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const int cols = ((mx + (w - 1) * dx) >> 10) + 8;
        const int rows = ((my + (h - 1) * dy) >> 10) + 8;
        const ptrdiff_t ss = cols + 3;
        const size_t sn = ss * rows;
        pixel *const src = malloc(sn * PXB);
        fill_pixels(&r, &in, src, sn, pat, BDMAX(bd));
        if (!prep) {
            const ptrdiff_t ds = w + 5;
            pixel *const dst = malloc(ds * h * PXB);
            fill_pixels(&r, &in, dst, ds * h, PAT_UNIFORM, BDMAX(bd));
            c.mc_scaled[f](dst, ds * PXB, src + 3 * ss + 3, ss * PXB, w, h, mx, my, dx, dy
                           HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * h);
            free(dst);
        } else {
            const size_t tn = w * h + 16;
            int16_t *const tmp = malloc(tn * 2);
            fill_i16(&r, &in, tmp, tn, PAT_NEAR_MAX, bd);
            c.mct_scaled[f](tmp, src + 3 * ss + 3, ss * PXB, w, h, mx, my, dx, dy
                            HBD(BDMAX(bd)));
            hash_i16(&res, tmp, tn);
            free(tmp);
        }
        free(src);
        fprintf(out, "%s %d %d %d %d %d %d %d %d %d %llu %08x %08x\n",
                prep ? "prep_scaled" : "put_scaled", bd, f, w, h, mx, my, dx, dy, pat,
                (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

enum { K_AVG, K_W_AVG, K_MASK, K_W_MASK444, K_W_MASK422, K_W_MASK420, N_COMP };
static const char *const comp_names[N_COMP] = {
    "avg", "w_avg", "mask", "w_mask_444", "w_mask_422", "w_mask_420",
};

static void gen_comp(FILE *const out, const int bd) {
    uint64_t seed = 4000000;
    for (int k = 0; k < N_COMP; k++)
    for (int wi = 0; wi < N_SIZES; wi++) for (int hi = 0; hi < N_SIZES; hi++)
    for (int pat = 0; pat < 3; pat++) {
        const int w = sizes[wi], h = sizes[hi];
        seed++;
        Rng pr = rng_new(seed);
        int arg = 0;
        if (k == K_W_AVG) arg = (int) (rng_next(&pr) % 17);
        if (k >= K_W_MASK444) arg = (int) (rng_next(&pr) & 1);
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const size_t tn = w * h;
        int16_t *const t1 = malloc(tn * 2), *const t2 = malloc(tn * 2);
        fill_i16(&r, &in, t1, tn, pat, bd);
        fill_i16(&r, &in, t2, tn, pat, bd);
        const ptrdiff_t ds = w + 3;
        pixel *const dst = malloc(ds * h * PXB);
        fill_pixels(&r, &in, dst, ds * h, PAT_UNIFORM, BDMAX(bd));
        if (k == K_AVG) {
            c.avg(dst, ds * PXB, t1, t2, w, h HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * h);
        } else if (k == K_W_AVG) {
            c.w_avg(dst, ds * PXB, t1, t2, w, h, arg HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * h);
        } else if (k == K_MASK) {
            uint8_t *const m = malloc(tn);
            fill_u8(&r, &in, m, tn, 65);
            c.mask(dst, ds * PXB, t1, t2, w, h, m HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * h);
            free(m);
        } else {
            const int idx = k - K_W_MASK444;
            const int ssh = idx > 0, ssv = idx > 1;
            const size_t mn = (w >> ssh) * (h >> ssv);
            uint8_t *const m = malloc(mn);
            fill_u8(&r, &in, m, mn, 256);
            c.w_mask[idx](dst, ds * PXB, t1, t2, w, h, m, arg HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * h);
            hash_u8(&res, m, mn);
            free(m);
        }
        free(t1);
        free(t2);
        free(dst);
        fprintf(out, "%s %d %d %d %d %d %llu %08x %08x\n", comp_names[k], bd, w, h, arg, pat,
                (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

static void gen_blend(FILE *const out, const int bd) {
    uint64_t seed = 5000000;
    for (int k = 0; k < 3; k++)
    for (int wi = 0; wi < N_SIZES; wi++) for (int hi = 0; hi < N_SIZES; hi++)
    for (int pat = 0; pat < 3; pat++) {
        const int w = sizes[wi], h = sizes[hi];
        if (k == 1 && w > 32) continue;
        if (k == 2 && h > 32) continue;
        seed++;
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const ptrdiff_t ds = w + 3;
        pixel *const dst = malloc(ds * h * PXB), *const tmp = malloc(w * h * PXB);
        fill_pixels(&r, &in, dst, ds * h, pat, BDMAX(bd));
        fill_pixels(&r, &in, tmp, w * h, pat, BDMAX(bd));
        if (k == 0) {
            uint8_t *const m = malloc(w * h);
            fill_u8(&r, &in, m, w * h, 65);
            c.blend(dst, ds * PXB, tmp, w, h, m);
            free(m);
        } else if (k == 1) {
            c.blend_v(dst, ds * PXB, tmp, w, h);
        } else {
            c.blend_h(dst, ds * PXB, tmp, w, h);
        }
        hash_pixels(&res, dst, ds * h);
        free(dst);
        free(tmp);
        fprintf(out, "%s %d %d %d %d %llu %08x %08x\n",
                k == 0 ? "blend" : k == 1 ? "blend_v" : "blend_h", bd, w, h, pat,
                (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

static int rand_range(Rng *const r, const int lo, const int hi) {
    return lo + rng_int(r, hi - lo + 1);
}

static void shear_pair(Rng *const r, int *const a, int *const b, const int ka, const int kb,
                       const int edge)
{
    const int amax = (0xffff / ka) & ~63;
    int va = edge ? amax : rand_range(r, 0, amax / 64) * 64;
    const int bmax = ((0xffff - ka * va) / kb) & ~63;
    int vb = edge ? bmax : rand_range(r, 0, bmax / 64) * 64;
    if (ka * va + kb * vb >= 0x10000) vb -= 64;
    if (rng_next(r) & 1) va = -va;
    if (rng_next(r) & 1) vb = -vb;
    *a = va;
    *b = vb;
}

static void gen_warp(FILE *const out, const int bd) {
    uint64_t seed = 6000000;
    for (int t = 0; t < 2; t++) for (int n = 0; n < 600; n++) {
        seed++;
        Rng pr = rng_new(seed);
        const int pat = (int) (seed % 3);
        const int edge = n % 5 == 0;
        int alpha, beta, gamma, delta;
        if (rng_next(&pr) & 1) {
            shear_pair(&pr, &alpha, &beta, 4, 7, edge);
            shear_pair(&pr, &gamma, &delta, 4, 4, edge);
        } else {
            shear_pair(&pr, &beta, &alpha, 7, 4, edge);
            shear_pair(&pr, &delta, &gamma, 4, 4, edge);
        }
        const int16_t abcd[4] = { alpha, beta, gamma, delta };
        const int mx = (((int) (rng_next(&pr) & 0xffff)) - alpha * 4 - beta * 7) & ~0x3f;
        const int my = (((int) (rng_next(&pr) & 0xffff)) - gamma * 4 - delta * 4) & ~0x3f;
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const ptrdiff_t ss = 20;
        pixel *const src = malloc(ss * 15 * PXB);
        fill_pixels(&r, &in, src, ss * 15, pat, BDMAX(bd));
        if (t == 0) {
            const ptrdiff_t ds = 11;
            pixel *const dst = malloc(ds * 8 * PXB);
            fill_pixels(&r, &in, dst, ds * 8, PAT_UNIFORM, BDMAX(bd));
            c.warp8x8(dst, ds * PXB, src + 3 * ss + 3, ss * PXB, abcd, mx, my HBD(BDMAX(bd)));
            hash_pixels(&res, dst, ds * 8);
            free(dst);
        } else {
            const ptrdiff_t ts = 13;
            int16_t *const tmp = malloc(ts * 8 * 2);
            fill_i16(&r, &in, tmp, ts * 8, PAT_NEAR_MAX, bd);
            c.warp8x8t(tmp, ts, src + 3 * ss + 3, ss * PXB, abcd, mx, my HBD(BDMAX(bd)));
            hash_i16(&res, tmp, ts * 8);
            free(tmp);
        }
        free(src);
        fprintf(out, "%s %d %d %d %d %d %d %d %d %llu %08x %08x\n",
                t ? "warp8x8t" : "warp8x8", bd, alpha, beta, gamma, delta, mx, my, pat,
                (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

static void gen_emu_edge(FILE *const out, const int bd) {
    uint64_t seed = 7000000;
    for (int n = 0; n < 1500;) {
        seed++;
        Rng pr = rng_new(seed);
        const int bw = rand_range(&pr, 1, 160);
        const int bh = rand_range(&pr, 1, 160);
        const int iw = rand_range(&pr, 1, 200);
        const int ih = rand_range(&pr, 1, 200);
        const int x = rand_range(&pr, -bw - 8, iw + 8);
        const int y = rand_range(&pr, -bh - 8, ih + 8);
        const int pat = (int) (seed % 3);
        const int left = iclip(-x, 0, bw - 1), right = iclip(x + bw - iw, 0, bw - 1);
        const int top = iclip(-y, 0, bh - 1), bottom = iclip(y + bh - ih, 0, bh - 1);
        if (left + right >= bw || top + bottom >= bh) continue;
        n++;
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const ptrdiff_t rs = iw + 3, ds = bw + 5;
        pixel *const ref = malloc(rs * ih * PXB), *const dst = malloc(ds * bh * PXB);
        fill_pixels(&r, &in, ref, rs * ih, pat, BDMAX(bd));
        fill_pixels(&r, &in, dst, ds * bh, PAT_UNIFORM, BDMAX(bd));
        c.emu_edge(bw, bh, iw, ih, x, y, dst, ds * PXB, ref, rs * PXB);
        hash_pixels(&res, dst, ds * bh);
        free(ref);
        free(dst);
        fprintf(out, "emu_edge %d %d %d %d %d %d %d %d %llu %08x %08x\n", bd, bw, bh, iw, ih,
                x, y, pat, (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

static void gen_resize(FILE *const out, const int bd) {
    uint64_t seed = 8000000;
    for (int n = 0; n < 800; n++) {
        seed++;
        Rng pr = rng_new(seed);
        const int pat = (int) (seed % 3);
        const int dst_w = rand_range(&pr, 1, 600);
        const int d = rand_range(&pr, 9, 16);
        const int src_w = imax(1, (dst_w * 8 + d / 2) / d);
        const int h = rand_range(&pr, 1, 8);
        const int dx = ((src_w << 14) + (dst_w >> 1)) / dst_w;
        int mx0;
        if (n & 1) {
            mx0 = (int) (rng_next(&pr) & 0x3fff);
        } else {
            const int64_t err = (int64_t) dst_w * dx - ((int64_t) src_w << 14);
            const int64_t x0 = (-(((int64_t) dst_w - src_w) << 13) + (dst_w >> 1)) / dst_w +
                               128 - err / 2;
            mx0 = (int) (x0 & 0x3fff);
        }
        Rng r = rng_new(seed);
        Hash in = hash_new(), res = hash_new();
        const ptrdiff_t ss = src_w + 4, ds = dst_w + 3;
        pixel *const src = malloc(ss * h * PXB), *const dst = malloc(ds * h * PXB);
        fill_pixels(&r, &in, src, ss * h, pat, BDMAX(bd));
        fill_pixels(&r, &in, dst, ds * h, PAT_UNIFORM, BDMAX(bd));
        c.resize(dst, ds * PXB, src, ss * PXB, dst_w, h, src_w, dx, mx0 HBD(BDMAX(bd)));
        hash_pixels(&res, dst, ds * h);
        free(src);
        free(dst);
        fprintf(out, "resize %d %d %d %d %d %d %d %llu %08x %08x\n", bd, dst_w, h, src_w, dx,
                mx0, pat, (unsigned long long) seed, fold(in.h), fold(res.h));
    }
}

void bitfn(mc_gen)(FILE *const out[], const int bd) {
    bitfn(dav1d_mc_dsp_init)(&c);
    gen_mc(out[F_PUT], bd, 0);
    gen_mc(out[F_PREP], bd, 1);
    gen_mc_scaled(out[F_PUT_SCALED], bd, 0);
    gen_mc_scaled(out[F_PREP_SCALED], bd, 1);
    gen_comp(out[F_COMP], bd);
    gen_blend(out[F_BLEND], bd);
    gen_warp(out[F_WARP], bd);
    gen_emu_edge(out[F_EMU_EDGE], bd);
    gen_resize(out[F_RESIZE], bd);
}
