# looprestoration golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/looprestoration`.

`lr8`, `lr10` and `lr12` hold 300 cases for each filter. A line is `kernel seed in out`.

| Kernel | Filter |
| --- | --- |
| 0, 1 | Wiener, 7 and 5 taps |
| 2, 3, 4 | Self-guided, 5x5, 3x3 and mixed |
