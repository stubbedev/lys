package confined

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// maxXText bounds the text an X bitmap or pixmap may be.
const maxXText = 64 << 20

// isXBM reports the head of an X bitmap: a #define of its width.
func isXBM(head []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(head, " \t\r\n"), []byte("#define")) && bytes.Contains(head[:min(len(head), 256)], []byte("_width"))
}

// isXPM reports the head of an X pixmap: its comment, or version 2's
// first line.
func isXPM(head []byte) bool {
	return bytes.HasPrefix(head, []byte("/* XPM */")) || bytes.HasPrefix(head, []byte("! XPM2"))
}

var (
	xbmDefine = regexp.MustCompile(`#define\s+\S*_(width|height)\s+(\d+)`)
	xbmBits   = regexp.MustCompile(`(?s)_bits\s*\[\s*\]\s*=\s*\{(.*?)\}`)
)

// decodeXBM decodes an X bitmap: its width and height defines, then its
// bits array of bytes (X11) or shorts (X10), each row padded to whole
// bytes or shorts, the lowest bit leftmost; a set bit black, a clear one
// white.
func decodeXBM(data []byte, maxPixels int) (image.Image, error) {
	if len(data) > maxXText {
		return nil, fmt.Errorf("%w: a bitmap of %d bytes", ErrTooLarge, len(data))
	}
	w, h := -1, -1
	for _, m := range xbmDefine.FindAllSubmatch(data, -1) {
		n, err := strconv.Atoi(string(m[2]))
		if err != nil {
			return nil, fmt.Errorf("%w: the size %q", ErrDamaged, m[2])
		}
		if string(m[1]) == "width" && w < 0 {
			w = n
		} else if string(m[1]) == "height" && h < 0 {
			h = n
		}
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	body := xbmBits.FindSubmatch(data)
	if body == nil {
		return nil, fmt.Errorf("%w: no bits", ErrDamaged)
	}
	unit := 8
	if bytes.Contains(data[:bytes.Index(data, body[0])], []byte("short")) {
		unit = 16
	}
	var values []uint64
	for _, f := range strings.FieldsFunc(string(body[1]), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
		v, err := strconv.ParseUint(f, 0, unit)
		if err != nil {
			return nil, fmt.Errorf("%w: the value %q", ErrDamaged, f)
		}
		values = append(values, v)
	}
	perRow := (w + unit - 1) / unit
	if len(values) < perRow*h {
		return nil, fmt.Errorf("%w: %d values for %d rows of %d", ErrDamaged, len(values), h, perRow)
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := byte(255)
			if values[y*perRow+x/unit]>>(x%unit)&1 == 1 {
				v = 0
			}
			img.Pix[y*w+x] = v
		}
	}
	return img, nil
}

// xpmStrings are an X pixmap's strings: version 3's C strings, or
// version 2's lines after its first.
func xpmStrings(data []byte) ([]string, error) {
	if bytes.HasPrefix(data, []byte("! XPM2")) {
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		return lines[1:], nil
	}
	var out []string
	s := string(data)
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("%w: a comment of no end", ErrDamaged)
			}
			i += end + 3
		case s[i] == '"':
			end := strings.IndexByte(s[i+1:], '"')
			if end < 0 {
				return nil, fmt.Errorf("%w: a string of no end", ErrDamaged)
			}
			out = append(out, s[i+1:i+1+end])
			i += end + 1
		}
	}
	return out, nil
}

// decodeXPM decodes an X pixmap: its values (width, height, colours,
// characters a pixel), each colour's characters and keys (its colour
// key c, else g, g4 or m: a #hex colour of any digits a channel, an X
// colour name, or None, transparent), then its rows.
func decodeXPM(data []byte, maxPixels int) (image.Image, error) {
	if len(data) > maxXText {
		return nil, fmt.Errorf("%w: a pixmap of %d bytes", ErrTooLarge, len(data))
	}
	lines, err := xpmStrings(data)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: no values", ErrDamaged)
	}
	f := strings.Fields(lines[0])
	if len(f) < 4 {
		return nil, fmt.Errorf("%w: the values %q", ErrDamaged, lines[0])
	}
	var v [4]int
	for i := range v {
		if v[i], err = strconv.Atoi(f[i]); err != nil {
			return nil, fmt.Errorf("%w: the values %q", ErrDamaged, lines[0])
		}
	}
	w, h, colours, cpp := v[0], v[1], v[2], v[3]
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	if cpp < 1 || cpp > 8 || colours < 1 || len(lines) < 1+colours+h {
		return nil, fmt.Errorf("%w: %d colours of %d characters for %d rows in %d strings", ErrDamaged, colours, cpp, h, len(lines))
	}
	table := make(map[string]color.NRGBA, colours)
	for _, l := range lines[1 : 1+colours] {
		if len(l) < cpp {
			return nil, fmt.Errorf("%w: the colour %q", ErrDamaged, l)
		}
		c, err := xpmColour(l[cpp:])
		if err != nil {
			return nil, err
		}
		table[l[:cpp]] = c
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y, row := range lines[1+colours : 1+colours+h] {
		if len(row) < w*cpp {
			return nil, fmt.Errorf("%w: row %d of %d characters", ErrDamaged, y, len(row))
		}
		for x := range w {
			c, ok := table[row[x*cpp:(x+1)*cpp]]
			if !ok {
				return nil, fmt.Errorf("%w: row %d has the colour %q it does not define", ErrDamaged, y, row[x*cpp:(x+1)*cpp])
			}
			copy(img.Pix[y*img.Stride+4*x:], []byte{c.R, c.G, c.B, c.A})
		}
	}
	return img, nil
}

// xpmColour is a colour definition's colour: of its keys and values,
// the c key's, else the g, g4 or m key's.
func xpmColour(def string) (color.NRGBA, error) {
	keys := map[string]bool{"c": true, "g": true, "g4": true, "m": true, "s": true}
	f := strings.Fields(def)
	values := map[string]string{}
	for i := 0; i < len(f); {
		if !keys[f[i]] {
			return color.NRGBA{}, fmt.Errorf("%w: the colour definition %q", ErrDamaged, def)
		}
		j := i + 1
		for j < len(f) && !keys[f[j]] {
			j++
		}
		values[f[i]] = strings.Join(f[i+1:j], "")
		i = j
	}
	for _, k := range []string{"c", "g", "g4", "m"} {
		if v, ok := values[k]; ok {
			return xpmValue(v)
		}
	}
	return color.NRGBA{}, fmt.Errorf("%w: the colour definition %q of no colour", ErrDamaged, def)
}

// x11Names are the X colour names by name.
var x11Names = sync.OnceValue(func() map[string]string {
	f := strings.Fields(x11Colours)
	out := make(map[string]string, len(f)/2)
	for i := 0; i+1 < len(f); i += 2 {
		out[f[i]] = f[i+1]
	}
	return out
})

// xpmValue is a colour value: None, #hex of one to four digits a
// channel, or an X colour name (case and spaces ignored).
func xpmValue(v string) (color.NRGBA, error) {
	name := strings.ToLower(v)
	if name == "none" {
		return color.NRGBA{}, nil
	}
	hex, ok := strings.CutPrefix(name, "#")
	if !ok {
		if hex, ok = x11Names()[name]; !ok {
			return color.NRGBA{}, fmt.Errorf("%w: the colour %q", ErrDamaged, v)
		}
	}
	if len(hex)%3 != 0 || len(hex) == 0 || len(hex) > 12 {
		return color.NRGBA{}, fmt.Errorf("%w: the colour %q", ErrDamaged, v)
	}
	n := len(hex) / 3
	var c [3]uint8
	for k := range c {
		x, err := strconv.ParseUint(hex[k*n:(k+1)*n], 16, 16)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("%w: the colour %q", ErrDamaged, v)
		}
		c[k] = uint8(x * 255 / (1<<(4*n) - 1)) //nolint:gosec // scaled to a byte
	}
	return color.NRGBA{c[0], c[1], c[2], 255}, nil
}
