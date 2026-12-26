package filmgrain

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

	"github.com/stubbedev/lys/lib/testbuild"
)

const (
	fgStride     = 256
	fgLumaStride = 512
)

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func genData(r *dsptest.Rng, in *dsptest.Hash) *levels.FilmGrainData {
	d := &levels.FilmGrainData{}
	d.Seed = uint32(r.Intn(65536))
	if r.Intn(3) != 0 {
		d.NumYPoints = r.Range(1, 14)
	}
	d.ChromaScalingFromLuma = r.Intn(4) == 0
	for k := range d.NumUVPoints {
		if r.Intn(3) != 0 {
			d.NumUVPoints[k] = r.Range(1, 10)
		}
	}
	d.ScalingShift = r.Range(8, 11)
	d.ArCoeffLag = r.Range(0, 3)
	for i := range d.ArCoeffsY {
		d.ArCoeffsY[i] = int8(r.Range(-128, 127))
	}
	for k := range d.ArCoeffsUV {
		for i := range d.ArCoeffsUV[k] {
			d.ArCoeffsUV[k][i] = int8(r.Range(-128, 127))
		}
	}
	d.ArCoeffShift = uint64(r.Range(6, 9))
	d.GrainScaleShift = r.Range(0, 3)
	for k := range 2 {
		d.UVMult[k] = r.Range(-128, 127)
		d.UVLumaMult[k] = r.Range(-128, 127)
		d.UVOffset[k] = r.Range(-256, 255)
	}
	d.OverlapFlag = r.Intn(2) == 1
	d.ClipToRestrictedRange = r.Intn(2) == 1

	in.I32(int32(d.Seed))
	in.I32(int32(d.NumYPoints))
	in.I32(b2i(d.ChromaScalingFromLuma))
	for _, n := range d.NumUVPoints {
		in.I32(int32(n))
	}
	in.I32(int32(d.ScalingShift))
	in.I32(int32(d.ArCoeffLag))
	for _, c := range d.ArCoeffsY {
		in.I32(int32(c))
	}
	for k := range d.ArCoeffsUV {
		for _, c := range d.ArCoeffsUV[k] {
			in.I32(int32(c))
		}
	}
	in.I32(int32(d.ArCoeffShift))
	in.I32(int32(d.GrainScaleShift))
	for k := range 2 {
		in.I32(int32(d.UVMult[k]))
		in.I32(int32(d.UVLumaMult[k]))
		in.I32(int32(d.UVOffset[k]))
	}
	in.I32(b2i(d.OverlapFlag))
	in.I32(b2i(d.ClipToRestrictedRange))
	return d
}

func hashGrain(h *dsptest.Hash, buf []Grain) {
	for _, row := range buf[:GrainHeight] {
		for _, v := range row {
			h.I32(int32(v))
		}
	}
}

func genLUT(r *dsptest.Rng, in *dsptest.Hash, bd int) []Grain {
	lut := make([]Grain, GrainHeight+1)
	ctr := 128 << (bd - 8)
	for y := range lut {
		for x := range lut[y] {
			lut[y][x] = int16(r.Range(-ctr, ctr-1))
		}
	}
	hashGrain(in, lut)
	return lut
}

func scalingSize(bd int) int {
	if bd == 8 {
		return 256
	}
	return 4096
}

func genScaling(r *dsptest.Rng, in *dsptest.Hash, bd int) []uint8 {
	s := make([]uint8, scalingSize(bd))
	for i := range s {
		s[i] = uint8(r.Intn(256))
		in.I32(int32(s[i]))
	}
	return s
}

func genPixels[P levels.Pixel](r *dsptest.Rng, in *dsptest.Hash, p []P, bd int) {
	maxV := 1<<bd - 1
	amp := r.Amp(bd)
	base := r.Range(0, maxV)
	for i := range p {
		p[i] = P(dsptest.Clip(base+r.Range(-amp, amp), 0, maxV))
	}
	dsptest.Pixels(in, p)
}

type fgCase[P levels.Pixel] struct {
	data           *levels.FilmGrainData
	src, dst, luma []P
	lut            []Grain
	scaling        []uint8
	layout         int
	uvPl, bh, pw   int
	rowNum, bdMax  int
	isID           bool
}

func newFgyCase[P levels.Pixel](bd int, seed uint64) (*fgCase[P], dsptest.Hash) {
	r := dsptest.NewRng(seed)
	in := dsptest.NewHash()
	c := &fgCase[P]{bdMax: 1<<bd - 1}
	c.data = genData(&r, &in)
	c.bh = r.Range(1, 32)
	if r.Intn(4) == 0 {
		c.pw = r.Range(1, 40)
	} else {
		c.pw = r.Range(1, 256)
	}
	c.rowNum = r.Range(0, 3)
	for _, v := range []int{c.bh, c.pw, c.rowNum} {
		in.I32(int32(v))
	}
	c.lut = genLUT(&r, &in, bd)
	c.scaling = genScaling(&r, &in, bd)
	c.src = make([]P, 32*fgStride)
	genPixels(&r, &in, c.src[:c.bh*fgStride], bd)
	c.dst = make([]P, 32*fgStride)
	return c, in
}

func (c *fgCase[P]) runY(dsp *Context[P]) {
	dsp.Fgy32x32xn(c.dst, c.src, fgStride, c.data, c.pw, c.scaling, c.lut, c.bh, c.rowNum, c.bdMax)
}

func newFguvCase[P levels.Pixel](layout, bd int, seed uint64) (*fgCase[P], dsptest.Hash) {
	r := dsptest.NewRng(seed)
	in := dsptest.NewHash()
	sx, sy := 0, 0
	if layout < 2 {
		sx = 1
	}
	if layout == 0 {
		sy = 1
	}
	c := &fgCase[P]{layout: layout, bdMax: 1<<bd - 1}
	c.data = genData(&r, &in)
	c.uvPl = r.Intn(2)
	c.isID = r.Intn(2) == 1
	c.bh = r.Range(1, 32>>sy)
	if r.Intn(4) == 0 {
		c.pw = r.Range(1, 40>>sx)
	} else {
		c.pw = r.Range(1, 256>>sx)
	}
	c.rowNum = r.Range(0, 3)
	for _, v := range []int32{int32(c.uvPl), b2i(c.isID), int32(c.bh), int32(c.pw), int32(c.rowNum)} {
		in.I32(v)
	}
	c.lut = genLUT(&r, &in, bd)
	c.scaling = genScaling(&r, &in, bd)
	c.src = make([]P, 32*fgStride)
	genPixels(&r, &in, c.src[:c.bh*fgStride], bd)
	c.luma = make([]P, 32*fgLumaStride)
	genPixels(&r, &in, c.luma[:(c.bh<<sy)*fgLumaStride], bd)
	c.dst = make([]P, 32*fgStride)
	return c, in
}

func (c *fgCase[P]) runUV(dsp *Context[P]) {
	dsp.Fguv32x32xn[c.layout](c.dst, c.src, fgStride, c.data, c.pw, c.scaling, c.lut, c.bh, c.rowNum,
		c.luma, fgLumaStride, c.uvPl, c.isID, c.bdMax)
}

func checkGolden[P levels.Pixel](t *testing.T, bd int) {
	var dsp Context[P]
	Init(&dsp)
	bdMax := 1<<bd - 1
	lines := func(family string) []dsptest.Line {
		return dsptest.Lines(t, fmt.Sprintf("testdata/%s%d.txt.gz", family, bd))
	}
	for _, l := range lines("gy") {
		r := dsptest.NewRng(l.Uint64(t, 0))
		in := dsptest.NewHash()
		data := genData(&r, &in)
		buf := make([]Grain, GrainHeight+1)
		dsp.GenerateGrainY(buf, data, bdMax)
		out := dsptest.NewHash()
		hashGrain(&out, buf)
		l.Check(t, 1, in, out)
	}
	for _, l := range lines("guv") {
		layout := l.Int(t, 0)
		r := dsptest.NewRng(l.Uint64(t, 1))
		in := dsptest.NewHash()
		data := genData(&r, &in)
		uv := r.Intn(2)
		in.I32(int32(uv))
		bufY := make([]Grain, GrainHeight+1)
		buf := make([]Grain, GrainHeight+1)
		dsp.GenerateGrainY(bufY, data, bdMax)
		dsp.GenerateGrainUV[layout](buf, bufY, data, uv, bdMax)
		out := dsptest.NewHash()
		hashGrain(&out, buf)
		l.Check(t, 2, in, out)
	}
	for _, l := range lines("fgy") {
		c, in := newFgyCase[P](bd, l.Uint64(t, 0))
		c.runY(&dsp)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, c.dst[:c.bh*fgStride])
		l.Check(t, 1, in, out)
	}
	for _, l := range lines("fguv") {
		c, in := newFguvCase[P](l.Int(t, 0), bd, l.Uint64(t, 1))
		c.runUV(&dsp)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, c.dst[:c.bh*fgStride])
		l.Check(t, 2, in, out)
	}
}

func TestGolden(t *testing.T) {
	t.Run("8bit", func(t *testing.T) { checkGolden[uint8](t, 8) })
	t.Run("10bit", func(t *testing.T) { checkGolden[uint16](t, 10) })
	t.Run("12bit", func(t *testing.T) { checkGolden[uint16](t, 12) })
}

func TestZeroScalingAddsNoGrain(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	for layout := range 4 {
		var c *fgCase[uint16]
		if layout == 3 {
			c, _ = newFgyCase[uint16](10, 9)
		} else {
			c, _ = newFguvCase[uint16](layout, 10, 9)
		}
		c.data.ClipToRestrictedRange = false
		clear(c.scaling)
		if layout == 3 {
			c.runY(&dsp)
		} else {
			c.runUV(&dsp)
		}
		for y := range c.bh {
			row := y * fgStride
			if !slices.Equal(c.dst[row:row+c.pw], c.src[row:row+c.pw]) {
				t.Fatalf("layout %d row %d: zero scaling changed pixels", layout, y)
			}
		}
	}
}

func TestRestrictedRangeClips(t *testing.T) {
	var dsp Context[uint8]
	Init(&dsp)
	c, _ := newFgyCase[uint8](8, 21)
	c.data.ClipToRestrictedRange = true
	c.runY(&dsp)
	for y := range c.bh {
		for _, v := range c.dst[y*fgStride : y*fgStride+c.pw] {
			if v < 16 || v > 235 {
				t.Fatalf("row %d: %d lies outside the restricted range", y, v)
			}
		}
	}
	c.data.ClipToRestrictedRange = false
	for i := range c.src {
		c.src[i] = 255
	}
	for i := range c.scaling {
		c.scaling[i] = 255
	}
	c.runY(&dsp)
	if !slices.Contains(c.dst[:c.pw], 255) {
		t.Errorf("full range never reaches 255: %v", c.dst[:c.pw])
	}
}

func TestGrainIsDeterministicPerSeed(t *testing.T) {
	var dsp Context[uint8]
	Init(&dsp)
	r := dsptest.NewRng(1)
	in := dsptest.NewHash()
	data := genData(&r, &in)
	a, b := make([]Grain, GrainHeight), make([]Grain, GrainHeight)
	dsp.GenerateGrainY(a, data, 255)
	dsp.GenerateGrainY(b, data, 255)
	if !slices.Equal(a, b) {
		t.Fatal("one seed gave two templates")
	}
	data.Seed ^= 1
	dsp.GenerateGrainY(b, data, 255)
	if slices.Equal(a, b) {
		t.Fatal("two seeds gave one template")
	}
}

func TestNoAllocations(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	y, _ := newFgyCase[uint16](12, 3)
	uv, _ := newFguvCase[uint16](0, 12, 3)
	buf := make([]Grain, GrainHeight+1)
	if n := testbuild.AllocsPerRun(5, func() {
		y.runY(&dsp)
		uv.runUV(&dsp)
		dsp.GenerateGrainY(buf, y.data, 4095)
		dsp.GenerateGrainUV[0](uv.lut, buf, y.data, 1, 4095)
	}); n != 0 {
		t.Errorf("film grain allocates %v times", n)
	}
}

func BenchmarkFgy(b *testing.B) {
	var dsp Context[uint8]
	Init(&dsp)
	c, _ := newFgyCase[uint8](8, 1)
	c.pw, c.bh, c.rowNum = 256, 32, 1
	c.data.OverlapFlag = true
	b.SetBytes(int64(c.pw * c.bh))
	for range b.N {
		c.runY(&dsp)
	}
}

func BenchmarkFguv420(b *testing.B) {
	var dsp Context[uint8]
	Init(&dsp)
	c, _ := newFguvCase[uint8](0, 8, 1)
	c.pw, c.bh, c.rowNum = 128, 16, 1
	c.data.OverlapFlag = true
	b.SetBytes(int64(c.pw * c.bh))
	for range b.N {
		c.runUV(&dsp)
	}
}

func BenchmarkGenerateGrainY(b *testing.B) {
	var dsp Context[uint8]
	Init(&dsp)
	r := dsptest.NewRng(1)
	in := dsptest.NewHash()
	data := genData(&r, &in)
	data.ArCoeffLag = 3
	buf := make([]Grain, GrainHeight+1)
	for range b.N {
		dsp.GenerateGrainY(buf, data, 255)
	}
}
