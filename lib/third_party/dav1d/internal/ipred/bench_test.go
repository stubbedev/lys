package ipred

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

type benchPred struct {
	name  string
	mode  levels.IntraPredMode
	angle int
}

var benchPreds = []benchPred{
	{"dc", levels.DcPred, 0},
	{"v", levels.VertPred, 0},
	{"h", levels.HorPred, 0},
	{"paeth", levels.PaethPred, 0},
	{"smooth", levels.SmoothPred, 0},
	{"smooth_v", levels.SmoothVPred, 0},
	{"smooth_h", levels.SmoothHPred, 0},
	{"z1", levels.Z1Pred, 42},
	{"z1_filtered", levels.Z1Pred, 42 | AngleUseEdgeFilterFlag},
	{"z2", levels.Z2Pred, 129},
	{"z2_filtered", levels.Z2Pred, 129 | AngleUseEdgeFilterFlag},
	{"z3", levels.Z3Pred, 219},
	{"z3_filtered", levels.Z3Pred, 219 | AngleUseEdgeFilterFlag},
	{"filter", levels.FilterPred, 1},
}

func benchIntraPred[P levels.Pixel](b *testing.B, bd int) {
	var c Context[P]
	Init(&c)
	bdmax := 1<<bd - 1
	r := dsptest.NewRng(1)
	edge := make([]P, edgeLen)
	fillRandom(&r, edge, bdmax)
	for _, size := range []int{4, 8, 16, 32} {
		dst := make([]P, size*size)
		for _, p := range benchPreds {
			b.Run(fmt.Sprintf("%s/%dx%d", p.name, size, size), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					c.IntraPred[p.mode](dst, size, edge, edgeOff, size, size, p.angle, size, size, bdmax)
				}
			})
		}
		ac := make([]int16, size*size)
		for i := range ac {
			ac[i] = int16(r.Intn(512) - 256)
		}
		b.Run(fmt.Sprintf("cfl_pred/%dx%d", size, size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.CflPred[levels.DcPred](dst, size, edge, edgeOff, size, size, ac, 5, bdmax)
			}
		})
		luma := make([]P, 4*size*size)
		fillRandom(&r, luma, bdmax)
		b.Run(fmt.Sprintf("cfl_ac420/%dx%d", size, size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.CflAc[0](ac, luma, 2*size, 0, 0, size, size)
			}
		})
		pal := make([]P, 8)
		fillRandom(&r, pal, bdmax)
		idx := make([]uint8, size*size/2)
		for i := range idx {
			idx[i] = uint8(r.Intn(8) | r.Intn(8)<<4)
		}
		b.Run(fmt.Sprintf("pal/%dx%d", size, size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				c.PalPred(dst, size, pal, idx, size, size)
			}
		})
	}
}

func BenchmarkIntraPred8(b *testing.B)  { benchIntraPred[uint8](b, 8) }
func BenchmarkIntraPred10(b *testing.B) { benchIntraPred[uint16](b, 10) }

func BenchmarkPrepareIntraEdge(b *testing.B) {
	const pw, ph = 8 + 64 + 8, 8 + 64 + 8
	r := dsptest.NewRng(2)
	plane := make([]uint8, pw*ph)
	fillRandom(&r, plane, 255)
	edge := make([]uint8, topleftLen)
	dstOff := (8+16)*pw + 8 + 16
	b.ReportAllocs()
	for b.Loop() {
		angle := 1
		PrepareIntraEdge(4, true, 4, true, 16, 16, EdgeAllTrAndBl, plane, dstOff, pw, nil,
			levels.DiagDownRightPred, &angle, 4, 4, true, edge, topleftOff, 255)
	}
}
