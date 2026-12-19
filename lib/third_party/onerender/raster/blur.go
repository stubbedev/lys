package raster

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// blurPlane blurs an interleaved float plane of w by h pixels with ch
// channels by a Gaussian of standard deviation (sx, sy) device pixels. Pixels
// past the edge are zero, or repeat the edge pixel when clamp is set. Small
// deviations convolve with the exact kernel; large ones use three box blurs,
// which is what browsers do (Filter Effects 1 section 5.1 allows it). Sums
// run in float64 and products are rounded before they are added, so the
// result is the same on every architecture.
func blurPlane(p []float32, w, h, ch int, sx, sy float64, clamp bool) {
	if w == 0 || h == 0 {
		return
	}
	if sx > 0 {
		tmp := make([]float32, max(w, h)*ch)
		line := make([]float32, max(w, h)*ch)
		for y := 0; y < h; y++ {
			row := p[y*w*ch : (y+1)*w*ch]
			blurLine(row, line, tmp, w, ch, sx, clamp)
		}
	}
	if sy > 0 {
		col := make([]float32, h*ch)
		tmp := make([]float32, h*ch)
		line := make([]float32, h*ch)
		for x := 0; x < w; x++ {
			for y := 0; y < h; y++ {
				copy(col[y*ch:(y+1)*ch], p[(y*w+x)*ch:(y*w+x)*ch+ch])
			}
			blurLine(col, line, tmp, h, ch, sy, clamp)
			for y := 0; y < h; y++ {
				copy(p[(y*w+x)*ch:(y*w+x)*ch+ch], col[y*ch:(y+1)*ch])
			}
		}
	}
}

// blurLine blurs one line of n pixels in place.
func blurLine(line, out, tmp []float32, n, ch int, sigma float64, clamp bool) {
	if sigma <= 0 {
		return
	}
	if sigma > float64(4*n) && n > 0 {
		// A deviation this far beyond the line spreads every pixel over all
		// the others: the line becomes its mean.
		for c := 0; c < ch; c++ {
			var sum float64
			for i := 0; i < n; i++ {
				sum += float64(line[i*ch+c])
			}
			m := float32(sum / float64(n))
			for i := 0; i < n; i++ {
				line[i*ch+c] = m
			}
		}
		return
	}
	if sigma > 6 {
		d := int(math.Floor(float64(sigma*3*math.Sqrt(2*math.Pi)/4) + 0.5))
		if d < 1 {
			d = 1
		}
		if d%2 == 1 {
			boxPass(line, out, n, ch, d/2, d/2, clamp)
			boxPass(out, line, n, ch, d/2, d/2, clamp)
			boxPass(line, out, n, ch, d/2, d/2, clamp)
		} else {
			boxPass(line, out, n, ch, d/2, d/2-1, clamp)
			boxPass(out, line, n, ch, d/2-1, d/2, clamp)
			boxPass(line, out, n, ch, d/2, d/2, clamp)
		}
		copy(line[:n*ch], out[:n*ch])
		return
	}
	r := int(math.Ceil(sigma * 3))
	k := make([]float64, 2*r+1)
	var sum float64
	for i := -r; i <= r; i++ {
		v := gomath.Exp(-float64(i*i) / (2 * sigma * sigma))
		k[i+r] = v
		sum += v
	}
	for i := range k {
		k[i] /= sum
	}
	for x := 0; x < n; x++ {
		for c := 0; c < ch; c++ {
			var acc float64
			for t := -r; t <= r; t++ {
				xx := x + t
				if xx < 0 || xx >= n {
					if !clamp {
						continue
					}
					if xx < 0 {
						xx = 0
					} else {
						xx = n - 1
					}
				}
				acc += float64(k[t+r] * float64(line[xx*ch+c]))
			}
			out[x*ch+c] = float32(acc)
		}
	}
	copy(line[:n*ch], out[:n*ch])
}

// boxPass averages each pixel with left pixels before it and right after it.
func boxPass(src, dst []float32, n, ch, left, right int, clamp bool) {
	size := float64(left + right + 1)
	at := func(i, c int) float64 {
		if i < 0 || i >= n {
			if !clamp {
				return 0
			}
			if i < 0 {
				i = 0
			} else {
				i = n - 1
			}
		}
		return float64(src[i*ch+c])
	}
	for c := 0; c < ch; c++ {
		var acc float64
		for i := -left; i <= right; i++ {
			acc += at(i, c)
		}
		for x := 0; x < n; x++ {
			dst[x*ch+c] = float32(acc / size)
			acc += at(x+right+1, c) - at(x-left, c)
		}
	}
}
