# itx golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/itx`.

Each line of `itx<bitdepth>.txt.gz` is one call of `itxfm_add[tx][txtp]`:

    bitdepth tx txtp eob cmode seed input-digest output-digest

- `tx` and `txtp` are dav1d's `RectTxfmSize` and `TxfmType`.
- `eob` takes five positions for each pair: 0, 1, two random ones and the last.
- `cmode` is the kind of coefficient: 0 small, 1 the largest magnitude, 2 the whole range.

Both digests cover the destination, its padding and the 32x32 coefficient buffer.
