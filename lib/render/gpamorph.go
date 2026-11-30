package render

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

const (
	gpaMorphDeviation = 4.0
	gpaMorphSolid     = 100.0
	gpaMorphSlope     = 100.0
	gpaMorphIntercept = -20.0
	gpaMorphMargin    = 0.5
	gpaGaussReach     = 3.0
)

type morphSource struct {
	w, h           int
	region         image.Rectangle
	sigmaX, sigmaY float64
	alpha, solid   []float32
}

func newMorphSource(src *image.Alpha, region image.Rectangle, sigmaX, sigmaY float64) *morphSource {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	m := &morphSource{w: w, h: h, region: region, sigmaX: sigmaX, sigmaY: sigmaY, alpha: make([]float32, w*h), solid: make([]float32, w*h)}
	for y := range h {
		for x, v := range src.Pix[y*src.Stride:][:w] {
			a := float32(v) / 255
			m.alpha[y*w+x] = a
			m.solid[y*w+x] = min(gpaMorphSolid*a, 1)
		}
	}
	m.clip(m.solid)
	return m
}

func morphRegion(bounds *pathTrack, t rasterx.Matrix2D, w, h int) image.Rectangle {
	bw, bh := bounds.maxX-bounds.minX, bounds.maxY-bounds.minY
	x0, y0 := bounds.minX-float64(gpaMorphMargin*bw), bounds.minY-float64(gpaMorphMargin*bh)
	x1, y1 := bounds.maxX+float64(gpaMorphMargin*bw), bounds.maxY+float64(gpaMorphMargin*bh)
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		x, y := t.Transform(c[0], c[1])
		minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
	}
	r := image.Rect(int(math.Ceil(minX-0.5)), int(math.Ceil(minY-0.5)), int(math.Floor(maxX-0.5))+1, int(math.Floor(maxY-0.5))+1)
	return r.Intersect(image.Rect(0, 0, w, h))
}

func (m *morphSource) clip(plane []float32) {
	for y := range m.h {
		row := plane[y*m.w:][:m.w]
		if y < m.region.Min.Y || y >= m.region.Max.Y {
			clear(row)
			continue
		}
		clear(row[:m.region.Min.X])
		clear(row[m.region.Max.X:])
	}
}

func (m *morphSource) step(v float64) *image.Alpha {
	deviation := float64(gpaMorphDeviation * (1 - v))
	sx, sy := float64(deviation*m.sigmaX), float64(deviation*m.sigmaY)
	blurred := gaussianBlur(m.alpha, m.w, m.h, sx, sy)
	m.clip(blurred)
	blob := gaussianBlur(m.solid, m.w, m.h, sx, sy)
	m.clip(blob)
	slope := float32(gpaMorphSlope + float64((1-gpaMorphSlope)*v))
	intercept := float32(gpaMorphIntercept + float64(-gpaMorphIntercept*v))
	out := image.NewAlpha(image.Rect(0, 0, m.w, m.h))
	for i, b := range blob {
		a := min(max(float32(slope*b)+intercept, 0), 1)
		out.Pix[i] = uint8(math.Round(float64(float32(a*blurred[i]) * 255)))
	}
	return out
}

func gaussianBlur(src []float32, w, h int, sigmaX, sigmaY float64) []float32 {
	tmp := make([]float32, len(src))
	gaussPass(tmp, src, w, h, 1, w, gaussKernel(sigmaX))
	out := make([]float32, len(src))
	gaussPass(out, tmp, h, w, w, 1, gaussKernel(sigmaY))
	return out
}

func gaussKernel(sigma float64) []float32 {
	reach := int(math.Ceil(gpaGaussReach * sigma))
	if reach < 1 {
		return []float32{1}
	}
	weights := make([]float64, 2*reach+1)
	sum := 0.0
	for i := range weights {
		d := float64(i - reach)
		weights[i] = gomath.Exp(-float64(d*d) / float64(2*sigma*sigma))
		sum += weights[i]
	}
	k := make([]float32, len(weights))
	for i, wt := range weights {
		k[i] = float32(wt / sum)
	}
	return k
}

func gaussPass(dst, src []float32, n, lines, step, lineStep int, k []float32) {
	reach := len(k) / 2
	for l := range lines {
		base := l * lineStep
		for i := range n {
			var acc float32
			for j, wt := range k {
				at := i + j - reach
				if at < 0 || at >= n {
					continue
				}
				acc += float32(wt * src[base+at*step])
			}
			dst[base+i*step] = acc
		}
	}
}
