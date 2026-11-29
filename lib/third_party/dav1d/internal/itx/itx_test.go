package itx

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

type txClass uint8

const (
	class2D txClass = iota
	classH
	classV
)

func classOf(txtp levels.TxfmType) txClass {
	switch txtp {
	case levels.HDct, levels.HAdst, levels.HFlipadst:
		return classH
	case levels.VDct, levels.VAdst, levels.VFlipadst:
		return classV
	}
	return class2D
}

func randPixel(r *dsptest.Rng, pmode, bdmax int) int {
	switch pmode {
	case 0:
		return 0
	case 1:
		return bdmax
	}
	return r.Intn(bdmax + 1)
}

type itxCase struct {
	bd, eob, cmode int
	tx             levels.TxfmSize
	txtp           levels.TxfmType
	seed           uint64
}

func parseItxCase(t *testing.T, l dsptest.Line) itxCase {
	return itxCase{
		bd:    l.Int(t, 0),
		tx:    levels.TxfmSize(l.Int(t, 1)),
		txtp:  levels.TxfmType(l.Int(t, 2)),
		eob:   l.Int(t, 3),
		cmode: l.Int(t, 4),
		seed:  l.Uint64(t, 5),
	}
}

func (tc itxCase) inputs(h, stride int, dst []int, cf []int32) {
	d := levels.TxfmDimensions[tc.tx]
	bdmax := 1<<tc.bd - 1
	slw, slh := min(d.Lw, 3), min(d.Lh, 3)
	cfmax := int32(128<<tc.bd) - 1
	r := dsptest.NewRng(tc.seed)
	pmode := r.Intn(4)
	for i := range dst[:h*stride] {
		dst[i] = randPixel(&r, pmode, bdmax)
	}
	clear(cf)
	cls := classOf(tc.txtp)
	for i := 0; i <= tc.eob; i++ {
		var rc int
		switch cls {
		case class2D:
			rc = int(levels.Scans[tc.tx][i])
		case classH:
			rc = i
		default:
			x, y := i&(4<<slw-1), i>>(slw+2)
			rc = x<<(slh+2) | y
		}
		if i != tc.eob && r.Intn(3) == 0 {
			continue
		}
		var v int32
		switch tc.cmode {
		case 0:
			k := r.Intn(12)
			v = int32(r.Next() & (1<<k - 1))
			if r.Next()&1 != 0 {
				v = -v
			}
		case 1:
			v = cfmax
			if r.Next()&1 != 0 {
				v = -cfmax - 1
			}
		default:
			v = int32(r.Intn(2*int(cfmax)+2)) - cfmax - 1
		}
		if v == 0 {
			v = 1
		}
		cf[rc] = v
	}
}

func runItx[P levels.Pixel](t *testing.T, path string) map[[2]int]bool {
	var c Context[P]
	Init(&c)
	seen := map[[2]int]bool{}
	dstInt := make([]int, 64*80)
	dst := make([]P, 64*80)
	cf := make([]int32, 1024)
	for _, l := range dsptest.Lines(t, path) {
		tc := parseItxCase(t, l)
		fn := c.ItxfmAdd[tc.tx][tc.txtp]
		if fn == nil {
			t.Fatalf("%s: no kernel for size %d type %d", l.Where, tc.tx, tc.txtp)
		}
		seen[[2]int{int(tc.tx), int(tc.txtp)}] = true
		d := levels.TxfmDimensions[tc.tx]
		w, h := 4*int(d.W), 4*int(d.H)
		stride := w + 16
		tc.inputs(h, stride, dstInt, cf)
		for i := range dst[:h*stride] {
			dst[i] = P(dstInt[i])
		}
		in := dsptest.NewHash()
		dsptest.Pixels(&in, dst[:h*stride])
		for _, v := range cf {
			in.I32(v)
		}
		fn(dst, stride, cf, tc.eob, 1<<tc.bd-1)
		out := dsptest.NewHash()
		dsptest.Pixels(&out, dst[:h*stride])
		for _, v := range cf {
			out.I32(v)
		}
		l.Check(t, 6, in, out)
	}
	for tx := range levels.NRectTxSizes {
		for txtp := range levels.NTxTypesPlusLL {
			if c.ItxfmAdd[tx][txtp] != nil && !seen[[2]int{int(tx), int(txtp)}] {
				t.Errorf("%s: kernel for size %d type %d has no golden vectors", path, tx, txtp)
			}
		}
	}
	return seen
}

func TestItxfmAddMatchesDav1d(t *testing.T) {
	var counts []int
	for _, bd := range []int{8, 10, 12} {
		path := fmt.Sprintf("testdata/itx%d.txt.gz", bd)
		var seen map[[2]int]bool
		if bd == 8 {
			seen = runItx[uint8](t, path)
		} else {
			seen = runItx[uint16](t, path)
		}
		counts = append(counts, len(seen))
	}
	for _, n := range counts {
		if n != 156 {
			t.Errorf("golden vectors cover %d size and type pairs, want all 156 dav1d has", n)
		}
	}
}
