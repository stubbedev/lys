package confined

import "testing"

// Chroma sampled every second coordinate is upsampled as OpenEXR's
// RgbaInputFile does it: a sample keeps its value, and a coordinate
// between samples is OpenEXR's 27-tap filter over the samples around
// it, so one lone sample spreads to its neighbours as the filter's
// weights; past the ends the nearest sample repeats, whether the
// window begins on a sample or between two.
func TestChromaIsUpsampledWithOpenEXRsFilter(t *testing.T) {
	const count, lone = 21, 10
	at := func(k int) float32 {
		if k == lone {
			return 1
		}
		return 0
	}
	out := make([]float32, 2*count-1)
	upsample(out, len(out), 0, 2, at, count)
	for i, v := range out {
		want := float32(0)
		switch d := i - 2*lone; {
		case d == 0:
			want = 1
		case d%2 != 0 && d >= -13 && d <= 13:
			want = float32(chromaTaps[(max(d, -d)-1)/2])
		}
		if v != want {
			t.Errorf("at %d the lone sample's response is %v, want %v", i, v, want)
		}
	}
	flat := func(int) float32 { return 0.5 }
	for _, lo := range []int{-3, 0, 1} {
		out := make([]float32, 9)
		upsample(out, len(out), lo, 2, flat, samples(lo, len(out), 2))
		for i, v := range out {
			if d := v - 0.5; d > 1e-5 || d < -1e-5 {
				t.Errorf("from %d, a flat chroma upsamples at %d to %v, want 0.5", lo, i, v)
			}
		}
	}
}

// A pixel far more saturated than its diagonal neighbours is
// desaturated as OpenEXR's RgbaInputFile does, to a quarter of the way
// from their mean saturation to 1, its luminance kept; one among
// neighbours as saturated as it is left alone.
func TestAChromaFringeIsDesaturated(t *testing.T) {
	c := &chroma{w: 3, h: 3, yw: rec709.luminanceWeights()}
	lum := func(rgb []float32) float64 {
		return float64(float64(rgb[0])*c.yw[0]) + float64(float64(rgb[1])*c.yw[1]) + float64(float64(rgb[2])*c.yw[2])
	}
	gray := floatPicture{w: 3, h: 3, rgb: make([]float32, 27)}
	for i := range gray.rgb {
		gray.rgb[i] = 0.5
	}
	copy(gray.rgb[12:15], []float32{1, 0, 0})
	before := lum(gray.rgb[12:15])
	c.fixSaturation(gray)
	centre := gray.rgb[12:15]
	if s := saturation(centre[0], centre[1], centre[2]); s < 0.75-1e-6 || s > 0.75+1e-6 {
		t.Errorf("a red among grays has saturation %v after, want 0.75", s)
	}
	if d := lum(centre) - before; d > 1e-6 || d < -1e-6 {
		t.Errorf("desaturating moved luminance from %v to %v", before, lum(centre))
	}
	red := floatPicture{w: 3, h: 3, rgb: make([]float32, 27)}
	for i := 0; i < len(red.rgb); i += 3 {
		copy(red.rgb[i:], []float32{1, 0, 0})
	}
	c.fixSaturation(red)
	if got := red.rgb[12:15]; got[0] != 1 || got[1] != 0 || got[2] != 0 {
		t.Errorf("a red among reds is %v after, want it untouched", got)
	}
}

// The luminance weights of a picture's primaries are the Y row of their
// RGB to XYZ matrix: Rec. 709's and ACES's as their standards give.
func TestPrimariesGiveTheirStandardsLuminanceWeights(t *testing.T) {
	for name, c := range map[string]struct {
		primaries chromaticities
		want      [3]float64
	}{
		"rec709": {rec709, [3]float64{0.2126390059, 0.7151686788, 0.0721923154}},
		"aces":   {chromaticities{0.7347, 0.2653, 0, 1, 0.0001, -0.077, 0.32168, 0.33767}, [3]float64{0.3439664498, 0.7281660966, -0.0721325464}},
	} {
		got := c.primaries.luminanceWeights()
		for k := range got {
			if d := got[k] - c.want[k]; d > 1e-6 || d < -1e-6 {
				t.Errorf("%s weights are %v, want %v", name, got, c.want)
				break
			}
		}
	}
}
