package avif

import (
	"encoding/binary"
	"image"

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

// chroma is the upsampled (Cb, Cr) of luma pixel (x, y).
func (r *reformat) chroma(p *planes, x, y int) (float32, float32) {
	sx, sy := p.layout.shift()
	cx, cy := x>>sx, y>>sy
	u, v := p.pix[1], p.pix[2]
	su, sv := p.stride[1], p.stride[2]
	if p.layout == layout444 {
		return r.lookup(r.tableUV, u[cy*su+cx]), r.lookup(r.tableUV, v[cy*sv+cx])
	}
	dx := 0
	if x != 0 && (x != p.width-1 || x%2 == 0) {
		dx = 1
		if x%2 == 0 {
			dx = -1
		}
	}
	dy := 0
	if p.layout == layout420 && y != 0 && (y != p.height-1 || y%2 == 0) {
		dy = 1
		if y%2 == 0 {
			dy = -1
		}
	}
	const w9, w3, w1 = float32(9.0 / 16), float32(3.0 / 16), float32(1.0 / 16)
	at := func(pl []uint16, stride, ox, oy int) float32 {
		return r.lookup(r.tableUV, pl[(cy+oy)*stride+cx+ox])
	}
	cb := float32(at(u, su, 0, 0)*w9) + float32(at(u, su, dx, 0)*w3) + float32(at(u, su, 0, dy)*w3) + float32(at(u, su, dx, dy)*w1)
	cr := float32(at(v, sv, 0, 0)*w9) + float32(at(v, sv, dx, 0)*w3) + float32(at(v, sv, 0, dy)*w3) + float32(at(v, sv, dx, dy)*w1)
	return cb, cr
}

// rgb is pixel (x, y) as R, G and B in [0,1].
func (r *reformat) rgb(p *planes, x, y int) (float32, float32, float32) {
	yv := r.lookup(r.tableY, p.pix[0][y*p.stride[0]+x])
	if p.layout == layout400 {
		c := clamp01(yv)
		return c, c, c
	}
	cb, cr := r.chroma(p, x, y)
	var red, green, blue float32
	switch r.mode {
	case modeIdentity:
		red, green, blue = cr, yv, cb
	case modeYCgCo:
		t := yv - cb
		red, green, blue = t+cr, yv+cb, t-cr
	default:
		red = yv + float32(r.c2r*cr)
		blue = yv + float32(r.c2b*cb)
		green = yv - 2*(float32(r.gr*cr)+float32(r.gb*cb))/r.kg
	}
	return clamp01(red), clamp01(green), clamp01(blue)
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

// toImage converts a picture to the image Go draws it as: at 8 bits an
// *image.RGBA without alpha, an *image.NRGBA with straight alpha and an
// *image.RGBA with premultiplied alpha, and their 64-bit kinds at 10
// and 12 bits. An alpha plane has the picture's size and depth.
// Premultiplied colour is held to its alpha, which a lossy coding may
// leave it above and image.RGBA does not allow.
func toImage(p *planes, alpha *plane, premultiplied bool, sig signal) (image.Image, error) {
	r, err := newReformat(p.depth, p.layout, sig)
	if err != nil {
		return nil, err
	}
	rect := image.Rect(0, 0, p.width, p.height)
	if p.depth == 8 {
		var pix []uint8
		var img image.Image
		switch {
		case alpha != nil && !premultiplied:
			m := image.NewNRGBA(rect)
			pix, img = m.Pix, m
		default:
			m := image.NewRGBA(rect)
			pix, img = m.Pix, m
		}
		for y := range p.height {
			row := pix[y*4*p.width:]
			for x := range p.width {
				red, green, blue := r.rgb(p, x, y)
				o := row[4*x : 4*x+4 : 4*x+4]
				o[0], o[1], o[2], o[3] = unorm8(red), unorm8(green), unorm8(blue), 0xff
				if alpha != nil {
					a := uint8(min(alpha.pix[y*alpha.stride+x], 255))
					o[3] = a
					if premultiplied {
						o[0], o[1], o[2] = min(o[0], a), min(o[1], a), min(o[2], a)
					}
				}
			}
		}
		return img, nil
	}
	var pix []uint8
	var img image.Image
	switch {
	case alpha != nil && !premultiplied:
		m := image.NewNRGBA64(rect)
		pix, img = m.Pix, m
	default:
		m := image.NewRGBA64(rect)
		pix, img = m.Pix, m
	}
	for y := range p.height {
		row := pix[y*8*p.width:]
		for x := range p.width {
			red, green, blue := r.rgb(p, x, y)
			c := [4]uint16{unorm16(red), unorm16(green), unorm16(blue), 0xffff}
			if alpha != nil {
				c[3] = alphaTo16(alpha.pix[y*alpha.stride+x], p.depth)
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
	return img, nil
}
