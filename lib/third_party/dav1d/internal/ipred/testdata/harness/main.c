#include "dsptest.h"

void gen_8bpc(FILE *const out[], int bd);
void gen_16bpc(FILE *const out[], int bd);

int main(int argc, char **argv) {
    static const char *const names[] = { "ipred", "cfl", "pal", "edge" };
    return dsptest_main(argc, argv, names, 4, gen_8bpc, gen_16bpc);
}
