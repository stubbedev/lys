# wedge golden vectors

`wedge.txt.gz` was written by dav1d 1.5.3's `dav1d_init_ii_wedge_masks`,
through the harness in `harness/`, built and run as
`../../dsptest/testdata/README.md` describes with
`pkg=lib/third_party/dav1d/internal/wedge`.

Each line is one mask, for every layout `c` (0 for 4:4:4, 1 for 4:2:2, 2
for 4:2:0) and every block size `bs` (dav1d's BlockSize) that has it:

    wedge c bs sign idx digest
    ii c bs mode digest

`wedge` is `WEDGE_MASK(c, bs, sign, idx)`, `ii` is `II_MASK` of an
`INTER_INTRA_BLEND` block with inter-intra mode `mode`. The digest covers
the samples a block of that size reads in that layout's plane: the block's
width times its height, each halved where the layout subsamples.
