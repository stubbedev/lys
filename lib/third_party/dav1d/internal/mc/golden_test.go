package mc

import (
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// gen draws a case's inputs as the harness does (testdata/README.md) and
// hashes them as it draws them.
type gen struct {
	rng dsptest.Rng
	in  dsptest.Hash
}

func newGen(seed uint64) *gen {
	return &gen{rng: dsptest.NewRng(seed), in: dsptest.NewHash()}
}

// The harness's fill patterns: uniform, the two extremes, near the maximum.
const (
	patUniform = iota
	patExtremes
	patNearMax
)

func fillPixels[P levels.Pixel](g *gen, p []P, pat, bdMax int) {
	for i := range p {
		v := g.rng.Next()
		switch pat {
		case patUniform:
			p[i] = P(v % uint64(bdMax+1))
		case patExtremes:
			p[i] = P(int(v&1) * bdMax)
		default:
			p[i] = P(bdMax - int(v%4))
		}
	}
	dsptest.Pixels(&g.in, p)
}

// prepRange is the range of prep's intermediates at each bit depth.
var prepRange = map[int][2]int{8: {-5132, 9212}, 10: {-28780, 28764}, 12: {-28794, 28791}}

// fillI16 draws intermediates: inside the range prep produces at bd, at its
// two ends, or any int16.
func (g *gen) fillI16(p []int16, pat, bd int) {
	lo, hi := prepRange[bd][0], prepRange[bd][1]
	for i := range p {
		v := g.rng.Next()
		switch pat {
		case patUniform:
			p[i] = int16(lo + int(v%uint64(hi-lo+1)))
		case patExtremes:
			if v&1 != 0 {
				p[i] = int16(hi)
			} else {
				p[i] = int16(lo)
			}
		default:
			p[i] = int16(uint16(v))
		}
	}
	hashI16(&g.in, p)
}

func (g *gen) fillU8(p []uint8, mod uint64) {
	for i := range p {
		p[i] = uint8(g.rng.Next() % mod)
	}
	hashU8(&g.in, p)
}

func hashI16(h *dsptest.Hash, p []int16) {
	for _, v := range p {
		h.U16(uint16(v))
	}
}

func hashU8(h *dsptest.Hash, p []uint8) {
	for _, v := range p {
		h.Byte(v)
	}
}

// fixtureCase is one line of a fixture: the kernel, its integer parameters
// and the seed of its inputs, then the hashes of its inputs and outputs.
type fixtureCase struct {
	dsptest.Line
	kernel string
	p      []int
	seed   uint64
}

// golden runs every case of the fixture family name, at each bit depth,
// through run8 or run16 by the case's bit depth (its first parameter), and
// checks the hashes of its inputs and outputs against dav1d's.
func golden(t *testing.T, name string, run8 func(*Context[uint8], fixtureCase) (in, out dsptest.Hash), run16 func(*Context[uint16], fixtureCase) (in, out dsptest.Hash)) {
	var c8 Context[uint8]
	var c16 Context[uint16]
	Init(&c8)
	Init(&c16)
	var lines []dsptest.Line
	for _, bd := range []string{"8", "10", "12"} {
		lines = append(lines, dsptest.Lines(t, filepath.Join("testdata", name+bd+".txt.gz"))...)
	}
	for _, l := range lines {
		n := len(l.Fields)
		if n < 5 {
			t.Fatalf("%s: malformed case %q", l.Where, l.Fields)
		}
		c := fixtureCase{Line: l, kernel: l.Fields[0], p: make([]int, n-4), seed: l.Uint64(t, n-3)}
		for i := range c.p {
			c.p[i] = l.Int(t, i+1)
		}
		var in, out dsptest.Hash
		if c.p[0] == 8 {
			in, out = run8(&c8, c)
		} else {
			in, out = run16(&c16, c)
		}
		l.Check(t, n-2, in, out)
	}
}

func bdMax(bd int) int { return 1<<bd - 1 }

func TestPutGolden(t *testing.T) { golden(t, "put", runPut[uint8], runPut[uint16]) }

func runPut[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, f, w, h, mx, my, pat := c.p[0], c.p[1], c.p[2], c.p[3], c.p[4], c.p[5], c.p[6]
	g := newGen(c.seed)
	ss, ds := w+16, w+5
	src := make([]P, ss*(h+7))
	fillPixels(g, src, pat, bdMax(bd))
	dst := make([]P, ds*h)
	fillPixels(g, dst, patUniform, bdMax(bd))
	k.MC[f](dst, ds, src, 3*ss+3, ss, w, h, mx, my, bdMax(bd))
	out = dsptest.NewHash()
	dsptest.Pixels(&out, dst)
	return g.in, out
}

func TestPrepGolden(t *testing.T) { golden(t, "prep", runPrep[uint8], runPrep[uint16]) }

func runPrep[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, f, w, h, mx, my, pat := c.p[0], c.p[1], c.p[2], c.p[3], c.p[4], c.p[5], c.p[6]
	g := newGen(c.seed)
	ss := w + 16
	src := make([]P, ss*(h+7))
	fillPixels(g, src, pat, bdMax(bd))
	tmp := make([]int16, w*h+16)
	g.fillI16(tmp, patNearMax, bd)
	k.MCT[f](tmp, src, 3*ss+3, ss, w, h, mx, my, bdMax(bd))
	out = dsptest.NewHash()
	hashI16(&out, tmp)
	return g.in, out
}

func TestPutScaledGolden(t *testing.T) {
	golden(t, "put_scaled", runScaled[uint8], runScaled[uint16])
}

func TestPrepScaledGolden(t *testing.T) {
	golden(t, "prep_scaled", runScaled[uint8], runScaled[uint16])
}

func runScaled[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, f, w, h, mx, my, dx, dy, pat := c.p[0], c.p[1], c.p[2], c.p[3], c.p[4], c.p[5], c.p[6], c.p[7], c.p[8]
	g := newGen(c.seed)
	cols := (mx+(w-1)*dx)>>10 + 8
	rows := (my+(h-1)*dy)>>10 + 8
	ss := cols + 3
	src := make([]P, ss*rows)
	fillPixels(g, src, pat, bdMax(bd))
	out = dsptest.NewHash()
	if c.kernel == "prep_scaled" {
		tmp := make([]int16, w*h+16)
		g.fillI16(tmp, patNearMax, bd)
		k.MCTScaled[f](tmp, src, 3*ss+3, ss, w, h, mx, my, dx, dy, bdMax(bd))
		hashI16(&out, tmp)
	} else {
		ds := w + 5
		dst := make([]P, ds*h)
		fillPixels(g, dst, patUniform, bdMax(bd))
		k.MCScaled[f](dst, ds, src, 3*ss+3, ss, w, h, mx, my, dx, dy, bdMax(bd))
		dsptest.Pixels(&out, dst)
	}
	return g.in, out
}

func TestCompGolden(t *testing.T) { golden(t, "comp", runComp[uint8], runComp[uint16]) }

var wMaskLayouts = map[string]levels.MaskLayout{
	"w_mask_444": levels.MaskLayout444,
	"w_mask_422": levels.MaskLayout422,
	"w_mask_420": levels.MaskLayout420,
}

func runComp[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, w, h, arg, pat := c.p[0], c.p[1], c.p[2], c.p[3], c.p[4]
	g := newGen(c.seed)
	t1, t2 := make([]int16, w*h), make([]int16, w*h)
	g.fillI16(t1, pat, bd)
	g.fillI16(t2, pat, bd)
	ds := w + 3
	dst := make([]P, ds*h)
	fillPixels(g, dst, patUniform, bdMax(bd))
	out = dsptest.NewHash()
	switch c.kernel {
	case "avg":
		k.Avg(dst, ds, t1, t2, w, h, bdMax(bd))
		dsptest.Pixels(&out, dst)
	case "w_avg":
		k.WAvg(dst, ds, t1, t2, w, h, arg, bdMax(bd))
		dsptest.Pixels(&out, dst)
	case "mask":
		m := make([]uint8, w*h)
		g.fillU8(m, 65)
		k.Mask(dst, ds, t1, t2, w, h, m, bdMax(bd))
		dsptest.Pixels(&out, dst)
	default:
		l, ok := wMaskLayouts[c.kernel]
		if !ok {
			panic(c.Where + ": unknown kernel " + c.kernel)
		}
		mw, mh := w, h
		if l != levels.MaskLayout444 {
			mw >>= 1
		}
		if l == levels.MaskLayout420 {
			mh >>= 1
		}
		m := make([]uint8, mw*mh)
		g.fillU8(m, 256)
		k.WMask[l](dst, ds, t1, t2, w, h, m, arg, bdMax(bd))
		dsptest.Pixels(&out, dst)
		hashU8(&out, m)
	}
	return g.in, out
}

func TestBlendGolden(t *testing.T) { golden(t, "blend", runBlend[uint8], runBlend[uint16]) }

func runBlend[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, w, h, pat := c.p[0], c.p[1], c.p[2], c.p[3]
	g := newGen(c.seed)
	ds := w + 3
	dst, tmp := make([]P, ds*h), make([]P, w*h)
	fillPixels(g, dst, pat, bdMax(bd))
	fillPixels(g, tmp, pat, bdMax(bd))
	switch c.kernel {
	case "blend":
		m := make([]uint8, w*h)
		g.fillU8(m, 65)
		k.Blend(dst, ds, tmp, w, h, m)
	case "blend_v":
		k.BlendV(dst, ds, tmp, w, h)
	default:
		k.BlendH(dst, ds, tmp, w, h)
	}
	out = dsptest.NewHash()
	dsptest.Pixels(&out, dst)
	return g.in, out
}

func TestWarpGolden(t *testing.T) { golden(t, "warp", runWarp[uint8], runWarp[uint16]) }

func runWarp[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, mx, my, pat := c.p[0], c.p[5], c.p[6], c.p[7]
	abcd := [4]int16{int16(c.p[1]), int16(c.p[2]), int16(c.p[3]), int16(c.p[4])}
	g := newGen(c.seed)
	const ss = 20
	src := make([]P, ss*15)
	fillPixels(g, src, pat, bdMax(bd))
	out = dsptest.NewHash()
	if c.kernel == "warp8x8t" {
		const ts = 13
		tmp := make([]int16, ts*8)
		g.fillI16(tmp, patNearMax, bd)
		k.Warp8x8t(tmp, ts, src, 3*ss+3, ss, abcd, mx, my, bdMax(bd))
		hashI16(&out, tmp)
	} else {
		const ds = 11
		dst := make([]P, ds*8)
		fillPixels(g, dst, patUniform, bdMax(bd))
		k.Warp8x8(dst, ds, src, 3*ss+3, ss, abcd, mx, my, bdMax(bd))
		dsptest.Pixels(&out, dst)
	}
	return g.in, out
}

func TestEmuEdgeGolden(t *testing.T) { golden(t, "emu_edge", runEmuEdge[uint8], runEmuEdge[uint16]) }

func runEmuEdge[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, bw, bh, iw, ih, x, y, pat := c.p[0], c.p[1], c.p[2], c.p[3], c.p[4], c.p[5], c.p[6], c.p[7]
	g := newGen(c.seed)
	rs, ds := iw+3, bw+5
	ref, dst := make([]P, rs*ih), make([]P, ds*bh)
	fillPixels(g, ref, pat, bdMax(bd))
	fillPixels(g, dst, patUniform, bdMax(bd))
	k.EmuEdge(bw, bh, iw, ih, x, y, dst, ds, ref, rs)
	out = dsptest.NewHash()
	dsptest.Pixels(&out, dst)
	return g.in, out
}

func TestResizeGolden(t *testing.T) { golden(t, "resize", runResize[uint8], runResize[uint16]) }

func runResize[P levels.Pixel](k *Context[P], c fixtureCase) (in, out dsptest.Hash) {
	bd, dstW, h, srcW, dx, mx0, pat := c.p[0], c.p[1], c.p[2], c.p[3], c.p[4], c.p[5], c.p[6]
	g := newGen(c.seed)
	ss, ds := srcW+4, dstW+3
	src, dst := make([]P, ss*h), make([]P, ds*h)
	fillPixels(g, src, pat, bdMax(bd))
	fillPixels(g, dst, patUniform, bdMax(bd))
	k.Resize(dst, ds, src, ss, dstW, h, srcW, dx, mx0, bdMax(bd))
	out = dsptest.NewHash()
	dsptest.Pixels(&out, dst)
	return g.in, out
}
