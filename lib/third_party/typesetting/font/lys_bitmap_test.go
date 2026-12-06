package font

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype/tables"
)

const testStrikePpem = 12

type testIndexSubtable struct {
	first, last uint16
	indexFormat uint16
	imageFormat uint16
	imageSize   uint32
	metrics     tables.SmallGlyphMetrics
	glyphIDs    []uint16
}

func testBitmapTables(sub testIndexSubtable, images []byte) (eblc, ebdt []byte) {
	be := binary.BigEndian
	const header, sizeRecord, arrayEntry = 8, 48, 8
	arrayOffset := header + sizeRecord
	var index []byte
	index = be.AppendUint16(index, sub.indexFormat)
	index = be.AppendUint16(index, sub.imageFormat)
	index = be.AppendUint32(index, 4)
	index = be.AppendUint32(index, sub.imageSize)
	m := sub.metrics
	index = append(index, m.Height, m.Width, byte(m.BearingX), byte(m.BearingY), m.Advance, 0, 0, 0)
	if sub.indexFormat == 5 {
		index = be.AppendUint32(index, uint32(len(sub.glyphIDs)))
		for _, g := range sub.glyphIDs {
			index = be.AppendUint16(index, g)
		}
	}

	eblc = be.AppendUint16(eblc, 2)
	eblc = be.AppendUint16(eblc, 0)
	eblc = be.AppendUint32(eblc, 1)
	eblc = be.AppendUint32(eblc, uint32(arrayOffset))
	eblc = be.AppendUint32(eblc, uint32(arrayEntry+len(index)))
	eblc = be.AppendUint32(eblc, 1)
	eblc = be.AppendUint32(eblc, 0)
	eblc = append(eblc, make([]byte, 24)...)
	eblc = be.AppendUint16(eblc, sub.first)
	eblc = be.AppendUint16(eblc, sub.last)
	eblc = append(eblc, testStrikePpem, testStrikePpem, 1, 1)
	eblc = be.AppendUint16(eblc, sub.first)
	eblc = be.AppendUint16(eblc, sub.last)
	eblc = be.AppendUint32(eblc, arrayEntry)
	eblc = append(eblc, index...)

	ebdt = be.AppendUint32(ebdt, 0x00020000)
	ebdt = append(ebdt, images...)
	return eblc, ebdt
}

func parseTestBitmap(t *testing.T, sub testIndexSubtable, images []byte) (bitmap, error) {
	t.Helper()
	eblc, ebdt := testBitmapTables(sub, images)
	loc, _, err := tables.ParseCBLC(eblc)
	if err != nil {
		t.Fatalf("parse the constructed EBLC: %v", err)
	}
	return newBitmap(loc, ebdt)
}

func wantGlyphBitmap(t *testing.T, bt bitmap, gid gID, want GlyphBitmap) {
	t.Helper()
	got, err := bt.glyphData(gid, testStrikePpem, testStrikePpem)
	if err != nil {
		t.Fatalf("glyph %d: %v", gid, err)
	}
	if got.Width != want.Width || got.Height != want.Height || got.Format != want.Format || !bytes.Equal(got.Data, want.Data) {
		t.Errorf("glyph %d = %dx%d format %v data %x, want %dx%d format %v data %x",
			gid, got.Width, got.Height, got.Format, got.Data, want.Width, want.Height, want.Format, want.Data)
	}
}

func TestIndexFormat5GivesEachGlyphItsOwnImage(t *testing.T) {
	sub := testIndexSubtable{
		first: 3, last: 7, indexFormat: 5, imageFormat: 5, imageSize: 2,
		metrics:  tables.SmallGlyphMetrics{Height: 4, Width: 4, BearingY: 4, Advance: 5},
		glyphIDs: []uint16{3, 7},
	}
	bt, err := parseTestBitmap(t, sub, []byte{0xaa, 0xbb, 0xcc, 0xdd})
	if err != nil {
		t.Fatal(err)
	}
	wantGlyphBitmap(t, bt, 3, GlyphBitmap{Width: 4, Height: 4, Format: BlackAndWhite, Data: []byte{0xaa, 0xbb}})
	wantGlyphBitmap(t, bt, 7, GlyphBitmap{Width: 4, Height: 4, Format: BlackAndWhite, Data: []byte{0xcc, 0xdd}})
	if _, err := bt.glyphData(5, testStrikePpem, testStrikePpem); err == nil {
		t.Error("glyph 5, not in the index's glyph ids, drew an image")
	}
}

func TestIndexFormat2ReadsImagesThatCarryTheirMetrics(t *testing.T) {
	sub := testIndexSubtable{
		first: 1, last: 2, indexFormat: 2, imageFormat: 1, imageSize: 7,
		metrics: tables.SmallGlyphMetrics{Height: 9, Width: 9, Advance: 9},
	}
	images := []byte{
		2, 8, 0, 2, 8, 0xf0, 0x0f,
		2, 6, 1, 2, 8, 0x81, 0x42,
	}
	bt, err := parseTestBitmap(t, sub, images)
	if err != nil {
		t.Fatal(err)
	}
	wantGlyphBitmap(t, bt, 1, GlyphBitmap{Width: 8, Height: 2, Format: BlackAndWhiteByteAligned, Data: []byte{0xf0, 0x0f}})
	wantGlyphBitmap(t, bt, 2, GlyphBitmap{Width: 6, Height: 2, Format: BlackAndWhiteByteAligned, Data: []byte{0x81, 0x42}})
}

func TestFixedSizeIndexesRefuseImagesPastTheData(t *testing.T) {
	for _, sub := range []testIndexSubtable{
		{first: 1, last: 2, indexFormat: 2, imageFormat: 1, imageSize: 8},
		{first: 1, last: 2, indexFormat: 5, imageFormat: 5, imageSize: 8, glyphIDs: []uint16{1, 2}},
	} {
		_, err := parseTestBitmap(t, sub, make([]byte, 14))
		if err == nil || !strings.Contains(err.Error(), "EOF") {
			t.Errorf("index format %d with two 8-byte images in 14 bytes: %v, want an EOF error", sub.indexFormat, err)
		}
	}
}

func TestFixedSizeIndexesRefuseUnimplementedImageFormats(t *testing.T) {
	for _, format := range []uint16{4, 6} {
		sub := testIndexSubtable{first: 1, last: 1, indexFormat: 2, imageFormat: format, imageSize: 8}
		_, err := parseTestBitmap(t, sub, make([]byte, 8))
		if err == nil || !strings.Contains(err.Error(), "not implemented") {
			t.Errorf("index format 2 with image format %d: %v, want it refused as not implemented", format, err)
		}
	}
}
