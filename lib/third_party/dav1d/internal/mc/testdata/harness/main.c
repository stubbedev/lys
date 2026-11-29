#include <stdio.h>

#include "dsptest.h"

#include "mc.h"

int main(int argc, char **argv) {
    static const char *const names[N_FAMILIES] = {
        [F_PUT] = "put", [F_PREP] = "prep", [F_PUT_SCALED] = "put_scaled",
        [F_PREP_SCALED] = "prep_scaled", [F_COMP] = "comp", [F_BLEND] = "blend",
        [F_WARP] = "warp", [F_EMU_EDGE] = "emu_edge", [F_RESIZE] = "resize",
    };
    return dsptest_main(argc, argv, names, N_FAMILIES, mc_gen_8bpc, mc_gen_16bpc);
}
