# libspeex 1.2.1's decoder, ported to Go for lys-lib

A port of the decoder of [libspeex](https://www.speex.org) 1.2.1 (BSD
3-Clause, LICENSE) to pure Go, as it is without `FIXED_POINT`. It is part of
the lys-lib module and imported as
`github.com/stubbedev/lys/lib/media/third_party/speex`.

| File | From |
| --- | --- |
| `speex.go`, `narrowband.go`, `highband.go` | `speex.c`, `nb_celp.c`, `sb_celp.c` |
| `submodes.go`, `tables.go` | `modes.c`, `modes_wb.c`, `cb_search.c`, the codebooks |
| `pitch.go`, `lsp.go` | `ltp.c`, `lsp.c`, `quant_lsp.c` |
| `filters.go`, `enhancer.go`, `join.go` | `filters.c`, `math_approx.h` |
| `stereo.go` | `stereo.c` |
| `speexhead` | `speex_header.c`, `speex_callbacks.c`, `bits.c` |

The encoder, the concealment of lost packets and the preprocessor are left out.

## What it does otherwise than libspeex

- The samples are those of `speex_decode`, for stereo of `speex_decode_stereo`,
  rounded once, halves to even. `speexdec` rounds halves up, and rounds a
  stereo stream before and after it spreads it, the second time towards zero.
- A frame that is damaged or cut short is found before it is decoded, so it
  changes nothing for the ones after.
- A narrowband decoder passes over a silent layer of a wider band, where
  libspeex goes back and gives up on the packet. So does a wideband one.
- A high layer folded from a silent lower band is silent. libspeex folds what
  its output buffer held.
- When the filters of a damaged stream make its sound infinite the decoder
  starts anew; libspeex gives no sound from there on.

The tests' streams are made as `testdata/SOURCE.txt` says.
