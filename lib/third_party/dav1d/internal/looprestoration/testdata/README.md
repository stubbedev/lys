# Golden vectors

`lr8.txt.gz`, `lr10.txt.gz` and `lr12.txt.gz` hold dav1d 1.5.3's C results
for the Wiener 7- and 5-tap filters and the self-guided 5x5, 3x3 and mixed
filters (kernels 0 to 4), 300 cases each per bit depth: widths 1 to 384
(a quarter of them under 9, where Wiener takes its fully conditional path),
heights 1 to 64, every edge combination, random taps, strengths and
weights in the ranges the bitstream allows. Each line is
`kernel seed in out`, as `../../dsptest/testdata/README.md` describes.

`harness/golden_tmpl.c` generates the cases and calls dav1d's
`looprestoration_tmpl.c` directly; `harness/main.c` writes the files. To
regenerate, build dav1d as that README says, then from the repository root:

```sh
pkg=lib/third_party/dav1d/internal/looprestoration
mkdir "$scratch/out"
lib/third_party/dav1d/internal/dsptest/testdata/build.sh \
  "$pkg/testdata/harness" "$scratch/dav1d" "$scratch/build" "$scratch/out"
"$scratch/out/golden" "$scratch/out"
gzip -9 -n "$scratch"/out/*.txt
cp "$scratch"/out/*.txt.gz "$pkg/testdata/"
```
