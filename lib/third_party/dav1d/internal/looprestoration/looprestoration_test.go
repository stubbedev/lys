package looprestoration

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

	"github.com/stubbedev/lys/lib/testbuild"
)

const caseStride = 400

type lrCase[P levels.Pixel] struct {
	dst, lpf    []P
	left        [][4]P
	w, h        int
	edges       EdgeFlags
	params      Params
	kernel      int
	bitdepthMax int
}

func newLRCase[P levels.Pixel](kernel, bd int, seed uint64) (*lrCase[P], dsptest.Hash) {
	r := dsptest.NewRng(seed)
	c := &lrCase[P]{kernel: kernel, bitdepthMax: 1<<bd - 1}
	c.dst = make([]P, 64*caseStride)
	c.lpf = make([]P, 8*caseStride)
	if r.Intn(4) == 0 {
		c.w = r.Range(1, 8)
	} else {
		c.w = r.Range(1, 384)
	}
	if r.Intn(4) == 0 {
		c.h = r.Range(1, 4)
	} else {
		c.h = r.Range(1, 64)
	}
	c.left = make([][4]P, c.h)
	c.edges = EdgeFlags(r.Intn(16))
	amp := r.Amp(bd)
	base := r.Range(0, c.bitdepthMax)
	px := func() P { return P(dsptest.Clip(base+r.Range(-amp, amp), 0, c.bitdepthMax)) }
	for i := range c.lpf {
		c.lpf[i] = px()
	}
	for y := range c.left {
		for x := range 4 {
			c.left[y][x] = px()
		}
	}
	for i := range c.h * caseStride {
		c.dst[i] = px()
	}

	if kernel < 2 {
		for k := range 2 {
			f := &c.params.Filter[k]
			c0 := 0
			if kernel == 0 {
				c0 = r.Range(-5, 10)
			}
			c1 := r.Range(-23, 8)
			c2 := r.Range(-17, 46)
			f[0], f[6] = int16(c0), int16(c0)
			f[1], f[5] = int16(c1), int16(c1)
			f[2], f[4] = int16(c2), int16(c2)
			f[3] = int16(128*k - (c0+c1+c2)*2)
			if k == 0 && bd != 8 {
				f[3] += 128
			}
		}
	} else {
		if kernel != 3 {
			c.params.Sgr.S0 = uint32(r.Range(1, 3300))
		}
		if kernel != 2 {
			c.params.Sgr.S1 = uint32(r.Range(1, 3300))
		}
		w0 := r.Range(-96, 31)
		wb := r.Range(-32, 95)
		c.params.Sgr.W0 = int16(w0)
		c.params.Sgr.W1 = int16(128 - (w0 + wb))
	}

	in := dsptest.NewHash()
	in.I32(int32(c.w))
	in.I32(int32(c.h))
	in.I32(int32(c.edges))
	dsptest.Pixels(&in, c.lpf)
	for _, l := range c.left {
		dsptest.Pixels(&in, l[:])
	}
	dsptest.Pixels(&in, c.dst[:c.h*caseStride])
	if kernel < 2 {
		for _, f := range c.params.Filter {
			for _, v := range f {
				in.I32(int32(v))
			}
		}
	} else {
		sgr := c.params.Sgr
		for _, v := range []int32{int32(sgr.S0), int32(sgr.S1), int32(sgr.W0), int32(sgr.W1)} {
			in.I32(v)
		}
	}
	return c, in
}

func (c *lrCase[P]) run(dsp *Context[P]) {
	f := dsp.Wiener[min(c.kernel, 1)]
	if c.kernel >= 2 {
		f = dsp.Sgr[c.kernel-2]
	}
	f(c.dst, caseStride, c.left, c.lpf, 3, c.w, c.h, &c.params, c.edges, c.bitdepthMax)
}

func checkGolden[P levels.Pixel](t *testing.T, bd int) {
	t.Parallel()
	var dsp Context[P]
	Init(&dsp)
	for _, l := range dsptest.Lines(t, fmt.Sprintf("testdata/lr%d.txt.gz", bd)) {
		c, in := newLRCase[P](l.Int(t, 0), bd, l.Uint64(t, 1))
		c.run(&dsp)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, c.dst[:c.h*caseStride])
		l.Check(t, 2, in, out)
	}
}

func TestGolden(t *testing.T) {
	t.Run("8bit", func(t *testing.T) { checkGolden[uint8](t, 8) })
	t.Run("10bit", func(t *testing.T) { checkGolden[uint16](t, 10) })
	t.Run("12bit", func(t *testing.T) { checkGolden[uint16](t, 12) })
}

func TestFlatStripeStaysFlat(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	for kernel := range 5 {
		c, _ := newLRCase[uint16](kernel, 10, 2)
		for _, s := range [][]uint16{c.dst, c.lpf} {
			for i := range s {
				s[i] = 517
			}
		}
		for y := range c.left {
			c.left[y] = [4]uint16{517, 517, 517, 517}
		}
		c.run(&dsp)
		for i, v := range c.dst[:c.h*caseStride] {
			if v != 517 {
				t.Fatalf("kernel %d: flat stripe changed at %d to %d", kernel, i, v)
			}
		}
	}
}

func TestOnlyTheStripeIsWritten(t *testing.T) {
	var dsp Context[uint8]
	Init(&dsp)
	for kernel := range 5 {
		c, _ := newLRCase[uint8](kernel, 8, 11)
		c.w, c.h = 37, 9
		before := slices.Clone(c.dst)
		c.run(&dsp)
		for y := range 64 {
			for x := range caseStride {
				if (y >= c.h || x >= c.w) && before[y*caseStride+x] != c.dst[y*caseStride+x] {
					t.Fatalf("kernel %d wrote (%d, %d) outside its %dx%d stripe", kernel, x, y, c.w, c.h)
				}
			}
		}
	}
}

func TestMissingNeighboursAreNotRead(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	for kernel := range 5 {
		c, _ := newLRCase[uint16](kernel, 12, 4)
		c.edges = 0
		c.w = 100
		orig := slices.Clone(c.dst)
		c.run(&dsp)
		want := slices.Clone(c.dst)
		copy(c.dst, orig)
		for i := range c.lpf {
			c.lpf[i] = 4095 - c.lpf[i]
		}
		for y := range c.left {
			c.left[y] = [4]uint16{}
		}
		for y := range c.h {
			for x := c.w; x < c.w+3; x++ {
				c.dst[y*caseStride+x] = 4095
			}
		}
		c.run(&dsp)
		for y := range c.h {
			if !slices.Equal(want[y*caseStride:y*caseStride+c.w], c.dst[y*caseStride:y*caseStride+c.w]) {
				t.Fatalf("kernel %d: row %d depends on neighbours edges excludes", kernel, y)
			}
		}
	}
}

func TestNoAllocations(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	cases := make([]*lrCase[uint16], 5)
	for k := range cases {
		cases[k], _ = newLRCase[uint16](k, 10, 0)
	}
	if n := testbuild.AllocsPerRun(5, func() {
		for _, c := range cases {
			c.run(&dsp)
		}
	}); n != 0 {
		t.Errorf("a stripe allocates %v times", n)
	}
}

func benchmarkLR(b *testing.B, kernel int) {
	var dsp Context[uint8]
	Init(&dsp)
	c, _ := newLRCase[uint8](kernel, 8, 0)
	c.w, c.h = 256, 64
	c.edges = HaveLeft | HaveRight | HaveTop | HaveBottom
	c.left = make([][4]uint8, 64)
	src := slices.Clone(c.dst)
	b.SetBytes(int64(c.w * c.h))
	b.ResetTimer()
	for range b.N {
		copy(c.dst, src)
		c.run(&dsp)
	}
}

func BenchmarkWiener7(b *testing.B) { benchmarkLR(b, 0) }
func BenchmarkSgr5x5(b *testing.B)  { benchmarkLR(b, 2) }
func BenchmarkSgr3x3(b *testing.B)  { benchmarkLR(b, 3) }
func BenchmarkSgrMix(b *testing.B)  { benchmarkLR(b, 4) }
