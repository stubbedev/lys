package onerender

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/symbolfont"
)

// symbolText draws text set in a symbol font (Symbol, Wingdings, Webdings),
// whose characters are pictures at codes of their own, as the Unicode
// characters they look like where no face of it has them. The zero value
// changes nothing.
type symbolText struct {
	font  symbolfont.Font
	faces []chainEntry // the faces the family is drawn with
	// letters reports whether no family before it draws the letters its
	// pictures are typed with.
	letters bool
}

// symbolTextOf is the symbol text of a style that names family, drawn with
// faces and first of the style's families with any or not: none for another
// family or for a font the page brings.
func symbolTextOf(family string, faces []chainEntry, first bool) symbolText {
	font, ok := symbolfont.Named(family)
	if !ok || len(faces) > 0 && faces[0].ff.webFont {
		return symbolText{}
	}
	return symbolText{font: font, faces: faces, letters: first}
}

// drawn is s as it is drawn, with the offset in s each byte of it comes from,
// and s itself with none where nothing changes.
func (t symbolText) drawn(s string) (string, []int32) {
	if t.font == nil || !strings.ContainsFunc(s, func(r rune) bool { _, ok := t.private(r); return ok }) {
		return s, nil
	}
	out := make([]byte, 0, 4*len(s))
	at := make([]int32, 0, cap(out))
	for i, r := range s {
		private, ok := t.private(r)
		if ok && slices.ContainsFunc(t.faces, func(e chainEntry) bool { return e.font.GlyphIndex(private) != 0 }) {
			out = utf8.AppendRune(out, private)
		} else if ok {
			out = t.font.AppendUnicode(out, r)
		} else {
			out = utf8.AppendRune(out, r)
		}
		for len(at) < len(out) {
			at = append(at, int32(i))
		}
	}
	return string(out), at
}

// private is the private use character of the picture r is drawn as, false
// where r is a character like any other.
func (t symbolText) private(r rune) (rune, bool) {
	private, ok := t.font.Private(r)
	return private, ok && (t.letters || r == private)
}
