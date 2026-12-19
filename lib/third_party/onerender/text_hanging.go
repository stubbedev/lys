package onerender

import (
	"math"
	"unicode"
	"unicode/utf8"
)

// HangingPunctuation is the computed hanging-punctuation (CSS Text 3 section
// 8.2): which punctuation marks may be placed outside the line box at the
// start or end of a line. The zero value is none.
type HangingPunctuation uint8

// The hanging-punctuation components; they combine.
const (
	// HangFirst hangs an opening bracket or quote at the start of the first
	// formatted line.
	HangFirst HangingPunctuation = 1 << iota
	// HangLast hangs a closing bracket or quote at the end of the last
	// formatted line.
	HangLast
	// HangForceEnd hangs a stop or comma at the end of every line.
	HangForceEnd
	// HangAllowEnd hangs a stop or comma at the end of a line when it would
	// not fit otherwise.
	HangAllowEnd
)

func parseHangingPunctuation(v string) HangingPunctuation {
	var h HangingPunctuation
	for _, w := range splitFields(asciiLower(v)) {
		switch w {
		case "first":
			h |= HangFirst
		case "last":
			h |= HangLast
		case "force-end":
			h |= HangForceEnd
		case "allow-end":
			h |= HangAllowEnd
		}
	}
	return h
}

// Kinds of punctuation that can hang at the end of a line.
const (
	hangClosing uint8 = 1 << iota // a closing bracket or quote
	hangStop                      // a stop or comma
)

// isOpeningHang reports whether r is an opening bracket or quote, which hangs
// at the start of a line: Ps and Pi, and the ASCII quotation mark and
// apostrophe.
func isOpeningHang(r rune) bool {
	return r == '"' || r == '\'' || unicode.In(r, unicode.Ps, unicode.Pi)
}

// endHangKind classifies r as a punctuation mark that can hang at the end of
// a line: a closing bracket or quote (Pe, Pf, the ASCII quotes), or a stop or
// comma from the list of CSS Text 3 section 8.2.
func endHangKind(r rune) uint8 {
	switch r {
	case '"', '\'':
		return hangClosing
	case ',', '.', 0x060C, 0x06D4, 0x3001, 0x3002, 0xFF0C, 0xFF0E, 0xFE50, 0xFE51, 0xFE52, 0xFF61, 0xFF64:
		return hangStop
	}
	if unicode.In(r, unicode.Pe, unicode.Pf) {
		return hangClosing
	}
	return 0
}

// firstHangWidth returns the advance of the opening bracket or quote that
// starts the paragraph's first line, which hangs outside it, or 0. Nothing
// may sit before it: a box edge of non-zero width (a border or padding) keeps
// it in the line.
func firstHangWidth(pa *para, i int) float64 {
	for k := i; k < len(pa.atoms); k++ {
		a := &pa.atoms[k]
		switch a.kind {
		case aOpen:
			if a.w != 0 {
				return 0
			}
		case aAbs, aFloat:
		case aText:
			if a.e <= a.s || a.p == nil || pa.items[a.item].wbr {
				continue
			}
			r, n := utf8.DecodeRune(pa.ps[a.s:a.e])
			// An ideographic space is set with the opening marks (the first value
			// hangs it as well).
			if !(isOpeningHang(r) || r == 0x3000) || a.s+n > a.e {
				return 0
			}
			return a.p.xAt(a.s+n) - a.p.xAt(a.s)
		default:
			return 0
		}
	}
	return 0
}

// trailInfoPunct records on a text atom the width and kind of the punctuation
// mark that ends it (ignoring spaces that trail it).
func trailInfoPunct(pa *para, a *atom) {
	a.punctW, a.punctKind = 0, 0
	if a.p == nil || a.e <= a.s {
		return
	}
	o := a.e
	for o > a.s && pa.ps[o-1] == ' ' {
		o--
	}
	if o <= a.s {
		return
	}
	r, n := utf8.DecodeLastRune(pa.ps[a.s:o])
	if k := endHangKind(r); k != 0 && o-n >= a.s {
		a.punctKind = k
		a.punctW = a.p.xAt(o) - a.p.xAt(o-n)
		a.punctTrim = math.Max(a.trail-(a.p.xAt(a.e)-a.p.xAt(o)), 0)
	}
}

// endHang returns how much of the end of atom k (a text atom) may hang at the
// end of a line under the style of its text, and whether it hangs even when it
// fits. last says the atom ends the paragraph's last line.
func endHang(atoms []atom, k int, pa *para, last bool) (w float64, always bool) {
	a := &atoms[k]
	if a.kind != aText || a.punctW <= 0 {
		return 0, false
	}
	st := pa.items[a.item].st
	if st == nil || st.HangingPunctuation&^HangFirst == 0 {
		return 0, false
	}
	// A box edge of non-zero width after the mark keeps it in the line.
	for j := k + 1; j < len(atoms); j++ {
		b := &atoms[j]
		if b.kind == aClose && b.w != 0 {
			return 0, false
		}
		if b.kind == aText && b.e > b.s && !pa.items[b.item].wbr || b.kind == aAtomic || b.kind == aBreak {
			break
		}
	}
	hp := st.HangingPunctuation
	switch {
	case a.punctKind&hangStop != 0 && hp&HangForceEnd != 0:
		return a.punctW, true
	case a.punctKind&hangStop != 0 && hp&HangAllowEnd != 0:
		// It hangs when it does not fit prior to justification, and a forced
		// break after it makes no difference (CSS Text 3 section 8.2).
		return a.punctW, false
	case a.punctKind&hangClosing != 0 && hp&HangLast != 0 && last:
		return a.punctW, true
	}
	return 0, false
}

// lastTextAtom returns the index of the last text atom with content, or -1.
func lastTextAtom(atoms []atom) int {
	for k := len(atoms) - 1; k >= 0; k-- {
		if atoms[k].kind == aText && atoms[k].e > atoms[k].s && !atoms[k].allSpace {
			return k
		}
	}
	return -1
}
