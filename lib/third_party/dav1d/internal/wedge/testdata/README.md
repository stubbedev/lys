# wedge golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/wedge`.

Each line of `wedge.txt.gz` is one mask of `dav1d_init_ii_wedge_masks`:

    wedge c bs sign idx digest
    ii c bs mode digest

- `c` is the layout: 0 for 4:4:4, 1 for 4:2:2 and 2 for 4:2:0.
- `bs` is dav1d's `BlockSize`, `mode` the inter-intra mode.
- `wedge` is `WEDGE_MASK(c, bs, sign, idx)`, and `ii` is `II_MASK` of an `INTER_INTRA_BLEND`
  block.

The digest covers the samples a block of that size reads in that layout.
