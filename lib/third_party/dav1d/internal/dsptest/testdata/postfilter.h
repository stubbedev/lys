#ifndef DSPTEST_POSTFILTER_H
#define DSPTEST_POSTFILTER_H

#include "dsptest.h"

static inline int rng_range(Rng *const r, const int lo, const int hi) {
    return lo + rng_int(r, hi - lo + 1);
}

static inline int rng_amp(Rng *const r, const int bd) {
    static const int amps[13] = { 0, 1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 64, 255 };
    const int a = amps[rng_int(r, 13)];
    return a == 255 ? (1 << bd) - 1 : a << (bd - 8);
}

static inline int clipi(const int v, const int lo, const int hi) {
    return v < lo ? lo : v > hi ? hi : v;
}

#endif
