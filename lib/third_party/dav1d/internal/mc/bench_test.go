package mc

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

var benchSizes = [][2]int{{4, 4}, {8, 8}, {16, 16}, {32, 32}, {64, 64}, {128, 128}}

// benchPositions are the four paths of put and prep: a copy, horizontal,
// vertical and both.
var benchPositions = []struct {
	name   string
	mx, my int
}{{"copy", 0, 0}, {"h", 5, 0}, {"v", 0, 11}, {"hv", 5, 11}}

func benchBuffers[P levels.Pixel](w, h, bd int) (src, dst []P, tmp []int16, ss int) {
	g := newGen(1)
	ss = w + 16
	src = make([]P, ss*(h+7))
	fillPixels(g, src, patUniform, bdMax(bd))
	dst = make([]P, w*h)
	tmp = make([]int16, w*h)
	return src, dst, tmp, ss
}

func benchPut[P levels.Pixel](b *testing.B, bd int, f levels.Filter2d) {
	var c Context[P]
	Init(&c)
	for _, sz := range benchSizes {
		for _, pos := range benchPositions {
			w, h := sz[0], sz[1]
			src, dst, tmp, ss := benchBuffers[P](w, h, bd)
			b.Run(fmt.Sprintf("put/%dx%d/%s", w, h, pos.name), func(b *testing.B) {
				b.SetBytes(int64(w * h))
				for b.Loop() {
					c.MC[f](dst, w, src, 3*ss+3, ss, w, h, pos.mx, pos.my, bdMax(bd))
				}
			})
			b.Run(fmt.Sprintf("prep/%dx%d/%s", w, h, pos.name), func(b *testing.B) {
				b.SetBytes(int64(w * h))
				for b.Loop() {
					c.MCT[f](tmp, src, 3*ss+3, ss, w, h, pos.mx, pos.my, bdMax(bd))
				}
			})
		}
	}
}

func BenchmarkMC8Regular(b *testing.B)   { benchPut[uint8](b, 8, levels.Filter2d8TapRegular) }
func BenchmarkMC10Regular(b *testing.B)  { benchPut[uint16](b, 10, levels.Filter2d8TapRegular) }
func BenchmarkMC8Bilinear(b *testing.B)  { benchPut[uint8](b, 8, levels.Filter2dBilinear) }
func BenchmarkMC10Bilinear(b *testing.B) { benchPut[uint16](b, 10, levels.Filter2dBilinear) }

func benchAvg[P levels.Pixel](b *testing.B, bd int) {
	var c Context[P]
	Init(&c)
	for _, sz := range benchSizes {
		w, h := sz[0], sz[1]
		g := newGen(2)
		t1, t2 := make([]int16, w*h), make([]int16, w*h)
		g.fillI16(t1, patUniform, bd)
		g.fillI16(t2, patUniform, bd)
		dst := make([]P, w*h)
		b.Run(fmt.Sprintf("avg/%dx%d", w, h), func(b *testing.B) {
			b.SetBytes(int64(w * h))
			for b.Loop() {
				c.Avg(dst, w, t1, t2, w, h, bdMax(bd))
			}
		})
		b.Run(fmt.Sprintf("w_avg/%dx%d", w, h), func(b *testing.B) {
			b.SetBytes(int64(w * h))
			for b.Loop() {
				c.WAvg(dst, w, t1, t2, w, h, 9, bdMax(bd))
			}
		})
	}
}

func BenchmarkAvg8(b *testing.B)  { benchAvg[uint8](b, 8) }
func BenchmarkAvg10(b *testing.B) { benchAvg[uint16](b, 10) }
