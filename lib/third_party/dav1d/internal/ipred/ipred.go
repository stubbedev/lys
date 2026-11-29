// Package ipred is dav1d 1.5.3's intra prediction (src/ipred_tmpl.c and
// src/ipred_prepare_tmpl.c): the Dav1dIntraPredDSPContext kernels and the
// edge preparation that feeds them, generic over the pixel type.
//
// A C pointer that dav1d indexes on both sides of its target is a slice and
// an offset here: the kernels read topleft[topleftOff+i] for the C's
// topleft[i]. Strides are in pixels.
package ipred

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// AngularIpredFn is dav1d's angular_ipred_fn. It predicts a width x height
// block at dst from the edge pixels around topleft[topleftOff], laid out as
// PrepareIntraEdge leaves them. angle is the directional angle in degrees
// ORed with AngleUseEdgeFilterFlag and AngleSmoothEdgeFlag for the
// directional modes, the filter index for FilterPred, and unused otherwise.
// maxWidth and maxHeight bound the visible part of the block for Z2Pred's
// edge filter. 8-bit pictures ignore bitdepthMax.
type AngularIpredFn[P levels.Pixel] func(dst []P, stride int, topleft []P, topleftOff,
	width, height, angle, maxWidth, maxHeight, bitdepthMax int)

// CflAcFn is dav1d's cfl_ac_fn: it fills ac (stride cw) with the luma block
// at y, subsampled to the cw x ch chroma block and with its average
// subtracted. wPad and hPad are the right and bottom parts of the block,
// in 4px units, that lie outside the picture and are replicated instead.
type CflAcFn[P levels.Pixel] func(ac []int16, y []P, stride, wPad, hPad, cw, ch int)

// CflPredFn is dav1d's cfl_pred_fn: the DC prediction from the edge at
// topleft[topleftOff] plus alpha (q3, in [-16, 16]) times ac.
type CflPredFn[P levels.Pixel] func(dst []P, stride int, topleft []P, topleftOff,
	width, height int, ac []int16, alpha, bitdepthMax int)

// PalPredFn is dav1d's pal_pred_fn: dst[x,y] = pal[idx[x,y]], with idx
// packing two 3-bit indices per byte, the left pixel in the low nibble.
type PalPredFn[P levels.Pixel] func(dst []P, stride int, pal []P, idx []uint8, w, h int)

// Context is Dav1dIntraPredDSPContext. IntraPred and CflPred are indexed by
// the DSP mode PrepareIntraEdge returns, CflAc by the chroma layout less
// one (4:2:0, 4:2:2, 4:4:4).
type Context[P levels.Pixel] struct {
	IntraPred [levels.NImplIntraPredModes]AngularIpredFn[P]
	CflAc     [3]CflAcFn[P]
	CflPred   [levels.Dc128Pred + 1]CflPredFn[P]
	PalPred   PalPredFn[P]
}

// The flags dav1d ORs into a directional predictor's angle.
const (
	// AngleUseEdgeFilterFlag lets the predictor filter or upsample the
	// edge.
	AngleUseEdgeFilterFlag = 1024
	// AngleSmoothEdgeFlag marks an edge next to a smooth-predicted block,
	// which filters it harder.
	AngleSmoothEdgeFlag = 512
)

// Init is dav1d_intra_pred_dsp_init: it fills c with the C kernels.
func Init[P levels.Pixel](c *Context[P]) {
	*c = Context[P]{}
	c.IntraPred[levels.DcPred] = ipredDC[P]
	c.IntraPred[levels.Dc128Pred] = ipredDC128[P]
	c.IntraPred[levels.TopDcPred] = ipredDCTop[P]
	c.IntraPred[levels.LeftDcPred] = ipredDCLeft[P]
	c.IntraPred[levels.HorPred] = ipredH[P]
	c.IntraPred[levels.VertPred] = ipredV[P]
	c.IntraPred[levels.PaethPred] = ipredPaeth[P]
	c.IntraPred[levels.SmoothPred] = ipredSmooth[P]
	c.IntraPred[levels.SmoothVPred] = ipredSmoothV[P]
	c.IntraPred[levels.SmoothHPred] = ipredSmoothH[P]
	c.IntraPred[levels.Z1Pred] = ipredZ1[P]
	c.IntraPred[levels.Z2Pred] = ipredZ2[P]
	c.IntraPred[levels.Z3Pred] = ipredZ3[P]
	c.IntraPred[levels.FilterPred] = ipredFilter[P]

	c.CflAc[0] = cflAc420[P]
	c.CflAc[1] = cflAc422[P]
	c.CflAc[2] = cflAc444[P]

	c.CflPred[levels.DcPred] = ipredCfl[P]
	c.CflPred[levels.Dc128Pred] = ipredCfl128[P]
	c.CflPred[levels.TopDcPred] = ipredCflTop[P]
	c.CflPred[levels.LeftDcPred] = ipredCflLeft[P]

	c.PalPred = palPred[P]
}

func is8bit[P levels.Pixel]() bool {
	_, ok := any(P(0)).(uint8)
	return ok
}

func pixelMax[P levels.Pixel](bitdepthMax int) int {
	if is8bit[P]() {
		return 0xff
	}
	return bitdepthMax
}

func clipPixel[P levels.Pixel](v, pxMax int) P {
	return P(min(max(v, 0), pxMax))
}

func iclip(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func splatDC[P levels.Pixel](dst []P, stride, width, height, dc int) {
	v := P(dc)
	for y := range height {
		row := dst[y*stride : y*stride+width]
		for x := range row {
			row[x] = v
		}
	}
}

func cflPred[P levels.Pixel](dst []P, stride, width, height, dc int, ac []int16, alpha, pxMax int) {
	for y := range height {
		row := dst[y*stride : y*stride+width]
		a := ac[y*width : y*width+width]
		for x := range row {
			diff := alpha * int(a[x])
			sign := diff >> 63
			m := ((diff ^ sign) - sign + 32) >> 6
			row[x] = clipPixel[P](dc+(m^sign)-sign, pxMax)
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func dcGenTop[P levels.Pixel](tl []P, off, width int) int {
	dc := width >> 1
	for _, v := range tl[off+1 : off+1+width] {
		dc += int(v)
	}
	return dc >> bits.TrailingZeros(uint(width))
}

func dcGenLeft[P levels.Pixel](tl []P, off, height int) int {
	dc := height >> 1
	for _, v := range tl[off-height : off] {
		dc += int(v)
	}
	return dc >> bits.TrailingZeros(uint(height))
}

func dcGen[P levels.Pixel](tl []P, off, width, height int) int {
	dc := (width + height) >> 1
	for _, v := range tl[off+1 : off+1+width] {
		dc += int(v)
	}
	for _, v := range tl[off-height : off] {
		dc += int(v)
	}
	dc >>= bits.TrailingZeros(uint(width + height))
	if width == height {
		return dc
	}
	mul1x2, mul1x4, shift := 0x5556, 0x3334, 16
	if !is8bit[P]() {
		mul1x2, mul1x4, shift = 0xAAAB, 0x6667, 17
	}
	if width > height*2 || height > width*2 {
		return dc * mul1x4 >> shift
	}
	return dc * mul1x2 >> shift
}

func dc128(pxMax int) int {
	return (pxMax + 1) >> 1
}

func ipredDCTop[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	splatDC(dst, stride, width, height, dcGenTop(tl, off, width))
}

func ipredCflTop[P levels.Pixel](dst []P, stride int, tl []P, off, width, height int, ac []int16, alpha, bitdepthMax int) {
	cflPred(dst, stride, width, height, dcGenTop(tl, off, width), ac, alpha, pixelMax[P](bitdepthMax))
}

func ipredDCLeft[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	splatDC(dst, stride, width, height, dcGenLeft(tl, off, height))
}

func ipredCflLeft[P levels.Pixel](dst []P, stride int, tl []P, off, width, height int, ac []int16, alpha, bitdepthMax int) {
	cflPred(dst, stride, width, height, dcGenLeft(tl, off, height), ac, alpha, pixelMax[P](bitdepthMax))
}

func ipredDC[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	splatDC(dst, stride, width, height, dcGen(tl, off, width, height))
}

func ipredCfl[P levels.Pixel](dst []P, stride int, tl []P, off, width, height int, ac []int16, alpha, bitdepthMax int) {
	cflPred(dst, stride, width, height, dcGen(tl, off, width, height), ac, alpha, pixelMax[P](bitdepthMax))
}

func ipredDC128[P levels.Pixel](dst []P, stride int, _ []P, _, width, height, _, _, _, bitdepthMax int) {
	splatDC(dst, stride, width, height, dc128(pixelMax[P](bitdepthMax)))
}

func ipredCfl128[P levels.Pixel](dst []P, stride int, _ []P, _, width, height int, ac []int16, alpha, bitdepthMax int) {
	pxMax := pixelMax[P](bitdepthMax)
	cflPred(dst, stride, width, height, dc128(pxMax), ac, alpha, pxMax)
}

func ipredV[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	top := tl[off+1 : off+1+width]
	for y := range height {
		copy(dst[y*stride:y*stride+width], top)
	}
}

func ipredH[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	for y := range height {
		v := tl[off-1-y]
		row := dst[y*stride : y*stride+width]
		for x := range row {
			row[x] = v
		}
	}
}

func ipredPaeth[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	topleft := int(tl[off])
	top := tl[off+1 : off+1+width]
	for y := range height {
		left := int(tl[off-1-y])
		row := dst[y*stride : y*stride+width]
		for x := range row {
			t := int(top[x])
			base := left + t - topleft
			ldiff, tdiff, tldiff := abs(left-base), abs(t-base), abs(topleft-base)
			switch {
			case ldiff <= tdiff && ldiff <= tldiff:
				row[x] = P(left)
			case tdiff <= tldiff:
				row[x] = P(t)
			default:
				row[x] = P(topleft)
			}
		}
	}
}

func ipredSmooth[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	weightsHor := smWeights[width : 2*width]
	weightsVer := smWeights[height : 2*height]
	right, bottom := int(tl[off+width]), int(tl[off-height])
	top := tl[off+1 : off+1+width]
	for y := range height {
		wv := int(weightsVer[y])
		left := int(tl[off-1-y])
		row := dst[y*stride : y*stride+width]
		for x := range row {
			wh := int(weightsHor[x])
			pred := wv*int(top[x]) + (256-wv)*bottom + wh*left + (256-wh)*right
			row[x] = P((pred + 256) >> 9)
		}
	}
}

func ipredSmoothV[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	weightsVer := smWeights[height : 2*height]
	bottom := int(tl[off-height])
	top := tl[off+1 : off+1+width]
	for y := range height {
		wv := int(weightsVer[y])
		row := dst[y*stride : y*stride+width]
		for x := range row {
			pred := wv*int(top[x]) + (256-wv)*bottom
			row[x] = P((pred + 128) >> 8)
		}
	}
}

func ipredSmoothH[P levels.Pixel](dst []P, stride int, tl []P, off, width, height, _, _, _, _ int) {
	weightsHor := smWeights[width : 2*width]
	right := int(tl[off+width])
	for y := range height {
		left := int(tl[off-1-y])
		row := dst[y*stride : y*stride+width]
		for x := range row {
			wh := int(weightsHor[x])
			pred := wh*left + (256-wh)*right
			row[x] = P((pred + 128) >> 8)
		}
	}
}

func getFilterStrength(wh, angle int, isSm bool) int {
	if isSm {
		switch {
		case wh <= 8:
			if angle >= 64 {
				return 2
			}
			if angle >= 40 {
				return 1
			}
		case wh <= 16:
			if angle >= 48 {
				return 2
			}
			if angle >= 20 {
				return 1
			}
		case wh <= 24:
			if angle >= 4 {
				return 3
			}
		default:
			return 3
		}
		return 0
	}
	switch {
	case wh <= 8:
		if angle >= 56 {
			return 1
		}
	case wh <= 16:
		if angle >= 40 {
			return 1
		}
	case wh <= 24:
		if angle >= 32 {
			return 3
		}
		if angle >= 16 {
			return 2
		}
		if angle >= 8 {
			return 1
		}
	case wh <= 32:
		if angle >= 32 {
			return 3
		}
		if angle >= 4 {
			return 2
		}
		return 1
	default:
		return 3
	}
	return 0
}

var filterEdgeKernel = [3][5]int{
	{0, 4, 8, 4, 0},
	{0, 5, 6, 5, 0},
	{2, 4, 4, 4, 2},
}

func filterEdge[P levels.Pixel](out []P, sz, limFrom, limTo int, in []P, inOff, from, to, strength int) {
	kernel := &filterEdgeKernel[strength-1]
	i := 0
	for ; i < min(sz, limFrom); i++ {
		out[i] = in[inOff+iclip(i, from, to-1)]
	}
	k0, k1, k2, k3, k4 := kernel[0], kernel[1], kernel[2], kernel[3], kernel[4]
	for ; i < min(limTo, sz); i++ {
		var s int
		if i-2 >= from && i+2 <= to-1 {
			p := in[inOff+i-2 : inOff+i+3]
			s = int(p[0])*k0 + int(p[1])*k1 + int(p[2])*k2 + int(p[3])*k3 + int(p[4])*k4
		} else {
			for j, k := range kernel {
				s += int(in[inOff+iclip(i-2+j, from, to-1)]) * k
			}
		}
		out[i] = P((s + 8) >> 4)
	}
	for ; i < sz; i++ {
		out[i] = in[inOff+iclip(i, from, to-1)]
	}
}

func getUpsample(wh, angle int, isSm bool) bool {
	lim := 16
	if isSm {
		lim = 8
	}
	return angle < 40 && wh <= lim
}

func upsampleEdge[P levels.Pixel](out []P, hsz int, in []P, inOff, from, to, pxMax int) {
	kernel := [4]int{-1, 9, 9, -1}
	i := 0
	for ; i < hsz-1; i++ {
		out[i*2] = in[inOff+iclip(i, from, to-1)]
		s := 0
		for j, k := range kernel {
			s += int(in[inOff+iclip(i+j-1, from, to-1)]) * k
		}
		out[i*2+1] = clipPixel[P]((s+8)>>4, pxMax)
	}
	out[i*2] = in[inOff+iclip(i, from, to-1)]
}

func angleFlags(angle int) (a int, isSm, edgeFilter bool) {
	return angle & 511, (angle>>9)&1 != 0, angle>>10 != 0
}

func ipredZ1[P levels.Pixel](dst []P, stride int, tlIn []P, off, width, height, angle, _, _, bitdepthMax int) {
	angle, isSm, enableFilter := angleFlags(angle)
	dx := int(drIntraDerivative[angle>>1])
	var topOut [64 + 64]P
	var top []P
	var maxBaseX int
	upsampleAbove := enableFilter && getUpsample(width+height, 90-angle, isSm)
	switch {
	case upsampleAbove:
		upsampleEdge(topOut[:], width+height, tlIn, off+1, -1, width+min(width, height), pixelMax[P](bitdepthMax))
		top = topOut[:]
		maxBaseX = 2*(width+height) - 2
		dx <<= 1
	case enableFilter && getFilterStrength(width+height, 90-angle, isSm) != 0:
		filterEdge(topOut[:], width+height, 0, width+height, tlIn, off+1, -1, width+min(width, height),
			getFilterStrength(width+height, 90-angle, isSm))
		top = topOut[:]
		maxBaseX = width + height - 1
	default:
		top = tlIn[off+1:]
		maxBaseX = width + min(width, height) - 1
	}
	baseInc := 1
	if upsampleAbove {
		baseInc = 2
	}
	xpos := dx
	for y := range height {
		frac := xpos & 0x3E
		row := dst[y*stride : y*stride+width]
		base := xpos >> 6
		for x := range row {
			if base >= maxBaseX {
				fill := top[maxBaseX]
				for x2 := x; x2 < width; x2++ {
					row[x2] = fill
				}
				break
			}
			v := int(top[base])*(64-frac) + int(top[base+1])*frac
			row[x] = P((v + 32) >> 6)
			base += baseInc
		}
		xpos += dx
	}
}

func ipredZ2[P levels.Pixel](dst []P, stride int, tlIn []P, off, width, height, angle, maxWidth, maxHeight, bitdepthMax int) {
	angle, isSm, enableFilter := angleFlags(angle)
	dy := int(drIntraDerivative[(angle-90)>>1])
	dx := int(drIntraDerivative[(180-angle)>>1])
	upsampleLeft := enableFilter && getUpsample(width+height, 180-angle, isSm)
	upsampleAbove := enableFilter && getUpsample(width+height, angle-90, isSm)
	pxMax := pixelMax[P](bitdepthMax)
	var edge [64 + 64 + 1]P
	const tl = 64

	if upsampleAbove {
		upsampleEdge(edge[tl:], width+1, tlIn, off, 0, width+1, pxMax)
		dx <<= 1
	} else {
		strength := 0
		if enableFilter {
			strength = getFilterStrength(width+height, angle-90, isSm)
		}
		if strength != 0 {
			filterEdge(edge[tl+1:], width, 0, maxWidth, tlIn, off+1, -1, width, strength)
		} else {
			copy(edge[tl+1:tl+1+width], tlIn[off+1:off+1+width])
		}
	}
	if upsampleLeft {
		upsampleEdge(edge[tl-height*2:], height+1, tlIn, off-height, 0, height+1, pxMax)
		dy <<= 1
	} else {
		strength := 0
		if enableFilter {
			strength = getFilterStrength(width+height, 180-angle, isSm)
		}
		if strength != 0 {
			filterEdge(edge[tl-height:], height, height-maxHeight, height, tlIn, off-height, 0, height+1, strength)
		} else {
			copy(edge[tl-height:tl], tlIn[off-height:off])
		}
	}
	edge[tl] = tlIn[off]

	ul, ua := 0, 0
	if upsampleLeft {
		ul = 1
	}
	if upsampleAbove {
		ua = 1
	}
	baseIncX := 1 + ua
	left := tl - (1 + ul)
	xpos := ((1 + ua) << 6) - dx
	for y := range height {
		baseX := xpos >> 6
		fracX := xpos & 0x3E
		ypos := (y << (6 + ul)) - dy
		row := dst[y*stride : y*stride+width]
		for x := range row {
			var v int
			if baseX >= 0 {
				v = int(edge[tl+baseX])*(64-fracX) + int(edge[tl+baseX+1])*fracX
			} else {
				baseY := ypos >> 6
				fracY := ypos & 0x3E
				v = int(edge[left-baseY])*(64-fracY) + int(edge[left-(baseY+1)])*fracY
			}
			row[x] = P((v + 32) >> 6)
			baseX += baseIncX
			ypos -= dy
		}
		xpos -= dx
	}
}

func ipredZ3[P levels.Pixel](dst []P, stride int, tlIn []P, off, width, height, angle, _, _, bitdepthMax int) {
	angle, isSm, enableFilter := angleFlags(angle)
	dy := int(drIntraDerivative[(270-angle)>>1])
	var leftOut [64 + 64]P
	var left []P
	var leftOff, maxBaseY int
	upsampleLeft := enableFilter && getUpsample(width+height, angle-180, isSm)
	switch {
	case upsampleLeft:
		upsampleEdge(leftOut[:], width+height, tlIn, off-(width+height),
			max(width-height, 0), width+height+1, pixelMax[P](bitdepthMax))
		left, leftOff = leftOut[:], 2*(width+height)-2
		maxBaseY = 2*(width+height) - 2
		dy <<= 1
	case enableFilter && getFilterStrength(width+height, angle-180, isSm) != 0:
		filterEdge(leftOut[:], width+height, 0, width+height, tlIn, off-(width+height),
			max(width-height, 0), width+height+1, getFilterStrength(width+height, angle-180, isSm))
		left, leftOff = leftOut[:], width+height-1
		maxBaseY = width + height - 1
	default:
		left, leftOff = tlIn, off-1
		maxBaseY = height + min(width, height) - 1
	}
	baseInc := 1
	if upsampleLeft {
		baseInc = 2
	}
	ypos := dy
	for x := range width {
		frac := ypos & 0x3E
		base := ypos >> 6
		for y := 0; y < height; y++ {
			if base >= maxBaseY {
				fill := left[leftOff-maxBaseY]
				for ; y < height; y++ {
					dst[y*stride+x] = fill
				}
				break
			}
			v := int(left[leftOff-base])*(64-frac) + int(left[leftOff-(base+1)])*frac
			dst[y*stride+x] = P((v + 32) >> 6)
			base += baseInc
		}
		ypos += dy
	}
}

func ipredFilter[P levels.Pixel](dst []P, stride int, tlIn []P, off, width, height, filtIdx, _, _, bitdepthMax int) {
	pxMax := pixelMax[P](bitdepthMax)
	filter := &filterIntraTaps[filtIdx&511]
	for y := 0; y < height; y += 2 {
		for x := 0; x < width; x += 4 {
			var p0, p5, p6 int
			var top []P
			switch {
			case y == 0:
				top = tlIn[off+1+x : off+5+x]
			default:
				top = dst[(y-1)*stride+x : (y-1)*stride+x+4]
			}
			switch {
			case x == 0:
				p0 = int(tlIn[off-y])
			case y == 0:
				p0 = int(tlIn[off+x])
			default:
				p0 = int(dst[(y-1)*stride+x-1])
			}
			if x == 0 {
				p5, p6 = int(tlIn[off-y-1]), int(tlIn[off-y-2])
			} else {
				p5, p6 = int(dst[y*stride+x-1]), int(dst[(y+1)*stride+x-1])
			}
			p1, p2, p3, p4 := int(top[0]), int(top[1]), int(top[2]), int(top[3])
			for yy := range 2 {
				row := dst[(y+yy)*stride+x : (y+yy)*stride+x+4]
				for xx := range row {
					f := &filter[yy*4+xx]
					acc := int(f[0])*p0 + int(f[1])*p1 + int(f[2])*p2 + int(f[3])*p3 +
						int(f[4])*p4 + int(f[5])*p5 + int(f[6])*p6
					row[xx] = clipPixel[P]((acc+8)>>4, pxMax)
				}
			}
		}
	}
}

func cflAc[P levels.Pixel](ac []int16, ypx []P, stride, wPad, hPad, width, height int, ssHor, ssVer bool) {
	ac = ac[:width*height]
	rowStride := stride
	if ssVer {
		rowStride <<= 1
	}
	visW := width - 4*wPad
	y := 0
	for ; y < height-4*hPad; y++ {
		row := ac[y*width : y*width+width]
		yo := y * rowStride
		switch {
		case ssHor && ssVer:
			y0 := ypx[yo : yo+2*visW]
			y1 := ypx[yo+stride : yo+stride+2*visW]
			for x := range row[:visW] {
				row[x] = int16((int(y0[2*x]) + int(y0[2*x+1]) + int(y1[2*x]) + int(y1[2*x+1])) << 1)
			}
		case ssHor:
			y0 := ypx[yo : yo+2*visW]
			for x := range row[:visW] {
				row[x] = int16((int(y0[2*x]) + int(y0[2*x+1])) << 2)
			}
		case ssVer:
			y0 := ypx[yo : yo+visW]
			y1 := ypx[yo+stride : yo+stride+visW]
			for x := range row[:visW] {
				row[x] = int16((int(y0[x]) + int(y1[x])) << 2)
			}
		default:
			y0 := ypx[yo : yo+visW]
			for x := range row[:visW] {
				row[x] = int16(int(y0[x]) << 3)
			}
		}
		last := row[visW-1]
		for x := visW; x < width; x++ {
			row[x] = last
		}
	}
	for ; y < height; y++ {
		copy(ac[y*width:y*width+width], ac[(y-1)*width:y*width])
	}

	log2sz := bits.TrailingZeros(uint(width)) + bits.TrailingZeros(uint(height))
	sum := (1 << log2sz) >> 1
	for _, v := range ac {
		sum += int(v)
	}
	dc := int16(sum >> log2sz)
	for i := range ac {
		ac[i] -= dc
	}
}

func cflAc420[P levels.Pixel](ac []int16, y []P, stride, wPad, hPad, cw, ch int) {
	cflAc(ac, y, stride, wPad, hPad, cw, ch, true, true)
}

func cflAc422[P levels.Pixel](ac []int16, y []P, stride, wPad, hPad, cw, ch int) {
	cflAc(ac, y, stride, wPad, hPad, cw, ch, true, false)
}

func cflAc444[P levels.Pixel](ac []int16, y []P, stride, wPad, hPad, cw, ch int) {
	cflAc(ac, y, stride, wPad, hPad, cw, ch, false, false)
}

func palPred[P levels.Pixel](dst []P, stride int, pal []P, idx []uint8, w, h int) {
	pal = pal[:8]
	for y := range h {
		row := dst[y*stride : y*stride+w]
		in := idx[y*w/2 : (y+1)*w/2]
		for x := 0; x < w; x += 2 {
			i := in[x/2]
			row[x] = pal[i&7]
			row[x+1] = pal[i>>4]
		}
	}
}
