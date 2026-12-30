# ipred golden vectors

Results of dav1d 1.5.3's C kernels. The format and how to regenerate them are in
`../../dsptest/testdata/README.md`, with `pkg=lib/third_party/dav1d/internal/ipred`.

| Files | Line | Calls |
| --- | --- | --- |
| `ipred<bd>` | `ipred bitdepth mode w h angle maxw maxh seed` | `intra_pred[mode]`, every mode, size and angle |
| `cfl<bd>` | `cflac bitdepth layout cw ch wpad hpad seed` | `cfl_ac[layout-1]`, every layout and chroma size |
| `cfl<bd>` | `cflpred bitdepth mode w h alpha seed` | `cfl_pred[mode]`, the four DC modes |
| `pal<bd>` | `pal bitdepth w h seed` | `pal_pred` |
| `edge<bd>` | `edge bitdepth seed` | `dav1d_prepare_intra_edges`, with every argument drawn from the seed |

The input and output digests end each line. The output digest covers the whole destination
or edge buffer.
