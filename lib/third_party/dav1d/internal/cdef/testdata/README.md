# cdef golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/cdef`.

| Files | Line | Cases for each bit depth |
| --- | --- | --- |
| `fb8`, `fb10`, `fb12` | `kernel seed in out` | 600 for each of the 8x8, 4x8 and 4x4 filters |
| `dir8`, `dir10`, `dir12` | `seed in out` | 600 of the direction finder; the output covers direction and variance |
