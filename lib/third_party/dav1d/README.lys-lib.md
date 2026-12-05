# dav1d 1.5.3, ported to Go for lys-lib

A port of [dav1d](https://code.videolan.org/videolan/dav1d) 1.5.3 'Sonic'
(BSD 2-Clause, LICENSE), VideoLAN's AV1 decoder, to pure Go: AVIF pictures
and AV1 sequences decode bit-exactly as dav1d decodes them, with no C and
no assembly. Its packages are part of the lys-lib module and imported as
`github.com/stubbedev/lys/lib/third_party/dav1d/...`.

## What is ported

dav1d's portable C, function by function, keeping its structure and names
(Go-cased) so a diff against upstream stays readable. Pixel templating
(dav1d's `*_tmpl.c`, built once per bitdepth) is Go generics over
`levels.Pixel` (`uint8 | uint16`); `bitdepth_max` is passed as dav1d
passes it.

| package | dav1d sources |
|---|---|
| `dav1d` | `include/dav1d/dav1d.h`'s API as lys uses it |
| `internal/levels` | `levels.h`, `headers.h`'s enums and the shared parts of `tables.c`, `scan.c` |
| `internal/obu` | `getbits.c`, the header parsing of `obu.c` |
| `internal/msac` | `msac.c` |
| `internal/cdf` | `cdf.c` |
| `internal/decode` | the OBU loop of `obu.c`, `lib.c`, `picture.c`, `decode.c`, `recon_tmpl.c`, `refmvs.c`, `lf_mask.c`, `lf_apply_tmpl.c`, `cdef_apply_tmpl.c`, `lr_apply_tmpl.c`, `fg_apply_tmpl.c`, `intra_edge.c`, `pal.c`, `qm.c`, `dequant_tables.c`, `env.h`, `ctx.h` |
| `internal/itx`, `internal/ipred` | `itx_1d.c`, `itx_tmpl.c`, `ipred_tmpl.c`, `ipred_prepare_tmpl.c` |
| `internal/mc`, `internal/wedge`, `internal/warpmv` | `mc_tmpl.c`, `wedge.c`, `warpmv.c` |
| `internal/loopfilter`, `internal/cdef`, `internal/looprestoration`, `internal/filmgrain` | their `*_tmpl.c` |

The default CDFs (`cdf.c`), the quantizer matrices (`qm.c`, after
`dav1d_init_qm_tables` has expanded them) and the dequantization tables
(`dequant_tables.c`) were dumped from dav1d's own C, compiled from the
1.5.3 sources, into `internal/cdf/tables.go` and `internal/decode/qmtables.go`.

## What is left out

- All assembly, and dav1d's thread pool and task scheduler
  (`thread_task.c`): frames decode one at a time, and dav1d's two-pass
  frame-thread path (`frame_thread.pass`) and the `lowest_px` bookkeeping
  it needs are not ported. In its place, see below, tile columns and the
  in-loop filters run on goroutines of their own.
- The picture allocator callbacks, logging, metadata OBUs (HDR10, ITU-T
  T.35) and `Dav1dDataProps`.
- Settings beyond the operating point, all-layers choice, frame size limit
  and thread count: strict standard compliance is off (dav1d's library
  default), every frame type is decoded, film grain is applied and
  invisible frames are not output.

## What lys changed

- Errors name what failed instead of `DAV1D_ERR(EINVAL)`, and a corrupt or
  truncated stream returns an error and never panics.
- dav1d stores coefficients as `int16_t` at 8 bits and `int32_t` above;
  here they are `int32` at every bitdepth. The decoder clips to the same
  range, so the results are identical.
- dav1d's intra edge tree is a static structure built at init; here a node
  is derived from its level and its top-right and bottom-left availability
  when the partition is read, as no lys package runs code at import.
- Pictures are reference counted and their planes recycled through a pool
  per decoder. Output pictures are copied into `uint16` planes of their own,
  so a caller may keep or release them on any goroutine.

- `Settings.FrameSizeLimit` of 0 is 16384x16384 pixels (libavif's default
  image size limit) instead of dav1d's no limit, so no stream can make the
  decoder allocate without bound.
- Threading (`Settings.Threads`, 0 for lys-lib's `parallel.Background`, one fewer than GOMAXPROCS): with three or more,
  the tile columns of a superblock row decode on up to Threads-1
  goroutines, each with its own task context, and with two or more each
  row's deblocking, CDEF, superres and loop restoration
  run on a goroutine of their own while the following rows decode. That is
  sound because a row's filters change only that row and the bottom of the
  row above, while decoding a row reads the pre-filter edge dav1d keeps in
  `ipred_edge`, never the filtered pixels above it. dav1d's own tile
  threading, which also filters superblock rows in parallel with each other
  through per-row line buffers, is not ported. The output does not depend
  on the thread count; `TestBitExactWithDav1d` checks one and four.

## Verified against upstream

Every stream in `testdata` decodes to the same planes as the dav1d 1.5.3
CLI gives (`TestBitExactWithDav1d` and `TestAOMVectors` compare the md5
dav1d's md5 muxer writes); `testdata/README` lists how each was made, and
`testdata/aom` holds the small AOMedia test vectors libaom's test suite
decodes, with the larger ones read from `LYS_DAV1D_AOM_VECTORS` when set.
A 4000x3000 photograph (avifenc -s 6 -q 60) decodes bit-exactly too, in
0.65 s on one core and about 0.3 s on four (i5-10400F; dav1d 1.5.3 with its
assembly takes 0.20 s on one core).
