// Package msmpeg4head tells Microsoft's MPEG-4 codecs apart by the FourCC a
// container gives them, and their keyframes by the first bytes of a packet,
// what the demuxers and the decoder both go by.
package msmpeg4head

import "strings"

// Codec is one of the codecs, in the order Microsoft made them.
type Codec uint8

// The codecs: Microsoft's MPEG-4 versions 1 to 3, and Windows Media Video 7
// and 8.
const (
	MSMPEG4v1 Codec = iota + 1
	MSMPEG4v2
	MSMPEG4v3
	WMV1
	WMV2
)

// StartCode opens a version 1 picture; the others have none.
const StartCode = "\x00\x00\x01\x00"

// Of is the codec a FourCC names, in any case, false where it is none of
// these. Most of version 3's are those of copies and hacks of its encoder.
func Of(tag string) (Codec, bool) {
	switch strings.ToUpper(tag) {
	case "MPG4", "MP41":
		return MSMPEG4v1, true
	case "MP42", "DIV2":
		return MSMPEG4v2, true
	case "MP43", "DIV3", "DIV4", "DIV5", "DIV6", "MPG3", "DVX3", "AP41", "COL0", "COL1":
		return MSMPEG4v3, true
	case "WMV1":
		return WMV1, true
	case "WMV2", "GXVE":
		return WMV2, true
	}
	return 0, false
}

// Keyframe reports whether packet is a picture decoding can start at, its
// type zero: the first bit of a WMV2 picture, the first two of the codecs
// before it, and in version 1 the two after the start code and a 5-bit frame
// number.
func (c Codec) Keyframe(packet []byte) bool {
	switch c {
	case MSMPEG4v1:
		rest, ok := strings.CutPrefix(string(packet[:min(len(packet), len(StartCode)+1)]), StartCode)
		return ok && len(rest) > 0 && rest[0]>>1&3 == 0
	case WMV2:
		return len(packet) > 0 && packet[0]>>7 == 0
	}
	return len(packet) > 0 && packet[0]>>6 == 0
}
