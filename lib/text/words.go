// Package text segments text into words for word-wise editing, as
// lys-ui's Entry and TextArea do: ctrl+arrow motion, ctrl+backspace and
// ctrl+delete deletion, double-click selection, and the typing-run
// coalescing in the undo history.
//
// Word segmentation is a rune-class rule, not UAX #29. A word is a
// maximal run of word runes — letters, digits, and underscore
// (IsWordRune) — and every other run (whitespace, punctuation) is a gap
// the word keys step over. The existing segmenters were checked first
// and rejected on that pinned rule: rivo/uniseg and
// go-text/typesetting's segmenter.WordIterator both implement UAX #29
// word boundaries, whose rules glue mid-word punctuation to the word
// (can't, 3.14) and cut punctuation runs into segments of their own,
// so a word-left across "server.hostname.example" would park on the
// dots instead of skipping them. The class rule keeps the caret on
// real words, keeps double-click selection and word motion on one
// definition of a word, and matches the undo history's typing-run
// breaks, which already used it.
//
// Since stubbedev/lys-ui#57 the unit under the class rule is the grapheme
// cluster, not the rune: uniseg's UAX #29 cluster segmentation (grapheme.go) splits
// rs into clusters, each cluster classified by its first rune, and
// words are maximal runs of same-class clusters. A combining mark, a
// skin-tone modifier, or a ZWJ continuation therefore extends the word
// it follows instead of reading as a boundary — "cafe\u0301" steps,
// deletes, and double-clicks as one unit. The exported functions still
// take and return rune indexes, so call sites are unchanged; clusters
// refine the unit under the same signatures.
package text

import "unicode"

// IsWordRune reports whether r counts as a word character: a letter, a
// digit, or an underscore. It is the single word-class rule behind
// word motion, word deletion, double-click selection, and typing-run
// coalescing. The class applies to a whole grapheme cluster through
// its first rune; the continuation runes of a cluster never carry a
// class of their own.
func IsWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// WordStart returns the column word-left motion lands on: the start of
// the word at or before at, stepping back over any gap (whitespace,
// punctuation) in between. Clusters are atomic: at snaps to its
// cluster first, and the walk steps cluster-wise, segmenting only the
// clusters it crosses. at is clamped into [0, len(rs)]; the slice start
// is returned unchanged, so a caret at 0 stays put.
func WordStart(rs []rune, at int) int {
	c := clusters{rs: rs}
	return c.wordStart(at)
}

// WordEnd returns the column word-right motion lands on: the end of
// the word at or after at, stepping over any gap in between. Clusters
// are atomic: at snaps to its cluster first, and the walk steps
// cluster-wise, segmenting only the clusters it crosses. at is clamped
// into [0, len(rs)]; the slice end is returned unchanged, so a caret at
// the end stays put.
func WordEnd(rs []rune, at int) int {
	c := clusters{rs: rs}
	return c.wordEnd(at)
}

// WordRun returns the span of the same-class run containing at: a
// word's [start, end) when at sits on a word cluster, the punctuation
// or whitespace run otherwise. Runs are cluster runs — a mark or
// modifier never splits one — and at is clamped into the slice; the
// empty slice yields (0, 0). Double-click selection uses this, so what
// it grabs is exactly what the ctrl+arrows steps land on.
func WordRun(rs []rune, at int) (start, end int) {
	c := clusters{rs: rs}
	return c.wordRun(at)
}

// wordStart is WordStart over c.rs.
func (c *clusters) wordStart(at int) int {
	return c.backOver(c.backOver(c.snap(at), false), true)
}

// wordEnd is WordEnd over c.rs.
func (c *clusters) wordEnd(at int) int {
	return c.forwardOver(c.forwardOver(c.snap(at), false), true)
}

// wordRun is WordRun over c.rs.
func (c *clusters) wordRun(at int) (start, end int) {
	if len(c.rs) == 0 {
		return 0, 0
	}
	start, end = c.run(at)
	word := IsWordRune(c.rs[start])
	return c.backOver(start, word), c.forwardOver(end, word)
}

// backOver steps boundary b back over the clusters before it while
// their class, read off each cluster's first rune so marks and
// modifiers inherit their base's, is word.
func (c *clusters) backOver(b int, word bool) int {
	for b > 0 {
		p := c.prev(b)
		if IsWordRune(c.rs[p]) != word {
			break
		}
		b = p
	}
	return b
}

// forwardOver steps boundary b forward over the clusters from it while
// their class is word, backOver's mirror.
func (c *clusters) forwardOver(b int, word bool) int {
	for b < len(c.rs) && IsWordRune(c.rs[b]) == word {
		b = c.next(b)
	}
	return b
}
