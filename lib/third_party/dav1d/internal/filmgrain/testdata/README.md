# Golden vectors

The files hold dav1d 1.5.3's C results, per bit depth (8, 10, 12), for
random film grain parameters of the whole range the bitstream allows
(every auto-regression lag, shift and coefficient, overlap and range
clipping on and off, luma-driven and own chroma scaling):

- `gy<bd>.txt.gz`: 200 luma grain templates, `seed in out`.
- `guv<bd>.txt.gz`: 200 chroma templates per layout (kernel 0 4:2:0,
  1 4:2:2, 2 4:4:4), each correlated with the luma template of the same
  parameters, `layout seed in out`.
- `fgy<bd>.txt.gz`: 200 luma rows of blocks over random grain, scaling and
  pixels, widths 1 to 256, heights 1 to 32, block rows 0 to 3,
  `seed in out`.
- `fguv<bd>.txt.gz`: 200 chroma rows per layout, with their luma rows,
  `layout seed in out`.

The format is `../../dsptest/testdata/README.md`'s. `harness/golden_tmpl.c`
generates the cases and calls dav1d's `filmgrain_tmpl.c` directly;
`harness/main.c` writes the files. To regenerate, build dav1d as that README
says, then from the repository root:

```sh
pkg=lib/third_party/dav1d/internal/filmgrain
mkdir "$scratch/out"
lib/third_party/dav1d/internal/dsptest/testdata/build.sh \
  "$pkg/testdata/harness" "$scratch/dav1d" "$scratch/build" "$scratch/out"
"$scratch/out/golden" "$scratch/out"
gzip -9 -n "$scratch"/out/*.txt
cp "$scratch"/out/*.txt.gz "$pkg/testdata/"
```
