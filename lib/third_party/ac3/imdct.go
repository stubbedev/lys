package ac3

import (
	"math"
	"math/bits"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Twiddles for the long (512-point) and short (256-point pair) inverse
// MDCTs: xcos[k] = -cos(2π(8k+1)/(8N)), xsin[k] = -sin(...), with N 512
// for the long transform and the doubled-angle table of §7.9.4.2 for
// the short pair.
var (
	longCos  [128]float32
	longSin  [128]float32
	shortCos [64]float32
	shortSin [64]float32
)

var twiddles sync.Once

// prepareTwiddles builds the inverse MDCT twiddle tables on first use.
func prepareTwiddles() {
	twiddles.Do(func() {
		const n = 512.0
		for k := range longCos {
			a := 2 * math.Pi * (float64(8*float64(k)) + 1) / (8 * n)
			longCos[k], longSin[k] = float32(-gomath.Cos(a)), float32(-gomath.Sin(a))
		}
		for k := range shortCos {
			a := 2 * math.Pi * (float64(8*float64(k)) + 1) / (4 * n)
			shortCos[k], shortSin[k] = float32(-gomath.Cos(a)), float32(-gomath.Sin(a))
		}
	})
}

// ifft is an in-place unnormalised radix-2 inverse FFT with the
// exp(+j2πkn/N) kernel.
func ifft(buf []complex64) {
	n := len(buf)
	log2 := bits.TrailingZeros(uint(n))
	for i := range n {
		j := int(bits.Reverse(uint(i)) >> (bits.UintSize - log2))
		if j > i {
			buf[i], buf[j] = buf[j], buf[i]
		}
	}
	for half := 1; half < n; half <<= 1 {
		theta := math.Pi / float64(half)
		wpr, wpi := float32(gomath.Cos(theta)), float32(gomath.Sin(theta))
		step := 2 * half
		for k := 0; k < n; k += step {
			wr, wi := float32(1), float32(0)
			for j := range half {
				a, b := buf[k+j], buf[k+j+half]
				br, bi := real(b), imag(b)
				tr, ti := float32(wr*br)-float32(wi*bi), float32(wr*bi)+float32(wi*br)
				buf[k+j] = complex(real(a)+tr, imag(a)+ti)
				buf[k+j+half] = complex(real(a)-tr, imag(a)-ti)
				wr, wi = float32(wr*wpr)-float32(wi*wpi), float32(wr*wpi)+float32(wi*wpr)
			}
		}
	}
}

// imdct512 is the §7.9.4.1 long-block 512-point inverse MDCT of the
// 256 transform coefficients in x, without the window multiplication.
func imdct512(x *[nCoeffs]float32, out *[512]float32) {
	var z [128]complex64
	for k := range z {
		a, b := x[256-2*k-1], x[2*k]
		cr, ci := longCos[k], longSin[k]
		z[k] = complex(float32(a*cr)-float32(b*ci), float32(b*cr)+float32(a*ci))
	}
	ifft(z[:])
	var yr, yi [128]float32
	for n := range yr {
		cr, ci := longCos[n], longSin[n]
		zr, zi := real(z[n]), imag(z[n])
		yr[n], yi[n] = float32(zr*cr)-float32(zi*ci), float32(zi*cr)+float32(zr*ci)
	}
	for n := range 64 {
		out[2*n] = -yi[64+n]
		out[2*n+1] = yr[64-n-1]
		out[128+2*n] = -yr[n]
		out[128+2*n+1] = yi[128-n-1]
		out[256+2*n] = -yr[64+n]
		out[256+2*n+1] = yi[64-n-1]
		out[384+2*n] = yi[n]
		out[384+2*n+1] = -yr[128-n-1]
	}
}

// imdct256Pair is the §7.9.4.2 pair of 256-point short inverse MDCTs
// of the interleaved coefficients in x, without the window.
func imdct256Pair(x *[nCoeffs]float32, out *[512]float32) {
	var x1, x2 [128]float32
	for k := range x1 {
		x1[k], x2[k] = x[2*k], x[2*k+1]
	}
	var z1, z2 [64]complex64
	for k := range z1 {
		cr, ci := shortCos[k], shortSin[k]
		a, b := x1[128-2*k-1], x1[2*k]
		z1[k] = complex(float32(a*cr)-float32(b*ci), float32(b*cr)+float32(a*ci))
		a, b = x2[128-2*k-1], x2[2*k]
		z2[k] = complex(float32(a*cr)-float32(b*ci), float32(b*cr)+float32(a*ci))
	}
	ifft(z1[:])
	ifft(z2[:])
	var yr1, yi1, yr2, yi2 [64]float32
	for n := range yr1 {
		cr, ci := shortCos[n], shortSin[n]
		zr, zi := real(z1[n]), imag(z1[n])
		yr1[n], yi1[n] = float32(zr*cr)-float32(zi*ci), float32(zi*cr)+float32(zr*ci)
		zr, zi = real(z2[n]), imag(z2[n])
		yr2[n], yi2[n] = float32(zr*cr)-float32(zi*ci), float32(zi*cr)+float32(zr*ci)
	}
	for n := range 64 {
		out[2*n] = -yi1[n]
		out[2*n+1] = yr1[64-n-1]
		out[128+2*n] = -yr1[n]
		out[128+2*n+1] = yi1[64-n-1]
		out[256+2*n] = -yr2[n]
		out[256+2*n+1] = yi2[64-n-1]
		out[384+2*n] = yi2[n]
		out[384+2*n+1] = -yr2[64-n-1]
	}
}
