#include "config.h"

#include <stdint.h>
#include <stdio.h>
#include <string.h>

#include "common/bitdepth.h"
#include "common/intops.h"
#include "src/itx.h"
#include "src/levels.h"
#include "src/scan.h"
#include "src/tables.h"

#include "dsptest.h"

static int rand_pixel(Rng *r, int pmode, int bdmax) {
    return pmode == 0 ? 0 : pmode == 1 ? bdmax : rng_int(r, bdmax + 1);
}

static void itx_case(FILE *f, const Dav1dInvTxfmDSPContext *c, int bd,
                     int tx, int txtp, int eob, int cmode, uint64_t seed)
{
    static pixel dst[64 * 80];
    static coef cf[1024];
    const int bdmax = (1 << bd) - 1;
    const TxfmInfo *t = &dav1d_txfm_dimensions[tx];
    const int w = 4 * t->w, h = 4 * t->h;
    const int stride = w + 16;
    const int slw = imin(t->lw, TX_32X32), slh = imin(t->lh, TX_32X32);
    const int cfmax = (128 << (bd == 8 ? 8 : bd)) - 1;
    const int cls = dav1d_tx_type_class[txtp];

    Rng r = rng_new(seed);
    const int pmode = rng_int(&r, 4);
    for (int i = 0; i < h * stride; i++)
        dst[i] = rand_pixel(&r, pmode, bdmax);
    memset(cf, 0, sizeof(cf));
    for (int i = 0; i <= eob; i++) {
        int rc;
        if (cls == TX_CLASS_2D) {
            rc = dav1d_scans[tx][i];
        } else if (cls == TX_CLASS_H) {
            rc = i;
        } else {
            const int x = i & ((4 << slw) - 1), y = i >> (slw + 2);
            rc = (x << (slh + 2)) | y;
        }
        if (i != eob && rng_int(&r, 3) == 0)
            continue;
        int v;
        if (cmode == 0) {
            const int k = rng_int(&r, 12);
            v = (int)(rng_next(&r) & ((1U << k) - 1));
            if (rng_next(&r) & 1)
                v = -v;
        } else if (cmode == 1) {
            v = (rng_next(&r) & 1) ? -cfmax - 1 : cfmax;
        } else {
            v = rng_int(&r, 2 * cfmax + 2) - cfmax - 1;
        }
        if (!v)
            v = 1;
        cf[rc] = v;
    }

    Hash in = hash_new();
    hash_pixels(&in, dst, h * stride);
    for (int i = 0; i < 1024; i++)
        hash_i32(&in, cf[i]);

    c->itxfm_add[tx][txtp](dst, stride * sizeof(pixel), cf, eob HBD(bdmax));

    Hash out = hash_new();
    hash_pixels(&out, dst, h * stride);
    for (int i = 0; i < 1024; i++)
        hash_i32(&out, cf[i]);
    fprintf(f, "%d %d %d %d %d %llu %08x %08x\n", bd, tx, txtp, eob, cmode,
            (unsigned long long)seed, fold(in.h),
            fold(out.h));
}

static void gen_itx(FILE *f, int bd, uint64_t *seed) {
    Dav1dInvTxfmDSPContext c;
    memset(&c, 0, sizeof(c));
    bitfn(dav1d_itx_dsp_init)(&c, bd);
    for (int tx = 0; tx < N_RECT_TX_SIZES; tx++) {
        const TxfmInfo *t = &dav1d_txfm_dimensions[tx];
        const int n = imin(4 * t->w, 32) * imin(4 * t->h, 32);
        for (int txtp = 0; txtp < N_TX_TYPES_PLUS_LL; txtp++) {
            if (!c.itxfm_add[tx][txtp])
                continue;
            Rng r = rng_new(*seed ^ 0x5eed);
            int eobs[5];
            eobs[0] = 0;
            eobs[1] = imin(1, n - 1);
            eobs[2] = rng_int(&r, n);
            eobs[3] = rng_int(&r, n);
            eobs[4] = n - 1;
            for (int e = 0; e < 5; e++)
                for (int cmode = 0; cmode < 3; cmode++)
                    itx_case(f, &c, bd, tx, txtp, eobs[e], cmode, (*seed)++);
        }
    }
}

void bitfn(gen)(FILE *const out[], const int bd) {
    uint64_t seed = (uint64_t)bd << 32;
    gen_itx(out[0], bd, &seed);
}
