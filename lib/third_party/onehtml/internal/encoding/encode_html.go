package encoding

import (
	"strconv"
	"sync"
	"unicode/utf8"
)

// This file holds the Encoding Standard's encoders in their exact form, with
// the "html" error mode: a character an encoder cannot hold is written as a
// decimal character reference. [Encoding.AppendRune] is the simpler, derived
// encoder editing uses; the two agree wherever the output is a plain index
// lookup, and this one follows the standard's special cases.

type pointerIndex struct {
	first, last map[rune]int
}

var (
	jisOnce, big5Once, krOnce, gbOnce sync.Once
	jisIdx, big5Idx, krIdx, gbIdx     pointerIndex
)

func buildIndex(tbl []uint32, skip func(p int) bool) pointerIndex {
	ix := pointerIndex{first: map[rune]int{}, last: map[rune]int{}}
	for p, cp := range tbl {
		if cp == 0 || (skip != nil && skip(p)) {
			continue
		}
		r := rune(cp)
		if _, ok := ix.first[r]; !ok {
			ix.first[r] = p
		}
		ix.last[r] = p
	}
	return ix
}

func jis0208Index() *pointerIndex {
	jisOnce.Do(func() { jisIdx = buildIndex(indexJis0208[:], nil) })
	return &jisIdx
}

// EncodeHTML encodes UTF-8 text in encoding e as the standard's encoder does
// in "html" error mode. Encodings without an encoder of their own
// (replacement and the UTF-16 pair) encode as UTF-8. Invalid UTF-8 in text is
// taken as U+FFFD.
func EncodeHTML(e Encoding, text []byte) []byte {
	out := make([]byte, 0, len(text)+len(text)/4)
	if e == Utf8 || e == Utf16le || e == Utf16be || e == Replacement {
		for i := 0; i < len(text); {
			r, n := utf8.DecodeRune(text[i:])
			out = utf8.AppendRune(out, r)
			i += n
		}
		return out
	}
	ref := func(out []byte, r rune) []byte {
		out = append(out, '&', '#')
		out = strconv.AppendInt(out, int64(r), 10)
		return append(out, ';')
	}
	if e == Iso2022Jp {
		return encodeISO2022JP(out, text, ref)
	}
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRune(text[i:])
		i += n
		if r < 0x80 {
			out = append(out, byte(r))
			continue
		}
		var ok bool
		out, ok = appendSpec(out, e, r)
		if !ok {
			out = ref(out, r)
		}
	}
	return out
}

// appendSpec appends the encoding of non-ASCII r, or reports that it has none.
func appendSpec(out []byte, e Encoding, r rune) ([]byte, bool) {
	switch e {
	case XUserDefined:
		if r >= 0xF780 && r <= 0xF7FF {
			return append(out, byte(r-0xF780+0x80)), true
		}
		return out, false
	case ShiftJis, EucJp:
		if r == 0x80 && e == ShiftJis {
			return append(out, 0x80), true
		}
		switch {
		case r == 0xA5:
			return append(out, 0x5C), true
		case r == 0x203E:
			return append(out, 0x7E), true
		case r >= 0xFF61 && r <= 0xFF9F:
			if e == EucJp {
				return append(out, 0x8E, byte(r-0xFF61+0xA1)), true
			}
			return append(out, byte(r-0xFF61+0xA1)), true
		case r == 0x2212:
			r = 0xFF0D
		}
		if e == EucJp {
			p, ok := jis0208Index().first[r]
			if !ok {
				return out, false
			}
			return append(out, byte(p/94+0xA1), byte(p%94+0xA1)), true
		}
		// Shift_JIS leaves pointers 8272 to 8835 out of its index.
		p, found := sjisPointer(r)
		if !found {
			return out, false
		}
		lead := p / 188
		lo := 0x81
		if lead >= 0x1F {
			lo = 0xC1
		}
		trail := p % 188
		to := 0x41
		if trail < 0x3F {
			to = 0x40
		}
		return append(out, byte(lead+lo), byte(trail+to)), true
	case EucKr:
		krOnce.Do(func() { krIdx = buildIndex(indexEucKr[:], nil) })
		p, ok := krIdx.first[r]
		if !ok {
			return out, false
		}
		return append(out, byte(p/190+0x81), byte(p%190+0x41)), true
	case Big5:
		big5Once.Do(func() {
			big5Idx = buildIndex(indexBig5[:], func(p int) bool { return p < (0xA1-0x81)*157 })
		})
		var p int
		var ok bool
		switch r {
		case 0x2550, 0x255E, 0x2561, 0x256A, 0x5341, 0x5345:
			p, ok = big5Idx.last[r]
		default:
			p, ok = big5Idx.first[r]
		}
		if !ok {
			return out, false
		}
		trail := p % 157
		to := 0x62
		if trail < 0x3F {
			to = 0x40
		}
		return append(out, byte(p/157+0x81), byte(trail+to)), true
	case Gbk, Gb18030:
		if r == 0xE5E5 {
			return out, false
		}
		if r == 0x20AC && e == Gbk {
			return append(out, 0x80), true
		}
		if b, ok := gb18030Private[r]; ok {
			return append(out, byte(b>>8), byte(b)), true
		}
		if r == 0xE7C7 {
			return append4(out, 7457), true
		}
		gbOnce.Do(func() { gbIdx = buildIndex(indexGb18030[:], nil) })
		if p, ok := gbIdx.first[r]; ok {
			trail := p % 190
			to := 0x41
			if trail < 0x3F {
				to = 0x40
			}
			return append(out, byte(p/190+0x81), byte(trail+to)), true
		}
		if e == Gbk {
			return out, false
		}
		// The last range that starts at or before r.
		lo, hi := 0, len(gb18030Ranges)
		for lo+1 < hi {
			m := (lo + hi) / 2
			if rune(gb18030Ranges[m][1]) <= r {
				lo = m
			} else {
				hi = m
			}
		}
		return append4(out, int(gb18030Ranges[lo][0])+int(r)-int(gb18030Ranges[lo][1])), true
	}
	if singleByte(e) {
		if b, ok := reverse(e)[r]; ok {
			return append(out, byte(b)), true
		}
	}
	return out, false
}

// gb18030Private is the encoder's side table of private-use code points,
// kept for compatibility with GB18030-2005 (Encoding Standard, gb18030
// encoder). The decoder's index maps these byte pairs to other characters.
var gb18030Private = map[rune]uint16{
	0xE78D: 0xA6D9, 0xE78E: 0xA6DA, 0xE78F: 0xA6DB, 0xE790: 0xA6DC, 0xE791: 0xA6DD,
	0xE792: 0xA6DE, 0xE793: 0xA6DF, 0xE794: 0xA6EC, 0xE795: 0xA6ED, 0xE796: 0xA6F3,
	0xE81E: 0xFE59, 0xE826: 0xFE61, 0xE82B: 0xFE66, 0xE82C: 0xFE67, 0xE832: 0xFE6D,
	0xE843: 0xFE7E, 0xE854: 0xFE90, 0xE864: 0xFEA0,
}

func append4(out []byte, p int) []byte {
	b1 := p / (10 * 126 * 10)
	p %= 10 * 126 * 10
	b2 := p / (126 * 10)
	p %= 126 * 10
	b3 := p / 10
	b4 := p % 10
	return append(out, byte(b1+0x81), byte(b2+0x30), byte(b3+0x81), byte(b4+0x30))
}

var (
	sjisOnce sync.Once
	sjisIdx  map[rune]int
)

// sjisPointer is the first pointer of r in the JIS X 0208 index outside the
// range 8272 to 8835.
func sjisPointer(r rune) (int, bool) {
	sjisOnce.Do(func() {
		sjisIdx = buildIndex(indexJis0208[:], func(p int) bool { return p >= 8272 && p <= 8835 }).first
	})
	p, ok := sjisIdx[r]
	return p, ok
}

func encodeISO2022JP(out, text []byte, ref func([]byte, rune) []byte) []byte {
	const (
		stASCII = iota
		stRoman
		stJIS
	)
	state := stASCII
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRune(text[i:])
		again := false
		switch {
		case (state == stASCII || state == stRoman) && (r == 0x0E || r == 0x0F || r == 0x1B):
			out = ref(out, 0xFFFD)
		case state == stASCII && r < 0x80:
			out = append(out, byte(r))
		case state == stRoman && ((r < 0x80 && r != 0x5C && r != 0x7E) || r == 0xA5 || r == 0x203E):
			switch r {
			case 0xA5:
				out = append(out, 0x5C)
			case 0x203E:
				out = append(out, 0x7E)
			default:
				out = append(out, byte(r))
			}
		case r < 0x80:
			state = stASCII
			out = append(out, 0x1B, '(', 'B')
			again = true
		case (r == 0xA5 || r == 0x203E) && state != stRoman:
			state = stRoman
			out = append(out, 0x1B, '(', 'J')
			again = true
		default:
			c := r
			if c == 0x2212 {
				c = 0xFF0D
			}
			if c >= 0xFF61 && c <= 0xFF9F {
				c = rune(iso2022jpKatakana[c-0xFF61])
			}
			p, ok := jis0208Index().first[c]
			switch {
			case !ok && state == stJIS:
				state = stASCII
				out = append(out, 0x1B, '(', 'B')
				again = true
			case !ok:
				out = ref(out, r)
			case state != stJIS:
				state = stJIS
				out = append(out, 0x1B, '$', 'B')
				again = true
			default:
				out = append(out, byte(p/94+0x21), byte(p%94+0x21))
			}
		}
		if !again {
			i += n
		}
	}
	if state != stASCII {
		out = append(out, 0x1B, '(', 'B')
	}
	return out
}
