package raster

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
)

// bitmapGlyph is a colour bitmap of one glyph: PNG data at a strike's size
// with the placement of its top-left corner relative to the pen and baseline.
type bitmapGlyph struct {
	t      *tex
	bx, by float64 // left and top bearing in bitmap pixels (top is above the baseline)
	ppem   float64
	w, h   int
}

type bitmapStrike struct {
	ppem       int
	first, end int
	off        int // offset of the index subtable array in CBLC
	count      int
}

type bitmapFace struct {
	cblc, cbdt []byte
	strikes    []bitmapStrike
	cache      map[uint16]*bitmapGlyph
	none       map[uint16]bool
}

func u16(b []byte, o int) int {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return int(b[o])<<8 | int(b[o+1])
}

func u32(b []byte, o int) int {
	if o < 0 || o+4 > len(b) {
		return 0
	}
	return int(b[o])<<24 | int(b[o+1])<<16 | int(b[o+2])<<8 | int(b[o+3])
}

// bitmapsOf returns the colour bitmap tables of a face (CBLC and CBDT), or
// nil when it has none.
func (r *renderer) bitmapsOf(f *onerender.FontFace) *bitmapFace {
	if r.bitmaps == nil {
		r.bitmaps = map[glyphKey]*bitmapGlyph{}
	}
	if r.faceBM == nil {
		r.faceBM = map[*onerender.FontFace]*bitmapFace{}
	}
	if b, ok := r.faceBM[f]; ok {
		return b
	}
	var out *bitmapFace
	if f.Face != nil {
		cblc, cbdt := f.Face.Table(onefont.MakeTag("CBLC")), f.Face.Table(onefont.MakeTag("CBDT"))
		if len(cblc) > 8 && len(cbdt) > 4 {
			out = &bitmapFace{cblc: cblc, cbdt: cbdt, cache: map[uint16]*bitmapGlyph{}, none: map[uint16]bool{}}
			n := u32(cblc, 4)
			if n > 64 {
				n = 64
			}
			for k := 0; k < n; k++ {
				o := 8 + k*48
				if o+48 > len(cblc) {
					break
				}
				out.strikes = append(out.strikes, bitmapStrike{
					off: u32(cblc, o), count: u32(cblc, o+8),
					first: u16(cblc, o+40), end: u16(cblc, o+42), ppem: int(cblc[o+45]),
				})
			}
		}
	}
	r.faceBM[f] = out
	return out
}

// glyph finds and decodes the bitmap of glyph g, or nil.
func (b *bitmapFace) glyph(r *renderer, g uint16) *bitmapGlyph {
	if bg, ok := b.cache[g]; ok {
		return bg
	}
	if b.none[g] {
		return nil
	}
	var res *bitmapGlyph
	for si := len(b.strikes) - 1; si >= 0 && res == nil; si-- {
		st := b.strikes[si]
		if int(g) < st.first || int(g) > st.end {
			continue
		}
		res = b.decode(r, st, g)
	}
	if res == nil {
		b.none[g] = true
		return nil
	}
	b.cache[g] = res
	return res
}

func (b *bitmapFace) decode(r *renderer, st bitmapStrike, g uint16) *bitmapGlyph {
	cb := b.cblc
	n := st.count
	if n > 1<<16 {
		n = 1 << 16
	}
	for k := 0; k < n; k++ {
		e := st.off + k*8
		first, last, add := u16(cb, e), u16(cb, e+2), u32(cb, e+4)
		if int(g) < first || int(g) > last {
			continue
		}
		sub := st.off + add
		format, imgFormat, dataOff := u16(cb, sub), u16(cb, sub+2), u32(cb, sub+4)
		idx := int(g) - first
		var start, end int
		var bigMetrics []byte
		switch format {
		case 1:
			start, end = u32(cb, sub+8+4*idx), u32(cb, sub+8+4*idx+4)
		case 3:
			start, end = u16(cb, sub+8+2*idx), u16(cb, sub+8+2*idx+2)
		case 2:
			sz := u32(cb, sub+8)
			bigMetrics = cb[min(sub+12, len(cb)):min(sub+20, len(cb))]
			start, end = idx*sz, (idx+1)*sz
		case 4:
			num := u32(cb, sub+8)
			found := false
			for q := 0; q < num && q < 1<<16; q++ {
				if u16(cb, sub+12+4*q) == int(g) {
					start, end = u16(cb, sub+12+4*q+2), u16(cb, sub+12+4*(q+1)+2)
					found = true
					break
				}
			}
			if !found {
				continue
			}
		case 5:
			sz := u32(cb, sub+8)
			bigMetrics = cb[min(sub+12, len(cb)):min(sub+20, len(cb))]
			num := u32(cb, sub+20)
			pos := -1
			for q := 0; q < num && q < 1<<16; q++ {
				if u16(cb, sub+24+2*q) == int(g) {
					pos = q
					break
				}
			}
			if pos < 0 {
				continue
			}
			start, end = pos*sz, (pos+1)*sz
		default:
			continue
		}
		if end <= start {
			continue
		}
		d := b.cbdt
		o := dataOff + start
		if o < 0 || o+end-start > len(d) {
			continue
		}
		data := d[o : o+end-start]
		var bx, by float64
		var w, h int
		switch imgFormat {
		case 17:
			if len(data) < 9 {
				continue
			}
			h, w = int(data[0]), int(data[1])
			bx, by = float64(int8(data[2])), float64(int8(data[3]))
			data = data[5:]
		case 18:
			if len(data) < 12 {
				continue
			}
			h, w = int(data[0]), int(data[1])
			bx, by = float64(int8(data[2])), float64(int8(data[3]))
			data = data[8:]
		case 19:
			if len(bigMetrics) < 8 {
				continue
			}
			h, w = int(bigMetrics[0]), int(bigMetrics[1])
			bx, by = float64(int8(bigMetrics[2])), float64(int8(bigMetrics[3]))
		default:
			continue
		}
		if len(data) < 4 {
			continue
		}
		ln := u32(data, 0)
		data = data[4:]
		if ln < 0 || ln > len(data) {
			continue
		}
		dec, err := oneimage.DecodeBytes(data[:ln])
		if err != nil || len(dec.Frames) == 0 || dec.Frames[0].Image == nil {
			continue
		}
		t := imageTex(dec.Frames[0].Image)
		if t == nil {
			continue
		}
		return &bitmapGlyph{t: t, bx: bx, by: by, ppem: float64(st.ppem), w: w, h: h}
	}
	return nil
}

// drawBitmapGlyph draws a colour bitmap at pen position (px, py) for a font
// size in CSS px. A face synthesised as italic shears the bitmap about the
// baseline by slant; a synthesised bold leaves a bitmap alone, as in browsers.
func (r *renderer) drawBitmapGlyph(bg *bitmapGlyph, px, py, size, slant float64) {
	if !(bg.ppem > 0) {
		return
	}
	k := size / bg.ppem
	w, h := float64(bg.t.w), float64(bg.t.h)
	dst := onerender.Rect{X: px + float64(bg.bx*k), Y: py - float64(bg.by*k), W: w * k, H: h * k}
	if slant != 0 {
		saved := r.st.m
		r.st.m = oneimage.Matrix3x2{1, 0, -slant, 1, slant * py, 0}.Mul(saved)
		r.devValid = false
		defer func() { r.st.m, r.devValid = saved, false }()
	}
	r.drawTexture(bg.t, onerender.Rect{W: w, H: h}, dst, true, nil)
}

var _ = math.Abs
