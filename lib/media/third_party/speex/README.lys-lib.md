# libspeex decoder

A Go port of the Speex decoder, as built without `FIXED_POINT`.

- **Upstream:** [libspeex](https://www.speex.org) 1.2.1
- **Licence:** BSD 3-Clause (`LICENSE`)

| File | From |
| --- | --- |
| `speex.go`, `narrowband.go`, `highband.go` | `speex.c`, `nb_celp.c`, `sb_celp.c` |
| `submodes.go`, `tables.go` | `modes.c`, `modes_wb.c`, `cb_search.c`, the codebooks |
| `pitch.go`, `lsp.go` | `ltp.c`, `lsp.c`, `quant_lsp.c` |
| `filters.go`, `enhancer.go`, `join.go` | `filters.c`, `math_approx.h` |
| `stereo.go` | `stereo.c` |
| `speexhead` | `speex_header.c`, `speex_callbacks.c`, `bits.c` |

## Differences from upstream

- The encoder, packet loss concealment and preprocessor are left out.
- Samples are rounded once, halves to even.
- A damaged or short frame is found before it is decoded and does not affect later ones.
- A silent layer of a wider band is skipped; libspeex gives up on the packet.
- A high layer folded from a silent lower band is silent.
- The decoder starts anew when a damaged stream makes its filters infinite.

`testdata/SOURCE.txt` says how to make the test streams.
