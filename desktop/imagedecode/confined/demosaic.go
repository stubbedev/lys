package confined

import "github.com/stubbedev/lys/lib/parallel"

// demosaic fills in each pixel's missing colours of a colour filter
// array, its rows spread over the background goroutines: Malvar, He and
// Cutler's gradient-corrected interpolation for a Bayer pattern (2 x 2
// of one red, two greens and one blue), Markesteijn's for an X-Trans
// pattern (isXTrans; its CIELab by toXYZ, camera RGB to XYZ of D50),
// else each missing colour the mean of its nearest pixels of that
// colour.
func demosaic(p samplePlane, c cfa, toXYZ mat3) (rgbPlane, error) {
	if isXTrans(c) {
		return markesteijn(p, c, toXYZ)
	}
	out := rgbPlane{w: p.w, h: p.h, v: make([]float32, 3*p.w*p.h)}
	reflect := func(v, n int) int {
		for v < 0 || v >= n {
			if v < 0 {
				v = -v
			}
			if v >= n {
				v = 2*(n-1) - v
			}
		}
		return v
	}
	at := func(x, y int) float64 {
		if p.w < 2 || p.h < 2 {
			return float64(p.v[min(max(y, 0), p.h-1)*p.w+min(max(x, 0), p.w-1)])
		}
		return float64(p.v[reflect(y, p.h)*p.w+reflect(x, p.w)])
	}
	bayer := c.rows == 2 && c.cols == 2 && c.colour[0]+c.colour[1]+c.colour[2]+c.colour[3] == 4 && c.colour[0] != c.colour[3]
	parallel.Each(p.h, func() func(int) {
		return func(y int) {
			for x := range p.w {
				own := c.at(x, y)
				var v [3]float64
				v[own] = at(x, y)
				if bayer {
					mhc(&v, own, c, x, y, at)
				} else {
					nearest(&v, own, c, x, y, at)
				}
				for k := range 3 {
					out.v[3*(y*p.w+x)+k] = float32(min(max(v[k], 0), 1))
				}
			}
		}
	})
	return out, nil
}

// tap is one weight of a demosaicing kernel, at an offset.
type tap struct {
	dx, dy int
	w      float64
}

// Malvar, He and Cutler's kernels, in eighths: green at red or blue
// (cross), red or blue at green from its row's neighbours (rowWise) or
// its column's (colWise), and red at blue or blue at red (diagonal).
var (
	mhcCross    = []tap{{0, 0, 4}, {-1, 0, 2}, {1, 0, 2}, {0, -1, 2}, {0, 1, 2}, {-2, 0, -1}, {2, 0, -1}, {0, -2, -1}, {0, 2, -1}}
	mhcRowWise  = []tap{{0, 0, 5}, {-1, 0, 4}, {1, 0, 4}, {-2, 0, -1}, {2, 0, -1}, {-1, -1, -1}, {1, -1, -1}, {-1, 1, -1}, {1, 1, -1}, {0, -2, 0.5}, {0, 2, 0.5}}
	mhcColWise  = []tap{{0, 0, 5}, {0, -1, 4}, {0, 1, 4}, {0, -2, -1}, {0, 2, -1}, {-1, -1, -1}, {1, -1, -1}, {-1, 1, -1}, {1, 1, -1}, {-2, 0, 0.5}, {2, 0, 0.5}}
	mhcDiagonal = []tap{{0, 0, 6}, {-1, -1, 2}, {1, -1, 2}, {-1, 1, 2}, {1, 1, 2}, {-2, 0, -1.5}, {2, 0, -1.5}, {0, -2, -1.5}, {0, 2, -1.5}}
)

// mhc fills in pixel (x, y)'s missing colours by Malvar, He and
// Cutler's 5 x 5 kernels.
func mhc(v *[3]float64, own int, c cfa, x, y int, at func(x, y int) float64) {
	k := func(taps []tap) float64 {
		sum := 0.0
		for _, t := range taps {
			sum += float64(t.w * at(x+t.dx, y+t.dy))
		}
		return float64(sum / 8)
	}
	if own != 1 {
		v[1] = k(mhcCross)
		v[2-own] = k(mhcDiagonal)
		return
	}
	horizontal := c.at(x+1, y)
	v[horizontal] = k(mhcRowWise)
	v[2-horizontal] = k(mhcColWise)
}

// nearest fills in pixel (x, y)'s missing colours each as the mean of
// that colour's pixels within one, else two, pixels of it.
func nearest(v *[3]float64, own int, c cfa, x, y int, at func(x, y int) float64) {
	for colour := range 3 {
		if colour == own {
			continue
		}
		for r := 1; r <= 3; r++ {
			sum, n := 0.0, 0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if c.at(((x+dx)%c.cols+c.cols)%c.cols, ((y+dy)%c.rows+c.rows)%c.rows) == colour {
						sum += at(x+dx, y+dy)
						n++
					}
				}
			}
			if n > 0 {
				v[colour] = sum / float64(n)
				break
			}
		}
	}
}
