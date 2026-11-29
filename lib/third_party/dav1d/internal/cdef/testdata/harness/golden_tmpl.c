#include "config.h"

#include "src/cdef_tmpl.c"
#include "dsptest.h"
#include "postfilter.h"

#define BYTES(x) ((x) * (ptrdiff_t) sizeof(pixel))

#define CASES 600

static void fb_case(FILE *const out, const int kernel, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    const int bdm8 = bd - 8;
    const int max = (1 << bd) - 1;
    const int w = kernel == 0 ? 8 : 4, h = kernel == 2 ? 4 : 8;
    const int stride = 16;
    pixel dst[8 * 16], top[2 * 16], bottom[2 * 16], left[8][2];

    const int edges = rng_int(&r, 16);
    const int amp = rng_amp(&r, bd);
    const int base = rng_range(&r, 0, max);
    for (int i = 0; i < 2 * 16; i++) {
        const int noise = rng_range(&r, -amp, amp);
        top[i] = clipi(base + noise, 0, max);
    }
    for (int y = 0; y < h; y++)
        for (int x = 0; x < 2; x++) {
            const int noise = rng_range(&r, -amp, amp);
            left[y][x] = clipi(base + noise, 0, max);
        }
    for (int i = 0; i < h * 16; i++) {
        const int noise = rng_range(&r, -amp, amp);
        dst[i] = clipi(base + noise, 0, max);
    }
    for (int i = 0; i < 2 * 16; i++) {
        const int noise = rng_range(&r, -amp, amp);
        bottom[i] = clipi(base + noise, 0, max);
    }

    static const int sec_values[4] = { 0, 1, 2, 4 };
    const int pri = rng_range(&r, 0, 15) << bdm8;
    int sec = sec_values[rng_int(&r, 4)] << bdm8;
    if (!pri && !sec) sec = 1 << bdm8;
    int damping = rng_range(&r, 3, 6) + bdm8;
    damping -= rng_int(&r, 2);
    const int dir = rng_range(&r, 0, 7);

    hash_i32(&in, edges);
    hash_pixels(&in, top, 2 * 16);
    hash_pixels(&in, &left[0][0], h * 2);
    hash_pixels(&in, dst, h * 16);
    hash_pixels(&in, bottom, 2 * 16);
    hash_i32(&in, pri);
    hash_i32(&in, sec);
    hash_i32(&in, damping);
    hash_i32(&in, dir);

    cdef_filter_block_c(dst, BYTES(stride), (const pixel (*)[2]) left, top + 2, bottom + 2,
                        pri, sec, dir, damping, w, h, edges HBD((1 << bd) - 1));
    hash_pixels(&res, dst, h * 16);
    fprintf(out, "%d %llu %08x %08x\n", kernel, (unsigned long long) seed, fold(in.h), fold(res.h));
}

static void dir_case(FILE *const out, const int bd, const uint64_t seed) {
    Rng r = rng_new(seed);
    Hash in = hash_new(), res = hash_new();
    const int bdm8 = bd - 8;
    const int max = (1 << bd) - 1;
    pixel img[8 * 8];
    const int amp = rng_amp(&r, bd);
    const int base = rng_range(&r, 0, max);
    const int dx = rng_range(&r, -2, 2);
    const int dy = rng_range(&r, -2, 2);
    const int slope = rng_range(&r, 0, 8) << bdm8;
    for (int y = 0; y < 8; y++)
        for (int x = 0; x < 8; x++) {
            const int noise = rng_range(&r, -amp, amp);
            img[y * 8 + x] = clipi(base + (x * dx + y * dy) * slope + noise, 0, max);
        }
    hash_pixels(&in, img, 64);
    unsigned var;
    const int d = cdef_find_dir_c(img, BYTES(8), &var HBD((1 << bd) - 1));
    hash_i32(&res, d);
    hash_i32(&res, var);
    fprintf(out, "%llu %08x %08x\n", (unsigned long long) seed, fold(in.h), fold(res.h));
}

void bitfn(gen)(FILE *const out[], const int bd) {
    for (int kernel = 0; kernel < 3; kernel++)
        for (int i = 0; i < CASES; i++)
            fb_case(out[0], kernel, bd, (uint64_t) kernel << 32 | (uint64_t) bd << 24 | i);
    for (int i = 0; i < CASES; i++)
        dir_case(out[1], bd, (uint64_t) 3 << 32 | (uint64_t) bd << 24 | i);
}
