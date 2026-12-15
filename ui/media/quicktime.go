package media

import (
	"errors"
	"fmt"
	"image"
)

// ErrInvalidFrame is a video frame that is damaged, cut short, or of
// another size than its track.
var ErrInvalidFrame = errors.New("media: invalid video frame")

// Bounds of a QuickTime frame the CPU decoders take on: as wide and
// tall as 8K, and no more pixels than 8K UHD.
const (
	qtMaxWidth  = 8192
	qtMaxHeight = 8192
	qtMaxPixels = 8192 * 4320
)

// expand5 widens a 5-bit RGB component to 8 bits.
func expand5(v uint32) uint8 {
	v &= 0x1f
	return uint8(v<<3 | v>>2) //nolint:gosec // at most 255
}

// premultiply8 is an 8-bit colour channel scaled by an 8-bit alpha,
// rounded, as image.RGBA stores it.
func premultiply8(c, a uint8) uint8 {
	return uint8((uint32(c)*uint32(a) + 127) / 255) //nolint:gosec // at most 255
}

// signedByte is b as a two's-complement signed byte.
func signedByte(b byte) int32 {
	if b < 0x80 {
		return int32(b)
	}
	return int32(b) - 256
}

// yuvPixel converts one Y'CbCr sample to RGB with m, cb and cr centred
// on zero.
func yuvPixel(y, cb, cr int32, m yuvMatrix) (uint8, uint8, uint8) {
	yy := (y-m.yoff)*m.ky + 1<<15
	return clamp8((yy + m.rv*cr) >> 16), clamp8((yy - m.gu*cb - m.gv*cr) >> 16), clamp8((yy + m.bu*cb) >> 16)
}

// setRGB writes a pixel to row, the RGBA row starting at x 0.
func setRGB(row []byte, x int, r, g, b, a uint8) {
	p := row[4*x : 4*x+4]
	p[0], p[1], p[2], p[3] = r, g, b, a
}

// trackPanics guards every QuickTime CPU decoder against a frame buffer
// that is not the track's size.
func checkFrameBuffer(dst *image.RGBA, w, h int) error {
	if dst.Rect.Dx() != w || dst.Rect.Dy() != h {
		return fmt.Errorf("%w: a %dx%d frame in a %dx%d track", ErrInvalidFrame, dst.Rect.Dx(), dst.Rect.Dy(), w, h)
	}
	return nil
}
