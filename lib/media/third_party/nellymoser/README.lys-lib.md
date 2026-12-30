# Nellymoser Asao decoder

A Go translation of the decoder for Flash's mono speech codec (FLV sound formats 4, 5
and 6).

- **Upstream:** `nellymoser.c`, `nellymoser.h` and `nellymoserdec.c` of FFmpeg 9.1's
  libavcodec
- **Licence:** MIT (`LICENSE`), the notice those three files carry. `transform.go`, the bit
  reader and the noise generator are written for lys under the same licence.

## Differences from upstream

- The random signs of coefficients coded as power alone come from another generator.
  With FFmpeg's signs, samples are within 1 of FFmpeg's.
