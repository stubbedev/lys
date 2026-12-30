# loopfilter golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/loopfilter`.

`lf8`, `lf10` and `lf12` hold 600 cases for each of the four superblock filters
(`loop_filter_sb[plane][dir]`). A line is `kernel seed in out`.
