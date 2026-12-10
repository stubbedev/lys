package tables

import (
	"encoding/binary"
	"testing"
)

func lysGDEF(markGlyphSets uint16, itemVarStore uint32) []byte {
	g := make([]byte, 18)
	binary.BigEndian.PutUint16(g[0:], 1)
	binary.BigEndian.PutUint16(g[2:], 3)
	binary.BigEndian.PutUint16(g[12:], markGlyphSets)
	binary.BigEndian.PutUint32(g[14:], itemVarStore)
	return g
}

func TestGDEFOffsetsPastTheTableAreRejected(t *testing.T) {
	if _, _, err := ParseGDEF(lysGDEF(0, 0)); err != nil {
		t.Fatalf("a GDEF 1.3 with neither mark glyph sets nor a variation store: %v", err)
	}
	for name, gdef := range map[string][]byte{
		"mark glyph sets":         lysGDEF(0xFFFF, 0),
		"an item variation store": lysGDEF(0, 0x10000000),
	} {
		if _, _, err := ParseGDEF(gdef); err == nil {
			t.Errorf("a GDEF whose %s lies past its end parses", name)
		}
	}
}
