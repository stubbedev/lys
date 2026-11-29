#ifndef MC_HARNESS_H
#define MC_HARNESS_H

#include <stdio.h>

enum { PAT_UNIFORM, PAT_EXTREMES, PAT_NEAR_MAX };

enum {
    F_PUT, F_PREP, F_PUT_SCALED, F_PREP_SCALED, F_COMP, F_BLEND, F_WARP, F_EMU_EDGE, F_RESIZE,
    N_FAMILIES
};

static const int sizes[] = { 2, 4, 8, 16, 32, 64, 128 };
#define N_SIZES 7

static inline int prep_lo(const int bd) { return bd == 8 ? -5132 : bd == 10 ? -28780 : -28794; }
static inline int prep_hi(const int bd) { return bd == 8 ? 9212 : bd == 10 ? 28764 : 28791; }

void mc_gen_8bpc(FILE *const out[], int bd);
void mc_gen_16bpc(FILE *const out[], int bd);

#endif
