# Golden vectors

`fb8.txt.gz`, `fb10.txt.gz` and `fb12.txt.gz` hold dav1d 1.5.3's C results
for the 8x8, 4x8 and 4x4 filters (`fb[0..2]`), 600 cases each per bit depth:
every edge combination, primary and secondary strengths alone and together,
every direction and damping, over noise of every amplitude. Each line is
`kernel seed in out`. `dir8.txt.gz`, `dir10.txt.gz` and `dir12.txt.gz` hold
600 cases of the direction finder over noisy ramps, `seed in out`, the
output hash covering the direction and the variance. The format is
`../../dsptest/testdata/README.md`'s.

`harness/golden_tmpl.c` generates the cases and calls dav1d's
`cdef_tmpl.c` directly; `harness/main.c` writes the files. To regenerate,
build dav1d as that README says, then from the repository root:

```sh
pkg=lib/third_party/dav1d/internal/cdef
mkdir "$scratch/out"
lib/third_party/dav1d/internal/dsptest/testdata/build.sh \
  "$pkg/testdata/harness" "$scratch/dav1d" "$scratch/build" "$scratch/out"
"$scratch/out/golden" "$scratch/out"
gzip -9 -n "$scratch"/out/*.txt
cp "$scratch"/out/*.txt.gz "$pkg/testdata/"
```
