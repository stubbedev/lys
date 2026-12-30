# MPEG-4 Part 2 and H.263 decoder

- **Upstream:** gen2brain's pure-Go decoder
- **Licence:** MIT (`LICENSE`)
- **Used by:** `ui/media`, for QuickTime `mp4v`, `h263` and `s263` video and Flash Video's
  Sorenson Spark

## Differences from upstream

- Lookup tables are computed for the first decoder, not when the program starts.
- There are no assembly kernels and no registry of them.
- `NewDecoder("FLV1")` decodes Sorenson Spark, after the SWF File Format Specification
  version 19 (`spark.go`). A packet is one picture; `SparkSize` is its size.
- `Packed` tells a packed bitstream, whose pictures the caller times.
