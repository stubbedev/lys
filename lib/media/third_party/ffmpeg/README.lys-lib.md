# FFmpeg's Windows Media decoders

Go translations of FFmpeg's C decoders for Microsoft's codecs.

- **Upstream:** libavcodec of FFmpeg 9.1
- **Licence:** LGPL 2.1 or later (`LICENSE`), with the copyright notices of the original
  files. The rest of lys is MIT, so do not move code out of this directory.

| Package | From |
| --- | --- |
| `wma` | `wma.c`, `wmadec.c`, `wmadata.h`, `wmaprodec.c`, `wmaprodata.h` |
| `wmalossless` | `wmalosslessdec.c` |
| `wmavoice` | `wmavoice.c`, `wmavoice_data.h` and what they use of the ACELP and LSP code |
| `msmpeg4` | `msmpeg4*.c`, `wmv2*.c`, `intrax8*.c` and what they use of the H.263 decoder |

The head of each file names what it is translated from and says that it was changed.
Files that name no original, such as `ffmpeg.go` and `streamtest`, are written for lys
under the same licence. Doc comments note where the ports differ from FFmpeg, mostly on
damaged data.

Each `testdata/SOURCE.txt` says how to make its test streams.
