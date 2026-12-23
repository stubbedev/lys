# gen2brain MPEG-4 Part 2/H.263 decoder, patched for lys-lib

A copy of the pure-Go MPEG-4 Part 2 and H.263 decoder (MIT, LICENSE),
carried as a package of the lys-lib module and imported as
`github.com/stubbedev/lys/lib/third_party/mpeg4`. `ui/media` uses it for
QuickTime `mp4v`, `h263` and `s263` video entries.

Changed from the original: the lookup tables are computed for the first
decoder (`computed.go`), not when a program starts, and the registry of
assembly kernels is gone, as this copy carries none.
