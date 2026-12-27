# Nellymoser Asao decoder, ported to Go for lys-lib

The mono speech codec of Flash (FLV sound formats 4, 5 and 6), translated
from `nellymoser.c`, `nellymoser.h` and `nellymoserdec.c` of FFmpeg 9.1's
libavcodec. Those three files carry an MIT notice of their own (LICENSE), not
FFmpeg's LGPL, and no other source of FFmpeg is used here: `transform.go`, the
bit reader and the noise generator are written for lys, under the same
licence.

A coefficient that is coded as its power alone has a random sign, drawn from
another generator than FFmpeg's. The tests give the decoder FFmpeg's signs,
with which its samples are within 1 of FFmpeg's.
