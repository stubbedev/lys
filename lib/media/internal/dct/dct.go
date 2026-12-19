// Package dct is the orthonormal 8x8 inverse DCT the ProRes and DV
// decoders share, in float32 on blocks in natural order.
package dct

// The inverse DCT's basis values, cos(kπ/16)/2.
const (
	C1 = 0.49039264020161522456
	C2 = 0.46193976625564337806
	C3 = 0.41573480615127261854
	C4 = 0.35355339059327376220
	C5 = 0.27778511650980111237
	C6 = 0.19134171618254488586
	C7 = 0.09754516100806413392
)

// Inverse transforms a block of coefficients in natural order into
// samples in place: the orthonormal 8x8 inverse DCT, rows then columns.
func Inverse(b *[64]float32) {
	for y := 0; y < 64; y += 8 {
		Inverse8(b, y, 1)
	}
	for x := range 8 {
		Inverse8(b, x, 8)
	}
}

// Inverse8 is the 8-point inverse DCT of the coefficients of b from at
// on, step apart, in place: the even coefficients make the symmetric
// half of the output, the odd ones the antisymmetric. A row or column of
// a DC alone, the common case, is flat.
func Inverse8(b *[64]float32, at, step int) {
	f0, f1, f2, f3 := b[at], b[at+step], b[at+2*step], b[at+3*step]
	f4, f5, f6, f7 := b[at+4*step], b[at+5*step], b[at+6*step], b[at+7*step]
	if f1 == 0 && f2 == 0 && f3 == 0 && f4 == 0 && f5 == 0 && f6 == 0 && f7 == 0 {
		v := C4 * f0
		for i := range 8 {
			b[at+i*step] = v
		}
		return
	}
	e0, e1 := float32(C4*(f0+f4)), float32(C4*(f0-f4))
	e2, e3 := float32(C2*f2)+float32(C6*f6), float32(C6*f2)-float32(C2*f6)
	a0, a1, a2, a3 := e0+e2, e1+e3, e1-e3, e0-e2
	o0 := float32(C1*f1) + float32(C3*f3) + float32(C5*f5) + float32(C7*f7)
	o1 := float32(C3*f1) - float32(C7*f3) - float32(C1*f5) - float32(C5*f7)
	o2 := float32(C5*f1) - float32(C1*f3) + float32(C7*f5) + float32(C3*f7)
	o3 := float32(C7*f1) - float32(C5*f3) + float32(C3*f5) - float32(C1*f7)
	b[at], b[at+7*step] = a0+o0, a0-o0
	b[at+step], b[at+6*step] = a1+o1, a1-o1
	b[at+2*step], b[at+5*step] = a2+o2, a2-o2
	b[at+3*step], b[at+4*step] = a3+o3, a3-o3
}
