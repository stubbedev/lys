package mpeg2

import (
	"math/bits"
	"sync"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// vlc is a table of codes, looked up by the next width bits.
type vlc struct {
	width   uint
	entries []vlcEntry
}

// vlcEntry is the code a lookup begins with; its length is zero where no
// code does.
type vlcEntry struct {
	length uint8
	value  int8
}

// next reads a code, reporting whether there was one.
func (v *vlc) next(r *msb.Reader) (int, bool) {
	e := v.entries[r.Peek(v.width)]
	r.Skip(uint(e.length))
	return int(e.value), e.length != 0
}

func newVLC(codes []code) vlc {
	var v vlc
	for _, c := range codes {
		v.width = max(v.width, uint(len(c.bits)))
	}
	v.entries = make([]vlcEntry, 1<<v.width)
	for _, c := range codes {
		for i, n := span(c.bits, v.width); n > 0; i, n = i+1, n-1 {
			v.entries[i] = vlcEntry{length: uint8(len(c.bits)), value: c.value} //nolint:gosec // at most 16 bits
		}
	}
	return v
}

// span is the first index and the number of the width-bit values a code
// begins.
func span(code string, width uint) (first, n int) {
	for _, b := range code {
		first = first<<1 | int(b-'0')
	}
	free := width - uint(len(code))
	return first << free, 1 << free
}

// The coefficient tables look a code up by its top coefShortBits, or
// where those that end them are all zero, by all 16 of the longest.
const (
	coefBits      = 16
	coefShortBits = 10
	coefLongLimit = 1 << 9
)

// coefEntry is a run and level, or with no level one of the codes that
// are neither: coefEnd, coefEscaped, or zero where there is no code.
// length leaves the sign bit out.
type coefEntry struct {
	length, run, level uint8
	kind               coefKind
}

type coefKind uint8

const (
	coefNone coefKind = iota
	coefLevel
	coefEnd
	coefEscaped
)

type coefTable struct {
	short [1 << coefShortBits]coefEntry
	long  [coefLongLimit]coefEntry
}

// lookup finds the code the 16 bits of c begin with.
func (t *coefTable) lookup(c uint64) coefEntry {
	if c < coefLongLimit {
		return t.long[c]
	}
	return t.short[c>>(coefBits-coefShortBits)&(1<<coefShortBits-1)]
}

func (t *coefTable) add(code string, e coefEntry) {
	e.length = uint8(len(code)) //nolint:gosec // at most 16 bits
	first, n := span(code, coefBits)
	for i := first; i < min(first+n, coefLongLimit); i++ {
		t.long[i] = e
	}
	if len(code) <= coefShortBits {
		for i, n := span(code, coefShortBits); n > 0; i, n = i+1, n-1 {
			t.short[i] = e
		}
	}
}

func newCoefTable(codes []coefCode, end string) coefTable {
	var t coefTable
	for _, c := range codes {
		t.add(c.bits, coefEntry{run: c.run, level: c.level, kind: coefLevel})
	}
	t.add(end, coefEntry{kind: coefEnd})
	t.add(coefEscape, coefEntry{kind: coefEscaped})
	return t
}

// tables are the lookup tables a decoder computes from the codes.
type tables struct {
	increment, pattern, motion vlc
	types                      [codingB + 1]vlc
	dcSizeLuma, dcSizeChroma   vlc
	coef                       [2]coefTable
}

var shared struct {
	once   sync.Once
	tables *tables
}

// sharedTables builds the tables on the first decoder's behalf, so a
// program that links the package and decodes no MPEG video pays nothing.
func sharedTables() *tables {
	shared.once.Do(func() { shared.tables = newTables() })
	return shared.tables
}

func newTables() *tables {
	return &tables{
		increment:    newVLC(incrementCodes[:]),
		pattern:      newVLC(patternCodes[:]),
		motion:       newVLC(motionCodes[:]),
		types:        [...]vlc{codingI: newVLC(typeCodesI[:]), codingP: newVLC(typeCodesP[:]), codingB: newVLC(typeCodesB[:])},
		dcSizeLuma:   newVLC(dcSizeLumaCodes[:]),
		dcSizeChroma: newVLC(dcSizeChromaCodes[:]),
		coef:         [2]coefTable{newCoefTable(coefCodes0[:], "10"), newCoefTable(coefCodes1[:], "0110")},
	}
}

// dcDifference is the DC difference its size bits v code: as they stand
// where the top one is set, a negative number where it is not.
func dcDifference(v, size int) int {
	if size == 0 || bits.Len(uint(v)) == size {
		return v
	}
	return v - (1<<size - 1)
}
