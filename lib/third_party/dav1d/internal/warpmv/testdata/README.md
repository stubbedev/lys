# warpmv golden vectors

`warpmv.txt.gz` was written by dav1d 1.5.3's C `warpmv.c`, through the
harness in `harness/`, built and run as `../../dsptest/testdata/README.md`
describes with `pkg=lib/third_party/dav1d/internal/warpmv`. Each line is
one call, its inputs and then dav1d's results:

    shear m2 m3 m4 m5 invalid alpha beta gamma delta
    affine_mv2d bw4 bh4 mv.y mv.x bx4 by4 m2 m3 m4 m5 m0 m1
    find_affine np bw4 bh4 mv.y mv.x bx4 by4 (src.x src.y dst.x dst.y)×np invalid m0..m5

The matrices are drawn from four ranges by turn: global motion's, the
clipped range `find_affine_int` produces, and two far wider ones. shear
keeps `m2` below 2^17, as both of dav1d's sources of models do, since a
larger one shifts past 31 bits in dav1d's C. affine_mv2d takes its
matrices from the first two ranges only, where dav1d's 32-bit arithmetic
does not overflow. find_affine fits 1 to 8 point pairs spread by 64, 512 or
4096 eighth pixels, every 50th case all at one point, so the determinant
is 0.
