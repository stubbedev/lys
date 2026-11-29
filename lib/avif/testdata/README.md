# AVIF fixtures

The `.avif` files were written by avifenc of libavif 1.4.2 (with libaom
3.15.2) from pictures ImageMagick draws: 37x23 plasma noise at 8 and 16 bits,
with and without a gradient alpha, a 128x128 one for the grid and the layered
image, and three 32x24 frames of a translucent disc moving over an opaque bar.
They cover 4:0:0, 4:2:0, 4:2:2 and 4:4:4 chroma; 8, 10 and 12 bits; full and
limited range; the BT.601, BT.709, BT.2020, identity, YCgCo and
chroma-derived matrices; lossless coding; straight and premultiplied alpha; a
2x2 grid; a clean aperture turned and mirrored; a progressive (two-layer)
image; and an image sequence with alpha, three durations and a repetition
count of 2.

`ref/` holds what libavif makes of each frame `n` of each file `name`:

- `name-n.planes.gz`: the planes dav1d 1.5.3 decoded, as libavif hands them
  over (an alpha plane coded in limited range already widened to full). A
  text line `AVIFPLANES width height depth layout full-range matrix primaries
  alpha`, layout 0 to 3 for 4:0:0, 4:2:0, 4:2:2 and 4:4:4, alpha 0 for none, 1
  straight, 2 premultiplied; then Y, U, V (not for 4:0:0) and alpha as
  little-endian 16-bit samples, rows unpadded, chroma rounded up.
- `name-n.png`: the RGBA libavif's own converter (`avifImageYUVToRGB` with
  `avoidLibYUV`, so no libyuv rounding, and its default bilinear chroma
  upsampling) makes of those planes, at 8 bits for 8-bit pictures and 16 bits
  otherwise, premultiplied where the picture is.
- `name-n.shown.png`, where it differs: that RGBA cut to the clean aperture,
  turned and mirrored as avifdec does before writing a PNG.

`harness/gen.sh` makes all of it: it builds `harness/avifref.c` against
nixpkgs' libavif, draws the sources, encodes them and writes the references
(`harness/pam2png.py` turning avifref's PAM output into PNG). It is
deterministic; from the repository root:

```sh
lib/avif/testdata/harness/gen.sh "$scratch/avif"
cp -r "$scratch/avif/testdata/." lib/avif/testdata/
```
