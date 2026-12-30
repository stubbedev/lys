# dav1d

A port of dav1d's AV1 decoder to Go, without C or assembly. It decodes bit-exactly as
dav1d does.

- **Upstream:** [dav1d](https://code.videolan.org/videolan/dav1d) 1.5.3
- **Licence:** BSD 2-Clause (`LICENSE`)
- **Used by:** `avif`

| Package | dav1d sources |
|---|---|
| `dav1d` | the API of `include/dav1d/dav1d.h` that lys uses |
| `internal/levels` | `levels.h`, enums of `headers.h`, the shared parts of `tables.c`, `scan.c` |
| `internal/obu` | `getbits.c`, the header parsing of `obu.c` |
| `internal/msac`, `internal/cdf` | `msac.c`, `cdf.c` |
| `internal/decode` | the OBU loop of `obu.c`, `lib.c`, `picture.c`, `decode.c`, `recon_tmpl.c`, `refmvs.c`, `lf_mask.c`, the `*_apply_tmpl.c` files, `intra_edge.c`, `pal.c`, `qm.c`, `dequant_tables.c`, `env.h`, `ctx.h` |
| `internal/itx`, `internal/ipred` | `itx_1d.c`, `itx_tmpl.c`, `ipred_tmpl.c`, `ipred_prepare_tmpl.c` |
| `internal/mc`, `internal/wedge`, `internal/warpmv` | `mc_tmpl.c`, `wedge.c`, `warpmv.c` |
| `internal/loopfilter`, `internal/cdef`, `internal/looprestoration`, `internal/filmgrain` | their `*_tmpl.c` |

`internal/cdf/tables.go` and `internal/decode/qmtables.go` hold tables dumped from
dav1d's compiled C.

## Differences from upstream

- No assembly, thread pool, frame threads, allocator callbacks, logging, metadata OBUs or
  `Dav1dDataProps`.
- Settings are the operating point, all layers, the frame size limit and the thread
  count. Film grain is always applied.
- `Settings.FrameSizeLimit` of 0 is 16384x16384 pixels, not unlimited.
- `Settings.Threads` runs tile columns and in-loop filters on goroutines; 0 is
  `parallel.Background`. The output does not depend on it.
- Errors name what failed. A corrupt stream returns an error and never panics.
- Coefficients are `int32` at every bit depth.
- An intra edge node is derived when it is read, not from a tree built at start.
- Output pictures are copies in `uint16` planes, which any goroutine may keep.

## Tests

The streams in `testdata` decode to the md5 that the dav1d CLI gives; `testdata/README`
lists how each was made. `testdata/aom` has AOMedia's small test vectors, and
`LYS_DAV1D_AOM_VECTORS` names a directory with the larger ones.
