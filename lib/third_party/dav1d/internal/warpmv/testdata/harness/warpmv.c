#include "config.h"

#include <stdint.h>
#include <stdio.h>

#include "src/levels.h"
#include "src/warpmv.h"

#include "dsptest.h"

static int rand_range(Rng *const r, const int lo, const int hi) {
    return lo + rng_int(r, hi - lo + 1);
}

static void random_matrix(Rng *const r, int32_t *const mat, const int n) {
    int lo2 = 1, hi2 = 0x7fffff, lo3 = -0x7fffff, hi3 = 0x7fffff, lo5 = -0x7fffff;
    switch (n % 4) {
    case 0: lo2 = lo5 = 0x10000 - 0x2000; hi2 = 0x10000 + 0x2000; lo3 = -0x2000; hi3 = 0x2000; break;
    case 1: lo2 = lo5 = 0xe001; hi2 = 0x11fff; lo3 = -0x1fff; hi3 = 0x1fff; break;
    case 2: lo2 = lo5 = -0x20000; hi2 = 0x40000; lo3 = -0x40000; hi3 = 0x40000; break;
    }
    mat[2] = rand_range(r, lo2, hi2);
    mat[3] = rand_range(r, lo3, hi3);
    mat[4] = rand_range(r, lo3, hi3);
    mat[5] = rand_range(r, lo5, n % 4 == 3 ? 0x7fffff : hi2);
    mat[0] = rand_range(r, -0x800000, 0x7fffff);
    mat[1] = rand_range(r, -0x800000, 0x7fffff);
}

static const int dims[] = { 1, 2, 4, 8, 16, 32 };

static void gen_shear(FILE *const out) {
    Rng r = rng_new(1);
    for (int n = 0; n < 1500; n++) {
        Dav1dWarpedMotionParams wm = { 0 };
        random_matrix(&r, wm.matrix, n);
        if (wm.matrix[2] > 0x1ffff) wm.matrix[2] = 1 + wm.matrix[2] % 0x1ffff;
        const int invalid = dav1d_get_shear_params(&wm);
        fprintf(out, "shear %d %d %d %d %d %d %d %d %d\n", wm.matrix[2], wm.matrix[3],
                wm.matrix[4], wm.matrix[5], invalid, wm.u.p.alpha, wm.u.p.beta,
                wm.u.p.gamma, wm.u.p.delta);
    }
}

static void gen_affine_mv2d(FILE *const out) {
    Rng r = rng_new(2);
    for (int n = 0; n < 1000; n++) {
        Dav1dWarpedMotionParams wm = { 0 };
        random_matrix(&r, wm.matrix, n % 2);
        const int bw4 = dims[rng_int(&r, 6)];
        const int bh4 = dims[rng_int(&r, 6)];
        const int bx4 = rand_range(&r, 0, 2048);
        const int by4 = rand_range(&r, 0, 2048);
        mv m;
        m.y = rand_range(&r, -0x3fff, 0x3fff);
        m.x = rand_range(&r, -0x3fff, 0x3fff);
        dav1d_set_affine_mv2d(bw4, bh4, m, &wm, bx4, by4);
        fprintf(out, "affine_mv2d %d %d %d %d %d %d %d %d %d %d %d %d\n", bw4, bh4, m.y, m.x,
                bx4, by4, wm.matrix[2], wm.matrix[3], wm.matrix[4], wm.matrix[5],
                wm.matrix[0], wm.matrix[1]);
    }
}

static void gen_find_affine(FILE *const out) {
    Rng r = rng_new(3);
    for (int n = 0; n < 1600; n++) {
        const int np = rand_range(&r, 1, 8);
        const int bw4 = dims[rng_int(&r, 6)];
        const int bh4 = dims[rng_int(&r, 6)];
        const int bx4 = rand_range(&r, 0, 1024);
        const int by4 = rand_range(&r, 0, 1024);
        mv m;
        m.y = rand_range(&r, -0x800, 0x800);
        m.x = rand_range(&r, -0x800, 0x800);
        const int spread = n % 3 == 0 ? 64 : n % 3 == 1 ? 512 : 4096;
        const int degenerate = n % 50 == 0;
        int pts[8][2][2];
        for (int i = 0; i < np; i++) {
            const int sx = degenerate ? 4 : rand_range(&r, -spread, spread);
            const int sy = degenerate ? 4 : rand_range(&r, -spread, spread);
            const int ex = rand_range(&r, -300, 300);
            const int ey = rand_range(&r, -300, 300);
            pts[i][0][0] = sx + (2 * bw4 - 1) * 8;
            pts[i][0][1] = sy + (2 * bh4 - 1) * 8;
            pts[i][1][0] = pts[i][0][0] + m.x + ex;
            pts[i][1][1] = pts[i][0][1] + m.y + ey;
        }
        Dav1dWarpedMotionParams wm = { 0 };
        const int invalid = dav1d_find_affine_int((const int (*)[2][2]) pts, np, bw4, bh4, m,
                                                  &wm, bx4, by4);
        fprintf(out, "find_affine %d %d %d %d %d %d %d", np, bw4, bh4, m.y, m.x, bx4, by4);
        for (int i = 0; i < np; i++)
            fprintf(out, " %d %d %d %d", pts[i][0][0], pts[i][0][1], pts[i][1][0], pts[i][1][1]);
        fprintf(out, " %d", invalid);
        for (int i = 0; i < 6; i++) fprintf(out, " %d", wm.matrix[i]);
        fprintf(out, "\n");
    }
}

int main(const int argc, char **const argv) {
    if (argc != 2) {
        fprintf(stderr, "usage: %s outdir\n", argv[0]);
        return 2;
    }
    char path[4096];
    snprintf(path, sizeof(path), "%s/warpmv.txt", argv[1]);
    FILE *const out = fopen(path, "w");
    if (!out) {
        perror(path);
        return 1;
    }
    gen_shear(out);
    gen_affine_mv2d(out);
    gen_find_affine(out);
    if (fclose(out)) {
        perror(path);
        return 1;
    }
    return 0;
}
