package demux

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
)

const (
	// bitmapFourCCEnd is where a BITMAPINFOHEADER's FourCC ends, the least
	// a video format holds, and bitmapHeader the whole header's size.
	bitmapFourCCEnd = 20
	bitmapHeader    = 40
)

// bitmapFormat is the video format of ASF, AVI and Matroska's VFW tracks, a
// BITMAPINFOHEADER with the codec's configuration behind it.
type bitmapFormat struct {
	width, height int
	tag           string
	config        []byte
}

func parseBitmapFormat(b []byte) (f bitmapFormat, ok bool) {
	if len(b) < bitmapFourCCEnd {
		return f, false
	}
	le := binary.LittleEndian
	height := int64(int32(le.Uint32(b[8:]))) //nolint:gosec // a signed height, negative for pictures stored from the top
	f = bitmapFormat{
		width: int(le.Uint32(b[4:]) & 0x7fffffff), height: int(min(max(height, -height), 1<<31-1)),
		tag: string(b[bitmapFourCCEnd-4 : bitmapFourCCEnd]),
	}
	if len(b) > bitmapHeader {
		f.config = b[bitmapHeader:]
	}
	return f, true
}

// describe sets the codec of t, a track of the container named, and its
// configuration, as far as the codec has one.
func (f bitmapFormat) describe(t *Track, container string) {
	t.Codec, t.CodecName = videoFourCC(f.tag)
	if t.CodecName == "" {
		t.CodecName = fmt.Sprintf("%s %q", container, f.tag)
	}
	switch t.Codec {
	case MPEG4, VC1:
		// The header of WMV3 has no start code. Bytes of the container's
		// own may come before that of the others.
		if t.CodecName == fourcc.WMV3 {
			t.Config = f.config
		} else if at := nextStartCode(f.config, 0); at >= 0 {
			t.Config = f.config[at:]
		}
	case H264, Unknown:
		t.Config = f.config
	}
}

// refuseH264 names the H.264 of a container whose packets are not
// rewritten from the byte stream format, as those of ASF are.
func refuseH264(t *Track, container string) {
	if t.Codec == H264 {
		t.Codec, t.CodecName, t.Config = Unknown, "H.264 in "+container, nil
	}
}

// videoFourCC is the codec a FourCC names, and its name: the FourCC, for a
// codec no decoder reads the name people know it by, and empty for one of
// neither.
func videoFourCC(tag string) (Codec, string) {
	switch upper := strings.ToUpper(tag); upper {
	case "MJPG", "AVRN", "AVDJ", "DMB1":
		return MJPEG, tag
	case "DVSD", "DV25", "DV50", "CDVC", "DVH1":
		return DV, tag
	case "DIVX", "DX50", "XVID", "FMP4", "MP4V", "MP4S", "M4S2":
		return MPEG4, tag
	case "MPG1", "MPG2", "MPEG":
		return MPEG2, tag
	case fourcc.WMV3, fourcc.WVC1:
		return VC1, upper
	case "H264", "X264", "AVC1":
		return H264, tag
	case "WMV1":
		return Unknown, "Windows Media Video 7"
	case "WMV2":
		return Unknown, "Windows Media Video 8"
	case "WMVA":
		return Unknown, "Windows Media Video 9 Advanced Profile, beta"
	case "WMVP", "WVP2":
		return Unknown, "Windows Media Video Image"
	case "MSS1", "MSS2":
		return Unknown, "Windows Media Screen"
	case "MPG4", "MP41":
		return Unknown, "MPEG-4 version 1"
	case "MP42":
		return Unknown, "MPEG-4 version 2"
	case "MP43", "DIV3":
		return Unknown, "MPEG-4 version 3"
	}
	return Unknown, ""
}
