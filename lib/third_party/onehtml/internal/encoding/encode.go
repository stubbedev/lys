package encoding

import (
	"sync"
	"unicode/utf8"
)

// The Encoding Standard defines encoders as well as decoders. The decoders
// here are written directly from the standard's index tables, so the encoders
// are derived from them: the first byte sequence that decodes to a character
// is the one written for it. For the legacy double-byte encodings that picks
// the lowest pointer, which is what the standard's index lookup picks except
// for a few Big5 duplicates; the output always decodes back to the same
// character, which is what editing needs.

// CanEncode reports whether the library can write text in e: the encodings the
// standard gives an encoder, except ISO-2022-JP, whose stateful output the
// editing code does not produce.
func (e Encoding) CanEncode() bool { return e != Replacement && e != Iso2022Jp }

// AppendRune appends the bytes of r in encoding e to dst. It returns false,
// and appends nothing, when e cannot represent r. ASCII-compatible encodings
// write ASCII as itself.
func (e Encoding) AppendRune(dst []byte, r rune) ([]byte, bool) {
	switch e {
	case Utf8:
		return utf8.AppendRune(dst, r), true
	case Utf16le, Utf16be:
		var u [2]uint16
		n := 1
		if r >= 0x10000 {
			r -= 0x10000
			u[0], u[1], n = uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)), 2
		} else {
			u[0] = uint16(r)
		}
		for _, w := range u[:n] {
			if e == Utf16le {
				dst = append(dst, byte(w), byte(w>>8))
			} else {
				dst = append(dst, byte(w>>8), byte(w))
			}
		}
		return dst, true
	case Replacement, Iso2022Jp:
		if r < 0x80 && e == Iso2022Jp {
			return append(dst, byte(r)), true
		}
		return dst, false
	}
	if r < 0x80 {
		return append(dst, byte(r)), true
	}
	if b, ok := reverse(e)[r]; ok {
		if b>>24 != 0 {
			return append(dst, byte(b>>24), byte(b>>16), byte(b>>8), byte(b)), true
		}
		if b>>16 != 0 {
			return append(dst, byte(b>>16), byte(b>>8), byte(b)), true
		}
		if b>>8 != 0 {
			return append(dst, byte(b>>8), byte(b)), true
		}
		return append(dst, byte(b)), true
	}
	return dst, false
}

var (
	revMu    sync.Mutex
	revCache = map[Encoding]map[rune]uint32{}
)

// reverse returns the map from character to bytes for a legacy encoding,
// building it once by decoding every one-, two- and (for EUC-JP) three-byte
// sequence.
func reverse(e Encoding) map[rune]uint32 {
	revMu.Lock()
	defer revMu.Unlock()
	if m, ok := revCache[e]; ok {
		return m
	}
	m := make(map[rune]uint32)
	put := func(r rune, b uint32) {
		if r == utf8.RuneError || r < 0x80 {
			return
		}
		if _, dup := m[r]; !dup {
			m[r] = b
		}
	}
	one := func(seq []byte, v uint32) {
		t, _ := Decode(e, seq)
		if r, n := utf8.DecodeRune(t); n == len(t) && n > 0 {
			put(r, v)
		}
	}
	for b := 0x80; b <= 0xFF; b++ {
		one([]byte{byte(b)}, uint32(b))
	}
	if singleByte(e) {
		revCache[e] = m
		return m
	}
	for l := 0x81; l <= 0xFE; l++ {
		for t := 0x40; t <= 0xFE; t++ {
			one([]byte{byte(l), byte(t)}, uint32(l)<<8|uint32(t))
		}
	}
	if e == EucJp {
		for l := 0xA1; l <= 0xFE; l++ {
			for t := 0xA1; t <= 0xFE; t++ {
				one([]byte{0x8F, byte(l), byte(t)}, 0x8F0000|uint32(l)<<8|uint32(t))
			}
		}
	}
	revCache[e] = m
	return m
}

func singleByte(e Encoding) bool {
	switch e {
	case Gbk, Gb18030, Big5, EucJp, EucKr, ShiftJis:
		return false
	}
	return true
}
