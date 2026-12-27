package msmpeg4head

import "testing"

func TestAKeyframeIsToldByItsType(t *testing.T) {
	for _, c := range []struct {
		tag    string
		codec  Codec
		packet string
		key    bool
	}{
		{"mpg4", MSMPEG4v1, "\x00\x00\x01\x00\xf9", true},
		{"MP41", MSMPEG4v1, "\x00\x00\x01\x00\x02", false},
		{"MPG4", MSMPEG4v1, "\x00\x00\x01\x00", false},
		{"MPG4", MSMPEG4v1, "\x00\x00\x02\x00\x00", false},
		{"MP42", MSMPEG4v2, "\x3f", true},
		{"div3", MSMPEG4v3, "\x40", false},
		{"WMV1", WMV1, "\x80", false},
		{"WMV2", WMV2, "\x7f", true},
		{"GXVE", WMV2, "\x80", false},
		{"WMV2", WMV2, "", false},
	} {
		codec, ok := Of(c.tag)
		if !ok || codec != c.codec {
			t.Fatalf("%s is %d, %v", c.tag, codec, ok)
		}
		if key := codec.Keyframe([]byte(c.packet)); key != c.key {
			t.Errorf("%s % x: keyframe %v", c.tag, c.packet, key)
		}
	}
	if c, ok := Of("XVID"); ok {
		t.Errorf("XVID is %d", c)
	}
}
