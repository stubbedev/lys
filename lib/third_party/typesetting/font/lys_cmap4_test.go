package font

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype/tables"
)

func TestCmap4RejectsARangeOffsetBeforeTheGlyphsArray(t *testing.T) {
	sub := func(rangeOffset uint16) tables.CmapSubtable4 {
		return tables.CmapSubtable4{
			EndCode:        []uint16{'B', 0xFFFF},
			StartCode:      []uint16{'A', 0xFFFF},
			IdDelta:        []uint16{0, 1},
			IdRangeOffsets: []uint16{rangeOffset, 0},
			GlyphIDArray:   []byte{0, 7, 0, 9},
		}
	}
	cmap, err := newCmap4(sub(4))
	if err != nil {
		t.Fatalf("a segment pointing at the glyphs array: %v", err)
	}
	if gid, ok := cmap.Lookup('B'); !ok || gid != 9 {
		t.Errorf("B maps to glyph %d (%v), want 9", gid, ok)
	}
	if _, err := newCmap4(sub(2)); err == nil {
		t.Error("a segment whose range offset points into the range offsets themselves is accepted")
	}
}
