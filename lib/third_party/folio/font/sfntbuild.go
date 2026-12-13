package font

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

// sfntTable is a table of an sfnt being built: its tag and its content.
type sfntTable struct {
	tag  string
	data []byte
}

// buildSFNT writes an sfnt of flavor of tables, in their order, each
// padded to four bytes, its directory sorted by tag with each table's
// checksum, its head's checksum adjustment set; an error for a table
// twice, a head too short, or more than limit bytes.
func buildSFNT(flavor uint32, tables []sfntTable, limit int) ([]byte, error) {
	n := len(tables)
	sorted := slices.Clone(tables)
	slices.SortFunc(sorted, func(a, b sfntTable) int { return strings.Compare(a.tag, b.tag) })

	out := make([]byte, 12+16*n)
	binary.BigEndian.PutUint32(out, flavor)
	binary.BigEndian.PutUint16(out[4:], uint16(n))
	sr, sel := 16, 0
	for sr*2 <= 16*n {
		sr, sel = sr*2, sel+1
	}
	binary.BigEndian.PutUint16(out[6:], uint16(sr))
	binary.BigEndian.PutUint16(out[8:], uint16(sel))
	binary.BigEndian.PutUint16(out[10:], uint16(16*n-sr))
	entry := make(map[string]int, n)
	for i, t := range sorted {
		copy(out[12+16*i:], t.tag)
		entry[t.tag] = 12 + 16*i
	}
	sum := woff2Sum(out)
	head := -1
	for _, t := range tables {
		content := t.data
		if t.tag == "head" {
			if len(content) < 12 {
				return nil, fmt.Errorf("%w: %d bytes of head", ErrInvalid, len(content))
			}
			content = append([]byte(nil), content...)
			binary.BigEndian.PutUint32(content[8:], 0)
			head = len(out)
		}
		at, ok := entry[t.tag]
		if !ok {
			return nil, fmt.Errorf("%w: the table %s twice", ErrInvalid, t.tag)
		}
		delete(entry, t.tag)
		off, checksum := len(out), woff2Sum(content)
		out = append(out, content...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		binary.BigEndian.PutUint32(out[at+4:], checksum)
		binary.BigEndian.PutUint32(out[at+8:], uint32(off))
		binary.BigEndian.PutUint32(out[at+12:], uint32(len(content)))
		sum += checksum + woff2Sum(out[at+4:at+16])
		if len(out) > limit {
			return nil, fmt.Errorf("%w: %d bytes of sfnt", ErrInvalid, len(out))
		}
	}
	if head >= 0 {
		binary.BigEndian.PutUint32(out[head+8:], 0xB1B0AFBA-sum)
	}
	return out, nil
}
