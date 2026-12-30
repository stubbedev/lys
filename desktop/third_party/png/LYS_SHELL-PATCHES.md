# Go's image/png decoder

- **Upstream:** Go 1.27.5's `image/png`: `reader.go` and `paeth.go`
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Test images:** the standard library's; `testdata/pngsuite/` is libpng's (its `README`)

## Differences from upstream

- `Decode(r, mem)` returns the image with the `memory.Slice` that frees its pixels. It
  replaces `Decode`, `DecodeConfig` and the `image` registration.
- `DecodeScaled(r, mem, shift)` averages the picture down to 1/2 to 1/256 while it decodes.
  An interlaced picture is decoded whole first.
- Rows and pixels are allocated off the Go heap, and freed on any error.
- Rows are converted to pixels in one place, `expand`, into any buffer.
- Interlaced passes go straight into the image.
- The zlib reader and its buffer are reused between decodes.
- Ancillary chunks are skipped through the decoder's own buffer.
- An error of the reader is returned as it is, never as a `FormatError`.
