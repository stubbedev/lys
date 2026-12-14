package colorformat

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/config"
)

// Parsed is a color read from text: the color, the form it was written
// in, and whether it lies inside sRGB (an oklch() one may not, and is
// clipped).
type Parsed struct {
	Color   RGB
	Form    config.ColorFormat
	InGamut bool
}

// maxChannels is the most components a functional form takes.
const maxChannels = 3

// Parse reads "#rgb", "#rrggbb", "rgb(r, g, b)" with channels 0 to 255,
// or "oklch(L C H)" with L a fraction or a percentage, case aside;
// false for anything else. Text that starts as none of them allocates
// nothing.
func Parse(text string) (Parsed, bool) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "#") {
		return parseHex(text)
	}
	if args, ok := functional(text, "rgb"); ok {
		return parseRGB(args)
	}
	if args, ok := functional(text, "oklch"); ok {
		return parseOKLCH(args)
	}
	return Parsed{}, false
}

func parseHex(text string) (Parsed, bool) {
	if n := len(text) - 1; n != 3 && n != 6 {
		return Parsed{}, false
	}
	c, ok := render.ParseStraightHex(text)
	if !ok {
		return Parsed{}, false
	}
	return Parsed{Color: RGB{c.R, c.G, c.B}, Form: config.ColorFormatHex, InGamut: true}, true
}

func parseRGB(args string) (Parsed, bool) {
	var ch [maxChannels]uint8
	n, ok := components(args, func(i int, word string) bool {
		v, err := strconv.ParseUint(word, 10, 8)
		ch[i] = uint8(v)
		return err == nil
	})
	if !ok || n != maxChannels {
		return Parsed{}, false
	}
	return Parsed{Color: RGB{ch[0], ch[1], ch[2]}, Form: config.ColorFormatRGB, InGamut: true}, true
}

// maxLightnessPercent is oklch()'s lightness as a percentage at most.
const maxLightnessPercent = 100

func parseOKLCH(args string) (Parsed, bool) {
	var v [maxChannels]float64
	n, ok := components(args, func(i int, word string) bool {
		pct := false
		if i == 0 {
			word, pct = strings.CutSuffix(word, "%")
		}
		if i == 2 {
			word = strings.TrimSuffix(word, "deg")
		}
		f, err := strconv.ParseFloat(word, 64)
		if err != nil {
			return false
		}
		if pct {
			f /= maxLightnessPercent
		}
		v[i] = f
		return true
	})
	if !ok || n != maxChannels || v[0] < 0 || v[0] > 1 || v[1] < 0 {
		return Parsed{}, false
	}
	c, inside := FromOKLCH(v[0], v[1], v[2])
	return Parsed{Color: c, Form: config.ColorFormatOKLCH, InGamut: inside}, true
}

// functional is what name(…) holds, case aside, false when text is not
// that call.
func functional(text, name string) (string, bool) {
	if len(text) < len(name)+2 || !strings.EqualFold(text[:len(name)], name) {
		return "", false
	}
	rest := strings.TrimSpace(text[len(name):])
	if !strings.HasPrefix(rest, "(") || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	return rest[1 : len(rest)-1], true
}

// components hands each of args' words, split at spaces and commas, to
// take with its index, and counts them; false once take refuses one or
// there are more than maxChannels.
func components(args string, take func(i int, word string) bool) (int, bool) {
	n := 0
	for word := range strings.FieldsFuncSeq(args, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }) {
		if n == maxChannels || !take(n, word) {
			return n, false
		}
		n++
	}
	return n, true
}
