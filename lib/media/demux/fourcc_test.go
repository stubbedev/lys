package demux

import (
	"encoding/binary"
	"testing"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
)

func TestABitmapFormatDescribesItsTrack(t *testing.T) {
	const headers = "\x00\x00\x01\x0f"
	for _, c := range []struct {
		tag, extra string
		codec      Codec
		name       string
		config     string
	}{
		{"xvid", headers, MPEG4, "xvid", headers},
		{"DX50", "\x07" + headers, MPEG4, "DX50", headers},
		{"DIVX", "junk", MPEG4, "DIVX", ""},
		{"wvc1", "\x01" + headers, VC1, fourcc.WVC1, headers},
		{"WMV3", "\x4e\xf9\x0a\x01", VC1, fourcc.WMV3, "\x4e\xf9\x0a\x01"},
		{"MJPG", "junk", MJPEG, "MJPG", ""},
		{"div3", "", MSMPEG4, "DIV3", ""},
		{"vp60", "", VP6, "VP60", ""},
		{"VP62", "", VP6, "VP62", ""},
		{"FLV4", "", VP6, "FLV4", ""},
		{"MSS2", "", Unknown, "Windows Media Screen", ""},
		{"IV50", "", Unknown, `AVI "IV50"`, ""},
	} {
		b := make([]byte, bitmapHeader)
		binary.LittleEndian.PutUint32(b[4:], 64)
		binary.LittleEndian.PutUint32(b[8:], 0xffffffd0)
		copy(b[bitmapFourCCEnd-4:], c.tag)
		f, ok := parseBitmapFormat(append(b, c.extra...))
		if !ok || f.width != 64 || f.height != 48 {
			t.Fatalf("%s: %+v, %v", c.tag, f, ok)
		}
		var tr Track
		if f.describe(&tr, "AVI"); tr.Codec != c.codec || tr.CodecName != c.name || string(tr.Config) != c.config {
			t.Errorf("%s: %v %q configured by %q, want %v %q by %q", c.tag, tr.Codec, tr.CodecName, tr.Config, c.codec, c.name, c.config)
		}
	}
	if _, ok := parseBitmapFormat(make([]byte, bitmapFourCCEnd-1)); ok {
		t.Error("a format cut before its FourCC reads")
	}
}
