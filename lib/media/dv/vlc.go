package dv

type codeword struct {
	bits      string
	run, amp  uint8
	endsBlock bool
}

// codewords is BT.1618-1 Table 25 without its escapes and sign bits.
// The table prints (7, 1), (8, 1), (1, 16) and (1, 17) a bit short, as
// prefixes of other codewords; they are written at Table 24's lengths.
var codewords = [...]codeword{
	{bits: "00", run: 0, amp: 1},
	{bits: "010", run: 0, amp: 2},
	{bits: "0110", endsBlock: true},
	{bits: "0111", run: 1, amp: 1},
	{bits: "1000", run: 0, amp: 3},
	{bits: "1001", run: 0, amp: 4},
	{bits: "10100", run: 2, amp: 1},
	{bits: "10101", run: 1, amp: 2},
	{bits: "10110", run: 0, amp: 5},
	{bits: "10111", run: 0, amp: 6},
	{bits: "110000", run: 3, amp: 1},
	{bits: "110001", run: 4, amp: 1},
	{bits: "110010", run: 0, amp: 7},
	{bits: "110011", run: 0, amp: 8},
	{bits: "1101000", run: 5, amp: 1},
	{bits: "1101001", run: 6, amp: 1},
	{bits: "1101010", run: 2, amp: 2},
	{bits: "1101011", run: 1, amp: 3},
	{bits: "1101100", run: 1, amp: 4},
	{bits: "1101101", run: 0, amp: 9},
	{bits: "1101110", run: 0, amp: 10},
	{bits: "1101111", run: 0, amp: 11},
	{bits: "11100000", run: 7, amp: 1},
	{bits: "11100001", run: 8, amp: 1},
	{bits: "11100010", run: 9, amp: 1},
	{bits: "11100011", run: 10, amp: 1},
	{bits: "11100100", run: 3, amp: 2},
	{bits: "11100101", run: 4, amp: 2},
	{bits: "11100110", run: 2, amp: 3},
	{bits: "11100111", run: 1, amp: 5},
	{bits: "11101000", run: 1, amp: 6},
	{bits: "11101001", run: 1, amp: 7},
	{bits: "11101010", run: 0, amp: 12},
	{bits: "11101011", run: 0, amp: 13},
	{bits: "11101100", run: 0, amp: 14},
	{bits: "11101101", run: 0, amp: 15},
	{bits: "11101110", run: 0, amp: 16},
	{bits: "11101111", run: 0, amp: 17},
	{bits: "111100000", run: 11, amp: 1},
	{bits: "111100001", run: 12, amp: 1},
	{bits: "111100010", run: 13, amp: 1},
	{bits: "111100011", run: 14, amp: 1},
	{bits: "111100100", run: 5, amp: 2},
	{bits: "111100101", run: 6, amp: 2},
	{bits: "111100110", run: 3, amp: 3},
	{bits: "111100111", run: 4, amp: 3},
	{bits: "111101000", run: 2, amp: 4},
	{bits: "111101001", run: 2, amp: 5},
	{bits: "111101010", run: 1, amp: 8},
	{bits: "111101011", run: 0, amp: 18},
	{bits: "111101100", run: 0, amp: 19},
	{bits: "111101101", run: 0, amp: 20},
	{bits: "111101110", run: 0, amp: 21},
	{bits: "111101111", run: 0, amp: 22},
	{bits: "1111100000", run: 5, amp: 3},
	{bits: "1111100001", run: 3, amp: 4},
	{bits: "1111100010", run: 3, amp: 5},
	{bits: "1111100011", run: 2, amp: 6},
	{bits: "1111100100", run: 1, amp: 9},
	{bits: "1111100101", run: 1, amp: 10},
	{bits: "1111100110", run: 1, amp: 11},
	{bits: "11111001110", run: 0, amp: 0},
	{bits: "11111001111", run: 1, amp: 0},
	{bits: "11111010000", run: 6, amp: 3},
	{bits: "11111010001", run: 4, amp: 4},
	{bits: "11111010010", run: 3, amp: 6},
	{bits: "11111010011", run: 1, amp: 12},
	{bits: "11111010100", run: 1, amp: 13},
	{bits: "11111010101", run: 1, amp: 14},
	{bits: "111110101100", run: 2, amp: 0},
	{bits: "111110101101", run: 3, amp: 0},
	{bits: "111110101110", run: 4, amp: 0},
	{bits: "111110101111", run: 5, amp: 0},
	{bits: "111110110000", run: 7, amp: 2},
	{bits: "111110110001", run: 8, amp: 2},
	{bits: "111110110010", run: 9, amp: 2},
	{bits: "111110110011", run: 10, amp: 2},
	{bits: "111110110100", run: 7, amp: 3},
	{bits: "111110110101", run: 8, amp: 3},
	{bits: "111110110110", run: 4, amp: 5},
	{bits: "111110110111", run: 3, amp: 7},
	{bits: "111110111000", run: 2, amp: 7},
	{bits: "111110111001", run: 2, amp: 8},
	{bits: "111110111010", run: 2, amp: 9},
	{bits: "111110111011", run: 2, amp: 10},
	{bits: "111110111100", run: 2, amp: 11},
	{bits: "111110111101", run: 1, amp: 15},
	{bits: "111110111110", run: 1, amp: 16},
	{bits: "111110111111", run: 1, amp: 17},
}

const (
	escapePrefixBits = 7
	runEscape        = 0b1111110
	ampEscape        = 0b1111111
	runEscapeBits    = 6
	ampEscapeBits    = 8
	minEscapedRun    = 6
	maxRun           = 61
	minEscapedAmp    = 23
	maxAmp           = 255
	maxCodeBits      = escapePrefixBits + ampEscapeBits + 1
	tableBits        = 12
)

type vlcEntry struct {
	bits      uint8
	run, amp  uint8
	endsBlock bool
}

var vlcTable = func() [1 << tableBits]vlcEntry {
	var t [1 << tableBits]vlcEntry
	for _, c := range codewords {
		code := 0
		for _, b := range c.bits {
			code = code<<1 | int(b-'0')
		}
		free := tableBits - len(c.bits)
		for i := range 1 << free {
			t[code<<free|i] = vlcEntry{bits: uint8(len(c.bits)), run: c.run, amp: c.amp, endsBlock: c.endsBlock}
		}
	}
	return t
}()

type symbol struct {
	bits      int
	run       int
	level     int32
	endsBlock bool
}

// decodeSymbol reads w, zero past its first avail bits. A codeword
// longer than avail is incomplete, its rest in data still to come.
func decodeSymbol(w uint32, avail int) (s symbol, complete, valid bool) {
	switch w >> (maxCodeBits - escapePrefixBits) {
	case runEscape:
		s = symbol{bits: escapePrefixBits + runEscapeBits, run: int(w>>(maxCodeBits-escapePrefixBits-runEscapeBits)) & (1<<runEscapeBits - 1)}
		if s.bits > avail {
			return s, false, true
		}
		return s, true, s.run >= minEscapedRun && s.run <= maxRun
	case ampEscape:
		s = symbol{bits: maxCodeBits, level: int32(w>>1) & maxAmp}
		if s.bits > avail {
			return s, false, true
		}
		if w&1 != 0 {
			s.level = -s.level
		}
		return s, true, s.level <= -minEscapedAmp || s.level >= minEscapedAmp
	}
	e := vlcTable[w>>(maxCodeBits-tableBits)]
	if e.bits == 0 {
		return s, avail >= maxCodeBits, avail < maxCodeBits
	}
	s = symbol{bits: int(e.bits), run: int(e.run), level: int32(e.amp), endsBlock: e.endsBlock}
	if e.amp != 0 {
		if w>>(maxCodeBits-1-int(e.bits))&1 != 0 {
			s.level = -s.level
		}
		s.bits++
	}
	return s, s.bits <= avail, true
}
