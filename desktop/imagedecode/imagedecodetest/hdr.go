package imagedecodetest

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"github.com/stubbedev/lys/lib/intconv"
)

// HDRPixel is a pixel of linear light.
type HDRPixel struct{ R, G, B, A float32 }

// Radiance is a w x h Radiance picture of pixels (row by row), its rows
// run-length encoded per channel where rle, else flat.
func Radiance(w, h int, pixels []HDRPixel, rle bool) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "#?RADIANCE\nFORMAT=32-bit_rle_rgbe\nEXPOSURE=1.0\n\n-Y %d +X %d\n", h, w)
	for y := range h {
		row := make([][4]byte, w)
		for x := range w {
			row[x] = rgbe(pixels[y*w+x])
		}
		if !rle {
			for _, p := range row {
				b.Write(p[:])
			}
			continue
		}
		b.Write([]byte{2, 2, intconv.Must[byte](w >> 8), intconv.Must[byte](w & 0xff)})
		for c := range 4 {
			for x := 0; x < w; {
				run := 1
				for x+run < w && run < 127 && row[x+run][c] == row[x][c] {
					run++
				}
				if run >= 3 {
					b.Write([]byte{byte(128 + run), row[x][c]})
					x += run
					continue
				}
				n := min(w-x, 128)
				for k := 2; k < n; k++ {
					if x+k+2 < w && row[x+k][c] == row[x+k+1][c] && row[x+k][c] == row[x+k+2][c] {
						n = k
						break
					}
				}
				b.WriteByte(byte(n))
				for k := range n {
					b.WriteByte(row[x+k][c])
				}
				x += n
			}
		}
	}
	return b.Bytes()
}

// rgbe is a pixel as Radiance's shared-exponent bytes.
func rgbe(p HDRPixel) [4]byte {
	v := math.Max(float64(p.R), math.Max(float64(p.G), float64(p.B)))
	if v < 1e-32 {
		return [4]byte{}
	}
	frac, exp := math.Frexp(v)
	scale := float64(frac*256) / v
	return [4]byte{byte(float64(float64(p.R) * scale)), byte(float64(float64(p.G) * scale)), byte(float64(float64(p.B) * scale)), intconv.Must[byte](exp + 128)}
}

// The EXR compressions EXR writes.
const (
	EXRNone = 0
	EXRRLE  = 1
	EXRZIPS = 2
	EXRZIP  = 3
	EXRPIZ  = 4
)

// EXR is a w x h OpenEXR picture of pixels, its R, G, B and (where alpha)
// A channels of half floats, or 32-bit floats where float, in
// compression.
func EXR(w, h int, pixels []HDRPixel, alpha, float bool, compression int) []byte {
	typ := int32(1)
	if float {
		typ = 2
	}
	at := func(f func(HDRPixel) float32) func(x, y int) float32 {
		return func(x, y int) float32 { return f(pixels[y*w+x]) }
	}
	var channels []exrChannel
	if alpha {
		channels = append(channels, exrChannel{"A", typ, 1, at(func(p HDRPixel) float32 { return p.A })})
	}
	channels = append(channels,
		exrChannel{"B", typ, 1, at(func(p HDRPixel) float32 { return p.B })},
		exrChannel{"G", typ, 1, at(func(p HDRPixel) float32 { return p.G })},
		exrChannel{"R", typ, 1, at(func(p HDRPixel) float32 { return p.R })},
	)
	return writeEXR(w, h, channels, compression, nil)
}

// EXRPrimaries are the chromaticities an OpenEXR picture names (red,
// green, blue and white, each x then y; none where zero) and the
// luminance weights they give.
type EXRPrimaries struct {
	Chromaticities [8]float32
	Weights        [3]float64
}

// The primaries of Rec. 709, which a picture naming none has, and of
// ACES (AP0), with the weights their standards give.
var (
	Rec709 = EXRPrimaries{Weights: [3]float64{0.2126390059, 0.7151686788, 0.0721923154}}
	ACES   = EXRPrimaries{
		Chromaticities: [8]float32{0.7347, 0.2653, 0, 1, 0.0001, -0.077, 0.32168, 0.33767},
		Weights:        [3]float64{0.3439664498, 0.7281660966, -0.0721325464},
	}
)

// EXRLumaChroma is a w x h OpenEXR picture of pixels as half-float
// luminance (Y) and alpha, and chroma (RY and BY: (R-Y)/Y and (B-Y)/Y)
// sampled every second column and line, in compression, of the
// primaries given.
func EXRLumaChroma(w, h int, pixels []HDRPixel, compression int, primaries EXRPrimaries) []byte {
	yw := primaries.Weights
	lum := func(p HDRPixel) float64 {
		return float64(float64(p.R)*yw[0]) + float64(float64(p.G)*yw[1]) + float64(float64(p.B)*yw[2])
	}
	chroma := func(c func(HDRPixel) float32) func(x, y int) float32 {
		return func(x, y int) float32 {
			p := pixels[y*w+x]
			l := lum(p)
			return float32((float64(c(p)) - l) / l)
		}
	}
	channels := []exrChannel{
		{"A", 1, 1, func(x, y int) float32 { return pixels[y*w+x].A }},
		{"BY", 1, 2, chroma(func(p HDRPixel) float32 { return p.B })},
		{"RY", 1, 2, chroma(func(p HDRPixel) float32 { return p.R })},
		{"Y", 1, 1, func(x, y int) float32 { return float32(lum(pixels[y*w+x])) }},
	}
	var chromaticities []byte
	if primaries.Chromaticities != ([8]float32{}) {
		for _, v := range primaries.Chromaticities {
			chromaticities = binary.LittleEndian.AppendUint32(chromaticities, math.Float32bits(v))
		}
	}
	return writeEXR(w, h, channels, compression, chromaticities)
}

// exrChannel is a channel EXR writes: its name, pixel type (1 half, 2
// float), sampling across and down, and its value at a pixel.
type exrChannel struct {
	name     string
	typ      int32
	sampling int
	value    func(x, y int) float32
}

// size is the bytes a sample of the channel takes.
func (c exrChannel) size() int { return 2 * int(c.typ) }

// sample is the channel's value at (x, y) as its bytes.
func (c exrChannel) sample(x, y int) []byte {
	if c.typ == 2 {
		return binary.LittleEndian.AppendUint32(nil, math.Float32bits(c.value(x, y)))
	}
	return binary.LittleEndian.AppendUint16(nil, floatToHalf(c.value(x, y)))
}

// writeEXR is a w x h OpenEXR picture of channels (named in order) in
// compression, naming chromaticities where there are any.
func writeEXR(w, h int, channels []exrChannel, compression int, chromaticities []byte) []byte {
	le := binary.LittleEndian
	var hb bytes.Buffer
	hb.Write([]byte{0x76, 0x2f, 0x31, 0x01, 2, 0, 0, 0})
	attr := func(name, kind string, value []byte) {
		hb.WriteString(name + "\x00" + kind + "\x00")
		hb.Write(le.AppendUint32(nil, intconv.Must[uint32](len(value))))
		hb.Write(value)
	}
	var ch []byte
	for _, c := range channels {
		ch = append(ch, c.name+"\x00"...)
		ch = le.AppendUint32(ch, intconv.Must[uint32](c.typ))
		ch = append(ch, 0, 0, 0, 0)
		ch = le.AppendUint32(ch, intconv.Must[uint32](c.sampling))
		ch = le.AppendUint32(ch, intconv.Must[uint32](c.sampling))
	}
	ch = append(ch, 0)
	attr("channels", "chlist", ch)
	if chromaticities != nil {
		attr("chromaticities", "chromaticities", chromaticities)
	}
	attr("compression", "compression", []byte{intconv.Must[byte](compression)})
	box := le.AppendUint32(le.AppendUint32(le.AppendUint32(le.AppendUint32(nil, 0), 0), intconv.Must[uint32](w-1)), intconv.Must[uint32](h-1))
	attr("dataWindow", "box2i", box)
	attr("displayWindow", "box2i", box)
	attr("lineOrder", "lineOrder", []byte{0})
	hb.WriteByte(0)
	lines := map[int]int{EXRNone: 1, EXRRLE: 1, EXRZIPS: 1, EXRZIP: 16, EXRPIZ: 32}[compression]
	chunks := (h + lines - 1) / lines
	var body [][]byte
	for c := range chunks {
		y0, ny := c*lines, min(lines, h-c*lines)
		var raw []byte
		regions := make([]pizRegion, len(channels))
		for y := y0; y < y0+ny; y++ {
			for i, ch := range channels {
				if y%ch.sampling != 0 {
					continue
				}
				regions[i].ny++
				regions[i].nx, regions[i].size = 0, ch.size()/2
				for x := 0; x < w; x += ch.sampling {
					b := ch.sample(x, y)
					raw = append(raw, b...)
					for k := 0; k < len(b); k += 2 {
						regions[i].words = append(regions[i].words, le.Uint16(b[k:]))
					}
					regions[i].nx++
				}
			}
		}
		data := raw
		switch compression {
		case EXRRLE:
			data = rleEXR(predictInterleave(raw))
		case EXRZIPS, EXRZIP:
			var z bytes.Buffer
			zw := zlib.NewWriter(&z)
			if _, err := zw.Write(predictInterleave(raw)); err != nil {
				panic(err)
			}
			if err := zw.Close(); err != nil {
				panic(err)
			}
			data = z.Bytes()
		case EXRPIZ:
			data = piz(regions)
		}
		chunk := le.AppendUint32(nil, intconv.Must[uint32](y0))
		chunk = le.AppendUint32(chunk, intconv.Must[uint32](len(data)))
		body = append(body, append(chunk, data...))
	}
	at := hb.Len() + 8*chunks
	for _, c := range body {
		hb.Write(le.AppendUint64(nil, intconv.Must[uint64](at)))
		at += len(c)
	}
	for _, c := range body {
		hb.Write(c)
	}
	return hb.Bytes()
}

// floatToHalf is v as an IEEE 754 half, rounded toward zero.
func floatToHalf(v float32) uint16 {
	b := math.Float32bits(v)
	sign := uint16(b>>16) & 0x8000
	exp := int(b>>23&0xff) - 127 + 15
	mant := b & 0x7fffff
	switch {
	case exp <= 0:
		return sign
	case exp >= 31:
		return sign | 0x7c00
	}
	return sign | uint16(exp)<<10 | uint16(mant>>13)
}

// predictInterleave splits raw into its even and odd bytes, then stores
// each byte as its difference from the one before, plus 128.
func predictInterleave(raw []byte) []byte {
	t := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i += 2 {
		t = append(t, raw[i])
	}
	for i := 1; i < len(raw); i += 2 {
		t = append(t, raw[i])
	}
	out := make([]byte, len(t))
	for i := range t {
		if i == 0 {
			out[i] = t[i]
			continue
		}
		out[i] = t[i] - t[i-1] + 128
	}
	return out
}

// rleEXR is EXR's run-length encoding: runs of three or more as a count
// one less than the run then the byte, others as a negative count then
// the bytes, each at most 127.
func rleEXR(b []byte) []byte {
	var out []byte
	for i := 0; i < len(b); {
		run := 1
		for i+run < len(b) && run < 127 && b[i+run] == b[i] {
			run++
		}
		if run >= 3 {
			out = append(out, byte(run-1), b[i])
			i += run
			continue
		}
		start := i
		for i < len(b) && i-start < 127 && (i+2 >= len(b) || b[i] != b[i+1] || b[i] != b[i+2]) {
			i++
		}
		out = append(out, byte(-(i - start)))
		out = append(out, b[start:i]...)
	}
	return out
}

// pizRegion is a channel's 16-bit words of a chunk, line by line: nx
// samples across, ny lines, of size words each.
type pizRegion struct {
	words        []uint16
	nx, ny, size int
}

// piz is a chunk's channels PIZ-compressed.
func piz(regions []pizRegion) []byte {
	le := binary.LittleEndian
	var words []uint16
	for _, r := range regions {
		words = append(words, r.words...)
	}
	bitmap := make([]byte, 8192)
	for _, v := range words {
		bitmap[v>>3] |= 1 << (v & 7)
	}
	bitmap[0] &^= 1
	lo, hi := 8191, 0
	for i, b := range bitmap {
		if b != 0 {
			lo, hi = min(lo, i), max(hi, i)
		}
	}
	lut, maxValue := forwardLUT(bitmap)
	for i, v := range words {
		words[i] = lut[v]
	}
	at := 0
	for _, r := range regions {
		for j := range r.size {
			wav2Encode(words[at+j:], r.nx, r.size, r.ny, r.nx*r.size, maxValue)
		}
		at += len(r.words)
	}
	out := le.AppendUint16(le.AppendUint16(nil, intconv.Must[uint16](lo)), intconv.Must[uint16](hi))
	if lo <= hi {
		out = append(out, bitmap[lo:hi+1]...)
	}
	coded := hufCompress(words)
	out = le.AppendUint32(out, intconv.Must[uint32](len(coded)))
	return append(out, coded...)
}

// forwardLUT maps each value the bitmap marks (and zero) to its index
// among them, and is the last index.
func forwardLUT(bitmap []byte) ([]uint16, uint16) {
	lut := make([]uint16, 1<<16)
	k := 0
	for i := range 1 << 16 {
		if i == 0 || bitmap[i>>3]&(1<<(i&7)) != 0 {
			lut[i] = intconv.Must[uint16](k)
			k++
		}
	}
	return lut, intconv.Must[uint16](k - 1)
}

func wenc14(a, b uint16) (uint16, uint16) {
	as, bs := int(int16(a)), int(int16(b)) //nolint:gosec // the step's signed halves
	ms := (as + bs) >> 1
	ds := as - bs
	return uint16(int16(ms)), uint16(int16(ds)) //nolint:gosec // modulo 2^16
}

func wenc16(a, b uint16) (uint16, uint16) {
	ao := (int(a) + 1<<15) & 0xffff
	m := (ao + int(b)) >> 1
	d := ao - int(b)
	if d < 0 {
		m = (m + 1<<15) & 0xffff
	}
	d &= 0xffff
	return uint16(m), uint16(d) //nolint:gosec // masked to 16 bits
}

// wav2Encode is the 2D Haar wavelet OpenEXR's PIZ applies.
func wav2Encode(in []uint16, nx, ox, ny, oy int, mx uint16) {
	enc := wenc16
	if mx < 1<<14 {
		enc = wenc14
	}
	n := min(nx, ny)
	p, p2 := 1, 2
	for p2 <= n {
		oy1, oy2, ox1, ox2 := oy*p, oy*p2, ox*p, ox*p2
		ey := oy * (ny - p2)
		py := 0
		for ; py <= ey; py += oy2 {
			ex := py + ox*(nx-p2)
			px := py
			for ; px <= ex; px += ox2 {
				p01, p10 := px+ox1, px+oy1
				p11 := p10 + ox1
				i00, i01 := enc(in[px], in[p01])
				i10, i11 := enc(in[p10], in[p11])
				in[px], in[p10] = enc(i00, i10)
				in[p01], in[p11] = enc(i01, i11)
			}
			if nx&p != 0 {
				p10 := px + oy1
				in[px], in[p10] = enc(in[px], in[p10])
			}
		}
		if ny&p != 0 {
			ex := py + ox*(nx-p2)
			for px := py; px <= ex; px += ox2 {
				p01 := px + ox1
				in[px], in[p01] = enc(in[px], in[p01])
			}
		}
		p = p2
		p2 <<= 1
	}
}

// hufCompress Huffman-codes words as OpenEXR's PIZ does, no runs used,
// the run symbol present past the last value.
func hufCompress(words []uint16) []byte {
	freq := map[int]int{}
	for _, v := range words {
		freq[int(v)]++
	}
	im, iM := 1<<16, 0
	for s := range freq {
		im, iM = min(im, s), max(iM, s)
	}
	iM++
	freq[iM] = 1
	syms := make([]int, 0, len(freq))
	for s := range freq {
		syms = append(syms, s)
	}
	sort.Ints(syms)
	lengths := huffmanLengths(syms, freq)
	codes := make([]uint64, 1<<16+1)
	for i, s := range syms {
		codes[s] = intconv.Must[uint64](lengths[i])
	}
	canonical(codes)
	var bits bitWriter
	for i := im; i <= iM; i++ {
		l := codes[i] & 63
		if l != 0 {
			bits.put(6, l)
			continue
		}
		run := 0
		for i+run <= iM && codes[i+run]&63 == 0 && run < 255+6 {
			run++
		}
		switch {
		case run >= 6:
			bits.put(6, 63)
			bits.put(8, uint64(run-6))
		case run >= 2:
			bits.put(6, uint64(59+run-2))
		default:
			bits.put(6, 0)
		}
		i += run - 1
	}
	table := bits.flush()
	var data bitWriter
	for _, v := range words {
		data.put(int(codes[v]&63), codes[v]>>6)
	}
	nBits := data.n
	coded := data.flush()
	le := binary.LittleEndian
	out := le.AppendUint32(nil, intconv.Must[uint32](im))
	out = le.AppendUint32(out, intconv.Must[uint32](iM))
	out = le.AppendUint32(out, intconv.Must[uint32](len(table)))
	out = le.AppendUint32(out, intconv.Must[uint32](nBits))
	out = le.AppendUint32(out, 0)
	return append(append(out, table...), coded...)
}

// huffmanLengths are the code lengths of a Huffman code of syms, of
// their freq: leaves sorted by frequency, then the two least of them
// and the trees built from them (built in order of frequency) joined.
func huffmanLengths(syms []int, freq map[int]int) []int {
	type tree struct {
		freq   int
		leaves []int
	}
	leaves := make([]tree, len(syms))
	for i, s := range syms {
		leaves[i] = tree{freq: freq[s], leaves: []int{i}}
	}
	sort.SliceStable(leaves, func(i, j int) bool { return leaves[i].freq < leaves[j].freq })
	var joined []tree
	least := func() tree {
		if len(joined) == 0 || (len(leaves) > 0 && leaves[0].freq <= joined[0].freq) {
			t := leaves[0]
			leaves = leaves[1:]
			return t
		}
		t := joined[0]
		joined = joined[1:]
		return t
	}
	lengths := make([]int, len(syms))
	for len(leaves)+len(joined) > 1 {
		a, b := least(), least()
		for _, i := range a.leaves {
			lengths[i]++
		}
		for _, i := range b.leaves {
			lengths[i]++
		}
		joined = append(joined, tree{freq: a.freq + b.freq, leaves: append(append([]int{}, a.leaves...), b.leaves...)})
	}
	return lengths
}

// canonical turns code lengths into OpenEXR's canonical codes.
func canonical(codes []uint64) {
	var n [59]uint64
	for _, l := range codes {
		n[l]++
	}
	c := uint64(0)
	for i := 58; i > 0; i-- {
		nc := (c + n[i]) >> 1
		n[i] = c
		c = nc
	}
	for i, l := range codes {
		if l > 0 {
			codes[i] = l | n[l]<<6
			n[l]++
		}
	}
}

// bitWriter writes bits most significant first.
type bitWriter struct {
	out []byte
	c   uint64
	lc  int
	n   int
}

func (w *bitWriter) put(n int, v uint64) {
	w.c = w.c<<n | v
	w.lc += n
	w.n += n
	for w.lc >= 8 {
		w.lc -= 8
		w.out = append(w.out, intconv.Must[byte](w.c>>w.lc&0xff))
	}
}

func (w *bitWriter) flush() []byte {
	if w.lc > 0 {
		w.out = append(w.out, intconv.Must[byte](w.c<<(8-w.lc)&0xff))
	}
	return w.out
}
