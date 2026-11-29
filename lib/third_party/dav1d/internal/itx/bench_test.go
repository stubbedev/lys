package itx

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/dsptest"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

var benchSizes = []levels.TxfmSize{
	levels.Tx4x4, levels.Tx8x8, levels.Tx16x16, levels.Tx32x32, levels.Tx64x64, levels.Rtx16x8,
}

func benchItx[P levels.Pixel](b *testing.B, bd int) {
	var c Context[P]
	Init(&c)
	bdmax := 1<<bd - 1
	for _, tx := range benchSizes {
		d := levels.TxfmDimensions[tx]
		w, h := 4*int(d.W), 4*int(d.H)
		n := min(w, 32) * min(h, 32)
		for _, txtp := range []levels.TxfmType{levels.DctDct, levels.AdstAdst, levels.Idtx} {
			fn := c.ItxfmAdd[tx][txtp]
			if fn == nil {
				continue
			}
			for _, eob := range []int{0, n - 1} {
				b.Run(fmt.Sprintf("%dx%d/type%d/eob%d", w, h, txtp, eob), func(b *testing.B) {
					dst := make([]P, w*h)
					src := make([]int32, 1024)
					cf := make([]int32, 1024)
					r := dsptest.NewRng(uint64(tx))
					for i := range eob + 1 {
						src[levels.Scans[tx][i]] = int32(r.Intn(512)) - 256
					}
					b.ReportAllocs()
					for b.Loop() {
						copy(cf, src)
						fn(dst, w, cf, eob, bdmax)
					}
				})
			}
		}
	}
}

func BenchmarkItxfmAdd8(b *testing.B)  { benchItx[uint8](b, 8) }
func BenchmarkItxfmAdd10(b *testing.B) { benchItx[uint16](b, 10) }
