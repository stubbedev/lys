package confined

import (
	"encoding/binary"
	"fmt"
	"image"
)

// pvrtcFormat is PVRTC of two or four bits a pixel.
//
// PVRTC (version 1), at two or four bits a pixel: 64-bit words, each a
// block of 8 x 4 or 4 x 4 pixels, laid out in Morton order over a
// texture whose sides are powers of two. A pixel blends two colours,
// each bilinearly upscaled from the four words around it, by its
// modulation. The arithmetic is Imagination's reference decoder's
// (PVRTDecompress), whose results it gives exactly.
type pvrtcFormat struct{ bpp int }

// trueSize is the size a texture's words cover: at least 16 (two bits)
// or 8 (four) across and 8 down.
func (f pvrtcFormat) trueSize(w, h int) (int, int) {
	minW := 8
	if f.bpp == 2 {
		minW = 16
	}
	return max(w, minW), max(h, 8)
}

func (f pvrtcFormat) levelBytes(w, h int) int {
	tw, th := f.trueSize(w, h)
	return tw * th * f.bpp / 8
}

// pvrtcWord is a word: its modulation bits and its colours.
type pvrtcWord struct{ modulation, colour uint32 }

func (f pvrtcFormat) draw(data []byte, w, h int) (image.Image, error) {
	tw, th := f.trueSize(w, h)
	if tw&(tw-1) != 0 || th&(th-1) != 0 {
		return nil, fmt.Errorf("%w: a PVRTC texture of %dx%d, its sides not powers of two", ErrDamaged, w, h)
	}
	if n := f.levelBytes(w, h); len(data) < n {
		return nil, fmt.Errorf("%w: %d bytes of PVRTC words, want %d", ErrDamaged, len(data), n)
	}
	ww, wh := 4, 4
	if f.bpp == 2 {
		ww = 8
	}
	nx, ny := tw/ww, th/wh
	word := func(x, y int) pvrtcWord {
		at := 8 * twiddle(nx, ny, x, y)
		return pvrtcWord{binary.LittleEndian.Uint32(data[at:]), binary.LittleEndian.Uint32(data[at+4:])}
	}
	wrap := func(v, n int) int { return (v + n) % n }
	out := make([][4]uint8, tw*th)
	for wy := -1; wy < ny-1; wy++ {
		for wx := -1; wx < nx-1; wx++ {
			px, py := wrap(wx, nx), wrap(wy, ny)
			qx, ry := wrap(wx+1, nx), wrap(wy+1, ny)
			pixels := pvrtcPixels(word(px, py), word(qx, py), word(px, ry), word(qx, ry), f.bpp)
			for y := range wh / 2 {
				for x := range ww / 2 {
					out[(py*wh+y+wh/2)*tw+px*ww+x+ww/2] = pixels[y*ww+x]
					out[(py*wh+y+wh/2)*tw+qx*ww+x] = pixels[y*ww+x+ww/2]
					out[(ry*wh+y)*tw+px*ww+x+ww/2] = pixels[(y+wh/2)*ww+x]
					out[(ry*wh+y)*tw+qx*ww+x] = pixels[(y+wh/2)*ww+x+ww/2]
				}
			}
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			copy(img.Pix[4*(y*w+x):], out[y*tw+x][:])
		}
	}
	return img, nil
}

// twiddle is word (x, y)'s place in Morton order over nx x ny words:
// the bits of the smaller side interleaved, y's lowest, the larger
// side's remaining bits above them.
func twiddle(nx, ny, x, y int) int {
	minDim, rest := nx, y
	if ny < nx {
		minDim, rest = ny, x
	}
	out, shift := 0, 0
	for bit := 1; bit < minDim; bit <<= 1 {
		if y&bit != 0 {
			out |= 1 << (2 * shift)
		}
		if x&bit != 0 {
			out |= 2 << (2 * shift)
		}
		shift++
	}
	return out | rest>>shift<<(2*shift)
}

// pvrtcColourA is a word's colour A: opaque RGB 5:5:4 or ARGB 3:4:4:3,
// as five bits a colour and four of alpha.
func pvrtcColourA(c uint32) [4]int {
	if c&0x8000 != 0 {
		return [4]int{int(c & 0x7c00 >> 10), int(c & 0x3e0 >> 5), int(c&0x1e | c&0x1e>>4), 0xf}
	}
	return [4]int{int(c&0xf00>>7 | c&0xf00>>11), int(c&0xf0>>3 | c&0xf0>>7), int(c&0xe<<1 | c&0xe>>2), int(c & 0x7000 >> 11)}
}

// pvrtcColourB is a word's colour B: opaque RGB 5:5:5 or ARGB 3:4:4:4.
func pvrtcColourB(c uint32) [4]int {
	if c&0x80000000 != 0 {
		return [4]int{int(c & 0x7c000000 >> 26), int(c & 0x3e00000 >> 21), int(c & 0x1f0000 >> 16), 0xf}
	}
	return [4]int{int(c&0xf000000>>23 | c&0xf000000>>27), int(c&0xf00000>>19 | c&0xf00000>>23), int(c&0xf0000>>15 | c&0xf0000>>19), int(c & 0x70000000 >> 27)}
}

// pvrtcUpscale is a colour of the four words P, Q (right), R (below)
// and S bilinearly upscaled over the pixels between their centres.
func pvrtcUpscale(p, q, r, s [4]int, bpp int) [32][4]int {
	ww, wh := 4, 4
	if bpp == 2 {
		ww = 8
	}
	var out [32][4]int
	var hp, hr, qp, sr [4]int
	for k := range 4 {
		qp[k], sr[k] = q[k]-p[k], s[k]-r[k]
		hp[k], hr[k] = p[k]*ww, r[k]*ww
	}
	outer, inner := ww, wh
	if bpp == 4 {
		outer, inner = wh, ww
	}
	for i := range outer {
		var result, dy [4]int
		for k := range 4 {
			result[k], dy[k] = 4*hp[k], hr[k]-hp[k]
		}
		for j := range inner {
			idx := j*ww + i
			if bpp == 4 {
				idx = i*ww + j
			}
			for k := range 4 {
				switch {
				case bpp == 2 && k < 3:
					out[idx][k] = result[k]>>7 + result[k]>>2
				case bpp == 2:
					out[idx][k] = result[k]>>5 + result[k]>>1
				case k < 3:
					out[idx][k] = result[k]>>6 + result[k]>>1
				default:
					out[idx][k] = result[k]>>4 + result[k]
				}
				result[k] += dy[k]
			}
		}
		for k := range 4 {
			hp[k] += qp[k]
			hr[k] += sr[k]
		}
	}
	return out
}

// pvrtcModulations unpacks a word's modulation into vals and modes at
// (ox, oy) of the four words' window: four bits a pixel's two-bit
// values, or (two bits a pixel) one bit a pixel or two bits for every
// other pixel, the rest interpolated as the word's mode says.
func pvrtcModulations(w pvrtcWord, ox, oy int, vals, modes *[16][8]int, bpp int) {
	mode := int(w.colour & 1)
	m := w.modulation
	if bpp == 4 {
		for y := range 4 {
			for x := range 4 {
				v := int(m & 3)
				if mode == 1 {
					v = [4]int{0, 4, 14, 8}[v]
				} else if v *= 3; v > 3 {
					v--
				}
				vals[y+oy][x+ox] = v
				m >>= 2
			}
		}
		return
	}
	if mode == 0 {
		for y := range 4 {
			for x := range 8 {
				modes[x+ox][y+oy] = 0
				vals[x+ox][y+oy] = int(m&1) * 3
				m >>= 1
			}
		}
		return
	}
	if m&1 != 0 {
		mode = 2
		if m&(1<<20) != 0 {
			mode = 3
		}
		if m&(1<<21) != 0 {
			m |= 1 << 20
		} else {
			m &^= 1 << 20
		}
	}
	if m&2 != 0 {
		m |= 1
	} else {
		m &^= 1
	}
	for y := range 4 {
		for x := range 8 {
			modes[x+ox][y+oy] = mode
			if (x^y)&1 == 0 {
				vals[x+ox][y+oy] = int(m & 3)
				m >>= 2
			}
		}
	}
}

// pvrtcModulation is the modulation (of 8; past 10, punch-through) of
// the pixel at (x, y) of the window.
func pvrtcModulation(vals, modes *[16][8]int, x, y, bpp int) int {
	if bpp == 4 {
		return vals[x][y]
	}
	rep := [4]int{0, 3, 5, 8}
	if modes[x][y] == 0 || (x^y)&1 == 0 {
		return rep[vals[x][y]]
	}
	switch modes[x][y] {
	case 1:
		return (rep[vals[x][y-1]] + rep[vals[x][y+1]] + rep[vals[x-1][y]] + rep[vals[x+1][y]] + 2) / 4
	case 2:
		return (rep[vals[x-1][y]] + rep[vals[x+1][y]] + 1) / 2
	}
	return (rep[vals[x][y-1]] + rep[vals[x][y+1]] + 1) / 2
}

// pvrtcPixels are the pixels between the centres of words P, Q (right),
// R (below) and S.
func pvrtcPixels(p, q, r, s pvrtcWord, bpp int) [32][4]uint8 {
	ww, wh := 4, 4
	if bpp == 2 {
		ww = 8
	}
	var vals, modes [16][8]int
	pvrtcModulations(p, 0, 0, &vals, &modes, bpp)
	pvrtcModulations(q, ww, 0, &vals, &modes, bpp)
	pvrtcModulations(r, 0, wh, &vals, &modes, bpp)
	pvrtcModulations(s, ww, wh, &vals, &modes, bpp)
	a := pvrtcUpscale(pvrtcColourA(p.colour), pvrtcColourA(q.colour), pvrtcColourA(r.colour), pvrtcColourA(s.colour), bpp)
	b := pvrtcUpscale(pvrtcColourB(p.colour), pvrtcColourB(q.colour), pvrtcColourB(r.colour), pvrtcColourB(s.colour), bpp)
	var out [32][4]uint8
	for y := range wh {
		for x := range ww {
			mod := pvrtcModulation(&vals, &modes, x+ww/2, y+wh/2, bpp)
			punch := mod > 10
			if punch {
				mod -= 10
			}
			i := y*ww + x
			var px [4]uint8
			for k := range 4 {
				px[k] = uint8((a[i][k]*(8-mod) + b[i][k]*mod) / 8) //nolint:gosec // the reference's byte
			}
			if punch {
				px[3] = 0
			}
			at := i
			if bpp == 4 {
				at = y + x*wh
			}
			out[at] = px
		}
	}
	return out
}
