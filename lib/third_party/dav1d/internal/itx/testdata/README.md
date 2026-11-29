# itx golden vectors

`itx<bitdepth>.txt.gz` were written by dav1d 1.5.3's C `itxfm_add`
kernels, through the harness in `harness/`, built and run as
`../../dsptest/testdata/README.md` describes with
`pkg=lib/third_party/dav1d/internal/itx`.

Each line is one call of `itxfm_add[tx][txtp]`:

    bitdepth tx txtp eob cmode seed input-digest output-digest

`tx` and `txtp` are dav1d's RectTxfmSize and TxfmType. Each pair dav1d
implements gets five end-of-block positions: the DC-only 0, 1, two random
ones and the last coefficient. Each position is tried with three kinds of
coefficient: small random values (`cmode` 0), the largest magnitude the
decoder lets through at that bitdepth (1), and random values over that
whole range (2). Coefficients are placed where dav1d's decoder places them for
the type's class. Coded coefficients before the end of the block are
dropped at random, and the coefficient at the end of the block is never
zero. The destination holds zeros, the pixel maximum or random pixels,
with 16 pixels of padding to the right of each row. The input digest
covers the destination and the 32x32 coefficient buffer, and the output
digest covers both again after the call, so a kernel that writes outside
its block or does not zero the coefficients it read fails too.
