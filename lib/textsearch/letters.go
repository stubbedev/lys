package textsearch

import (
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// isLetter reports whether the tokenizer takes r for a part of a word.
func isLetter(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Co, r)
}

// accents are the marks after a letter that the tokenizer drops. It takes any
// other for the end of the word.
var accents = unicode.RangeTable{R16: []unicode.Range16{
	{Lo: 0x0300, Hi: 0x0304, Stride: 1},
	{Lo: 0x0306, Hi: 0x030c, Stride: 1},
	{Lo: 0x030f, Hi: 0x0311, Stride: 2},
	{Lo: 0x031b, Hi: 0x0323, Stride: 8},
	{Lo: 0x0324, Hi: 0x0328, Stride: 1},
	{Lo: 0x032d, Hi: 0x032e, Stride: 1},
	{Lo: 0x0330, Hi: 0x0331, Stride: 1},
}}

func isAccent(r rune) bool { return r >= utf8.RuneSelf && unicode.Is(&accents, r) }

// plain is r in small letters, and without its accents where the tokenizer
// drops those: on the letters from a to z.
func plain(r rune) rune {
	if r < utf8.RuneSelf {
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	r = unicode.ToLower(r)
	var letter [utf8.UTFMax]byte
	var apart [4 * utf8.UTFMax]byte
	if base := norm.NFD.Append(apart[:0], letter[:utf8.EncodeRune(letter[:], r)]...)[0]; 'a' <= base && base <= 'z' {
		return rune(base)
	}
	return r
}
