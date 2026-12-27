// Package yuv is the decoded picture that lys's own video decoders hand
// out.
package yuv

import "time"

// Picture is a decoded picture of 8-bit Y'CbCr in three planes, each
// starting at the top left of the part that is displayed.
type Picture struct {
	// Width and Height are the displayed size.
	Width, Height int

	Y, Cb, Cr        []uint8
	StrideY, StrideC int
	// ChromaX and ChromaY are how far the chroma planes are subsampled
	// each way, as powers of two: 1 and 1 is 4:2:0, 1 and 0 is 4:2:2 and
	// 0 and 0 is 4:4:4.
	ChromaX, ChromaY int
	// PTS is the presentation time of the packet the picture was coded in.
	PTS time.Duration
}
