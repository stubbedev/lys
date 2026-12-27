# FFmpeg's Windows Media decoders, ported to Go for lys-lib

The decoders of Microsoft's codecs that have no public specification,
translated from the C of FFmpeg 9.1's libavcodec. They are works based on
FFmpeg and stay under its licence, the GNU Lesser General Public License,
version 2.1 or later (LICENSE), with the copyright notices of the files they
come from. The rest of lys is MIT; code from here is not to be moved out of
this directory.

| Package | From |
| --- | --- |
| `wma` | `wma.c`, `wmadec.c`, `wmadata.h`, `wmaprodec.c`, `wmaprodata.h` |
| `wmalossless` | `wmalosslessdec.c` |
| `wmavoice` | `wmavoice.c`, `wmavoice_data.h` and what they use of the ACELP and LSP code |
| `msmpeg4` | `msmpeg4*.c`, `wmv2*.c`, `intrax8*.c` and what they use of the H.263 decoder |

`ffmpeg.go`, `streamtest` and the files that name no original are written for
lys, under the same licence. A file's head names what it is translated from and
that it was changed. What the ports do otherwise than FFmpeg, on damaged data
above all, is in the doc comments. Their tests' streams are made as each
`testdata/SOURCE.txt` says.
