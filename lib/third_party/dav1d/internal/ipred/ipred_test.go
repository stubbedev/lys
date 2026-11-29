package ipred

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

const (
	edgeOff    = 144
	edgeLen    = 2*edgeOff + 1
	dstStride  = 80
	planeMarg  = 8
	topleftOff = 128
	topleftLen = 2*topleftOff + 1
)

func randPixel(r *dsptest.Rng, pmode, bdmax int) int {
	switch pmode {
	case 0:
		return 0
	case 1:
		return bdmax
	}
	return r.Intn(bdmax + 1)
}

func fillEdge[P levels.Pixel](r *dsptest.Rng, edge []P, bdmax int) {
	pmode := min(r.Intn(8), 2)
	for i := range edge {
		edge[i] = P(randPixel(r, pmode, bdmax))
	}
}

func fillRandom[P levels.Pixel](r *dsptest.Rng, s []P, bdmax int) {
	for i := range s {
		s[i] = P(r.Intn(bdmax + 1))
	}
}

func forBitdepths(t *testing.T, family string, run8 func(*testing.T, []dsptest.Line), run16 func(*testing.T, []dsptest.Line)) {
	for _, bd := range []int{8, 10, 12} {
		lines := dsptest.Lines(t, fmt.Sprintf("testdata/%s%d.txt.gz", family, bd))
		for _, l := range lines {
			if l.Int(t, 1) != bd {
				t.Fatalf("%s: bitdepth %s in the %d-bit file", l.Where, l.Fields[1], bd)
			}
		}
		if bd == 8 {
			run8(t, lines)
		} else {
			run16(t, lines)
		}
	}
}

func runPredLines[P levels.Pixel](t *testing.T, lines []dsptest.Line) map[[2]string]bool {
	var c Context[P]
	Init(&c)
	edge := make([]P, edgeLen)
	dst := make([]P, 64*dstStride)
	ac := make([]int16, 32*32)
	modes := map[[2]string]bool{}
	for _, l := range lines {
		bd := l.Int(t, 1)
		bdmax := 1<<bd - 1
		mode, w, h := l.Int(t, 2), l.Int(t, 3), l.Int(t, 4)
		modes[[2]string{l.Fields[0], l.Fields[2]}] = true
		switch l.Fields[0] {
		case "ipred":
			angle, maxw, maxh, seed := l.Int(t, 5), l.Int(t, 6), l.Int(t, 7), l.Uint64(t, 8)
			r := dsptest.NewRng(seed)
			fillEdge(&r, edge, bdmax)
			d := dst[:h*dstStride]
			fillRandom(&r, d, bdmax)
			in := dsptest.NewHash()
			dsptest.Pixels(&in, edge)
			dsptest.Pixels(&in, d)
			c.IntraPred[mode](dst, dstStride, edge, edgeOff, w, h, angle, maxw, maxh, bdmax)
			out := dsptest.NewHash()
			dsptest.Pixels(&out, d)
			l.Check(t, 9, in, out)
		case "cflpred":
			alpha, seed := l.Int(t, 5), l.Uint64(t, 6)
			r := dsptest.NewRng(seed)
			fillEdge(&r, edge, bdmax)
			d := dst[:h*dstStride]
			fillRandom(&r, d, bdmax)
			acmax := (bdmax + 1) << 3
			a := ac[:w*h]
			for i := range a {
				a[i] = int16(r.Intn(2*acmax) - acmax)
			}
			in := dsptest.NewHash()
			dsptest.Pixels(&in, edge)
			dsptest.Pixels(&in, d)
			for _, v := range a {
				in.I32(int32(v))
			}
			c.CflPred[mode](dst, dstStride, edge, edgeOff, w, h, a, alpha, bdmax)
			out := dsptest.NewHash()
			dsptest.Pixels(&out, d)
			l.Check(t, 7, in, out)
		default:
			t.Fatalf("%s: unknown kind %q", l.Where, l.Fields[0])
		}
	}
	return modes
}

func checkCoverage(t *testing.T, kind string, fns []bool, modes map[[2]string]bool) {
	for m, ok := range fns {
		if ok && !modes[[2]string{kind, strconv.Itoa(m)}] {
			t.Errorf("%s mode %d has no golden vectors", kind, m)
		}
	}
}

func runIntraPred[P levels.Pixel](t *testing.T, lines []dsptest.Line) {
	var c Context[P]
	Init(&c)
	fns := make([]bool, len(c.IntraPred))
	for m, fn := range c.IntraPred {
		fns[m] = fn != nil
	}
	checkCoverage(t, "ipred", fns, runPredLines[P](t, lines))
}

func TestIntraPredMatchesDav1d(t *testing.T) {
	forBitdepths(t, "ipred", runIntraPred[uint8], runIntraPred[uint16])
}

func runCflAcAndPred[P levels.Pixel](t *testing.T, lines []dsptest.Line) {
	var c Context[P]
	Init(&c)
	ypx := make([]P, 64*dstStride)
	ac := make([]int16, 32*32)
	layouts := map[int]bool{}
	var pred []dsptest.Line
	for _, l := range lines {
		if l.Fields[0] == "cflpred" {
			pred = append(pred, l)
			continue
		}
		if l.Fields[0] != "cflac" {
			t.Fatalf("%s: unknown kind %q", l.Where, l.Fields[0])
		}
		bdmax := 1<<l.Int(t, 1) - 1
		layout, cw, ch := l.Int(t, 2), l.Int(t, 3), l.Int(t, 4)
		wpad, hpad, seed := l.Int(t, 5), l.Int(t, 6), l.Uint64(t, 7)
		layouts[layout] = true
		r := dsptest.NewRng(seed)
		pmode := min(r.Intn(6), 2)
		for i := range ypx {
			ypx[i] = P(randPixel(&r, pmode, bdmax))
		}
		for i := range ac {
			ac[i] = int16(r.Next())
		}
		in := dsptest.NewHash()
		dsptest.Pixels(&in, ypx)
		for _, v := range ac {
			in.I32(int32(v))
		}
		c.CflAc[layout-1](ac, ypx, dstStride, wpad, hpad, cw, ch)
		out := dsptest.NewHash()
		for _, v := range ac {
			out.I32(int32(v))
		}
		l.Check(t, 8, in, out)
	}
	if len(layouts) != 3 {
		t.Errorf("golden vectors cover layouts %v, want 4:2:0, 4:2:2 and 4:4:4", layouts)
	}
	fns := make([]bool, len(c.CflPred))
	for m, fn := range c.CflPred {
		fns[m] = fn != nil
	}
	checkCoverage(t, "cflpred", fns, runPredLines[P](t, pred))
}

func TestCflMatchesDav1d(t *testing.T) {
	forBitdepths(t, "cfl", runCflAcAndPred[uint8], runCflAcAndPred[uint16])
}

func runPal[P levels.Pixel](t *testing.T, lines []dsptest.Line) {
	var c Context[P]
	Init(&c)
	dst := make([]P, 64*dstStride)
	idx := make([]uint8, 64*32)
	pal := make([]P, 8)
	for _, l := range lines {
		bdmax := 1<<l.Int(t, 1) - 1
		w, h, seed := l.Int(t, 2), l.Int(t, 3), l.Uint64(t, 4)
		r := dsptest.NewRng(seed)
		fillRandom(&r, pal, bdmax)
		ix := idx[:w/2*h]
		for i := range ix {
			lo := r.Intn(8)
			ix[i] = uint8(lo | r.Intn(8)<<4)
		}
		d := dst[:h*dstStride]
		fillRandom(&r, d, bdmax)
		in := dsptest.NewHash()
		dsptest.Pixels(&in, pal)
		for _, v := range ix {
			in.Byte(v)
		}
		dsptest.Pixels(&in, d)
		c.PalPred(dst, dstStride, pal, ix, w, h)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, d)
		l.Check(t, 5, in, out)
	}
}

func TestPalPredMatchesDav1d(t *testing.T) {
	forBitdepths(t, "pal", runPal[uint8], runPal[uint16])
}

func runEdge[P levels.Pixel](t *testing.T, lines []dsptest.Line) {
	topleft := make([]P, topleftLen)
	seenModes := map[levels.IntraPredMode]bool{}
	for _, l := range lines {
		bdmax := 1<<l.Int(t, 1) - 1
		r := dsptest.NewRng(l.Uint64(t, 2))
		d := levels.TxfmDimensions[r.Intn(int(levels.NRectTxSizes))]
		tw, th := int(d.W), int(d.H)
		x := r.Intn(24)
		y := r.Intn(24)
		w := x + 1 + r.Intn(2*tw+4)
		h := y + 1 + r.Intn(2*th+4)
		haveLeft := x > 0 && r.Intn(4) != 0
		haveTop := y > 0 && r.Intn(4) != 0
		edgeFlags := EdgeFlags(r.Intn(64))
		usePrefilter := r.Intn(3) == 0
		mode := levels.IntraPredMode(r.Intn(int(levels.NIntraPredModes) + 1))
		angle := r.Intn(7) - 3
		filterEdge := r.Intn(2) != 0
		pw, ph := planeMarg+4*w+planeMarg, planeMarg+4*h+planeMarg
		plane := make([]P, pw*ph)
		pre := make([]P, pw)
		fillRandom(&r, plane, bdmax)
		fillRandom(&r, pre, bdmax)
		fillRandom(&r, topleft, bdmax)

		in := dsptest.NewHash()
		dsptest.Pixels(&in, plane)
		dsptest.Pixels(&in, pre)
		dsptest.Pixels(&in, topleft)

		var topSbEdge []P
		if usePrefilter {
			topSbEdge = pre[planeMarg:]
		}
		dstOff := (planeMarg+4*y)*pw + planeMarg + 4*x
		m := PrepareIntraEdge(x, haveLeft, y, haveTop, w, h, edgeFlags, plane, dstOff, pw,
			topSbEdge, mode, &angle, tw, th, filterEdge, topleft, topleftOff, bdmax)
		seenModes[m] = true

		out := dsptest.NewHash()
		dsptest.Pixels(&out, topleft)
		out.I32(int32(m))
		out.I32(int32(angle))
		l.Check(t, 3, in, out)
	}
	if len(seenModes) != int(levels.NImplIntraPredModes) {
		t.Errorf("golden vectors reach DSP modes %v, want all %d", seenModes, levels.NImplIntraPredModes)
	}
}

func TestPrepareIntraEdgeMatchesDav1d(t *testing.T) {
	forBitdepths(t, "edge", runEdge[uint8], runEdge[uint16])
}
