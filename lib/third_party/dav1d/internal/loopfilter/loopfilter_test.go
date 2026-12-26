package loopfilter

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

	"github.com/stubbedev/lys/lib/testbuild"
)

func calcEIH(lut *FilterLUT, sharp int) {
	for lvl := range 64 {
		limit := lvl
		if sharp > 0 {
			limit >>= (sharp + 3) >> 2
			limit = min(limit, 9-sharp)
		}
		limit = max(limit, 1)
		lut.I[lvl] = uint8(limit)
		lut.E[lvl] = uint8(2*(lvl+2) + limit)
	}
}

type lfCase[P levels.Pixel] struct {
	buf         []P
	dstOff      int
	stride      int
	mask        [3]uint32
	lvl         [64 * 4]uint8
	lvlOff      int
	lvlStride   int
	lut         FilterLUT
	plane, dir  int
	bitdepthMax int
}

func newLFCase[P levels.Pixel](kernel, bd int, seed uint64) (*lfCase[P], dsptest.Hash) {
	r := dsptest.NewRng(seed)
	c := &lfCase[P]{plane: kernel >> 1, dir: kernel & 1, bitdepthMax: 1<<bd - 1}
	span, edge := 16, 8
	c.stride = 16
	if c.dir == 1 {
		span, edge = 14, 7
		c.stride = 128
	}
	c.buf = make([]P, 128*16)

	nb := r.Range(1, 32)
	for j := range c.mask {
		c.mask[j] = uint32(r.Next())
		c.mask[j] &= uint32(r.Next())
		if nb < 32 {
			c.mask[j] &= 1<<nb - 1
		}
	}
	if c.plane == 1 {
		c.mask[2] = 0
	}
	for j := range c.lvl {
		if r.Intn(4) == 0 {
			c.lvl[j] = 0
		} else {
			c.lvl[j] = uint8(r.Range(1, 63))
		}
	}
	comp := r.Range(0, 3)
	if c.dir == 1 {
		c.lvlStride, c.lvlOff = 32, 32*4+comp
	} else {
		c.lvlStride, c.lvlOff = 2, 4+comp
	}
	sharp := r.Range(0, 7)
	calcEIH(&c.lut, sharp)

	for seg := range 32 {
		amp := r.Amp(bd)
		base := r.Range(0, c.bitdepthMax)
		step := 0
		if r.Intn(2) == 0 {
			step = r.Range(-3*amp-1, 3*amp+1)
		}
		for a := range 4 {
			for b := range span {
				i := (4*seg+a)*c.stride + b
				if c.dir == 1 {
					i = b*c.stride + 4*seg + a
				}
				s := 0
				if b >= edge {
					s = step
				}
				c.buf[i] = P(dsptest.Clip(base+s+r.Range(-amp, amp), 0, c.bitdepthMax))
			}
		}
	}
	c.dstOff = 8
	if c.dir == 1 {
		c.dstOff = 7 * c.stride
	}

	in := dsptest.NewHash()
	for _, m := range c.mask {
		in.I32(int32(m))
	}
	for _, l := range c.lvl {
		in.U16(uint16(l))
	}
	in.I32(int32(comp))
	in.I32(int32(sharp))
	dsptest.Pixels(&in, c.buf[:c.area()])
	return c, in
}

func (c *lfCase[P]) area() int {
	if c.dir == 1 {
		return 14 * 128
	}
	return 128 * 16
}

func (c *lfCase[P]) run(dsp *Context[P]) {
	dsp.LoopFilterSb[c.plane][c.dir](c.buf, c.dstOff, c.stride, &c.mask, c.lvl[:], c.lvlOff, c.lvlStride, &c.lut, 32, c.bitdepthMax)
}

func checkGolden[P levels.Pixel](t *testing.T, bd int) {
	var dsp Context[P]
	Init(&dsp)
	for _, l := range dsptest.Lines(t, fmt.Sprintf("testdata/lf%d.txt.gz", bd)) {
		c, in := newLFCase[P](l.Int(t, 0), bd, l.Uint64(t, 1))
		c.run(&dsp)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, c.buf[:c.area()])
		l.Check(t, 2, in, out)
	}
}

func TestGolden(t *testing.T) {
	t.Run("8bit", func(t *testing.T) { checkGolden[uint8](t, 8) })
	t.Run("10bit", func(t *testing.T) { checkGolden[uint16](t, 10) })
	t.Run("12bit", func(t *testing.T) { checkGolden[uint16](t, 12) })
}

func TestNoMaskNoLevelLeavesPixels(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	for kernel := range 4 {
		c, _ := newLFCase[uint16](kernel, 10, 7)
		before := slices.Clone(c.buf)
		c.mask = [3]uint32{}
		c.run(&dsp)
		if !slices.Equal(before, c.buf) {
			t.Errorf("kernel %d: an empty mask changed pixels", kernel)
		}
		c.mask = [3]uint32{^uint32(0), 0, 0}
		clear(c.lvl[:])
		c.run(&dsp)
		if !slices.Equal(before, c.buf) {
			t.Errorf("kernel %d: level 0 everywhere changed pixels", kernel)
		}
	}
}

func TestStepSmoothedOnlyWithinLimits(t *testing.T) {
	var dsp Context[uint8]
	Init(&dsp)
	var lut FilterLUT
	calcEIH(&lut, 0)
	lvl := make([]uint8, 8)
	for i := range lvl {
		lvl[i] = 32
	}
	for _, tc := range []struct {
		step     int
		smoothed bool
	}{{2, true}, {40, true}, {60, false}, {200, false}} {
		buf := make([]uint8, 4*16)
		for y := range 4 {
			for x := range 16 {
				buf[y*16+x] = 20
				if x >= 8 {
					buf[y*16+x] = uint8(20 + tc.step)
				}
			}
		}
		mask := [3]uint32{1, 0, 0}
		dsp.LoopFilterSb[0][0](buf, 8, 16, &mask, lvl, 4, 1, &lut, 1, 255)
		changed := buf[7] != 20 || buf[8] != uint8(20+tc.step)
		if changed != tc.smoothed {
			t.Errorf("step %d: filtered %v, want %v (row %v)", tc.step, changed, tc.smoothed, buf[:16])
		}
	}
}

func TestNoAllocations(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	c, _ := newLFCase[uint16](0, 12, 3)
	if n := testbuild.AllocsPerRun(10, func() { c.run(&dsp) }); n != 0 {
		t.Errorf("a superblock column allocates %v times", n)
	}
}

func BenchmarkLoopFilter(b *testing.B) {
	var dsp Context[uint8]
	Init(&dsp)
	cases := make([]*lfCase[uint8], 4)
	for k := range cases {
		cases[k], _ = newLFCase[uint8](k, 8, 1)
		cases[k].mask = [3]uint32{^uint32(0), 0x55555555, 0x11111111}
		if k >= 2 {
			cases[k].mask[2] = 0
		}
	}
	src := make([][]uint8, 4)
	for k, c := range cases {
		src[k] = slices.Clone(c.buf)
	}
	b.ResetTimer()
	for range b.N {
		for k, c := range cases {
			copy(c.buf, src[k])
			c.run(&dsp)
		}
	}
}
