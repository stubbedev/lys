package onerender

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// BaseDirection is the paragraph direction handed to [AnalyzeBidi].
type BaseDirection uint8

// The base directions.
const (
	// BaseDirectionAuto takes the first strong character (UAX #9 rules P2 and
	// P3), left to right when there is none.
	BaseDirectionAuto BaseDirection = iota
	BaseDirectionLTR
	BaseDirectionRTL
)

// BidiAnalysis is the result of [AnalyzeBidi].
type BidiAnalysis struct {
	// ParagraphLevel is the embedding level of the first paragraph.
	ParagraphLevel int
	// Levels holds one resolved level per code point after rule L1 (trailing
	// white space and isolate controls, and white space before a separator,
	// take the paragraph level). A character that rule X9 removes has the
	// level -1.
	Levels []int
	// Order lists the code point indices of the characters shown, left to
	// right, after rule L2; removed characters are left out.
	Order []int
}

// AnalyzeBidi runs the Unicode Bidirectional Algorithm (UAX #9, Unicode
// 17.0.0) over text shown as one line. It is the algorithm text layout uses
// to order runs, exposed for hosts that need levels themselves.
func AnalyzeBidi(text []rune, dir BaseDirection) BidiAnalysis {
	s, offs := runesToString(text)
	d := onefont.DirectionAuto
	switch dir {
	case BaseDirectionLTR:
		d = onefont.DirectionLTR
	case BaseDirectionRTL:
		d = onefont.DirectionRTL
	}
	var b onefont.Bidi
	b.Resolve(s, d)
	out := BidiAnalysis{ParagraphLevel: int(b.ParagraphLevel()), Levels: make([]int, 0, len(text))}
	for _, l := range b.Levels() {
		if l == onefont.BidiRemoved {
			out.Levels = append(out.Levels, -1)
		} else {
			out.Levels = append(out.Levels, int(l))
		}
	}
	idx := make(map[int]int, len(offs))
	for i, o := range offs {
		idx[o] = i
	}
	for _, o := range b.VisualOrder(nil, 0, len(s)) {
		out.Order = append(out.Order, idx[o])
	}
	return out
}

// LineBreakOpportunities returns the positions, as code point indices, where
// a line may or must end (UAX #14, Unicode 17.0.0, default rules without
// tailoring). Thai, Lao, Khmer and Burmese runs are not split into words:
// the dictionary breaking that page layout adds is not part of the default
// rules. Position i is the boundary before code point i; the end of the
// text is always one and the start never is.
func LineBreakOpportunities(text []rune) []int {
	s, offs := runesToString(text)
	idx := make(map[int]int, len(offs)+1)
	for i, o := range offs {
		idx[o] = i
	}
	idx[len(s)] = len(text)
	var out []int
	seg := onefont.Segmenter{NoDictionary: true}
	for _, b := range seg.AppendLineBreaks(nil, s) {
		out = append(out, idx[b.Pos])
	}
	return out
}

// runesToString encodes text and returns the byte offset of every rune. A
// value that is not a code point encodes as U+FFFD.
func runesToString(text []rune) (string, []int) {
	buf := make([]byte, 0, len(text)*2)
	offs := make([]int, len(text))
	for i, r := range text {
		offs[i] = len(buf)
		if !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		buf = utf8.AppendRune(buf, r)
	}
	return string(buf), offs
}
