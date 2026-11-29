package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/loopfilter"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
)

type txArea [2][2][32][32]uint8

func decompTx(txa *txArea, y0, x0 int, from levels.TxfmSize, depth, yOff, xOff int, txMasks *[2]uint16) {
	tDim := &levels.TxfmDimensions[from]
	isSplit := from != levels.Tx4x4 && depth <= 1 && (txMasks[depth]>>(yOff*4+xOff))&1 != 0
	if isSplit {
		sub := tDim.Sub
		htw4, hth4 := int(tDim.W>>1), int(tDim.H>>1)
		decompTx(txa, y0, x0, sub, depth+1, yOff*2, xOff*2, txMasks)
		if tDim.W >= tDim.H {
			decompTx(txa, y0, x0+htw4, sub, depth+1, yOff*2, xOff*2+1, txMasks)
		}
		if tDim.H >= tDim.W {
			decompTx(txa, y0+hth4, x0, sub, depth+1, yOff*2+1, xOff*2, txMasks)
			if tDim.W >= tDim.H {
				decompTx(txa, y0+hth4, x0+htw4, sub, depth+1, yOff*2+1, xOff*2+1, txMasks)
			}
		}
		return
	}
	lw, lh := min(2, tDim.Lw), min(2, tDim.Lh)
	w, h := int(tDim.W), int(tDim.H)
	for y := range h {
		fill(txa[0][0][y0+y][x0:x0+w], lw)
		fill(txa[1][0][y0+y][x0:x0+w], lh)
		txa[0][1][y0+y][x0] = tDim.W
	}
	fill(txa[1][1][y0][x0:x0+w], tDim.H)
}

func sideMask(mask uint32) (int, uint16) {
	if mask >= 0x10000 {
		return 1, uint16(mask >> 16)
	}
	return 0, uint16(mask)
}

func maskEdgesInter(masks *[2][32][3][2]uint16, by4, bx4, w4, h4 int, skip bool, maxTx levels.TxfmSize,
	txMasks *[2]uint16, a, l []uint8) {
	tDim := &levels.TxfmDimensions[maxTx]
	var txa txArea
	for yOff, y := 0, 0; y < h4; y, yOff = y+int(tDim.H), yOff+1 {
		for xOff, x := 0, 0; x < w4; x, xOff = x+int(tDim.W), xOff+1 {
			decompTx(&txa, y, x, maxTx, 0, yOff, xOff, txMasks)
		}
	}
	mask := uint32(1) << by4
	for y := 0; y < h4; y, mask = y+1, mask<<1 {
		sidx, smask := sideMask(mask)
		masks[0][bx4][min(txa[0][0][y][0], l[y])][sidx] |= smask
	}
	mask = uint32(1) << bx4
	for x := 0; x < w4; x, mask = x+1, mask<<1 {
		sidx, smask := sideMask(mask)
		masks[1][by4][min(txa[1][0][0][x], a[x])][sidx] |= smask
	}
	if !skip {
		mask = uint32(1) << by4
		for y := 0; y < h4; y, mask = y+1, mask<<1 {
			sidx, smask := sideMask(mask)
			ltx := txa[0][0][y][0]
			step := int(txa[0][1][y][0])
			for x := step; x < w4; x += step {
				rtx := txa[0][0][y][x]
				masks[0][bx4+x][min(rtx, ltx)][sidx] |= smask
				ltx = rtx
				step = int(txa[0][1][y][x])
			}
		}
		mask = uint32(1) << bx4
		for x := 0; x < w4; x, mask = x+1, mask<<1 {
			sidx, smask := sideMask(mask)
			ttx := txa[1][0][0][x]
			step := int(txa[1][1][0][x])
			for y := step; y < h4; y += step {
				btx := txa[1][0][y][x]
				masks[1][by4+y][min(ttx, btx)][sidx] |= smask
				ttx = btx
				step = int(txa[1][1][y][x])
			}
		}
	}
	for y := range h4 {
		l[y] = txa[0][0][y][w4-1]
	}
	copy(a[:w4], txa[1][0][h4-1][:w4])
}

func maskEdgesIntra(masks *[2][32][3][2]uint16, by4, bx4, w4, h4 int, tx levels.TxfmSize, a, l []uint8) {
	tDim := &levels.TxfmDimensions[tx]
	twl4c, thl4c := min(2, tDim.Lw), min(2, tDim.Lh)
	mask := uint32(1) << by4
	for y := 0; y < h4; y, mask = y+1, mask<<1 {
		sidx, smask := sideMask(mask)
		masks[0][bx4][min(twl4c, l[y])][sidx] |= smask
	}
	mask = uint32(1) << bx4
	for x := 0; x < w4; x, mask = x+1, mask<<1 {
		sidx, smask := sideMask(mask)
		masks[1][by4][min(thl4c, a[x])][sidx] |= smask
	}
	t := uint64(1) << by4
	inner := uint32(t<<h4 - t)
	inner1, inner2 := uint16(inner), uint16(inner>>16)
	for x := int(tDim.W); x < w4; x += int(tDim.W) {
		if inner1 != 0 {
			masks[0][bx4+x][twl4c][0] |= inner1
		}
		if inner2 != 0 {
			masks[0][bx4+x][twl4c][1] |= inner2
		}
	}
	t = uint64(1) << bx4
	inner = uint32(t<<w4 - t)
	inner1, inner2 = uint16(inner), uint16(inner>>16)
	for y := int(tDim.H); y < h4; y += int(tDim.H) {
		if inner1 != 0 {
			masks[1][by4+y][thl4c][0] |= inner1
		}
		if inner2 != 0 {
			masks[1][by4+y][thl4c][1] |= inner2
		}
	}
	fill(a[:w4], thl4c)
	fill(l[:h4], twl4c)
}

func maskEdgesChroma(masks *[2][32][2][2]uint16, cby4, cbx4, cw4, ch4 int, skipInter bool, tx levels.TxfmSize,
	a, l []uint8, ssHor, ssVer int) {
	tDim := &levels.TxfmDimensions[tx]
	twl4c, thl4c := b2u8(tDim.Lw != 0), b2u8(tDim.Lh != 0)
	vbits, hbits := 4-ssVer, 4-ssHor
	vmask, hmask := 16>>ssVer, 16>>ssHor
	vmax, hmax := uint32(1)<<vmask, uint32(1)<<hmask
	mask := uint32(1) << cby4
	for y := 0; y < ch4; y, mask = y+1, mask<<1 {
		sidx := b2i(mask >= vmax)
		smask := mask >> (sidx << vbits)
		masks[0][cbx4][min(twl4c, l[y])][sidx] |= uint16(smask)
	}
	mask = uint32(1) << cbx4
	for x := 0; x < cw4; x, mask = x+1, mask<<1 {
		sidx := b2i(mask >= hmax)
		smask := mask >> (sidx << hbits)
		masks[1][cby4][min(thl4c, a[x])][sidx] |= uint16(smask)
	}
	if !skipInter {
		t := uint64(1) << cby4
		inner := uint32(t<<ch4 - t)
		inner1, inner2 := uint16(inner&(1<<vmask-1)), uint16(inner>>vmask)
		for x := int(tDim.W); x < cw4; x += int(tDim.W) {
			if inner1 != 0 {
				masks[0][cbx4+x][twl4c][0] |= inner1
			}
			if inner2 != 0 {
				masks[0][cbx4+x][twl4c][1] |= inner2
			}
		}
		t = uint64(1) << cbx4
		inner = uint32(t<<cw4 - t)
		inner1, inner2 = uint16(inner&(1<<hmask-1)), uint16(inner>>hmask)
		for y := int(tDim.H); y < ch4; y += int(tDim.H) {
			if inner1 != 0 {
				masks[1][cby4+y][thl4c][0] |= inner1
			}
			if inner2 != 0 {
				masks[1][cby4+y][thl4c][1] |= inner2
			}
		}
	}
	fill(a[:cw4], thl4c)
	fill(l[:ch4], twl4c)
}

// lfMaskArgs carries what dav1d_create_lf_mask_intra and _inter share.
type lfMaskArgs struct {
	levelCache []uint8
	b4Stride   int
	level      [4]uint8
	bx, by     int
	iw, ih     int
	bs         levels.BlockSize
	uvtx       levels.TxfmSize
	layout     levels.PixelLayout
	ay, ly     []uint8
	auv, luv   []uint8
}

func (m *lfMaskArgs) fillLevels(bw4, bh4 int) (ok bool) {
	if bw4 == 0 || bh4 == 0 {
		return false
	}
	for y := range bh4 {
		row := m.levelCache[((m.by+y)*m.b4Stride+m.bx)*4:]
		for x := range bw4 {
			row[x*4+0] = m.level[0]
			row[x*4+1] = m.level[1]
		}
	}
	return true
}

func (m *lfMaskArgs) chroma(lflvl *av1Filter, skipInter bool) {
	if m.auv == nil {
		return
	}
	bDim := &levels.BlockDimensions[m.bs]
	ssVer := b2i(m.layout == levels.PixelLayoutI420)
	ssHor := b2i(m.layout != levels.PixelLayoutI444)
	cbw4 := min(((m.iw+ssHor)>>ssHor)-(m.bx>>ssHor), (int(bDim[0])+ssHor)>>ssHor)
	cbh4 := min(((m.ih+ssVer)>>ssVer)-(m.by>>ssVer), (int(bDim[1])+ssVer)>>ssVer)
	if cbw4 == 0 || cbh4 == 0 {
		return
	}
	cbx4 := (m.bx & 31) >> ssHor
	cby4 := (m.by & 31) >> ssVer
	for y := range cbh4 {
		row := m.levelCache[(((m.by>>ssVer)+y)*m.b4Stride+(m.bx>>ssHor))*4:]
		for x := range cbw4 {
			row[x*4+2] = m.level[2]
			row[x*4+3] = m.level[3]
		}
	}
	maskEdgesChroma(&lflvl.filterUV, cby4, cbx4, cbw4, cbh4, skipInter, m.uvtx, m.auv, m.luv, ssHor, ssVer)
}

// createLfMaskIntra is dav1d_create_lf_mask_intra.
func createLfMaskIntra(lflvl *av1Filter, m *lfMaskArgs, ytx levels.TxfmSize) {
	bDim := &levels.BlockDimensions[m.bs]
	bw4 := min(m.iw-m.bx, int(bDim[0]))
	bh4 := min(m.ih-m.by, int(bDim[1]))
	if m.fillLevels(bw4, bh4) {
		maskEdgesIntra(&lflvl.filterY, m.by&31, m.bx&31, bw4, bh4, ytx, m.ay, m.ly)
	}
	m.chroma(lflvl, false)
}

// createLfMaskInter is dav1d_create_lf_mask_inter.
func createLfMaskInter(lflvl *av1Filter, m *lfMaskArgs, skip bool, maxYtx levels.TxfmSize, txMasks *[2]uint16) {
	bDim := &levels.BlockDimensions[m.bs]
	bw4 := min(m.iw-m.bx, int(bDim[0]))
	bh4 := min(m.ih-m.by, int(bDim[1]))
	if m.fillLevels(bw4, bh4) {
		maskEdgesInter(&lflvl.filterY, m.by&31, m.bx&31, bw4, bh4, skip, maxYtx, txMasks, m.ay, m.ly)
	}
	m.chroma(lflvl, skip)
}

// calcEih is dav1d_calc_eih without the SIMD-only sharpness field.
func calcEih(lut *loopfilter.FilterLUT, sharp int) {
	for level := range 64 {
		limit := level
		if sharp > 0 {
			limit >>= (sharp + 3) >> 2
			limit = min(limit, 9-sharp)
		}
		limit = max(limit, 1)
		lut.I[level] = uint8(limit)
		lut.E[level] = uint8(2*(level+2) + limit)
	}
}

func calcLfValue(values *[8][2]uint8, baseLvl, lfDelta, segDelta int, mr *levels.LoopfilterModeRefDeltas) {
	base := iclip(iclip(baseLvl+lfDelta, 0, 63)+segDelta, 0, 63)
	if mr == nil {
		for r := range values {
			values[r] = [2]uint8{uint8(base), uint8(base)}
		}
		return
	}
	sh := b2i(base >= 32)
	v := uint8(iclip(base+int(mr.RefDelta[0])*(1<<sh), 0, 63))
	values[0] = [2]uint8{v, v}
	for r := 1; r < 8; r++ {
		for m := range 2 {
			delta := int(mr.ModeDelta[m]) + int(mr.RefDelta[r])
			values[r][m] = uint8(iclip(base+delta*(1<<sh), 0, 63))
		}
	}
}

func calcLfValueChroma(values *[8][2]uint8, baseLvl, lfDelta, segDelta int, mr *levels.LoopfilterModeRefDeltas) {
	if baseLvl == 0 {
		*values = [8][2]uint8{}
		return
	}
	calcLfValue(values, baseLvl, lfDelta, segDelta, mr)
}

// calcLfValues is dav1d_calc_lf_values.
func calcLfValues(values *[8][4][8][2]uint8, hdr *obu.FrameHeader, lfDelta *[4]int8) {
	nSeg := 1
	if hdr.Segmentation.Enabled {
		nSeg = 8
	}
	lf := &hdr.Loopfilter
	if lf.LevelY[0] == 0 && lf.LevelY[1] == 0 {
		for s := range nSeg {
			values[s] = [4][8][2]uint8{}
		}
		return
	}
	var mr *levels.LoopfilterModeRefDeltas
	if lf.ModeRefDeltaEnabled {
		mr = &lf.ModeRefDeltas
	}
	multi := func(i int) int {
		if hdr.DeltaLf.Multi {
			return int(lfDelta[i])
		}
		return int(lfDelta[0])
	}
	for s := range nSeg {
		var segd levels.SegmentationData
		if hdr.Segmentation.Enabled {
			segd = hdr.Segmentation.SegData.D[s]
		}
		calcLfValue(&values[s][0], int(lf.LevelY[0]), int(lfDelta[0]), int(segd.DeltaLfYV), mr)
		calcLfValue(&values[s][1], int(lf.LevelY[1]), multi(1), int(segd.DeltaLfYH), mr)
		calcLfValueChroma(&values[s][2], int(lf.LevelU), multi(2), int(segd.DeltaLfU), mr)
		calcLfValueChroma(&values[s][3], int(lf.LevelV), multi(3), int(segd.DeltaLfV), mr)
	}
}
