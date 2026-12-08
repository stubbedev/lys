package confined

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// toneKey is the middle grey a picture's log-average luminance is
// scaled to.
const toneKey = 0.18

// floatPicture is a picture of linear light: red, green and blue for
// every pixel, row by row, and its alpha where it has one.
type floatPicture struct {
	w, h  int
	rgb   []float32
	alpha []float32
}

// luminance is a linear colour's (Rec. 709) luminance.
func luminance(r, g, b float32) float64 {
	return float64(0.2126*float64(r)) + float64(0.7152*float64(g)) + float64(0.0722*float64(b))
}

// finite is v where it is a number and not negative, else 0.
func finite(v float32) float32 {
	if !(v >= 0) || math.IsInf(float64(v), 0) {
		return 0
	}
	return v
}

// toneMapped is p's light, past what a screen shows, brought within it:
// scaled so its log-average luminance is middle grey, compressed as
// L/(1+L) does (Reinhard's global operator), then encoded as sRGB.
func (p floatPicture) toneMapped() *image.NRGBA {
	n := p.w * p.h
	sum := 0.0
	for i := range n {
		sum += gomath.Log(1e-4 + luminance(finite(p.rgb[3*i]), finite(p.rgb[3*i+1]), finite(p.rgb[3*i+2])))
	}
	scale := toneKey / gomath.Exp(sum/float64(max(n, 1)))
	img := image.NewNRGBA(image.Rect(0, 0, p.w, p.h))
	for i := range n {
		r, g, b := finite(p.rgb[3*i]), finite(p.rgb[3*i+1]), finite(p.rgb[3*i+2])
		l := float64(luminance(r, g, b) * scale)
		k := scale / (1 + l)
		a := uint8(255)
		if p.alpha != nil {
			a = coverageOf(float64(p.alpha[i]))
		}
		img.Pix[4*i] = linearToSRGB(float64(float64(r) * k))
		img.Pix[4*i+1] = linearToSRGB(float64(float64(g) * k))
		img.Pix[4*i+2] = linearToSRGB(float64(float64(b) * k))
		img.Pix[4*i+3] = a
	}
	return img
}

// coverageOf is an alpha of 0..1 as a byte.
func coverageOf(f float64) uint8 {
	switch {
	case !(f > 0):
		return 0
	case f >= 1:
		return 255
	}
	return uint8(math.Round(float64(f * 255)))
}

// isRadiance reports the head of a Radiance picture (.hdr, .pic).
func isRadiance(head []byte) bool {
	return bytes.HasPrefix(head, []byte("#?RADIANCE")) || bytes.HasPrefix(head, []byte("#?RGBE"))
}

// decodeRadiance decodes a Radiance picture of 32-bit RGBE pixels: its
// header lines to a blank one (the format must be 32-bit_rle_rgbe), its
// size (-Y h +X w, or +Y for rows bottom first), then its rows, each
// run-length encoded per channel (2 2 w) or flat, tone mapped.
func decodeRadiance(data []byte, maxPixels int) (image.Image, error) {
	r := bufio.NewReader(bytes.NewReader(data))
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("%w: a header with no end", ErrDamaged)
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if f, ok := strings.CutPrefix(line, "FORMAT="); ok && f != "32-bit_rle_rgbe" {
			return nil, fmt.Errorf("%w: the format %s", ErrDamaged, f)
		}
	}
	size, err := r.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("%w: no size line", ErrDamaged)
	}
	f := strings.Fields(size)
	if len(f) != 4 || (f[0] != "-Y" && f[0] != "+Y") || f[2] != "+X" {
		return nil, fmt.Errorf("%w: the size %q", ErrDamaged, strings.TrimSpace(size))
	}
	h, errH := strconv.Atoi(f[1])
	w, errW := strconv.Atoi(f[3])
	if errH != nil || errW != nil {
		return nil, fmt.Errorf("%w: the size %q", ErrDamaged, strings.TrimSpace(size))
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	p := floatPicture{w: w, h: h, rgb: make([]float32, 3*w*h)}
	row := make([]byte, 4*w)
	for y := range h {
		if err := radianceRow(r, row, w); err != nil {
			return nil, fmt.Errorf("row %d: %w", y, err)
		}
		dst := y
		if f[0] == "+Y" {
			dst = h - 1 - y
		}
		for x := range w {
			m := row[4*x:]
			if m[3] == 0 {
				continue
			}
			scale := float32(gomath.Pow(2, float64(int(m[3])-136)))
			for c := range 3 {
				p.rgb[3*(dst*w+x)+c] = float32(float32(m[c]) * scale)
			}
		}
	}
	return p.toneMapped(), nil
}

// radianceRow reads a row of w RGBE pixels into row: per channel
// run-length encoded where it begins 2 2 and its width (a count past
// 128 repeats the next byte that many less 128 times, else that many
// bytes follow), else flat.
func radianceRow(r *bufio.Reader, row []byte, w int) error {
	head, err := r.Peek(4)
	if err != nil {
		return fmt.Errorf("%w: a row cut short", ErrDamaged)
	}
	if w < 8 || w > 0x7fff || head[0] != 2 || head[1] != 2 || int(head[2])<<8|int(head[3]) != w {
		if _, err := io.ReadFull(r, row); err != nil {
			return fmt.Errorf("%w: a flat row cut short", ErrDamaged)
		}
		return nil
	}
	if _, err := r.Discard(4); err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	for c := range 4 {
		for x := 0; x < w; {
			n, err := r.ReadByte()
			if err != nil {
				return fmt.Errorf("%w: a run cut short", ErrDamaged)
			}
			if n > 128 {
				run := int(n) - 128
				v, err := r.ReadByte()
				if err != nil || x+run > w {
					return fmt.Errorf("%w: a run past its row", ErrDamaged)
				}
				for range run {
					row[4*x+c] = v
					x++
				}
				continue
			}
			if n == 0 || x+int(n) > w {
				return fmt.Errorf("%w: a literal of %d past its row", ErrDamaged, n)
			}
			for range int(n) {
				v, err := r.ReadByte()
				if err != nil {
					return fmt.Errorf("%w: a literal cut short", ErrDamaged)
				}
				row[4*x+c] = v
				x++
			}
		}
	}
	return nil
}
