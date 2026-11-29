#include "config.h"

#include <stdint.h>
#include <stdio.h>

#include "src/levels.h"
#include "src/wedge.h"

#include "dsptest.h"

static unsigned digest(const uint8_t *const p, const int n) {
    Hash h = hash_new();
    for (int i = 0; i < n; i++) hash_byte(&h, p[i]);
    return fold(h.h);
}

static const struct { int bs, w, h, ii; } sizes[] = {
    { BS_32x32, 32, 32, 1 }, { BS_32x16, 32, 16, 1 }, { BS_32x8, 32, 8, 0 },
    { BS_16x32, 16, 32, 1 }, { BS_16x16, 16, 16, 1 }, { BS_16x8, 16, 8, 1 },
    { BS_8x32, 8, 32, 0 }, { BS_8x16, 8, 16, 1 }, { BS_8x8, 8, 8, 1 },
};

int main(const int argc, char **const argv) {
    if (argc != 2) {
        fprintf(stderr, "usage: %s outdir\n", argv[0]);
        return 2;
    }
    char path[4096];
    snprintf(path, sizeof(path), "%s/wedge.txt", argv[1]);
    FILE *const out = fopen(path, "w");
    if (!out) {
        perror(path);
        return 1;
    }
    dav1d_init_ii_wedge_masks();
    for (int c = 0; c < 3; c++)
    for (size_t s = 0; s < sizeof(sizes) / sizeof(*sizes); s++) {
        const int bs = sizes[s].bs;
        const int n = (sizes[s].w >> (c > 0)) * (sizes[s].h >> (c > 1));
        for (int sign = 0; sign < 2; sign++) for (int idx = 0; idx < 16; idx++)
            fprintf(out, "wedge %d %d %d %d %08x\n", c, bs, sign, idx,
                    digest(WEDGE_MASK(c, bs, sign, idx), n));
        if (!sizes[s].ii) continue;
        for (int mode = 0; mode < N_INTER_INTRA_PRED_MODES; mode++) {
            const Av1Block b = { .interintra_type = INTER_INTRA_BLEND, .interintra_mode = mode };
            fprintf(out, "ii %d %d %d %08x\n", c, bs, mode, digest(II_MASK(c, bs, &b), n));
        }
    }
    if (fclose(out)) {
        perror(path);
        return 1;
    }
    return 0;
}
