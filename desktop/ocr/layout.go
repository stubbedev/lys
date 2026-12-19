package ocr

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/dochelper"
)

const (
	wordSpace     = 0.45
	propRunSpaces = 3
)

type token struct {
	text   string
	spaces int
}

func layout(ds []decoded, lns []line) dochelper.Text {
	minPen := math.Inf(1)
	for _, d := range ds {
		if d.gs.mono {
			minPen = math.Min(minPen, d.glyphs[0].penX)
		}
	}
	t := dochelper.Text{Lines: make([]dochelper.Line, len(ds))}
	for i, d := range ds {
		w := lineWriter{y0: float64(lns[i].box.Min.Y), y1: float64(lns[i].box.Max.Y)}
		if first := d.glyphs[0].penX; d.gs.mono {
			n := int(math.Round((first - minPen) / d.gs.space))
			w.put(strings.Repeat(" ", n), first-float64(float64(n)*d.gs.space), first)
		}
		ts := disambiguate(tokens(d))
		for j, tk := range ts {
			g := d.glyphs[j]
			if tk.spaces > 0 {
				prev := d.glyphs[j-1]
				w.put(strings.Repeat(" ", tk.spaces), prev.penX+prev.g.adv, g.penX)
			}
			end := g.penX + g.g.adv
			if j+1 < len(ts) && ts[j+1].spaces == 0 {
				end = max(d.glyphs[j+1].penX, g.penX)
			}
			w.put(tk.text, g.penX, end)
		}
		t.Lines[i].Chars = w.chars
	}
	return t
}

// lineWriter lays a line's characters out between y0 and y1.
type lineWriter struct {
	y0, y1 float64
	chars  []dochelper.Char
}

// put lays s out across x0 to x1, its runes sharing the width alike.
func (w *lineWriter) put(s string, x0, x1 float64) {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return
	}
	each := (x1 - x0) / float64(n)
	k := 0
	for _, r := range s {
		left := x0 + float64(float64(k)*each)
		w.chars = append(w.chars, dochelper.Char{Rune: r, Box: dochelper.Box{X0: left, Y0: w.y0, X1: left + each, Y1: w.y1}})
		k++
	}
}

func tokens(d decoded) []token {
	out := make([]token, len(d.glyphs))
	for j, g := range d.glyphs {
		out[j].text = g.g.text
		if j == 0 {
			continue
		}
		prev := d.glyphs[j-1]
		gap := g.penX - (prev.penX + prev.g.adv)
		if gap <= wordSpace*d.gs.space {
			continue
		}
		n := max(1, int(math.Round(gap/d.gs.space)))
		if !d.gs.mono && n < propRunSpaces {
			n = 1
		}
		out[j].spaces = n
	}
	return out
}

func disambiguate(ts []token) []token {
	for j := range ts {
		before, after := neighbour(ts, j, -1), neighbour(ts, j, 1)
		switch ts[j].text {
		case "I", "|":
			if unicode.IsLower(before) {
				ts[j].text = "l"
			}
		case "O", "o":
			if (unicode.IsDigit(before) || unicode.IsDigit(after)) && !unicode.IsLetter(before) && !unicode.IsLetter(after) {
				ts[j].text = "0"
			}
		}
	}
	return ts
}

func neighbour(ts []token, j, dir int) rune {
	if dir < 0 {
		if j == 0 || ts[j].spaces > 0 {
			return utf8.RuneError
		}
		r, _ := utf8.DecodeLastRuneInString(ts[j-1].text)
		return r
	}
	if j+1 >= len(ts) || ts[j+1].spaces > 0 {
		return utf8.RuneError
	}
	r, _ := utf8.DecodeRuneInString(ts[j+1].text)
	return r
}
