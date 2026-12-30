# AVIF fixtures

The `.avif` files are written by avifenc of libavif 1.4.2, with libaom 3.15.2, from
pictures ImageMagick draws. They cover every chroma layout, 8 to 12 bits, both ranges, the
colour matrices, lossless coding, alpha, a grid, a clean aperture, a layered image and a
sequence.

To regenerate them, run from the repository root:

```sh
lib/avif/testdata/harness/gen.sh "$scratch/avif"
cp -r "$scratch/avif/testdata/." lib/avif/testdata/
```

`ref/` holds what libavif makes of frame `n` of each file `name`:

| File | Holds |
| --- | --- |
| `name-n.planes.gz` | The decoded planes, after a text line `AVIFPLANES width height depth layout full-range matrix primaries alpha` |
| `name-n.png` | The RGBA of libavif's own converter, without libyuv |
| `name-n.shown.png` | That RGBA cropped, turned and mirrored, where it differs |

The planes are Y, U, V and alpha as little-endian 16-bit samples. Layout is 0 to 3 for
4:0:0, 4:2:0, 4:2:2 and 4:4:4 (4:0:0 has no U and V). Alpha is 0 for none, 1 for straight
and 2 for premultiplied.
