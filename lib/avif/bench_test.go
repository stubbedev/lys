package avif

import "testing"

func benchPlanes(l layout, depth int) planes {
	const w, h = 4000, 3000
	p := planes{width: w, height: h, depth: depth, layout: l}
	p.pix[0], p.stride[0] = make([]uint16, w*h), w
	for i := range p.pix[0] {
		p.pix[0][i] = uint16(i*7) & (1<<depth - 1)
	}
	sx, sy := l.shift()
	cw, ch := (w+sx)>>sx, (h+sy)>>sy
	for i := 1; i < 3; i++ {
		p.pix[i], p.stride[i] = make([]uint16, cw*ch), cw
		for k := range p.pix[i] {
			p.pix[i][k] = uint16(k*13+i) & (1<<depth - 1)
		}
	}
	return p
}

func BenchmarkToImage420(b *testing.B) {
	p := benchPlanes(layout420, 8)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := toImage(&p, nil, false, signal{matrix: mcBT601, fullRange: true}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkToImage444(b *testing.B) {
	p := benchPlanes(layout444, 10)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := toImage(&p, nil, false, signal{matrix: mcBT709}); err != nil {
			b.Fatal(err)
		}
	}
}
