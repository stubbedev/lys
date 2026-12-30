# mc golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/mc`.

Each line of `<family><bitdepth>.txt.gz` is one call: its name and parameters, the seed, the
digest of each input buffer and the digest of the output buffers. The Go test draws the
buffers in the order listed.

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

`w` and `h` run from 2 to 128. `pat` is how a buffer is filled:

| `pat` | Pixels | Intermediate samples |
| --- | --- | --- |
| 0 | Uniform in `[0, max]` | Uniform over the range prep gives |
| 1 | 0 or max | Either end of that range |
| 2 | Within 3 of max | Any int16 |
