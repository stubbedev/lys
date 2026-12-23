# image/png's decoder from Go 1.27.5, patched for lys

A copy of the standard library's `image/png` decoder (`reader.go` and
`paeth.go`) whose memory lives in memory-go instead of on the Go heap.
The test images under `testdata/` are the standard library's, those of
`testdata/pngsuite/` libpng's (its `README`).

- `Decode(r, mem)` replaces `Decode`, `DecodeConfig` and the `image`
  format registration: it returns the image with the `memory.Slice`
  that frees its pixels. The stock decoder stays registered for every
  other caller.
- `DecodeScaled(r, mem, shift)` averages the picture down to 1/2 to
  1/256 row by row as it decodes (`scaled.go`), holding a row of sums
  and never the whole picture. An interlaced picture, whose rows come in
  seven passes, is decoded whole first, off the heap, and freed.
- `reader.go`, `readRows`: the two rows the filters need are off the
  heap too. `decodeWhole` places an interlaced pass's rows straight into
  the image, where the standard library makes an image of each pass and
  merges it.
- `pixels.go`, `expand`: the conversion of a row to pixels, a row at a
  time into any buffer, in place of the per-type loops that write into
  the image.
- `inflate.go`: the zlib reader, 40 KiB of window and tables, and its
  buffer are kept in a `sync.Pool` between decodes.
- `reader.go`, `parseChunk`: an ancillary chunk is skipped through the
  decoder's own buffer, not 4 KiB allocated for each.
- An error of the reader is returned as it is, where the standard
  library calls one past the last row a `FormatError`.
- On any error every allocation is freed.

`decode_test.go` pins the decoded images to `image/png`'s for its test
images and a generated file of every colour type, depth, interlacing and
transparency, the scaled ones to those averaged, its errors to
`image/png`'s on cut and damaged files, that nothing stays allocated
after an error or a free, and that a decode allocates at most 64 KiB on
the Go heap. `FuzzDecode` compares the two on any input.
