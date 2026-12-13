package opentype

import (
	"encoding/binary"
	"math/bits"
)

// Table is one opentype binary table and its tag.
type Table struct {
	Content []byte
	Tag     Tag
}

// WriteFont creates a single font file of flavor ([TrueType] for glyf
// outlines, [OpenType] for CFF ones) from the given [tables] slice,
// which must be sorted by Tag. Each table starts on a four-byte
// boundary, zero padded, and its directory entry carries its checksum.
func WriteFont(flavor Tag, tables []Table) []byte {
	introLength := otfHeaderSize + len(tables)*otfEntrySize
	size := introLength
	for _, table := range tables {
		size += padded(len(table.Content))
	}
	buffer := make([]byte, introLength, size)
	writeHeader(flavor, len(tables), buffer)
	for i, table := range tables {
		slice := buffer[otfHeaderSize+i*otfEntrySize:]
		binary.BigEndian.PutUint32(slice, uint32(table.Tag))
		binary.BigEndian.PutUint32(slice[4:], checksum(table.Content))
		binary.BigEndian.PutUint32(slice[8:], uint32(len(buffer)))
		binary.BigEndian.PutUint32(slice[12:], uint32(len(table.Content)))
		buffer = append(buffer, table.Content...)
		buffer = append(buffer, make([]byte, padded(len(table.Content))-len(table.Content))...)
	}
	return buffer
}

// padded is n rounded up to a multiple of four.
func padded(n int) int { return (n + 3) &^ 3 }

// writeHeader writes the offset table of a font of flavor holding
// nTables tables into out, of at least otfHeaderSize bytes.
func writeHeader(flavor Tag, nTables int, out []byte) {
	entrySelector, searchRange := 0, 0
	if nTables > 0 {
		entrySelector = bits.Len(uint(nTables)) - 1
		searchRange = (1 << entrySelector) * 16
	}
	binary.BigEndian.PutUint32(out, uint32(flavor))
	binary.BigEndian.PutUint16(out[4:], uint16(nTables))
	binary.BigEndian.PutUint16(out[6:], uint16(searchRange))
	binary.BigEndian.PutUint16(out[8:], uint16(entrySelector))
	binary.BigEndian.PutUint16(out[10:], uint16(nTables*16-searchRange))
}

// checksum is the sum of table read as big-endian uint32s, a last
// partial one zero padded.
func checksum(table []byte) uint32 {
	var sum uint32
	for len(table) >= 4 {
		sum += binary.BigEndian.Uint32(table)
		table = table[4:]
	}
	var last [4]byte
	copy(last[:], table)
	return sum + binary.BigEndian.Uint32(last[:])
}
