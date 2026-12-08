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

// xyzD50 is D50's white.
var xyzD50 = [3]float64{0.96422, 1, 0.82521}

// d50ToSRGB takes XYZ of a D50 white to linear sRGB (D65), Bradford
// adapted.
var d50ToSRGB = mat3{
	3.1338561, -1.6168667, -0.4906146,
	-0.9787684, 1.9161415, 0.0334540,
	0.0719453, -0.2289914, 1.4052427,
}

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

// dngColour is how a DNG's camera RGB renders to sRGB: divided by the
// neutral (white balanced) and clipped at 1, through a matrix to linear
// sRGB, scaled by the baseline exposure, sRGB encoded.
type dngColour struct {
	grey     bool
	neutral  [3]float64
	toSRGB   mat3
	exposure float64
}

// render is a pixel of linear camera RGB in sRGB bytes.
func (c dngColour) render(v [3]float64) [3]uint8 {
	if c.grey {
		g := srgbByte(float64(v[0] * c.exposure))
		return [3]uint8{g, g, g}
	}
	for k := range v {
		v[k] = min(v[k]/c.neutral[k], 1)
	}
	out := c.toSRGB.apply(v)
	return [3]uint8{srgbByte(float64(out[0] * c.exposure)), srgbByte(float64(out[1] * c.exposure)), srgbByte(float64(out[2] * c.exposure))}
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

// dngColour reads how a DNG renders (DNG specification, chapter 6): its
// colour matrices (and forward matrices, camera calibrations and analog
// balance) interpolated between their two illuminants by the white's
// temperature, the white found from the as-shot neutral (or white xy),
// camera RGB taken to XYZ of D50 and on to linear sRGB.
func (t rawTIFF) dngColour(ifd0 map[uint16]ifdEntry, spp int) (dngColour, error) {
	exposure, err := t.numbers(ifd0, tagBaselineExposure, 0)
	if err != nil || len(exposure) != 1 {
		return dngColour{}, fmt.Errorf("%w: a baseline exposure of %v", ErrDamaged, exposure)
	}
	out := dngColour{exposure: gomath.Pow(2, exposure[0])}
	cm1, err := t.numbers(ifd0, tagColorMatrix1)
	if err != nil {
		return dngColour{}, err
	}
	if spp == 1 && len(cm1) != 9 {
		out.grey = true
		return out, nil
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
	var cm, cc, fm [2]mat3
	tags := [2][3]uint16{{tagColorMatrix1, tagCameraCalibration1, tagForwardMatrix1}, {tagColorMatrix2, tagCameraCalibration2, tagForwardMatrix2}}
	for i, tg := range tags {
		if cm[i], err = matrix(tg[0], mat3{}); err != nil {
			return dngColour{}, err
		}
		if cc[i], err = matrix(tg[1], identity3); err != nil {
			return dngColour{}, err
		}
		if fm[i], err = matrix(tg[2], mat3{}); err != nil {
			return dngColour{}, err
		}
	}
	if cm[0] == (mat3{}) {
		return dngColour{}, fmt.Errorf("%w: no colour matrix", ErrDamaged)
	}
	two := cm[1] != (mat3{})
	ab, err := t.numbers(ifd0, tagAnalogBalance, 1, 1, 1)
	if err != nil || len(ab) != 3 {
		return dngColour{}, fmt.Errorf("%w: an analog balance of %v", ErrDamaged, ab)
	}
	t1, t2 := illuminantTemperature(t, ifd0, tagCalibrationIllum1), illuminantTemperature(t, ifd0, tagCalibrationIllum2)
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
	toCamera := func(g float64) mat3 { return diag([3]float64(ab)).mul(mix(cc, g)).mul(mix(cm, g)) }
	neutral, err := t.numbers(ifd0, tagAsShotNeutral)
	if err != nil {
		return dngColour{}, err
	}
	wx, wy, g := xyzD50[0]/(xyzD50[0]+1+xyzD50[2]), 1/(xyzD50[0]+1+xyzD50[2]), 1.0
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
		xy, err := t.numbers(ifd0, tagAsShotWhiteXY)
		if err != nil {
			return dngColour{}, err
		}
		if len(xy) == 2 {
			wx, wy = xy[0], xy[1]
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
		abcc := diag([3]float64(ab)).mul(mix(cc, g))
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
		toXYZ = adaptTo(xyzOf(wx, wy), xyzD50).mul(inv)
		toXYZ = toXYZ.scale(1 / toXYZ.apply(out.neutral)[1])
	}
	out.toSRGB = d50ToSRGB.mul(toXYZ).mul(diag(out.neutral))
	return out, nil
}

// illuminantTemperature is the temperature of the light source a tag
// names, 0 for one it does not know.
func illuminantTemperature(t rawTIFF, ifd0 map[uint16]ifdEntry, tag uint16) float64 {
	v, _ := t.first(ifd0, tag)
	return illuminantTemperatures[v]
}
