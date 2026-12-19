package onerender

import "unicode/utf8"

// keepsIdeographs reports whether the word-break value keeps ideographic
// letters together: keep-all, and auto-phrase between its phrase boundaries.
// When a phrase does not fit a line, both give way to the ordinary breaks
// (CSS Text 3 section 5.2, CSS Text 4 section 5.2).
func keepsIdeographs(w WordBreak) bool {
	return w == WordBreakKeepAll || w == WordBreakAutoPhrase
}

func isHiragana(r rune) bool { return r >= 0x3041 && r <= 0x309F }

func isKatakana(r rune) bool {
	return r >= 0x30A1 && r <= 0x30FF || r >= 0x31F0 && r <= 0x31FF || r >= 0xFF66 && r <= 0xFF9D
}

func isHan(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF || r >= 0x3400 && r <= 0x4DBF || r >= 0xF900 && r <= 0xFAFF || r >= 0x20000 && r <= 0x3FFFF || r == 0x3005
}

// phraseBoundary reports whether a phrase starts between prev and next. The
// choice of phrases is up to the user agent (CSS Text 4 section 5.2); this one
// follows how Japanese is built from phrases: a content word (ideographs or
// katakana) opens a phrase and the hiragana after it, the particles and
// endings, stay with it, so a phrase starts where a content word follows
// hiragana. There is no dictionary or model behind it.
func phraseBoundary(prev, next rune) bool {
	if !isHiragana(prev) {
		return false
	}
	return (isHan(next) && next != 0x3005) || isKatakana(next) && next != 0x30FC && next != 0x30FD && next != 0x30FE
}

// addPhraseBreaks opens the break opportunities at the phrase boundaries of
// ps[s:e] in brk.
func addPhraseBreaks(ps []byte, s, e int, brk []uint8) {
	var prev rune
	if s > 0 {
		// The text before, in another element, still counts.
		prev, _ = utf8.DecodeLastRune(ps[:s])
	}
	for o := s; o < e; {
		r, n := utf8.DecodeRune(ps[o:e])
		if o > 0 && o < len(brk) && phraseBoundary(prev, r) {
			brk[o] |= 1
		}
		prev = r
		o += n
	}
}
