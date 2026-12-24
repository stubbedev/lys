// Package hexcolor reads and writes CSS hex colors: #rgb, #rgba, #rrggbb
// and #rrggbbaa in straight alpha, a short form doubling each digit.
package hexcolor

import (
	"encoding/hex"
	"strings"
)

// RGBA is a color as its red, green, blue and alpha bytes.
type RGBA [4]uint8

const opaque = 0xff

// RGB is an opaque color.
func RGB(r, g, b uint8) RGBA { return RGBA{r, g, b, opaque} }

// Parse reads a color written in hexadecimal after a #; ok is false for
// any other text.
func Parse(s string) (RGBA, bool) {
	digits, ok := strings.CutPrefix(s, "#")
	if !ok || len(digits) > 2*len(RGBA{}) {
		return RGBA{}, false
	}
	var long [2 * len(RGBA{})]byte
	n := copy(long[:], digits)
	if n == 3 || n == 4 {
		for i := range n {
			long[2*i], long[2*i+1] = digits[i], digits[i]
		}
		n *= 2
	}
	if n != 6 && n != 8 {
		return RGBA{}, false
	}
	color := RGBA{3: opaque}
	if _, err := hex.Decode(color[:], long[:n]); err != nil {
		return RGBA{}, false
	}
	return color, true
}

func (c RGBA) String() string {
	channels := c[:]
	if c[3] == opaque {
		channels = c[:3]
	}
	text := make([]byte, 1, 1+2*len(c))
	text[0] = '#'
	return string(hex.AppendEncode(text, channels))
}
