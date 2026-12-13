package confined

import (
	"math"
	"testing"
)

// standardXTrans is the X-Trans pattern of Fujifilm's cameras from the raw
// image's origin, row by row.
var standardXTrans = cfa{rows: 6, cols: 6, colour: []int{
	1, 1, 0, 1, 1, 2,
	1, 1, 2, 1, 1, 0,
	2, 0, 1, 0, 2, 1,
	1, 1, 2, 1, 1, 0,
	1, 1, 0, 1, 1, 2,
	0, 2, 1, 2, 0, 1,
}}

// mosaic is scene, w x h, sampled through pattern c.
func mosaic(scene func(x, y int) [3]float32, w, h int, c cfa) samplePlane {
	p := samplePlane{w: w, h: h, spp: 1, v: make([]float32, w*h)}
	for y := range h {
		for x := range w {
			p.v[y*w+x] = scene(x, y)[c.at(x, y)]
		}
	}
	return p
}

// sceneError is the greatest and the mean difference of a demosaiced
// image from scene, over its pixels at least margin from its edges.
func sceneError(img rgbPlane, scene func(x, y int) [3]float32, margin int) (float64, float64) {
	worst, sum, n := 0.0, 0.0, 0
	for y := margin; y < img.h-margin; y++ {
		for x := margin; x < img.w-margin; x++ {
			want := scene(x, y)
			for k := range 3 {
				d := math.Abs(float64(img.v[3*(y*img.w+x)+k] - want[k]))
				worst = max(worst, d)
				sum += d
				n++
			}
		}
	}
	return worst, sum / float64(n)
}

// Markesteijn's demosaic is taken for the X-Trans pattern and its
// shifts, not for a Bayer pattern nor a 6x6 one of other counts.
func TestMarkesteijnTakesXTransPatterns(t *testing.T) {
	shifted := cfa{rows: 6, cols: 6, colour: make([]int, 36)}
	for y := range 6 {
		for x := range 6 {
			shifted.colour[y*6+x] = standardXTrans.at(x+2, y+3)
		}
	}
	allGreen := cfa{rows: 6, cols: 6, colour: make([]int, 36)}
	for i := range allGreen.colour {
		allGreen.colour[i] = 1
	}
	allGreen.colour[0], allGreen.colour[7] = 0, 2
	for name, c := range map[string]struct {
		c    cfa
		want bool
	}{"X-Trans": {standardXTrans, true}, "X-Trans shifted": {shifted, true}, "Bayer": {bayer(0), false}, "6x6 mostly green": {allGreen, false}} {
		if got := isXTrans(c.c); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// A flat colour, an X-Trans mosaic of it at any shift, demosaics to
// that colour everywhere, its edges too.
func TestMarkesteijnKeepsAFlatColour(t *testing.T) {
	for _, colour := range [][3]float32{{0.5, 0.5, 0.5}, {0.8, 0.3, 0.1}, {0.05, 0.6, 0.9}} {
		scene := func(int, int) [3]float32 { return colour }
		for _, shift := range []int{0, 1, 4} {
			c := cfa{rows: 6, cols: 6, colour: make([]int, 36)}
			for y := range 6 {
				for x := range 6 {
					c.colour[y*6+x] = standardXTrans.at(x+shift, y+shift)
				}
			}
			img, err := demosaic(mosaic(scene, 72, 60, c), c, srgbToPCS)
			if err != nil {
				t.Fatal(err)
			}
			if worst, _ := sceneError(img, scene, 0); worst > 1e-5 {
				t.Errorf("%v shifted %d: off by up to %g", colour, shift, worst)
			}
		}
	}
}

// Step edges, vertical, horizontal and diagonal, demosaic with no
// zipper: each row (column, diagonal) by an edge varies along it by
// next to nothing, where the mean of the nearest colours varies by
// tenths; between two greys with no false colour, every pixel grey
// past the outer ones filled from their neighbours.
// (A diagonal edge between two colours is LibRaw's diagonal scene of
// TestMarkesteijnDemosaicsAsLibRawDoes.)
func TestMarkesteijnEdgesHaveNoZipperNorFalseColour(t *testing.T) {
	const w, h = 96, 96
	grey := [2][3]float32{{0.1, 0.1, 0.1}, {0.7, 0.7, 0.7}}
	coloured := [2][3]float32{{0.7, 0.3, 0.2}, {0.2, 0.5, 0.6}}
	for _, c := range []struct {
		name   string
		sides  [2][3]float32
		edge   string
		chroma bool
	}{
		{"grey vertical", grey, "vertical", true},
		{"grey horizontal", grey, "horizontal", true},
		{"grey diagonal", grey, "diagonal", true},
		{"coloured vertical", coloured, "vertical", false},
		{"coloured horizontal", coloured, "horizontal", false},
	} {
		onEdge := func(d, s int) (int, int) {
			switch c.edge {
			case "vertical":
				return 47 + d, s
			case "horizontal":
				return s, 50 + d
			}
			return s, 97 + d - s
		}
		scene := func(x, y int) [3]float32 {
			switch {
			case c.edge == "vertical" && x >= 47, c.edge == "horizontal" && y >= 50, c.edge == "diagonal" && x+y >= 97:
				return c.sides[1]
			}
			return c.sides[0]
		}
		p := mosaic(scene, w, h, standardXTrans)
		img, err := demosaic(p, standardXTrans, srgbToPCS)
		if err != nil {
			t.Fatal(err)
		}
		along := func(img rgbPlane) float64 {
			worst := 0.0
			for k := range 3 {
				for d := -3; d <= 3; d++ {
					lo, hi := math.Inf(1), math.Inf(-1)
					for s := range w {
						x, y := onEdge(d, s)
						if x < xtransBorder || y < xtransBorder || x >= w-xtransBorder || y >= h-xtransBorder {
							continue
						}
						v := float64(img.v[3*(y*w+x)+k])
						lo, hi = min(lo, v), max(hi, v)
					}
					worst = max(worst, hi-lo)
				}
			}
			return worst
		}
		if zipper, ref := along(img), along(nearestDemosaic(p, standardXTrans)); zipper > 1e-3 || ref < 0.1 {
			t.Errorf("%s: varies along the edge by %g (the nearest colours' mean by %g)", c.name, zipper, ref)
		}
		if !c.chroma {
			continue
		}
		chroma := 0.0
		for y := xtransBorder; y < h-xtransBorder; y++ {
			for x := xtransBorder; x < w-xtransBorder; x++ {
				i := 3 * (y*w + x)
				chroma = max(chroma, math.Abs(float64(img.v[i]-img.v[i+1])), math.Abs(float64(img.v[i+2]-img.v[i+1])))
			}
		}
		if chroma > 1e-3 {
			t.Errorf("%s: false colour up to %g", c.name, chroma)
		}
	}
}

// libRawScenes are scenes LibRaw 0.22.3 demosaiced through the X-Trans
// pattern, as an X-T3's 14-bit RAFs of 768x528 (the visible 756x516
// from (6, 6)), by xtrans_interpolate(1) (dcraw_emu -4 -o 0 -r 1 1 1 1
// -k 0 -S 16383 -q 2 -j): its greatest difference from the scene over
// the pixels at least 20 from the edges, its mean, and the samples off
// by more than a tenth.
var libRawScenes = []struct {
	name        string
	scene       func(x, y int) [3]float64
	worst, mean float64
	offTenth    int
}{
	{"a vertical edge", func(x, _ int) [3]float64 {
		if x >= 301 {
			return [3]float64{0.2, 0.5, 0.6}
		}
		return [3]float64{0.7, 0.3, 0.2}
	}, 0, 0.000009, 0},
	{"a diagonal edge", func(x, y int) [3]float64 {
		if x+y >= 400 {
			return [3]float64{0.2, 0.5, 0.6}
		}
		return [3]float64{0.7, 0.3, 0.2}
	}, 0.3500, 0.000238, 602},
	{"a disc on gradients", func(x, y int) [3]float64 {
		dx, dy := float64(x-380), float64(y-260)
		if dx*dx+dy*dy < 150*150 {
			return [3]float64{0.15, 0.6, 0.25}
		}
		return [3]float64{0.1 + float64(x)/1600, 0.3, 0.5 - float64(y)/1600}
	}, 0.3857, 0.000403, 1849},
	{"waves", func(x, y int) [3]float64 {
		v := 0.5 + 0.3*math.Sin(float64(x)*0.08+float64(y)*0.03)
		return [3]float64{v, 0.4 + 0.2*math.Cos(float64(y)*0.05), 1 - v}
	}, 0.0121, 0.001373, 0},
}

// Markesteijn's demosaic follows LibRaw 0.22.3's on scenes it
// demosaiced (libRawScenes), its CIELab by the X-T3's matrix as
// LibRaw's cielab takes it (the colour table's, its rows to sRGB
// summing to one): off from each scene by no more than LibRaw's
// greatest difference and a hundredth, in the mean by no more than a
// fifth of a thousandth more, and by more than a tenth at no more
// samples than LibRaw and a twentieth.
func TestMarkesteijnDemosaicsAsLibRawDoes(t *testing.T) {
	const w, h, margin = 768, 528, 20
	cam := cameraOfMaker(t, "Fujifilm", "X-T3")
	var xyzToCam mat3
	for i := range xyzToCam {
		xyzToCam[i] = float64(cam.XYZ[i]) / 10000
	}
	srgbToXYZ := mat3{0.412453, 0.357580, 0.180423, 0.212671, 0.715160, 0.072169, 0.019334, 0.119193, 0.950227}
	camFromSRGB := xyzToCam.mul(srgbToXYZ)
	for r := range 3 {
		sum := camFromSRGB[3*r] + camFromSRGB[3*r+1] + camFromSRGB[3*r+2]
		for k := range 3 {
			camFromSRGB[3*r+k] /= sum
		}
	}
	srgbFromCam, ok := camFromSRGB.inverse()
	if !ok {
		t.Fatal("the X-T3's matrix has no inverse")
	}
	d65 := srgbToXYZ.apply([3]float64{1, 1, 1})
	toXYZ := diag([3]float64{pcsWhite[0] / d65[0], pcsWhite[1] / d65[1], pcsWhite[2] / d65[2]}).mul(srgbToXYZ).mul(srgbFromCam)
	for _, c := range libRawScenes {
		scene := func(x, y int) [3]float32 {
			v := c.scene(x, y)
			for k := range v {
				v[k] = math.Round(v[k]*16383) / 16383
			}
			return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
		}
		img, err := demosaic(mosaic(scene, w, h, standardXTrans), standardXTrans, toXYZ)
		if err != nil {
			t.Fatal(err)
		}
		worst, mean := sceneError(img, scene, margin)
		off := 0
		for y := margin; y < h-margin; y++ {
			for x := margin; x < w-margin; x++ {
				want := scene(x, y)
				for k := range 3 {
					if math.Abs(float64(img.v[3*(y*w+x)+k]-want[k])) > 0.1 {
						off++
					}
				}
			}
		}
		if worst > c.worst+0.01 || mean > c.mean+0.0002 || off > c.offTenth+c.offTenth/20 {
			t.Errorf("%s: off by %g at most, %g in the mean, by a tenth at %d samples; LibRaw by %g, %g, %d", c.name, worst, mean, off, c.worst, c.mean, c.offTenth)
		}
	}
}

// A coloured scene of edges and gradients demosaics closer to it than
// the mean of the nearest colours does, exactly away from its edges.
func TestMarkesteijnFollowsAColouredScene(t *testing.T) {
	scene := func(x, y int) [3]float32 {
		if (x/24+y/24)%2 == 0 {
			return [3]float32{0.7, 0.2, 0.1}
		}
		return [3]float32{0.1, 0.3 + float32(x)/400, 0.6}
	}
	p := mosaic(scene, 96, 96, standardXTrans)
	img, err := demosaic(p, standardXTrans, srgbToPCS)
	if err != nil {
		t.Fatal(err)
	}
	_, mean := sceneError(img, scene, xtransBorder)
	_, refMean := sceneError(nearestDemosaic(p, standardXTrans), scene, xtransBorder)
	if mean > refMean/3 {
		t.Errorf("off by %g in the mean, the nearest colours' mean by %g", mean, refMean)
	}
	for _, at := range [][2]int{{12, 12}, {36, 12}, {60, 36}, {84, 84}} {
		got := img.v[3*(at[1]*96+at[0]) : 3*(at[1]*96+at[0])+3]
		want := scene(at[0], at[1])
		for k := range 3 {
			if math.Abs(float64(got[k]-want[k])) > 0.01 {
				t.Errorf("at %v: %v, want %v", at, got, want)
				break
			}
		}
	}
}

// nearestDemosaic is p demosaiced by the mean of the nearest pixels of
// each colour.
func nearestDemosaic(p samplePlane, c cfa) rgbPlane {
	out := rgbPlane{w: p.w, h: p.h, v: make([]float32, 3*p.w*p.h)}
	at := func(x, y int) float64 {
		return float64(p.v[min(max(y, 0), p.h-1)*p.w+min(max(x, 0), p.w-1)])
	}
	for y := range p.h {
		for x := range p.w {
			own := c.at(x, y)
			var v [3]float64
			v[own] = at(x, y)
			nearest(&v, own, c, x, y, at)
			for k := range 3 {
				out.v[3*(y*p.w+x)+k] = float32(v[k])
			}
		}
	}
	return out
}
