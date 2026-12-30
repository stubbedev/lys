# warpmv golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/warpmv`.

Each line of `warpmv.txt.gz` is one call, its inputs and then dav1d's results:

    shear m2 m3 m4 m5 invalid alpha beta gamma delta
    affine_mv2d bw4 bh4 mv.y mv.x bx4 by4 m2 m3 m4 m5 m0 m1
    find_affine np bw4 bh4 mv.y mv.x bx4 by4 (src.x src.y dst.x dst.y)×np invalid m0..m5

`shear` keeps `m2` below 2^17, and `affine_mv2d` keeps its matrices where dav1d's 32-bit
arithmetic does not overflow. `find_affine` fits 1 to 8 point pairs.
