package icc_test

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/icctest"
)

var (
	adobeColorants = [3][3]float64{{0.6097, 0.3111, 0.0195}, {0.2053, 0.6257, 0.0609}, {0.1492, 0.0632, 0.7446}}
	proColorants   = [3][3]float64{{0.7977, 0.2880, 0}, {0.1352, 0.7119, 0}, {0.0313, 0.0001, 0.8249}}
)

func shaper(c [3][3]float64, trc []byte) []byte {
	return icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], trc)...)
}

func srgbProfile() []byte { return shaper(icctest.SRGBColorants, icctest.SRGBCurve()) }

func parse(t *testing.T, data []byte) *icc.Profile {
	t.Helper()
	p, err := icc.Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return p
}

// The colours of matrix/TRC profiles convert to where Little CMS 2.19.1
// (transicc -t0 -c0 -n, to Argyll's version 2 sRGB.icm) puts them, of
// a gamma curve, a sampled curve, a parametric grey curve.
func TestMatrixProfilesConvertAsLittleCMSDoes(t *testing.T) {
	rgbIn := [][]float32{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {51, 128, 204}, {230, 25, 102}}
	for _, c := range []struct {
		name    string
		profile []byte
		in      [][]float32
		want    [][3]float64
	}{
		{"adobe", shaper(adobeColorants, icctest.Gamma(2.2)), rgbIn, [][3]float64{
			{255, 0, 0.1984}, {0, 255, 0}, {0.1012, 0, 255}, {0, 129.0234, 207.7510}, {255, 17.9922, 104.1401},
		}},
		{"prophoto", shaper(proColorants, icctest.Sampled(256, func(x float64) float64 { return math.Pow(x, 1.8) })), rgbIn, [][3]float64{
			{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {0, 157.9572, 222.3035}, {255, 0, 127.4475},
		}},
		{"srgb", srgbProfile(), rgbIn, [][3]float64{
			{255, 0, 0.0506}, {0, 255, 0.1984}, {0, 0, 255}, {50.9533, 128.0039, 204.0350}, {230.0117, 24.9728, 102.0233},
		}},
		{"grey", icctest.Profile("GRAY", "XYZ ", icctest.Tag{Sig: "kTRC", Body: icctest.Para(0, 1.8)}), [][]float32{{0}, {64}, {128}, {204}, {255}}, [][3]float64{
			{0, 0, 0}, {81.3696, 81.3696, 81.3696}, {146.4047, 146.4047, 146.4047}, {213.5409, 213.5447, 213.5409}, {255, 255, 255},
		}},
	} {
		p := parse(t, c.profile)
		conv := p.Converter()
		for i, in := range c.in {
			unit := make([]float32, len(in))
			for k, v := range in {
				unit[k] = v / 255
			}
			r, g, b := p.ToSRGB(unit)
			for k, got := range []float32{r, g, b} {
				if d := math.Abs(float64(got*255) - c.want[i][k]); d > 0.25 {
					t.Errorf("%s %v: channel %d is %.3f, Little CMS %.3f", c.name, in, k, got*255, c.want[i][k])
				}
			}
			in3 := [3]uint8{uint8(in[0]), uint8(in[0]), uint8(in[0])}
			if len(in) == 3 {
				in3 = [3]uint8{uint8(in[0]), uint8(in[1]), uint8(in[2])}
			}
			cr, cg, cb := conv.RGB(in3[0], in3[1], in3[2])
			for k, got := range []uint8{cr, cg, cb} {
				if d := math.Abs(float64(got) - c.want[i][k]); d > 0.75 {
					t.Errorf("%s %v: the converter's channel %d is %d, Little CMS %.3f", c.name, in, k, got, c.want[i][k])
				}
			}
		}
	}
}

// An sRGB profile is the identity, and converting by it changes no
// byte; a wider space is not.
func TestAnSRGBProfileIsTheIdentity(t *testing.T) {
	p := parse(t, srgbProfile())
	if !p.Identity() {
		t.Fatal("an sRGB profile is not the identity")
	}
	conv := p.Converter()
	for v := range 256 {
		b := uint8(v)
		if r, g, bl := conv.RGB(b, b, b); r != b || g != b || bl != b {
			t.Fatalf("sRGB grey %d converts to %d %d %d", v, r, g, bl)
		}
	}
	for _, other := range [][]byte{shaper(adobeColorants, icctest.Gamma(2.2)), shaper(icctest.SRGBColorants, icctest.Gamma(1.8))} {
		if parse(t, other).Identity() {
			t.Error("a profile other than sRGB is the identity")
		}
	}
}

// The profiles the small parser leaves to the confined transform are
// ErrUnsupported, and ones whose bytes are wrong ErrDamaged.
func TestProfilesItDoesNotConvertByAreRefused(t *testing.T) {
	table := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[0], 0.5, 0.5} }}
	srgbTags := icctest.Shaper(icctest.SRGBColorants[0], icctest.SRGBColorants[1], icctest.SRGBColorants[2], icctest.SRGBCurve())
	truncated := srgbProfile()
	binary.BigEndian.PutUint32(truncated, uint32(len(truncated)+1))
	tagPast := srgbProfile()
	binary.BigEndian.PutUint32(tagPast[132+8:], 1<<20)
	tooManyTags := srgbProfile()
	binary.BigEndian.PutUint32(tooManyTags[128:], 1000)
	for _, c := range []struct {
		name    string
		profile []byte
		want    error
	}{
		{"a table beside the matrix", icctest.Profile("RGB ", "XYZ ", append(srgbTags, icctest.Tag{Sig: "A2B0", Body: table.Lut16()})...), icc.ErrUnsupported},
		{"CMYK", icctest.Profile("CMYK", "Lab ", icctest.Tag{Sig: "A2B0", Body: table.Lut8()}), icc.ErrUnsupported},
		{"a Lab connection space", icctest.Profile("RGB ", "Lab ", srgbTags...), icc.ErrUnsupported},
		{"a Lab device", icctest.Profile("Lab ", "XYZ "), icc.ErrUnsupported},
		{"past 4 MiB", append(srgbProfile(), make([]byte, 4<<20)...), icc.ErrUnsupported},
		{"no signature", make([]byte, 200), icc.ErrDamaged},
		{"shorter than its size", truncated, icc.ErrDamaged},
		{"a tag past its end", tagPast, icc.ErrDamaged},
		{"more tags than it holds", tooManyTags, icc.ErrDamaged},
		{"no green colorant", icctest.Profile("RGB ", "XYZ ", srgbTags[0], srgbTags[2], srgbTags[3], srgbTags[4], srgbTags[5]), icc.ErrDamaged},
		{"no grey curve", icctest.Profile("GRAY", "XYZ "), icc.ErrDamaged},
		{"a curve of no type", shaper(icctest.SRGBColorants, []byte("text\x00\x00\x00\x00\x00\x00\x00\x00")), icc.ErrDamaged},
		{"a curve longer than its tag", shaper(icctest.SRGBColorants, icctest.Sampled(16, math.Sqrt)[:20]), icc.ErrDamaged},
		{"a parametric curve of gamma 0", shaper(icctest.SRGBColorants, icctest.Para(1, 0, 1, 0)), icc.ErrDamaged},
		{"a parametric curve of slope 0", shaper(icctest.SRGBColorants, icctest.Para(1, 2.2, 0, 0)), icc.ErrDamaged},
		{"a parametric curve of function 5", shaper(icctest.SRGBColorants, icctest.Para(5, 2.2)), icc.ErrDamaged},
	} {
		if _, err := icc.Parse(c.profile); !errors.Is(err, c.want) {
			t.Errorf("%s: Parse is %v, want %v", c.name, err, c.want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(srgbProfile())
	f.Add(shaper(proColorants, icctest.Sampled(64, math.Sqrt)))
	f.Add(icctest.Profile("GRAY", "XYZ ", icctest.Tag{Sig: "kTRC", Body: icctest.Para(4, 2.4, 1/1.055, 0.055/1.055, 1/12.92, 0.04045, 0, 0)}))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := icc.Parse(data)
		if err != nil {
			if !errors.Is(err, icc.ErrUnsupported) && !errors.Is(err, icc.ErrDamaged) {
				t.Fatalf("Parse failed with %v, neither unsupported nor damaged", err)
			}
			return
		}
		in := []float32{0.5, 0.25, 1}
		r, g, b := p.ToSRGB(in[:p.Channels()])
		for _, v := range []float32{r, g, b} {
			if !(v >= 0 && v <= 1) {
				t.Fatalf("a colour converts to %v, outside 0..1", v)
			}
		}
		p.Converter().RGB(255, 0, 128)
		p.Identity()
	})
}
