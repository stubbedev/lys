package confined

import (
	"fmt"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// mat3 is a 3 x 3 matrix, row by row.
type mat3 [9]float64

func (m mat3) mul(n mat3) mat3 {
	var out mat3
	for r := range 3 {
		for c := range 3 {
			out[3*r+c] = float64(m[3*r]*n[c]) + float64(m[3*r+1]*n[3+c]) + float64(m[3*r+2]*n[6+c])
		}
	}
	return out
}

func (m mat3) apply(v [3]float64) [3]float64 {
	var out [3]float64
	for r := range 3 {
		out[r] = float64(m[3*r]*v[0]) + float64(m[3*r+1]*v[1]) + float64(m[3*r+2]*v[2])
	}
	return out
}

func diag(v [3]float64) mat3 { return mat3{v[0], 0, 0, 0, v[1], 0, 0, 0, v[2]} }

func (m mat3) scale(k float64) mat3 {
	for i := range m {
		m[i] = float64(m[i] * k)
	}
	return m
}

// inverse is m's inverse, false where it has none.
func (m mat3) inverse() (mat3, bool) {
	cof := func(a, b, c, d int) float64 { return float64(m[a]*m[d]) - float64(m[b]*m[c]) }
	inv := mat3{
		cof(4, 5, 7, 8), -cof(1, 2, 7, 8), cof(1, 2, 4, 5),
		-cof(3, 5, 6, 8), cof(0, 2, 6, 8), -cof(0, 2, 3, 5),
		cof(3, 4, 6, 7), -cof(0, 1, 6, 7), cof(0, 1, 3, 4),
	}
	det := float64(m[0]*inv[0]) + float64(m[1]*inv[3]) + float64(m[2]*inv[6])
	if det == 0 {
		return mat3{}, false
	}
	return inv.scale(1 / det), true
}

// identity3 is the identity matrix.
var identity3 = mat3{1, 0, 0, 0, 1, 0, 0, 0, 1}

// pcsWhite is the white of the profile connection space, D50, as the
// DNG SDK places it.
var pcsWhite = xyzOf(0.3457, 0.3585)

// toPCS is a colour space's matrix to XYZ scaled, as the DNG SDK scales
// its rounded values, so its white lands on pcsWhite exactly.
func toPCS(m mat3) mat3 {
	w := m.apply([3]float64{1, 1, 1})
	return diag([3]float64{pcsWhite[0] / w[0], pcsWhite[1] / w[1], pcsWhite[2] / w[2]}).mul(m)
}

// The DNG SDK's linear ProPhoto RGB and sRGB (D50 adapted) to XYZ.
var (
	proPhotoToPCS = toPCS(mat3{0.7977, 0.1352, 0.0313, 0.2880, 0.7119, 0.0001, 0.0000, 0.0000, 0.8249})
	srgbToPCS     = toPCS(mat3{0.4361, 0.3851, 0.1431, 0.2225, 0.7169, 0.0606, 0.0139, 0.0971, 0.7141})
)

// bradford is the Bradford cone response matrix.
var bradford = mat3{0.8951, 0.2664, -0.1614, -0.7502, 1.7135, 0.0367, 0.0389, -0.0685, 1.0296}

// adaptTo is the Bradford adaptation from white src to white dst (XYZ).
func adaptTo(src, dst [3]float64) mat3 {
	s, d := bradford.apply(src), bradford.apply(dst)
	inv, _ := bradford.inverse()
	return inv.mul(diag([3]float64{d[0] / s[0], d[1] / s[1], d[2] / s[2]})).mul(bradford)
}

// xyOf is an XYZ colour's chromaticity.
func xyOf(v [3]float64) (float64, float64) {
	sum := v[0] + v[1] + v[2]
	return v[0] / sum, v[1] / sum
}

// xyzOf is a chromaticity's XYZ of Y 1.
func xyzOf(x, y float64) [3]float64 { return [3]float64{x / y, 1, (1 - x - y) / y} }

// cctOf is a chromaticity's correlated colour temperature (McCamy).
func cctOf(x, y float64) float64 {
	n := (x - 0.3320) / (0.1858 - y)
	return float64(float64(float64(449*n)*n)*n) + float64(float64(3525*n)*n) + float64(6823.3*n) + 5520.33
}

// illuminantTemperatures are the colour temperatures of the EXIF light
// sources a DNG calibrates its matrices under.
var illuminantTemperatures = map[uint32]float64{
	1: 5500, 2: 4150, 3: 2850, 4: 5500, 9: 5500, 10: 6500, 11: 7500, 12: 6430, 13: 5000, 14: 4150,
	15: 3525, 16: 3000, 17: 2856, 18: 4874, 19: 6774, 20: 5503, 21: 6504, 22: 7504, 23: 5003, 24: 3200,
}

// dngColour is how a DNG's camera RGB renders to sRGB, as the DNG SDK
// renders it by default: divided by the neutral (white balanced) and
// clipped at 1, to linear ProPhoto RGB, through the exposure ramp (the
// baseline exposure, and the default shadows' black), through the tone
// curve keeping each pixel's hue, to linear sRGB, sRGB encoded.
type dngColour struct {
	grey         bool
	neutral      [3]float64
	toProPhoto   mat3
	fromProPhoto mat3
	ramp         exposureRamp
	tone         []float32
}

// cameraToXYZ is the matrix taking linear camera RGB to XYZ of D50, its
// neutral to D50's white.
func (c dngColour) cameraToXYZ() mat3 {
	return proPhotoToPCS.mul(c.toProPhoto).mul(diag([3]float64{1 / c.neutral[0], 1 / c.neutral[1], 1 / c.neutral[2]}))
}

// render is a pixel of linear camera RGB in sRGB bytes.
func (c dngColour) render(v [3]float64) [3]uint8 {
	if c.grey {
		g := srgbByte(toneAt(c.tone, c.ramp.at(v[0])))
		return [3]uint8{g, g, g}
	}
	for k := range v {
		v[k] = min(v[k]/c.neutral[k], 1)
	}
	p := c.toProPhoto.apply(v)
	for k := range p {
		p[k] = c.ramp.at(p[k])
	}
	out := c.fromProPhoto.apply(rgbTone(p, c.tone))
	return [3]uint8{srgbByte(out[0]), srgbByte(out[1]), srgbByte(out[2])}
}

// exposureRamp is the DNG SDK's exposure ramp: the baseline exposure's
// white brought to 1 and a black taken to 0 linearly, a quadratic toe
// about the black, clipped at 1.
type exposureRamp struct {
	black, slope, radius, qscale float64
}

// newExposureRamp is the ramp of an exposure (in stops) and a black of
// shadows thousandths.
func newExposureRamp(exposure, shadows float64) exposureRamp {
	white := 1 / gomath.Pow(2, max(exposure, 0))
	black := min(float64(shadows*0.001), float64(0.99*white))
	r := exposureRamp{black: black, slope: 1 / (white - black)}
	r.radius = min(float64(0.5*black), float64(1.0/16)/r.slope)
	if r.radius > 0 {
		r.qscale = r.slope / float64(4*r.radius)
	}
	return r
}

func (r exposureRamp) at(x float64) float64 {
	switch {
	case x <= r.black-r.radius:
		return 0
	case x >= r.black+r.radius:
		return min(float64((x-r.black)*r.slope), 1)
	}
	y := x - (r.black - r.radius)
	return float64(float64(r.qscale*y) * y)
}

// toneSteps are the intervals a tone table samples 0..1 at.
const toneSteps = 4096

// toneTable samples a tone curve (after darkening for a negative
// exposure, as the DNG SDK fakes one) at toneSteps intervals.
func toneTable(curve func(float64) float64, exposure float64) []float32 {
	slope := gomath.Pow(2, exposure)
	a := float64(16.0 / 9 * (1 - slope))
	b := slope - float64(0.5*a)
	c := 1 - a - b
	out := make([]float32, toneSteps+1)
	for i := range out {
		x := float64(float64(i) / toneSteps)
		if exposure < 0 {
			if x <= 0.25 {
				x = float64(x * slope)
			} else {
				x = float64(float64(float64(a*x)+b)*x) + c
			}
		}
		out[i] = float32(curve(x))
	}
	return out
}

// toneAt is a tone table at x, clipped to 0..1, interpolated linearly.
func toneAt(t []float32, x float64) float64 {
	y := float64(min(max(x, 0), 1) * toneSteps)
	i := min(int(y), toneSteps-1)
	f := y - float64(i)
	return float64(float64(t[i])*(1-f)) + float64(float64(t[i+1])*f)
}

// rgbTone is a pixel through a tone curve keeping its hue, as the DNG
// SDK's RefBaselineRGBTone does: its greatest and least channels through
// the curve, the middle one where it lay between them.
func rgbTone(p [3]float64, t []float32) [3]float64 {
	for k := range p {
		p[k] = min(max(p[k], 0), 1)
	}
	hi, lo := 0, 0
	for k := 1; k < 3; k++ {
		if p[k] > p[hi] {
			hi = k
		}
		if p[k] < p[lo] {
			lo = k
		}
	}
	if p[hi] == p[lo] {
		v := toneAt(t, p[hi])
		return [3]float64{v, v, v}
	}
	mid := 3 - hi - lo
	var out [3]float64
	out[hi], out[lo] = toneAt(t, p[hi]), toneAt(t, p[lo])
	out[mid] = out[lo] + float64((out[hi]-out[lo])*(p[mid]-p[lo]))/(p[hi]-p[lo])
	return out
}

// acr3At is the ACR3 default curve at x, interpolated linearly.
func acr3At(x float64) float64 {
	y := float64(min(max(x, 0), 1) * float64(len(acr3Curve)-1))
	i := min(int(y), len(acr3Curve)-2)
	f := y - float64(i)
	return float64(float64(acr3Curve[i])*(1-f)) + float64(float64(acr3Curve[i+1])*f)
}

// srgbSteps are the steps of linear light srgbByte encodes by.
const srgbSteps = 1 << 16

// srgbTable is linearToSRGB at each of srgbSteps steps of 0..1.
var srgbTable = sync.OnceValue(func() []uint8 {
	t := make([]uint8, srgbSteps)
	for i := range t {
		t[i] = linearToSRGB(float64(float64(i) / (srgbSteps - 1)))
	}
	return t
})

// srgbByte is linear light, clipped to 0..1, sRGB encoded by srgbTable.
func srgbByte(v float64) uint8 {
	return srgbTable()[int(min(max(float64(v*(srgbSteps-1)), 0), srgbSteps-1)+0.5)]
}

// dngColour reads how a DNG renders (DNG specification, chapter 6): the
// colourSpec its tags give.
func (t rawTIFF) dngColour(ifd0 map[uint16]ifdEntry, spp int) (dngColour, error) {
	exposure, err := t.numbers(ifd0, tagBaselineExposure, 0)
	if err != nil || len(exposure) != 1 {
		return dngColour{}, fmt.Errorf("%w: a baseline exposure of %v", ErrDamaged, exposure)
	}
	offset, err := t.numbers(ifd0, tagBaselineExposureOffset, 0)
	if err != nil || len(offset) != 1 {
		return dngColour{}, fmt.Errorf("%w: a baseline exposure offset of %v", ErrDamaged, offset)
	}
	s := colourSpec{stops: exposure[0] + offset[0], shadows: 5}
	if black, ok := t.first(ifd0, tagDefaultBlackRender); ok && black == 1 {
		s.shadows = 0
	}
	if s.curve, err = t.toneCurve(ifd0); err != nil {
		return dngColour{}, err
	}
	cm1, err := t.numbers(ifd0, tagColorMatrix1)
	if err != nil {
		return dngColour{}, err
	}
	if spp == 1 && len(cm1) != 9 {
		s.grey = true
		return s.colour()
	}
	matrix := func(tag uint16, def mat3) (mat3, error) {
		v, err := t.numbers(ifd0, tag)
		if err != nil {
			return mat3{}, err
		}
		switch len(v) {
		case 0:
			return def, nil
		case 9:
			return mat3(v), nil
		}
		return mat3{}, fmt.Errorf("%w: a matrix of %d values for three colours", ErrUnsupported, len(v))
	}
	tags := [2][3]uint16{{tagColorMatrix1, tagCameraCalibration1, tagForwardMatrix1}, {tagColorMatrix2, tagCameraCalibration2, tagForwardMatrix2}}
	for i, tg := range tags {
		if s.cm[i], err = matrix(tg[0], mat3{}); err != nil {
			return dngColour{}, err
		}
		if s.cc[i], err = matrix(tg[1], identity3); err != nil {
			return dngColour{}, err
		}
		if s.fm[i], err = matrix(tg[2], mat3{}); err != nil {
			return dngColour{}, err
		}
	}
	ab, err := t.numbers(ifd0, tagAnalogBalance, 1, 1, 1)
	if err != nil || len(ab) != 3 {
		return dngColour{}, fmt.Errorf("%w: an analog balance of %v", ErrDamaged, ab)
	}
	s.ab = [3]float64(ab)
	s.temps = [2]float64{illuminantTemperature(t, ifd0, tagCalibrationIllum1), illuminantTemperature(t, ifd0, tagCalibrationIllum2)}
	if s.neutral, err = t.numbers(ifd0, tagAsShotNeutral); err != nil {
		return dngColour{}, err
	}
	if s.whiteXY, err = t.numbers(ifd0, tagAsShotWhiteXY); err != nil {
		return dngColour{}, err
	}
	return s.colour()
}

// colourSpec is what a camera's colour rendering is made of, as a DNG
// gives it: the exposure in stops, the shadows' black, the tone curve,
// one sample a pixel (grey) or else the colour matrices, camera
// calibrations and forward matrices of its two illuminants (each's
// temperature), the analog balance, and the white as shot, a neutral
// (nil none) or else an xy (nil D50).
type colourSpec struct {
	stops, shadows float64
	curve          func(float64) float64
	grey           bool
	cm, cc, fm     [2]mat3
	temps          [2]float64
	ab             [3]float64
	neutral        []float64
	whiteXY        []float64
}

// colour is the rendering the spec makes, as the DNG SDK makes it: the
// colour matrices (and forward matrices, camera calibrations and analog
// balance) interpolated between their two illuminants by the white's
// temperature, the white found from the neutral (or white xy), camera
// RGB taken to XYZ of D50 and on to linear sRGB.
func (s colourSpec) colour() (dngColour, error) {
	out := dngColour{grey: s.grey, ramp: newExposureRamp(s.stops, s.shadows), tone: toneTable(s.curve, s.stops)}
	if s.grey {
		return out, nil
	}
	cm, cc, fm := s.cm, s.cc, s.fm
	if cm[0] == (mat3{}) {
		return dngColour{}, fmt.Errorf("%w: no colour matrix", ErrDamaged)
	}
	two := cm[1] != (mat3{})
	t1, t2 := s.temps[0], s.temps[1]
	weight := func(temp float64) float64 {
		if !two || t1 <= 0 || t2 <= 0 || t1 == t2 {
			return 1
		}
		g := (1/temp - 1/t2) / (1/t1 - 1/t2)
		return min(max(g, 0), 1)
	}
	mix := func(m [2]mat3, g float64) mat3 {
		if !two || m[1] == (mat3{}) {
			return m[0]
		}
		var out mat3
		for i := range out {
			out[i] = float64(g*m[0][i]) + float64((1-g)*m[1][i])
		}
		return out
	}
	toCamera := func(g float64) mat3 { return diag(s.ab).mul(mix(cc, g)).mul(mix(cm, g)) }
	neutral := s.neutral
	wx, wy, g := 0.3457, 0.3585, 1.0
	switch {
	case len(neutral) == 3:
		for range 30 {
			g = weight(cctOf(wx, wy))
			inv, ok := toCamera(g).inverse()
			if !ok {
				return dngColour{}, fmt.Errorf("%w: a colour matrix of no inverse", ErrDamaged)
			}
			nx, ny := xyOf(inv.apply([3]float64(neutral)))
			if d := float64((nx-wx)*(nx-wx)) + float64((ny-wy)*(ny-wy)); d < 1e-14 {
				break
			}
			wx, wy = nx, ny
		}
	case neutral == nil:
		if len(s.whiteXY) == 2 {
			wx, wy = s.whiteXY[0], s.whiteXY[1]
		}
		g = weight(cctOf(wx, wy))
		n := toCamera(g).apply(xyzOf(wx, wy))
		top := max(n[0], n[1], n[2])
		neutral = []float64{n[0] / top, n[1] / top, n[2] / top}
	default:
		return dngColour{}, fmt.Errorf("%w: an as-shot neutral of %d values", ErrDamaged, len(neutral))
	}
	for _, v := range neutral {
		if !(v > 0) {
			return dngColour{}, fmt.Errorf("%w: an as-shot neutral of %v", ErrDamaged, neutral)
		}
	}
	out.neutral = [3]float64(neutral)
	var toXYZ mat3
	if f := mix(fm, g); f != (mat3{}) {
		abcc := diag(s.ab).mul(mix(cc, g))
		inv, ok := abcc.inverse()
		if !ok {
			return dngColour{}, fmt.Errorf("%w: a camera calibration of no inverse", ErrDamaged)
		}
		ref := inv.apply(out.neutral)
		toXYZ = f.mul(diag([3]float64{1 / ref[0], 1 / ref[1], 1 / ref[2]})).mul(inv)
	} else {
		inv, ok := toCamera(g).inverse()
		if !ok {
			return dngColour{}, fmt.Errorf("%w: a colour matrix of no inverse", ErrDamaged)
		}
		toXYZ = adaptTo(xyzOf(wx, wy), pcsWhite).mul(inv)
		toXYZ = toXYZ.scale(1 / toXYZ.apply(out.neutral)[1])
	}
	fromPCS, _ := proPhotoToPCS.inverse()
	srgbFromPCS, _ := srgbToPCS.inverse()
	out.toProPhoto = fromPCS.mul(toXYZ).mul(diag(out.neutral))
	out.fromProPhoto = srgbFromPCS.mul(proPhotoToPCS)
	return out, nil
}

// toneCurve is the tone curve a DNG renders by: its profile's
// (ProfileToneCurve, points of input and output joined by the DNG SDK's
// spline), else the ACR3 default.
func (t rawTIFF) toneCurve(ifd0 map[uint16]ifdEntry) (func(float64) float64, error) {
	points, err := t.numbers(ifd0, tagProfileToneCurve)
	if err != nil {
		return nil, err
	}
	if points == nil {
		return acr3At, nil
	}
	if len(points) < 4 || len(points)%2 != 0 {
		return nil, fmt.Errorf("%w: a tone curve of %d values", ErrDamaged, len(points))
	}
	var xs, ys []float64
	for i := 0; i < len(points); i += 2 {
		if i > 0 && points[i] <= points[i-2] {
			return nil, fmt.Errorf("%w: a tone curve's inputs not rising", ErrDamaged)
		}
		xs, ys = append(xs, points[i]), append(ys, points[i+1])
	}
	return newSpline(xs, ys).at, nil
}

// illuminantTemperature is the temperature of the light source a tag
// names, 0 for one it does not know.
func illuminantTemperature(t rawTIFF, ifd0 map[uint16]ifdEntry, tag uint16) float64 {
	v, _ := t.first(ifd0, tag)
	return illuminantTemperatures[v]
}
