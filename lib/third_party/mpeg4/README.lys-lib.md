# gen2brain MPEG-4 Part 2/H.263 decoder, patched for lys-lib

A copy of the pure-Go MPEG-4 Part 2 and H.263 decoder (MIT, LICENSE),
carried as a package of the lys-lib module and imported as
`github.com/stubbedev/lys/lib/third_party/mpeg4`. `ui/media` uses it for
QuickTime `mp4v`, `h263` and `s263` video entries and for the Sorenson
Spark of Flash Video.

Changed from the original: the lookup tables are computed for the first
decoder (`computed.go`), not when a program starts, and the registry of
assembly kernels is gone, as this copy carries none.

Added by lys (`spark.go`): `NewDecoder("FLV1")` decodes Sorenson Spark, the
H.263 variant of Flash Video, from the SWF File Format Specification version
19: its picture header and sizes, the escape codes of its version 1, disposable
inter pictures and four motion vectors a macroblock. A packet is one picture,
starting with the 17-bit start code and 5-bit version, bytes 00 00 80-83 or
00 00 84-87. `SparkSize` is the picture size a packet names.
`Packed` tells a caller that times pictures of a packed bitstream.
