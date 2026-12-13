package alac

// firstOrder is the predictor order that integrates the residuals once,
// ignoring the coefficients, as Apple's dp_dec.c short-circuits it.
const firstOrder = 31

// unpredict reconstructs a channel's samples into out from its
// residuals pc, which may be out itself for the first-order predictor:
// order 0 copies them, firstOrder integrates them once, and any other
// order runs the adaptive linear predictor of coefs[:order], adapting
// the coefficients as Apple's dp_dec.c does. Samples wrap to chanBits
// bits; the arithmetic wraps in int32 as there.
func unpredict(pc, out []int32, coefs []int16, order int, chanBits, denShift uint) {
	num := len(out)
	if num == 0 {
		return
	}
	shift := 32 - chanBits
	wrap := func(v int32) int32 { return v << shift >> shift }
	out[0] = pc[0]
	switch order {
	case 0:
		copy(out[1:], pc[1:num])
		return
	case firstOrder:
		for j := 1; j < num; j++ {
			out[j] = wrap(pc[j] + out[j-1])
		}
		return
	}
	for j := 1; j <= order && j < num; j++ {
		out[j] = wrap(pc[j] + out[j-1])
	}
	lim := order + 1
	denHalf := int32(1) << (denShift - 1)
	for j := lim; j < num; j++ {
		top := out[j-lim]
		recent := out[j-order : j]
		var sum int32
		for k, c := range coefs[:order] {
			sum += int32(c) * (recent[order-1-k] - top)
		}
		del := pc[j]
		out[j] = wrap(del + top + (sum+denHalf)>>denShift)
		adapt(coefs[:order], recent, top, del, denShift)
	}
}

// adapt moves the coefficients a step against the sign of the residual
// del, from the oldest sample's, until the steps account for it.
func adapt(coefs []int16, recent []int32, top, del int32, denShift uint) {
	order := len(coefs)
	switch {
	case del > 0:
		for k := order - 1; k >= 0; k-- {
			dd := top - recent[order-1-k]
			sgn := sign(dd)
			coefs[k] -= int16(sgn)                           //nolint:gosec // -1, 0 or 1
			del -= int32(order-k) * ((sgn * dd) >> denShift) //nolint:gosec // order is at most 30
			if del <= 0 {
				return
			}
		}
	case del < 0:
		for k := order - 1; k >= 0; k-- {
			dd := top - recent[order-1-k]
			sgn := sign(dd)
			coefs[k] += int16(sgn)                            //nolint:gosec // -1, 0 or 1
			del -= int32(order-k) * ((-sgn * dd) >> denShift) //nolint:gosec // order is at most 30
			if del >= 0 {
				return
			}
		}
	}
}

func sign(v int32) int32 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}
