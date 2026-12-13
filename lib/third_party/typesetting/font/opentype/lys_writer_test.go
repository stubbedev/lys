package opentype

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// A written font reads back as the flavor it was written as, each table
// as written, starting on a four-byte boundary and summed as the
// OpenType checksum sums it: a last partial word zero padded. The
// tables given are left as they were.
func TestAWrittenFontReadsBackTableByTable(t *testing.T) {
	tables := []Table{
		{Tag: MustNewTag("CFF "), Content: []byte{1, 2, 3, 4, 5}},
		{Tag: MustNewTag("cmap"), Content: []byte{0xff, 0xff, 0xff, 0xff, 0x01, 0x02}},
		{Tag: MustNewTag("head"), Content: []byte{9}},
	}
	given := make([][]byte, len(tables))
	for i, table := range tables {
		given[i] = bytes.Clone(table.Content[:cap(table.Content)])
	}
	data := WriteFont(OpenType, tables)
	ld, err := NewLoader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if ld.Type != OpenType {
		t.Errorf("the font reads as flavor %s, want %s", ld.Type, OpenType)
	}
	if got := binary.BigEndian.Uint16(data[4:]); got != uint16(len(tables)) {
		t.Errorf("the font says it holds %d tables, want %d", got, len(tables))
	}
	if sr, es, rs := binary.BigEndian.Uint16(data[6:]), binary.BigEndian.Uint16(data[8:]), binary.BigEndian.Uint16(data[10:]); sr != 32 || es != 1 || rs != 16 {
		t.Errorf("the search fields of three tables are %d %d %d, want 32 1 16", sr, es, rs)
	}
	wantSums := []uint32{0x01020304 + 0x05000000, (0xffffffff + 0x01020000) & 0xffffffff, 0x09000000}
	for i, table := range tables {
		got, err := ld.RawTable(table.Tag)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, table.Content) {
			t.Errorf("%s reads back as %v, want %v", table.Tag, got, table.Content)
		}
		entry := data[otfHeaderSize+i*otfEntrySize:]
		if offset := binary.BigEndian.Uint32(entry[8:]); offset%4 != 0 {
			t.Errorf("%s starts at %d, off a four-byte boundary", table.Tag, offset)
		}
		if sum := binary.BigEndian.Uint32(entry[4:]); sum != wantSums[i] {
			t.Errorf("%s sums to %#x, want %#x", table.Tag, sum, wantSums[i])
		}
		if !bytes.Equal(table.Content[:cap(table.Content)], given[i]) {
			t.Errorf("writing changed the bytes behind %s", table.Tag)
		}
	}
	if len(data)%4 != 0 {
		t.Errorf("the font is %d bytes, its last table unpadded", len(data))
	}
}

// A font of no tables is its offset table alone, its search fields zero.
func TestAFontOfNoTablesIsItsOffsetTable(t *testing.T) {
	data := WriteFont(TrueType, nil)
	want := []byte{0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(data, want) {
		t.Errorf("an empty font is %v, want %v", data, want)
	}
}
