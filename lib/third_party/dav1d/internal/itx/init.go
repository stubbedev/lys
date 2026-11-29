package itx

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

var shifts = [levels.NRectTxSizes]uint{
	levels.Tx4x4:    0,
	levels.Rtx4x8:   0,
	levels.Rtx4x16:  1,
	levels.Rtx8x4:   0,
	levels.Tx8x8:    1,
	levels.Rtx8x16:  1,
	levels.Rtx8x32:  2,
	levels.Rtx16x4:  1,
	levels.Rtx16x8:  1,
	levels.Tx16x16:  2,
	levels.Rtx16x32: 1,
	levels.Rtx16x64: 2,
	levels.Rtx32x8:  2,
	levels.Rtx32x16: 1,
	levels.Tx32x32:  2,
	levels.Rtx32x64: 1,
	levels.Rtx64x16: 2,
	levels.Rtx64x32: 1,
	levels.Tx64x64:  2,
}

var slotTypes = [levels.NTxTypes]levels.TxfmType{
	levels.DctDct:           levels.DctDct,
	levels.Idtx:             levels.Idtx,
	levels.DctAdst:          levels.AdstDct,
	levels.AdstDct:          levels.DctAdst,
	levels.AdstAdst:         levels.AdstAdst,
	levels.AdstFlipadst:     levels.FlipadstAdst,
	levels.FlipadstAdst:     levels.AdstFlipadst,
	levels.DctFlipadst:      levels.FlipadstDct,
	levels.FlipadstDct:      levels.DctFlipadst,
	levels.FlipadstFlipadst: levels.FlipadstFlipadst,
	levels.HDct:             levels.VDct,
	levels.VDct:             levels.HDct,
	levels.HFlipadst:        levels.VFlipadst,
	levels.VFlipadst:        levels.HFlipadst,
	levels.HAdst:            levels.VAdst,
	levels.VAdst:            levels.HAdst,
}

func slotCount(tx levels.TxfmSize) int {
	switch tx {
	case levels.Tx16x16:
		return 12
	case levels.Rtx8x32, levels.Rtx16x32, levels.Rtx32x8, levels.Rtx32x16, levels.Tx32x32:
		return 2
	case levels.Rtx16x64, levels.Rtx32x64, levels.Rtx64x16, levels.Rtx64x32, levels.Tx64x64:
		return 1
	}
	return int(levels.NTxTypes)
}

var slotOrder = [levels.NTxTypes]levels.TxfmType{
	levels.DctDct, levels.Idtx,
	levels.DctAdst, levels.AdstDct, levels.AdstAdst, levels.AdstFlipadst,
	levels.FlipadstAdst, levels.DctFlipadst, levels.FlipadstDct,
	levels.FlipadstFlipadst, levels.HDct, levels.VDct,
	levels.HFlipadst, levels.VFlipadst, levels.HAdst, levels.VAdst,
}

// Init is dav1d_itx_dsp_init: it fills c with the C kernels.
func Init[P levels.Pixel](c *Context[P]) {
	*c = Context[P]{}
	c.ItxfmAdd[levels.Tx4x4][levels.WhtWht] = invTxfmAddWht4x4[P]
	for tx := range levels.NRectTxSizes {
		for _, slot := range slotOrder[:slotCount(tx)] {
			c.ItxfmAdd[tx][slot] = txfmFn[P](tx, slotTypes[slot])
		}
	}
}

func txfmFn[P levels.Pixel](tx levels.TxfmSize, txtp levels.TxfmType) ItxfmFn[P] {
	shift := shifts[tx]
	d := levels.TxfmDimensions[tx]
	switch n := int(d.W) * int(d.H) * 16; {
	case n <= 16:
		return func(dst []P, stride int, coeff []int32, eob, bitdepthMax int) {
			var col [16]int32
			invTxfmAdd(dst, stride, coeff, eob, tx, shift, txtp, bitdepthMax, col[:])
		}
	case n <= 64:
		return func(dst []P, stride int, coeff []int32, eob, bitdepthMax int) {
			var col [64]int32
			invTxfmAdd(dst, stride, coeff, eob, tx, shift, txtp, bitdepthMax, col[:])
		}
	case n <= 256:
		return func(dst []P, stride int, coeff []int32, eob, bitdepthMax int) {
			var col [256]int32
			invTxfmAdd(dst, stride, coeff, eob, tx, shift, txtp, bitdepthMax, col[:])
		}
	case n <= 1024:
		return func(dst []P, stride int, coeff []int32, eob, bitdepthMax int) {
			var col [1024]int32
			invTxfmAdd(dst, stride, coeff, eob, tx, shift, txtp, bitdepthMax, col[:])
		}
	default:
		return func(dst []P, stride int, coeff []int32, eob, bitdepthMax int) {
			var col [4096]int32
			invTxfmAdd(dst, stride, coeff, eob, tx, shift, txtp, bitdepthMax, col[:])
		}
	}
}

func invTxfmAddWht4x4[P levels.Pixel](dst []P, stride int, coeff []int32, _, bitdepthMax int) {
	pixelMax := 0xff
	if !is8bit[P]() {
		pixelMax = bitdepthMax
	}
	var tmp [16]int32
	for y := range 4 {
		c := tmp[y*4 : y*4+4]
		for x := range 4 {
			c[x] = coeff[y+x*4] >> 2
		}
		invWht4(c, 1)
	}
	clear(coeff[:16])
	for x := range 4 {
		invWht4(tmp[x:], 4)
	}
	for y := range 4 {
		row := dst[y*stride : y*stride+4]
		for x := range row {
			row[x] = clipPixel[P](int(row[x])+int(tmp[y*4+x]), pixelMax)
		}
	}
}
