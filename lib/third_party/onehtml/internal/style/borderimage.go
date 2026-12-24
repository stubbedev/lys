package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// borderImageValue computes border-image-slice, -width or -outset: one to four
// numbers, or what else item takes (Backgrounds 3, sections 6.2 to 6.4).
func (s *Style) borderImageValue(v value, cs [][2]int, item handler) (string, bool) {
	if len(cs) < 1 || len(cs) > 4 {
		return "", false
	}
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		side := pieceValue(v, c[0], c[1])
		text, ok := s.nonNegativeNumber(side)
		if !ok {
			text, ok = s.lengthValue(side, item)
		}
		if !ok {
			return "", false
		}
		out = append(out, text)
	}
	return strings.Join(out, " "), true
}

// borderImageSlice computes [<number [0,inf]> | <percentage [0,inf]>]{1,4} &&
// fill?.
func (s *Style) borderImageSlice(v value) (string, bool) {
	cs := components(v)
	isFill := func(i int) bool {
		return v.t.Kind(cs[i][0]) == css.Ident && v.t.ValueEquals(cs[i][0], "fill")
	}
	fill := ""
	if len(cs) > 1 {
		switch last := len(cs) - 1; {
		case isFill(0):
			fill, cs = " fill", cs[1:]
		case isFill(last):
			fill, cs = " fill", cs[:last]
		}
	}
	text, ok := s.borderImageValue(v, cs, handler{flags: fNonNeg})
	if !ok || strings.Contains(text, "px") {
		return "", false
	}
	return text + fill, true
}

// borderImageRepeat computes [stretch | repeat | round | space]{1,2}.
func borderImageRepeat(v value) (string, bool) {
	cs := components(v)
	if len(cs) < 1 || len(cs) > 2 {
		return "", false
	}
	var out [2]string
	for i, c := range cs {
		text, ok := keywordValue(pieceValue(v, c[0], c[1]), "stretch repeat round space")
		if !ok {
			return "", false
		}
		out[i] = text
	}
	if len(cs) == 1 || out[0] == out[1] {
		return out[0], true
	}
	return out[0] + " " + out[1], true
}

// expandBorderImage expands <source> || <slice> [/ <width> | / <width>? /
// <outset>]? || <repeat> (Backgrounds 3, section 6.7).
func expandBorderImage(p Prop, v value) ([]longval, bool) {
	ls := p.Longhands()
	source, slice, width, outset, repeat := ls[0], ls[1], ls[2], ls[3], ls[4]
	cs := components(v)
	got := map[Prop]value{}
	at := 0
	// take gives a longhand the longest run of components it accepts, up to
	// the four sides and fill.
	take := func(l Prop) bool {
		if _, dup := got[l]; dup {
			return false
		}
		most := 5
		if l == source {
			if !imageLike(v.t, cs[at][0]) {
				return false
			}
			most = 1
		}
		for n := min(most, len(cs)-at); n > 0; n-- {
			if run := pieceValue(v, cs[at][0], cs[at+n-1][1]); accepts(l, run) {
				got[l] = run
				at += n
				return true
			}
		}
		return false
	}
	slash := func() bool {
		if at >= len(cs) || !v.t.IsDelim(cs[at][0], '/') {
			return false
		}
		at++
		return true
	}
	for at < len(cs) {
		switch {
		case take(source) || take(repeat):
		case take(slice):
			if !slash() {
				continue
			}
			wide := take(width)
			if slash() {
				wide = take(outset)
			}
			if !wide {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	out := make([]longval, 0, len(ls))
	for _, l := range ls {
		if run, ok := got[l]; ok {
			out = append(out, longval{l, run})
		} else {
			out = append(out, initialLong(l))
		}
	}
	return out, true
}
