package cdef

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

	"github.com/stubbedev/lys/lib/testbuild"
)

const caseStride = 16

type fbCase[P levels.Pixel] struct {
	dst, top, bottom       []P
	left                   [8][2]P
	pri, sec, dir, damp    int
	edges                  EdgeFlags
	kernel, h, bitdepthMax int
}

func newFbCase[P levels.Pixel](kernel, bd int, seed uint64) (*fbCase[P], dsptest.Hash) {
	r := dsptest.NewRng(seed)
	bdm8 := bd - 8
	c := &fbCase[P]{kernel: kernel, h: 8, bitdepthMax: 1<<bd - 1}
	if kernel == 2 {
		c.h = 4
	}
	c.dst = make([]P, 8*caseStride)
	c.top = make([]P, 2*caseStride)
	c.bottom = make([]P, 2*caseStride)

	c.edges = EdgeFlags(r.Intn(16))
	amp := r.Amp(bd)
	base := r.Range(0, c.bitdepthMax)
	px := func() P { return P(dsptest.Clip(base+r.Range(-amp, amp), 0, c.bitdepthMax)) }
	for i := range c.top {
		c.top[i] = px()
	}
	for y := range c.h {
		for x := range 2 {
			c.left[y][x] = px()
		}
	}
	for i := range c.h * caseStride {
		c.dst[i] = px()
	}
	for i := range c.bottom {
		c.bottom[i] = px()
	}

	secValues := [4]int{0, 1, 2, 4}
	c.pri = r.Range(0, 15) << bdm8
	c.sec = secValues[r.Intn(4)] << bdm8
	if c.pri == 0 && c.sec == 0 {
		c.sec = 1 << bdm8
	}
	c.damp = r.Range(3, 6) + bdm8
	c.damp -= r.Intn(2)
	c.dir = r.Range(0, 7)

	in := dsptest.NewHash()
	in.I32(int32(c.edges))
	dsptest.Pixels(&in, c.top)
	for _, l := range c.left[:c.h] {
		dsptest.Pixels(&in, l[:])
	}
	dsptest.Pixels(&in, c.dst[:c.h*caseStride])
	dsptest.Pixels(&in, c.bottom)
	for _, v := range []int{c.pri, c.sec, c.damp, c.dir} {
		in.I32(int32(v))
	}
	return c, in
}

func (c *fbCase[P]) run(dsp *Context[P]) {
	dsp.Fb[c.kernel](c.dst, caseStride, c.left[:], c.top, 2, c.bottom, 2, c.pri, c.sec, c.dir, c.damp, c.edges, c.bitdepthMax)
}

func newDirCase[P levels.Pixel](bd int, seed uint64) ([]P, dsptest.Hash) {
	r := dsptest.NewRng(seed)
	bdm8 := bd - 8
	bitdepthMax := 1<<bd - 1
	img := make([]P, 64)
	amp := r.Amp(bd)
	base := r.Range(0, bitdepthMax)
	dx := r.Range(-2, 2)
	dy := r.Range(-2, 2)
	slope := r.Range(0, 8) << bdm8
	for y := range 8 {
		for x := range 8 {
			img[y*8+x] = P(dsptest.Clip(base+(x*dx+y*dy)*slope+r.Range(-amp, amp), 0, bitdepthMax))
		}
	}
	in := dsptest.NewHash()
	dsptest.Pixels(&in, img)
	return img, in
}

func checkGolden[P levels.Pixel](t *testing.T, bd int) {
	var dsp Context[P]
	Init(&dsp)
	for _, l := range dsptest.Lines(t, fmt.Sprintf("testdata/fb%d.txt.gz", bd)) {
		c, in := newFbCase[P](l.Int(t, 0), bd, l.Uint64(t, 1))
		c.run(&dsp)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, c.dst[:c.h*caseStride])
		l.Check(t, 2, in, out)
	}
	for _, l := range dsptest.Lines(t, fmt.Sprintf("testdata/dir%d.txt.gz", bd)) {
		img, in := newDirCase[P](bd, l.Uint64(t, 0))
		dir, variance := dsp.Dir(img, 8, 1<<bd-1)
		out := dsptest.NewHash()
		out.I32(int32(dir))
		out.I32(int32(variance))
		l.Check(t, 1, in, out)
	}
}

func TestGolden(t *testing.T) {
	t.Run("8bit", func(t *testing.T) { checkGolden[uint8](t, 8) })
	t.Run("10bit", func(t *testing.T) { checkGolden[uint16](t, 10) })
	t.Run("12bit", func(t *testing.T) { checkGolden[uint16](t, 12) })
}

func TestFlatBlockStaysFlat(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	for kernel := range 3 {
		c, _ := newFbCase[uint16](kernel, 10, 0)
		for _, s := range [][]uint16{c.dst, c.top, c.bottom} {
			for i := range s {
				s[i] = 300
			}
		}
		for y := range c.left {
			c.left[y] = [2]uint16{300, 300}
		}
		c.edges = HaveLeft | HaveRight | HaveTop | HaveBottom
		c.pri, c.sec = 15<<2, 4<<2
		c.run(&dsp)
		for i, v := range c.dst[:c.h*caseStride] {
			if v != 300 {
				t.Fatalf("kernel %d: flat block changed at %d to %d", kernel, i, v)
			}
		}
	}
}

func TestMissingNeighboursAreNotRead(t *testing.T) {
	var dsp Context[uint8]
	Init(&dsp)
	c, _ := newFbCase[uint8](0, 8, 5)
	c.edges = 0
	c.pri, c.sec = 8, 2
	want := slices.Clone(c.dst)
	c.run(&dsp)
	got := slices.Clone(c.dst)
	copy(c.dst, want)
	for i := range c.top {
		c.top[i], c.bottom[i] = 255-c.top[i], 255-c.bottom[i]
	}
	for y := range c.left {
		c.left[y] = [2]uint8{0, 255}
	}
	for y := range 8 {
		c.dst[y*caseStride+8], c.dst[y*caseStride+9] = 0, 255
	}
	c.run(&dsp)
	for y := range 8 {
		if !slices.Equal(got[y*caseStride:y*caseStride+8], c.dst[y*caseStride:y*caseStride+8]) {
			t.Fatalf("row %d depends on neighbours edges excludes", y)
		}
	}
}

func TestDirFindsStripes(t *testing.T) {
	var dsp Context[uint8]
	Init(&dsp)
	for _, tc := range []struct {
		name string
		px   func(x, y int) uint8
		dir  int
	}{
		{"horizontal stripes", func(_, y int) uint8 { return uint8(64 * (y & 1)) }, 2},
		{"vertical stripes", func(x, _ int) uint8 { return uint8(64 * (x & 1)) }, 6},
	} {
		img := make([]uint8, 64)
		for y := range 8 {
			for x := range 8 {
				img[y*8+x] = tc.px(x, y)
			}
		}
		if dir, variance := dsp.Dir(img, 8, 255); dir != tc.dir || variance == 0 {
			t.Errorf("%s: direction %d variance %d, want %d and a nonzero variance", tc.name, dir, variance, tc.dir)
		}
	}
	if _, variance := dsp.Dir(make([]uint8, 64), 8, 255); variance != 0 {
		t.Errorf("a flat block has variance %d, want 0", variance)
	}
}

func TestNoAllocations(t *testing.T) {
	var dsp Context[uint16]
	Init(&dsp)
	c, _ := newFbCase[uint16](0, 12, 3)
	img, _ := newDirCase[uint16](12, 3)
	if n := testbuild.AllocsPerRun(10, func() {
		c.run(&dsp)
		dsp.Dir(img, 8, 4095)
	}); n != 0 {
		t.Errorf("a block allocates %v times", n)
	}
}

func BenchmarkFilter8x8(b *testing.B) {
	var dsp Context[uint8]
	Init(&dsp)
	c, _ := newFbCase[uint8](0, 8, 1)
	c.pri, c.sec, c.damp = 8, 2, 5
	c.edges = HaveLeft | HaveRight | HaveTop | HaveBottom
	src := slices.Clone(c.dst)
	b.ResetTimer()
	for range b.N {
		copy(c.dst, src)
		c.run(&dsp)
	}
}

func BenchmarkDir(b *testing.B) {
	var dsp Context[uint8]
	Init(&dsp)
	img, _ := newDirCase[uint8](8, 1)
	for range b.N {
		dsp.Dir(img, 8, 255)
	}
}
