# ipred golden vectors

These files were written by dav1d 1.5.3's C intra predictors through the
harness in `harness/`, built and run as `../../dsptest/testdata/README.md`
describes, with `pkg=lib/third_party/dav1d/internal/ipred`. Each line is
one call. Its first field names the kernel, then come its parameters,
the seed, and the input and output digests.

- `ipred<bitdepth>.txt.gz`: `ipred bitdepth mode w h angle maxw maxh seed`,
  a call of `intra_pred[mode]`. It covers every non-directional mode at
  every block size with sides of 4 to 64 and a ratio up to 4:1, and every
  directional angle that a base angle and an angle delta give. Each angle
  is tried with no flags, with the edge filter, with the edge filter for a
  smooth neighbour, and with the smooth flag alone. The filter-intra
  modes 0 to 4 are covered up to 32x32. The edge around the top-left
  pixel at offset 144 is all zeros, all pixel maxima or random, and the
  output digest covers the whole destination of stride 80.
- `cfl<bitdepth>.txt.gz`: `cflac bitdepth layout cw ch wpad hpad seed`,
  a call of `cfl_ac[layout-1]` for every layout and chroma size, with no
  padding, the most padding or random padding. Also `cflpred bitdepth mode
  w h alpha seed`, a call of `cfl_pred[mode]` for the four DC modes,
  alphas across [-16, 16] and AC values over their whole range.
- `pal<bitdepth>.txt.gz`: `pal bitdepth w h seed`, a call of `pal_pred`.
- `edge<bitdepth>.txt.gz`: `edge bitdepth seed`, a call of
  `dav1d_prepare_intra_edges`. All of its arguments come from the seed:
  transform size, position, tile and picture ends, edge availability,
  edge flags, superblock top edge or none, every coded mode (including
  filter intra), angle delta and edge filter. The output digest covers the
  whole edge buffer, the returned mode and the returned angle.
