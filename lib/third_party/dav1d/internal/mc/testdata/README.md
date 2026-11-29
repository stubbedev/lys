# mc golden vectors

`<family><bitdepth>.txt.gz` were written by dav1d 1.5.3's C `mc_tmpl.c`
kernels, through the harness in `harness/`, built and run as
`../../dsptest/testdata/README.md` describes with
`pkg=lib/third_party/dav1d/internal/mc`.

Each line is one kernel call: its name and parameters, then the case's
seed, the digest of every input buffer as it was drawn and the digest of
the output buffers after the call. The parameters of a case are drawn from
`rng_new(seed)` and written out; its buffers are then drawn, in the order
listed, from a second `rng_new(seed)`. A pixel buffer is `pat` 0 uniform
in `[0, max]`, 1 each sample 0 or max, 2 within 3 of max; an intermediate
buffer is 0 uniform over the range prep produces at that bitdepth, 1 each
sample one end of it, 2 any int16. Every destination is prefilled and
hashed whole, row padding included, so a kernel that writes outside its
block fails too. Sizes `w` and `h` run over 2, 4, ..., 128.

| family | line | buffers |
|---|---|---|
| put | `put bd filter2d w h mx my pat` | src (stride w+16, h+7 rows, block at 3,3), dst (stride w+5, uniform) |
| prep | `prep bd filter2d w h mx my pat` | src as put, tmp (w·h+16, any int16) |
| put_scaled | `put_scaled bd filter2d w h mx my dx dy pat` | src (just covering the taps, block at 3,3), dst as put |
| prep_scaled | `prep_scaled bd filter2d w h mx my dx dy pat` | src as put_scaled, tmp as prep |
| comp | `avg`, `w_avg`, `mask`, `w_mask_444/422/420`: `bd w h arg pat` | tmp1, tmp2, dst (stride w+3, uniform), mask (`mask`: 0..64; `w_mask`: any byte, hashed again as output) |
| blend | `blend`, `blend_v`, `blend_h`: `bd w h pat` | dst (stride w+3), tmp, mask (`blend`: 0..64) |
| warp | `warp8x8`, `warp8x8t`: `bd alpha beta gamma delta mx my pat` | src (stride 20, 15 rows, block at 3,3), dst (stride 11, uniform) or tmp (stride 13, any int16) |
| emu_edge | `emu_edge bd bw bh iw ih x y pat` | ref (stride iw+3), dst (stride bw+5, uniform) |
| resize | `resize bd dst_w h src_w dx mx0 pat` | src (stride src_w+4), dst (stride dst_w+3, uniform) |

put and prep cover every filter pair with `(mx, my)` both zero, either
zero and both nonzero, the positions rotating through 1..15. The scaled
steps `dx` and `dy` are half the time 64, 512, 1024 or 2048 (the range
AV1's reference scaling allows) and otherwise uniform in it, from a random
1/1024-pixel position. The warp shears are multiples of 64 inside the
bounds `dav1d_get_shear_params` accepts, a fifth of them at those bounds,
with `mx` and `my` derived as dav1d's `warp_affine` derives them.
emu_edge places blocks of up to 160×160 anywhere up to 8 samples beyond
any edge of pictures of up to 200×200. resize upscales by 9/8 to 2, from
dav1d's superres start position or a random one.
