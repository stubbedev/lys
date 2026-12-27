package theorahead

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestFramesOfAGranulePosition(t *testing.T) {
	const shift = 6
	for _, c := range []struct {
		revision uint8
		granule  int64
		want     int64
	}{
		{1, 1 << shift, 1},
		{1, 1<<shift | 35, 36},
		{1, 1271 << shift, 1271},
		{0, 0, 1},
		{0, 35, 36},
		{0, 1270<<shift | 2, 1273},
	} {
		if got := (Info{Revision: c.revision, GranuleShift: shift}).Frames(c.granule); got != c.want {
			t.Errorf("revision %d, granule position %#x: %d frames, want %d", c.revision, c.granule, got, c.want)
		}
	}
}

func TestPacketKinds(t *testing.T) {
	for _, c := range []struct {
		name          string
		packet        []byte
		header, frame bool
	}{
		{"empty", nil, false, false},
		{"intra", []byte{0x3f}, false, true},
		{"inter", []byte{0x40}, false, false},
		{"header", []byte{0x81}, true, false},
	} {
		if IsHeader(c.packet) != c.header || IsKeyframe(c.packet) != c.frame {
			t.Errorf("%s: header %v, keyframe %v", c.name, IsHeader(c.packet), IsKeyframe(c.packet))
		}
	}
}
