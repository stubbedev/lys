// Package itx is dav1d 1.5.3's inverse transforms (src/itx_1d.c and
// src/itx_tmpl.c): every inv_txfm_add_* of Dav1dInvTxfmDSPContext, for
// every transform size and type pair, generic over the pixel type.
package itx

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// ItxfmFn is dav1d's itxfm_fn: it inverse-transforms the coefficients of one
// transform block, whose last nonzero coefficient in scan order is at eob,
// adds the residual to dst (stride in pixels) clipped to the pixel range, and
// zeroes the coefficients it read. coeff is dav1d's coef buffer, int32 at
// every bitdepth; 8-bit pictures ignore bitdepthMax.
type ItxfmFn[P levels.Pixel] func(dst []P, stride int, coeff []int32, eob, bitdepthMax int)

// Context is Dav1dInvTxfmDSPContext: ItxfmAdd[size][type] is nil for the
// pairs AV1 never codes.
type Context[P levels.Pixel] struct {
	ItxfmAdd [levels.NRectTxSizes][levels.NTxTypesPlusLL]ItxfmFn[P]
}

type tx1dType uint8

const (
	dct tx1dType = iota
	adst
	identity
	flipadst
)

var tx1dTypes = [levels.NTxTypes][2]tx1dType{
	levels.DctDct:           {dct, dct},
	levels.AdstDct:          {adst, dct},
	levels.DctAdst:          {dct, adst},
	levels.AdstAdst:         {adst, adst},
	levels.FlipadstDct:      {flipadst, dct},
	levels.DctFlipadst:      {dct, flipadst},
	levels.FlipadstFlipadst: {flipadst, flipadst},
	levels.AdstFlipadst:     {adst, flipadst},
	levels.FlipadstAdst:     {flipadst, adst},
	levels.Idtx:             {identity, identity},
	levels.VDct:             {dct, identity},
	levels.HDct:             {identity, dct},
	levels.VAdst:            {adst, identity},
	levels.HAdst:            {identity, adst},
	levels.VFlipadst:        {flipadst, identity},
	levels.HFlipadst:        {identity, flipadst},
}

func txfm1d(c []int32, stride int, mn, mx int32, sz uint8, typ tx1dType) {
	switch sz {
	case 0:
		switch typ {
		case dct:
			invDct4(c, stride, mn, mx)
		case adst:
			invAdst4(c, stride)
		case flipadst:
			invFlipadst4(c, stride)
		case identity:
			invIdentity4(c, stride)
		}
	case 1:
		switch typ {
		case dct:
			invDct8(c, stride, mn, mx)
		case adst:
			invAdst8(c, stride, mn, mx)
		case flipadst:
			invFlipadst8(c, stride, mn, mx)
		case identity:
			invIdentity8(c, stride)
		}
	case 2:
		switch typ {
		case dct:
			invDct16(c, stride, mn, mx)
		case adst:
			invAdst16(c, stride, mn, mx)
		case flipadst:
			invFlipadst16(c, stride, mn, mx)
		case identity:
			invIdentity16(c, stride)
		}
	case 3:
		if typ == identity {
			invIdentity32(c, stride)
		} else {
			invDct32(c, stride, mn, mx)
		}
	default:
		invDct64(c, stride, mn, mx)
	}
}

func clipPixel[P levels.Pixel](v, pixelMax int) P {
	return P(min(max(v, 0), pixelMax))
}

func invTxfmAdd[P levels.Pixel](dst []P, stride int, coeff []int32, eob int,
	tx levels.TxfmSize, shift uint, txtp levels.TxfmType, bitdepthMax int,
	tmp []int32,
) {
	tDim := &levels.TxfmDimensions[tx]
	w, h := 4*int(tDim.W), 4*int(tDim.H)
	isRect2 := w*2 == h || h*2 == w
	rnd := int32(1<<shift) >> 1
	hbd := !is8bit[P]()
	pixelMax := 0xff
	if hbd {
		pixelMax = bitdepthMax
	}

	if txtp == levels.DctDct && eob < 1 {
		dc := int(coeff[0])
		coeff[0] = 0
		if isRect2 {
			dc = (dc*181 + 128) >> 8
		}
		dc = (dc*181 + 128) >> 8
		dc = (dc + int(rnd)) >> shift
		dc = (dc*181 + 128 + 2048) >> 12
		for y := range h {
			row := dst[y*stride : y*stride+w]
			for x := range row {
				row[x] = clipPixel[P](int(row[x])+dc, pixelMax)
			}
		}
		return
	}

	txtps := tx1dTypes[txtp]
	sh, sw := min(h, 32), min(w, 32)
	rowClipMin, colClipMin := int32(-1<<15), int32(-1<<15)
	if hbd {
		rowClipMin = int32(^uint32(bitdepthMax) << 7)
		colClipMin = int32(^uint32(bitdepthMax) << 5)
	}
	rowClipMax, colClipMax := ^rowClipMin, ^colClipMin

	var lastNonzeroCol int
	switch {
	case txtps[1] == identity && txtps[0] != identity:
		lastNonzeroCol = min(sh-1, eob)
	case txtps[0] == identity && txtps[1] != identity:
		lastNonzeroCol = eob >> (tDim.Lw + 2)
	default:
		lastNonzeroCol = int(levels.LastNonzeroColFromEOB[tx][eob])
	}
	tmp = tmp[:w*h]
	for y := 0; y <= lastNonzeroCol; y++ {
		c := tmp[y*w : (y+1)*w]
		if isRect2 {
			for x := range sw {
				c[x] = (coeff[y+x*sh]*181 + 128) >> 8
			}
		} else {
			for x := range sw {
				c[x] = coeff[y+x*sh]
			}
		}
		txfm1d(c, 1, rowClipMin, rowClipMax, tDim.Lw, txtps[0])
	}
	clear(tmp[(lastNonzeroCol+1)*w : sh*w])
	clear(coeff[:sw*sh])
	for i, v := range tmp[:w*sh] {
		tmp[i] = iclip((v+rnd)>>shift, colClipMin, colClipMax)
	}
	for x := range w {
		txfm1d(tmp[x:], w, colClipMin, colClipMax, tDim.Lh, txtps[1])
	}
	for y := range h {
		row := dst[y*stride : y*stride+w]
		c := tmp[y*w : (y+1)*w]
		for x := range row {
			row[x] = clipPixel[P](int(row[x])+int((c[x]+8)>>4), pixelMax)
		}
	}
}

func is8bit[P levels.Pixel]() bool {
	_, ok := any(P(0)).(uint8)
	return ok
}
