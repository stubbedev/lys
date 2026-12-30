# filmgrain golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/filmgrain`.

| Files | Line | Cases for each bit depth |
| --- | --- | --- |
| `gy<bd>` | `seed in out` | 200 luma grain templates |
| `guv<bd>` | `layout seed in out` | 200 chroma templates for each layout |
| `fgy<bd>` | `seed in out` | 200 luma rows of blocks |
| `fguv<bd>` | `layout seed in out` | 200 chroma rows for each layout, with their luma rows |

Layout is 0 for 4:2:0, 1 for 4:2:2 and 2 for 4:4:4.
