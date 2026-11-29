# Golden vectors

`lf8.txt.gz`, `lf10.txt.gz` and `lf12.txt.gz` hold dav1d 1.5.3's C results
for the four superblock filters (`loop_filter_sb[plane][dir]`), 600 cases
each per bit depth: random masks over up to 32 blocks, filter levels with
holes, every sharpness, and per-block flat areas with steps across the edge
so every filter width and branch runs. Each line is `kernel seed in out`,
as `../../dsptest/testdata/README.md` describes.

`harness/golden_tmpl.c` generates the cases and calls dav1d's
`loopfilter_tmpl.c` directly; `harness/main.c` writes the files. To
regenerate, build dav1d as that README says, then from the repository root:

```sh
pkg=lib/third_party/dav1d/internal/loopfilter
mkdir "$scratch/out"
lib/third_party/dav1d/internal/dsptest/testdata/build.sh \
  "$pkg/testdata/harness" "$scratch/dav1d" "$scratch/build" "$scratch/out"
"$scratch/out/golden" "$scratch/out"
gzip -9 -n "$scratch"/out/*.txt
cp "$scratch"/out/*.txt.gz "$pkg/testdata/"
```
