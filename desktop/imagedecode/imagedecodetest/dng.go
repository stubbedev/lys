package imagedecodetest

import (
	"bytes"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// DNGOptions are a DNG's raw image and how it renders.
type DNGOptions struct {
	// W, H and Samples are its raw image: one sample a pixel (a colour
	// filter array of CFA, "RGGB" and the like) or three (linear),
	// row by row, of Bits each.
	W, H, Bits int
	Samples    []uint16
	CFA        string
	Linear     bool
	// Lossless compresses it as lossless JPEG, two components a row;
	// Tile, where set, lays it in tiles of that side, else one strip.
	Lossless bool
	Tile     int
	// Black and White are its levels; Linearization its table.
	Black, White  float64
	Linearization []float64
	// ActiveArea (top, left, bottom, right) and DefaultCrop (left, top,
	// width, height) crop it, where set.
	ActiveArea, DefaultCrop []float64
	// ColorMatrix1 and 2 under Illuminant1 and 2, ForwardMatrix1, the
	// as-shot neutral and baseline exposure render it.
	ColorMatrix1, ColorMatrix2, ForwardMatrix1 []float64
	Illuminant1, Illuminant2                   int
	Neutral                                    []float64
	BaselineExposure                           float64
	// ToneCurve, where set, is its profile's tone curve: input and
	// output pairs.
	ToneCurve   []float64
	Orientation uint16
	// Preview is a JPEG preview in IFD0.
	Preview []byte
}

// DNG is a little-endian DNG of o: IFD0 of its rendering and preview,
// a SubIFD of its raw image.
func DNG(o DNGOptions) []byte {
	spp, photometric := 1, 32803
	if o.Linear {
		spp, photometric = 3, 34892
	}
	tag := func(t, typ uint16, v ...float64) TIFFTag { return TIFFTag{t, typ, v} }
	raw := &RawIFD{Tags: []TIFFTag{
		tag(0x00FE, 4, 0),
		tag(0x0100, 4, float64(o.W)), tag(0x0101, 4, float64(o.H)),
		tag(0x0102, 3, slices.Repeat([]float64{float64(o.Bits)}, spp)...), tag(0x0106, 3, float64(photometric)),
		tag(0x0115, 3, float64(spp)), tag(0x011C, 3, 1),
		tag(0xC61D, 4, slices.Repeat([]float64{o.White}, spp)...),
	}}
	if o.Black != 0 {
		raw.Tags = append(raw.Tags, tag(0xC61A, 5, slices.Repeat([]float64{o.Black}, spp)...))
	}
	if o.CFA != "" {
		var cells []float64
		for _, c := range o.CFA {
			cells = append(cells, float64(map[rune]int{'R': 0, 'G': 1, 'B': 2}[c]))
		}
		side := 2
		if len(cells) == 36 {
			side = 6
		}
		raw.Tags = append(raw.Tags, tag(0x828D, 3, float64(side), float64(side)), tag(0x828E, 1, cells...))
	}
	if o.Linearization != nil {
		raw.Tags = append(raw.Tags, tag(0xC618, 3, o.Linearization...))
	}
	if o.ActiveArea != nil {
		raw.Tags = append(raw.Tags, tag(0xC68D, 4, o.ActiveArea...))
	}
	if o.DefaultCrop != nil {
		raw.Tags = append(raw.Tags, tag(0xC61F, 4, o.DefaultCrop[:2]...), tag(0xC620, 4, o.DefaultCrop[2:]...))
	}
	raw.Compression = 1
	segW, segH := o.W, o.H
	if o.Tile > 0 {
		segW, segH = o.Tile, o.Tile
		raw.Tiled = true
		raw.Tags = append(raw.Tags, tag(0x0142, 4, float64(segW)), tag(0x0143, 4, float64(segH)))
	} else {
		raw.Tags = append(raw.Tags, tag(0x0116, 4, float64(o.H)))
	}
	if o.Lossless {
		raw.Compression = 7
	}
	for y0 := 0; y0 < o.H; y0 += segH {
		for x0 := 0; x0 < o.W; x0 += segW {
			seg := make([]uint16, 0, segW*segH*spp)
			for y := y0; y < y0+segH; y++ {
				for x := x0; x < x0+segW; x++ {
					for c := range spp {
						v := uint16(0)
						if x < o.W && y < o.H {
							v = o.Samples[(y*o.W+x)*spp+c]
						}
						seg = append(seg, v)
					}
				}
			}
			if o.Lossless {
				raw.Segments = append(raw.Segments, LJ92(seg, segW*spp/2, segH, 2, o.Bits))
				continue
			}
			raw.Segments = append(raw.Segments, packSamples(seg, segW*spp, o.Bits))
		}
	}
	ifd0 := &RawIFD{Orientation: o.Orientation, JPEG: o.Preview, Sub: []*RawIFD{raw}, Tags: []TIFFTag{
		tag(0x00FE, 4, 1), tag(0xC612, 1, 1, 4, 0, 0),
		tag(0xC62A, 10, o.BaselineExposure),
	}}
	for t, m := range map[uint16][]float64{0xC621: o.ColorMatrix1, 0xC622: o.ColorMatrix2, 0xC714: o.ForwardMatrix1} {
		if m != nil {
			ifd0.Tags = append(ifd0.Tags, tag(t, 10, m...))
		}
	}
	if o.Neutral != nil {
		ifd0.Tags = append(ifd0.Tags, tag(0xC628, 5, o.Neutral...))
	}
	if o.ToneCurve != nil {
		ifd0.Tags = append(ifd0.Tags, tag(0xC6FC, 11, o.ToneCurve...))
	}
	if o.Illuminant1 != 0 {
		ifd0.Tags = append(ifd0.Tags, tag(0xC65A, 3, float64(o.Illuminant1)))
	}
	if o.Illuminant2 != 0 {
		ifd0.Tags = append(ifd0.Tags, tag(0xC65B, 3, float64(o.Illuminant2)))
	}
	return TIFFRaw("II*\x00", ifd0)
}

// packSamples packs samples of bits each, rows of perRow, most
// significant bit first, each row whole bytes; 8 and 16 bits as bytes
// and little-endian shorts.
func packSamples(samples []uint16, perRow, bits int) []byte {
	var out []byte
	for r := 0; r < len(samples); r += perRow {
		row := samples[r : r+perRow]
		switch bits {
		case 8:
			for _, v := range row {
				out = append(out, intconv.Must[byte](v))
			}
		case 16:
			for _, v := range row {
				out = append(out, intconv.Must[byte](v&0xff), intconv.Must[byte](v>>8))
			}
		default:
			var acc uint64
			n := 0
			for _, v := range row {
				acc = acc<<bits | uint64(v)
				n += bits
				for n >= 8 {
					n -= 8
					out = append(out, intconv.Must[byte](acc>>n&0xff))
				}
			}
			if n > 0 {
				out = append(out, intconv.Must[byte](acc<<(8-n)&0xff))
			}
		}
	}
	return out
}

// LJ92 is a lossless JPEG (SOF3) of samples, rows of cols samples of
// comps components each, of bits precision, predictor 1, one Huffman
// table of every difference category.
func LJ92(samples []uint16, cols, rows, comps, bits int) []byte {
	out := []byte{0xFF, 0xD8, 0xFF, 0xC3}
	frame := []byte{intconv.Must[byte](bits), intconv.Must[byte](rows >> 8), intconv.Must[byte](rows & 0xff), intconv.Must[byte](cols >> 8), intconv.Must[byte](cols & 0xff), intconv.Must[byte](comps)}
	for c := range comps {
		frame = append(frame, intconv.Must[byte](c), 0x11, 0)
	}
	out = append(out, intconv.Must[byte]((len(frame)+2)>>8), intconv.Must[byte]((len(frame)+2)&0xff))
	out = append(out, frame...)
	counts := []byte{0, 1, 5, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0}
	symbols := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	dht := append(append([]byte{0}, counts...), symbols...)
	out = append(out, 0xFF, 0xC4, intconv.Must[byte]((len(dht)+2)>>8), intconv.Must[byte]((len(dht)+2)&0xff))
	out = append(out, dht...)
	var codes [17]struct{ code, length int }
	code, k := 0, 0
	for l := 1; l <= 16; l++ {
		for range counts[l-1] {
			codes[symbols[k]] = struct{ code, length int }{code, l}
			code++
			k++
		}
		code <<= 1
	}
	sos := []byte{intconv.Must[byte](comps)}
	for c := range comps {
		sos = append(sos, intconv.Must[byte](c), 0)
	}
	sos = append(sos, 1, 0, 0)
	out = append(out, 0xFF, 0xDA, 0, intconv.Must[byte](len(sos)+2))
	out = append(out, sos...)
	var w bytes.Buffer
	var acc uint64
	n := 0
	put := func(v, l int) {
		acc = acc<<l | intconv.Must[uint64](v&(1<<l-1))
		n += l
		for n >= 8 {
			n -= 8
			b := intconv.Must[byte](acc >> n & 0xff)
			w.WriteByte(b)
			if b == 0xFF {
				w.WriteByte(0)
			}
		}
	}
	stride := cols * comps
	for i, v := range samples {
		x := i % stride / comps
		pred := 1 << (bits - 1)
		switch {
		case i < stride && x > 0:
			pred = int(samples[i-comps])
		case i >= stride && x == 0:
			pred = int(samples[i-stride])
		case i >= stride:
			pred = int(samples[i-comps])
		}
		diff := (int(v) - pred) & 0xffff
		if diff >= 0x8000 {
			diff -= 0x10000
		}
		s := 0
		for a := max(diff, -diff); a > 0; a >>= 1 {
			s++
		}
		put(codes[s].code, codes[s].length)
		if s > 0 && s < 16 {
			if diff < 0 {
				diff += 1<<s - 1
			}
			put(diff, s)
		}
	}
	if n > 0 {
		put(0xff, 8-n)
	}
	out = append(out, w.Bytes()...)
	return append(out, 0xFF, 0xD9)
}
