# Go's image/jpeg decoder

- **Upstream:** Go 1.27.3's `image/jpeg`: `reader.go`, `scan.go`, `huffman.go` and the
  inverse half of `dct.go`
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Test images:** the standard library's, and `flat-1024.progressive.444.jpeg`

## Differences from upstream

- `Decode(r, mem)` returns the image with the `memory.Slice` that frees its pixels. It
  replaces `Decode`, `DecodeConfig` and the `image` registration.
- Planes, progressive coefficients and converted images are allocated off the Go heap, and
  freed on any error.
- Progressive coefficients are `int16`, not `int32`.
- `DecodeScaled(r, mem, shift)` decodes at 1/2, 1/4 or 1/8 straight from the coefficients.
- `image/draw.Draw` replaces `imageutil.DrawYCbCr`.
- The encoder, the `Reader` interface and the config-only decode are left out.
- Newer Go forms are applied.
