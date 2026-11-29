package avif

import (
	"encoding/binary"
	"image"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/intconv"
)

// layout is how a picture's chroma is sampled.
type layout uint8

const (
	layout400 layout = iota
	layout420
	layout422
	layout444
)

func (l layout) String() string {
	return [...]string{"4:0:0", "4:2:0", "4:2:2", "4:4:4"}[l]
}

// shift is how far chroma coordinates are shifted from luma ones.
func (l layout) shift() (int, int) {
	switch l {
	case layout420:
		return 1, 1
	case layout422:
		return 1, 0
	}
	return 0, 0
}

// planes is a decoded picture's samples: luma and, but for 4:0:0, two
// chroma planes, each sample a uint16 whatever the depth, rows stride
// samples apart.
type planes struct {
	width, height int
	depth         int
	layout        layout
	pix           [3][]uint16
	stride        [3]int
}

// plane is one plane of samples, as an alpha plane is.
type plane struct {
	pix    []uint16
	stride int
}

// signal is the colour coding a picture's samples are in: CICP colour
// primaries and matrix coefficients (ITU-T H.273), full or limited
// range.
type signal struct {
	primaries, matrix uint16
	fullRange         bool
}

// The matrix coefficients code points (ITU-T H.273 table 4).
const (
	mcIdentity         = 0
	mcBT709            = 1
	mcUnspecified      = 2
	mcFCC              = 4
	mcBT470BG          = 5
	mcBT601            = 6
	mcSMPTE240         = 7
	mcYCgCo            = 8
	mcBT2020NCL        = 9
	mcChromaDerivedNCL = 12
)

// reformat is the conversion of a picture's samples to RGB, as
// libavif's avifImageYUVAnyToRGBAnySlow does it in float32 arithmetic,
// rounded the same at every step so its output is libavif's to the bit:
// unorm samples through lookup tables to [0,1], chroma upsampled
// bilinearly (weights 9/16, 3/16, 3/16 and 1/16 from the nearest four
// chroma samples, edges repeated), the matrix applied, clamped and
// scaled to the output depth.
type reformat struct {
	mode reformatMode
	// kg and, as libavif rounds them, 2(1-Kr), 2(1-Kb), Kr(1-Kr) and
	// Kb(1-Kb).
	kg, c2r, c2b, gr, gb float32
	tableY, tableUV      []float32
	maxIn                uint16
}

type reformatMode uint8

const (
	modeCoefficients reformatMode = iota
	modeIdentity
	modeYCgCo
)

// newReformat prepares the conversion of samples of the given depth and
// layout coded as sig says, refusing what libavif refuses: the matrices
// that are not linear (BT.2020 constant luminance, SMPTE ST 2085,
// chroma-derived constant luminance, ICtCp), YCgCo in limited range,
// identity with subsampled chroma, and the reserved and newer code
// points.
func newReformat(depth int, l layout, sig signal) (*reformat, error) {
	r := &reformat{maxIn: uint16(1<<depth - 1)}
	switch m := sig.matrix; m {
	case mcIdentity:
		if l != layout444 && l != layout400 {
			return nil, unsupported("identity matrix coefficients with %s chroma", l)
		}
		r.mode = modeIdentity
	case mcYCgCo:
		if !sig.fullRange {
			return nil, unsupported("YCgCo in limited range")
		}
		r.mode = modeYCgCo
	case mcChromaDerivedNCL:
		kr, kg, kb := chromaDerivedCoefficients(sig.primaries)
		r.setCoefficients(kr, kg, kb)
	default:
		kr, kb, ok := matrixCoefficients(m)
		if !ok {
			return nil, unsupported("matrix coefficients %d", m)
		}
		r.setCoefficients(kr, 1-kr-kb, kb)
	}
	biasY, rangeY := float32(0), float32(r.maxIn)
	biasUV, rangeUV := float32(int(1)<<(depth-1)), float32(r.maxIn)
	if !sig.fullRange {
		biasY, rangeY, rangeUV = float32(int(16)<<(depth-8)), float32(int(219)<<(depth-8)), float32(int(224)<<(depth-8))
	}
	r.tableY = make([]float32, 1<<depth)
	for cp := range r.tableY {
		r.tableY[cp] = (float32(cp) - biasY) / rangeY
	}
	if r.mode == modeIdentity || l == layout400 {
		r.tableUV = r.tableY
		return r, nil
	}
	r.tableUV = make([]float32, 1<<depth)
	for cp := range r.tableUV {
		r.tableUV[cp] = (float32(cp) - biasUV) / rangeUV
	}
	return r, nil
}

func (r *reformat) setCoefficients(kr, kg, kb float32) {
	r.kg = kg
	r.c2r, r.c2b = 2*(1-kr), 2*(1-kb)
	r.gr, r.gb = float32(kr*(1-kr)), float32(kb*(1-kb))
}

// matrixCoefficients is libavif's Kr and Kb for a matrix: BT.601's for
// unspecified ones, as MIAF 7.3.6.4 defaults to.
func matrixCoefficients(m uint16) (float32, float32, bool) {
	switch m {
	case mcBT709:
		return 0.2126, 0.0722, true
	case mcFCC:
		return 0.30, 0.11, true
	case mcBT470BG, mcBT601, mcUnspecified:
		return 0.299, 0.114, true
	case mcSMPTE240:
		return 0.212, 0.087, true
	case mcBT2020NCL:
		return 0.2627, 0.0593, true
	}
	return 0, 0, false
}

// colourPrimaries are rX, rY, gX, gY, bX, bY, wX, wY of the colour
// primaries code points (ITU-T H.273 table 2), as libavif tabulates
// them; BT.709's stand for any other.
var colourPrimaries = map[uint16][8]float32{
	1:  {0.64, 0.33, 0.3, 0.6, 0.15, 0.06, 0.3127, 0.329},
	4:  {0.67, 0.33, 0.21, 0.71, 0.14, 0.08, 0.310, 0.316},
	5:  {0.64, 0.33, 0.29, 0.60, 0.15, 0.06, 0.3127, 0.3290},
	6:  {0.630, 0.340, 0.310, 0.595, 0.155, 0.070, 0.3127, 0.3290},
	7:  {0.630, 0.340, 0.310, 0.595, 0.155, 0.070, 0.3127, 0.3290},
	8:  {0.681, 0.319, 0.243, 0.692, 0.145, 0.049, 0.310, 0.316},
	9:  {0.708, 0.292, 0.170, 0.797, 0.131, 0.046, 0.3127, 0.3290},
	10: {1.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.3333, 0.3333},
	11: {0.680, 0.320, 0.265, 0.690, 0.150, 0.060, 0.314, 0.351},
	12: {0.680, 0.320, 0.265, 0.690, 0.150, 0.060, 0.3127, 0.3290},
	22: {0.630, 0.340, 0.295, 0.605, 0.155, 0.077, 0.3127, 0.3290},
}

// chromaDerivedCoefficients is Kr, Kg and Kb derived from the colour
// primaries (ITU-T H.273 equations 32 to 37), each product rounded to
// float32 as libavif's avifColorPrimariesComputeYCoeffs rounds it.
func chromaDerivedCoefficients(cp uint16) (float32, float32, float32) {
	p, ok := colourPrimaries[cp]
	if !ok {
		p = colourPrimaries[1]
	}
	rX, rY, gX, gY, bX, bY, wX, wY := p[0], p[1], p[2], p[3], p[4], p[5], p[6], p[7]
	rZ, gZ, bZ, wZ := 1-(rX+rY), 1-(gX+gY), 1-(bX+bY), 1-(wX+wY)
	mul := func(a, b float32) float32 { return float32(a * b) }
	det := func(a, b, c, d float32) float32 { return mul(a, b) - mul(c, d) }
	den := mul(wY, mul(rX, det(gY, bZ, bY, gZ))+mul(gX, det(bY, rZ, rY, bZ))+mul(bX, det(rY, gZ, gY, rZ)))
	kr := mul(rY, mul(wX, det(gY, bZ, bY, gZ))+mul(wY, det(bX, gZ, gX, bZ))+mul(wZ, det(gX, bY, bX, gY))) / den
	kb := mul(bY, mul(wX, det(rY, gZ, gY, rZ))+mul(wY, det(gX, rZ, rX, gZ))+mul(wZ, det(rX, gY, gX, rY))) / den
	return kr, 1 - kr - kb, kb
}

// lookup is the [0,1] value of a sample, clamped to the depth first as
// libavif clamps out-of-range samples.
func (r *reformat) lookup(table []float32, v uint16) float32 {
	return table[min(v, r.maxIn)]
}

// rowBuffers are one row's values in [0,1]: the chroma rows a row
// reads, looked up, and the row's R, G and B.
type rowBuffers struct {
	near, far [2][]float32
	rgb       [3][]float32
}

func newRowBuffers(p *planes) *rowBuffers {
	sx, _ := p.layout.shift()
	cw := (p.width + sx) >> sx
	b := &rowBuffers{}
	for i := range 2 {
		b.near[i], b.far[i] = make([]float32, cw), make([]float32, cw)
	}
	for i := range b.rgb {
		b.rgb[i] = make([]float32, p.width)
	}
	return b
}

// lookupRow looks up chroma row cy of plane i into dst.
func (r *reformat) lookupRow(p *planes, i, cy int, dst []float32) {
	src := p.pix[i][cy*p.stride[i]:]
	for x := range dst {
		dst[x] = r.lookup(r.tableUV, src[x])
	}
}

// chromaRow fills cb and cr with row y's chroma, upsampled bilinearly
// for subsampled chroma: weights 9/16 on the nearest chroma sample, 3/16
// on the next one along the row and down the column, 1/16 on the
// diagonal one, the next one being the sample itself at an edge.
func (r *reformat) chromaRow(p *planes, y int, b *rowBuffers, cb, cr []float32) {
	sx, sy := p.layout.shift()
	cy := y >> sy
	if p.layout == layout444 {
		r.lookupRow(p, 1, cy, cb)
		r.lookupRow(p, 2, cy, cr)
		return
	}
	dy := 0
	if p.layout == layout420 && y != 0 && (y != p.height-1 || y%2 == 0) {
		dy = 1
		if y%2 == 0 {
			dy = -1
		}
	}
	const w9, w3, w1 = float32(9.0 / 16), float32(3.0 / 16), float32(1.0 / 16)
	for i, out := range [2][]float32{cb, cr} {
		near, far := b.near[i], b.far[i]
		r.lookupRow(p, i+1, cy, near)
		if dy != 0 {
			r.lookupRow(p, i+1, cy+dy, far)
		} else {
			far = near
		}
		for x := range out {
			cx := x >> sx
			ax := cx
			if x != 0 && (x != p.width-1 || x%2 == 0) {
				ax = cx + 1
				if x%2 == 0 {
					ax = cx - 1
				}
			}
			out[x] = float32(near[cx]*w9) + float32(near[ax]*w3) + float32(far[cx]*w3) + float32(far[ax]*w1)
		}
	}
}

// rgbRow fills b.rgb with row y's R, G and B in [0,1].
func (r *reformat) rgbRow(p *planes, y int, b *rowBuffers) {
	red, green, blue := b.rgb[0], b.rgb[1], b.rgb[2]
	luma := p.pix[0][y*p.stride[0]:]
	if p.layout == layout400 {
		for x := range red {
			c := clamp01(r.lookup(r.tableY, luma[x]))
			red[x], green[x], blue[x] = c, c, c
		}
		return
	}
	cb, cr := blue, red
	r.chromaRow(p, y, b, cb, cr)
	for x := range red {
		yv, u, v := r.lookup(r.tableY, luma[x]), cb[x], cr[x]
		var rv, gv, bv float32
		switch r.mode {
		case modeIdentity:
			rv, gv, bv = v, yv, u
		case modeYCgCo:
			t := yv - u
			rv, gv, bv = t+v, yv+u, t-v
		default:
			rv = yv + float32(r.c2r*v)
			bv = yv + float32(r.c2b*u)
			gv = yv - 2*(float32(r.gr*v)+float32(r.gb*u))/r.kg
		}
		red[x], green[x], blue[x] = clamp01(rv), clamp01(gv), clamp01(bv)
	}
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

// unorm8 and unorm16 scale a [0,1] value to 8 and 16 bits, rounding as
// libavif rounds: half up, then truncated.
func unorm8(v float32) uint8   { return uint8(0.5 + float32(v*255)) }
func unorm16(v float32) uint16 { return uint16(0.5 + float32(v*65535)) }

// alphaTo16 scales an alpha sample of depth bits to 16, as libavif's
// avifReformatAlpha does.
func alphaTo16(v uint16, depth int) uint16 {
	maxIn := float32(int(1)<<depth - 1)
	return intconv.Clamp[uint16](int(0.5 + float32(float32(v)/maxIn*65535)))
}

// bandRows is how many rows a goroutine of toImage converts at a time.
const bandRows = 64

// toImage converts a picture to the image Go draws it as: at 8 bits an
// *image.RGBA without alpha, an *image.NRGBA with straight alpha and an
// *image.RGBA with premultiplied alpha, and their 64-bit kinds at 10
// and 12 bits. An alpha plane has the picture's size and depth.
// Premultiplied colour is held to its alpha, which a lossy coding may
// leave it above and image.RGBA does not allow. Bands of rows convert
// on as many goroutines as GOMAXPROCS allows; each row reads only the
// planes, so the result is the same however they split.
func toImage(p *planes, alpha *plane, premultiplied bool, sig signal) (image.Image, error) {
	r, err := newReformat(p.depth, p.layout, sig)
	if err != nil {
		return nil, err
	}
	rect := image.Rect(0, 0, p.width, p.height)
	straight := alpha != nil && !premultiplied
	var img image.Image
	var pix []uint8
	var bpp int
	switch {
	case p.depth == 8 && straight:
		m := image.NewNRGBA(rect)
		img, pix, bpp = m, m.Pix, 4
	case p.depth == 8:
		m := image.NewRGBA(rect)
		img, pix, bpp = m, m.Pix, 4
	case straight:
		m := image.NewNRGBA64(rect)
		img, pix, bpp = m, m.Pix, 8
	default:
		m := image.NewRGBA64(rect)
		img, pix, bpp = m, m.Pix, 8
	}
	bands := (p.height + bandRows - 1) / bandRows
	workers := min(runtime.GOMAXPROCS(0), bands)
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			b := newRowBuffers(p)
			for band := int(next.Add(1) - 1); band < bands; band = int(next.Add(1) - 1) {
				for y := band * bandRows; y < min((band+1)*bandRows, p.height); y++ {
					r.rgbRow(p, y, b)
					row := pix[y*bpp*p.width : (y+1)*bpp*p.width]
					var a []uint16
					if alpha != nil {
						a = alpha.pix[y*alpha.stride : y*alpha.stride+p.width]
					}
					if bpp == 4 {
						store8(row, b, a, premultiplied)
					} else {
						store16(row, b, a, premultiplied, p.depth)
					}
				}
			}
		})
	}
	wg.Wait()
	return img, nil
}

func store8(row []uint8, b *rowBuffers, alpha []uint16, premultiplied bool) {
	for x, red := range b.rgb[0] {
		o := row[4*x : 4*x+4 : 4*x+4]
		o[0], o[1], o[2], o[3] = unorm8(red), unorm8(b.rgb[1][x]), unorm8(b.rgb[2][x]), 0xff
		if alpha == nil {
			continue
		}
		a := uint8(min(alpha[x], 0xff))
		o[3] = a
		if premultiplied {
			o[0], o[1], o[2] = min(o[0], a), min(o[1], a), min(o[2], a)
		}
	}
}

func store16(row []uint8, b *rowBuffers, alpha []uint16, premultiplied bool, depth int) {
	for x, red := range b.rgb[0] {
		c := [4]uint16{unorm16(red), unorm16(b.rgb[1][x]), unorm16(b.rgb[2][x]), 0xffff}
		if alpha != nil {
			c[3] = alphaTo16(alpha[x], depth)
			if premultiplied {
				c[0], c[1], c[2] = min(c[0], c[3]), min(c[1], c[3]), min(c[2], c[3])
			}
		}
		o := row[8*x : 8*x+8 : 8*x+8]
		for i, v := range c {
			binary.BigEndian.PutUint16(o[2*i:], v)
		}
	}
}
