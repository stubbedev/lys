package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/ipred"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
)

const invalidRef2Cur = -32

// refmvsTemporalBlock is dav1d's refmvs_temporal_block: a projectable
// motion vector of an 8x8 block, kept with its frame for later frames.
type refmvsTemporalBlock struct {
	mv  levels.Mv
	ref uint8
}

// refmvsRefpair is dav1d's refmvs_refpair: reference + 1 of each
// prediction, 0 for intra and -1 for a missing second one.
type refmvsRefpair [2]int8

type refmvsMvpair [2]levels.Mv

// refmvsBlock is dav1d's refmvs_block: one 4x4 unit's motion.
type refmvsBlock struct {
	mv  refmvsMvpair
	ref refmvsRefpair
	bs  levels.BlockSize
	mf  uint8
}

type refmvsCandidate struct {
	mv     refmvsMvpair
	weight int
}

// refmvsFrame is dav1d's refmvs_frame.
type refmvsFrame struct {
	frmHdr             *obu.FrameHeader
	iw4, ih4, iw8, ih8 int
	sbsz               int
	useRefFrameMvs     bool
	signBias, mfmvSign [7]uint8
	pocdiff            [7]int8
	mfmvRef            [3]uint8
	mfmvRef2cur        [3]int8
	mfmvRef2ref        [3][7]uint8
	nMfmvs             int
	nBlocks            int
	rp                 []refmvsTemporalBlock
	rpRef              *[7][]refmvsTemporalBlock
	rpProj             []refmvsTemporalBlock
	rpStride           int
	r                  []refmvsBlock
	nTileThreads       int
}

// refmvsTile is dav1d's refmvs_tile; r holds row offsets into rf.r, -1 for
// a row that is never read.
type refmvsTile struct {
	rf      *refmvsFrame
	r       [32 + 5]int
	rpProj  int
	tileCol struct{ start, end int }
	tileRow struct{ start, end int }
}

func (rt *refmvsTile) row(i int) []refmvsBlock {
	return rt.rf.r[rt.r[i] : rt.r[i]+rt.rf.rpStride*2]
}

func addSpatialCandidate(mvstack *[8]refmvsCandidate, cnt *int, weight int, b *refmvsBlock,
	ref refmvsRefpair, gmv *[2]levels.Mv, haveNewmvMatch, haveRefmvMatch *int) {
	if b.mv[0] == levels.InvalidMv {
		return
	}
	if ref[1] == -1 {
		for n := range 2 {
			if b.ref[n] != ref[0] {
				continue
			}
			candMv := b.mv[n]
			if b.mf&1 != 0 && gmv[0] != levels.InvalidMv {
				candMv = gmv[0]
			}
			*haveRefmvMatch = 1
			*haveNewmvMatch |= int(b.mf >> 1)
			last := *cnt
			for m := range last {
				if mvstack[m].mv[0] == candMv {
					mvstack[m].weight += weight
					return
				}
			}
			if last < 8 {
				mvstack[last].mv[0] = candMv
				mvstack[last].weight = weight
				*cnt = last + 1
			}
			return
		}
		return
	}
	if b.ref != ref {
		return
	}
	cand := b.mv
	if b.mf&1 != 0 {
		if gmv[0] != levels.InvalidMv {
			cand[0] = gmv[0]
		}
		if gmv[1] != levels.InvalidMv {
			cand[1] = gmv[1]
		}
	}
	*haveRefmvMatch = 1
	*haveNewmvMatch |= int(b.mf >> 1)
	last := *cnt
	for n := range last {
		if mvstack[n].mv == cand {
			mvstack[n].weight += weight
			return
		}
	}
	if last < 8 {
		mvstack[last].mv = cand
		mvstack[last].weight = weight
		*cnt = last + 1
	}
}

func scanRow(mvstack *[8]refmvsCandidate, cnt *int, ref refmvsRefpair, gmv *[2]levels.Mv,
	b []refmvsBlock, bw4, w4, maxRows, step int, haveNewmvMatch, haveRefmvMatch *int) int {
	cand := &b[0]
	firstDim := &levels.BlockDimensions[cand.bs]
	candBw4 := int(firstDim[0])
	length := max(step, min(bw4, candBw4))
	if bw4 <= candBw4 {
		weight := 2
		if bw4 != 1 {
			weight = max(2, min(2*maxRows, int(firstDim[1])))
		}
		addSpatialCandidate(mvstack, cnt, length*weight, cand, ref, gmv, haveNewmvMatch, haveRefmvMatch)
		return weight >> 1
	}
	for x := 0; ; {
		addSpatialCandidate(mvstack, cnt, length*2, cand, ref, gmv, haveNewmvMatch, haveRefmvMatch)
		x += length
		if x >= w4 {
			return 1
		}
		cand = &b[x]
		candBw4 = int(levels.BlockDimensions[cand.bs][0])
		length = max(step, candBw4)
	}
}

func scanCol(rt *refmvsTile, mvstack *[8]refmvsCandidate, cnt *int, ref refmvsRefpair, gmv *[2]levels.Mv,
	row0, bh4, h4, bx4, maxCols, step int, haveNewmvMatch, haveRefmvMatch *int) int {
	cand := &rt.row(row0)[bx4]
	firstDim := &levels.BlockDimensions[cand.bs]
	candBh4 := int(firstDim[1])
	length := max(step, min(bh4, candBh4))
	if bh4 <= candBh4 {
		weight := 2
		if bh4 != 1 {
			weight = max(2, min(2*maxCols, int(firstDim[0])))
		}
		addSpatialCandidate(mvstack, cnt, length*weight, cand, ref, gmv, haveNewmvMatch, haveRefmvMatch)
		return weight >> 1
	}
	for y := 0; ; {
		addSpatialCandidate(mvstack, cnt, length*2, cand, ref, gmv, haveNewmvMatch, haveRefmvMatch)
		y += length
		if y >= h4 {
			return 1
		}
		cand = &rt.row(row0 + y)[bx4]
		candBh4 = int(levels.BlockDimensions[cand.bs][1])
		length = max(step, candBh4)
	}
}

var divMult = [32]uint16{
	0, 16384, 8192, 5461, 4096, 3276, 2730, 2340,
	2048, 1820, 1638, 1489, 1365, 1260, 1170, 1092,
	1024, 963, 910, 862, 819, 780, 744, 712,
	682, 655, 630, 606, 585, 564, 546, 528,
}

func mvProjection(mv levels.Mv, num, den int) levels.Mv {
	frac := num * int(divMult[den])
	y := int32(int(mv.Y) * frac)
	x := int32(int(mv.X) * frac)
	return levels.Mv{
		Y: int16(iclip(int((y+8192+(y>>31))>>14), -0x3fff, 0x3fff)),
		X: int16(iclip(int((x+8192+(x>>31))>>14), -0x3fff, 0x3fff)),
	}
}

func addTemporalCandidate(rf *refmvsFrame, mvstack *[8]refmvsCandidate, cnt *int, rb *refmvsTemporalBlock,
	ref refmvsRefpair, globalmvCtx *int, gmv *[2]levels.Mv) {
	if rb.mv == levels.InvalidMv {
		return
	}
	mv := mvProjection(rb.mv, int(rf.pocdiff[ref[0]-1]), int(rb.ref))
	fixMvPrecision(rf.frmHdr, &mv)
	last := *cnt
	if ref[1] == -1 {
		if globalmvCtx != nil {
			*globalmvCtx = b2i((iabs(int(mv.X)-int(gmv[0].X)) | iabs(int(mv.Y)-int(gmv[0].Y))) >= 16)
		}
		for n := range last {
			if mvstack[n].mv[0] == mv {
				mvstack[n].weight += 2
				return
			}
		}
		if last < 8 {
			mvstack[last].mv[0] = mv
			mvstack[last].weight = 2
			*cnt = last + 1
		}
		return
	}
	mvp := refmvsMvpair{mv, mvProjection(rb.mv, int(rf.pocdiff[ref[1]-1]), int(rb.ref))}
	fixMvPrecision(rf.frmHdr, &mvp[1])
	for n := range last {
		if mvstack[n].mv == mvp {
			mvstack[n].weight += 2
			return
		}
	}
	if last < 8 {
		mvstack[last].mv = mvp
		mvstack[last].weight = 2
		*cnt = last + 1
	}
}

func negMv(m levels.Mv) levels.Mv { return levels.Mv{Y: -m.Y, X: -m.X} }

func addCompoundExtendedCandidate(same []refmvsCandidate, sameCount *[4]int, candB *refmvsBlock,
	sign0, sign1 uint8, ref refmvsRefpair, signBias *[7]uint8) {
	diff := same[2:]
	diffCount := sameCount[2:]
	for n := range 2 {
		candRef := candB.ref[n]
		if candRef <= 0 {
			break
		}
		candMv := candB.mv[n]
		switch candRef {
		case ref[0]:
			if sameCount[0] < 2 {
				same[sameCount[0]].mv[0] = candMv
				sameCount[0]++
			}
			if diffCount[1] < 2 {
				if sign1^signBias[candRef-1] != 0 {
					candMv = negMv(candMv)
				}
				diff[diffCount[1]].mv[1] = candMv
				diffCount[1]++
			}
		case ref[1]:
			if sameCount[1] < 2 {
				same[sameCount[1]].mv[1] = candMv
				sameCount[1]++
			}
			if diffCount[0] < 2 {
				if sign0^signBias[candRef-1] != 0 {
					candMv = negMv(candMv)
				}
				diff[diffCount[0]].mv[0] = candMv
				diffCount[0]++
			}
		default:
			iCandMv := negMv(candMv)
			if diffCount[0] < 2 {
				if sign0^signBias[candRef-1] != 0 {
					diff[diffCount[0]].mv[0] = iCandMv
				} else {
					diff[diffCount[0]].mv[0] = candMv
				}
				diffCount[0]++
			}
			if diffCount[1] < 2 {
				if sign1^signBias[candRef-1] != 0 {
					diff[diffCount[1]].mv[1] = iCandMv
				} else {
					diff[diffCount[1]].mv[1] = candMv
				}
				diffCount[1]++
			}
		}
	}
}

func addSingleExtendedCandidate(mvstack *[8]refmvsCandidate, cnt *int, candB *refmvsBlock, sign uint8, signBias *[7]uint8) {
	for n := range 2 {
		candRef := candB.ref[n]
		if candRef <= 0 {
			break
		}
		candMv := candB.mv[n]
		if sign^signBias[candRef-1] != 0 {
			candMv = negMv(candMv)
		}
		last := *cnt
		m := 0
		for m < last && candMv != mvstack[m].mv[0] {
			m++
		}
		if m == last {
			mvstack[m].mv[0] = candMv
			mvstack[m].weight = 2
			*cnt = last + 1
		}
	}
}

func clipMv(m *levels.Mv, left, right, top, bottom int) {
	m.X = int16(iclip(int(m.X), left, right))
	m.Y = int16(iclip(int(m.Y), top, bottom))
}

// find is dav1d_refmvs_find: the candidate motion vector list of a block
// and its mode contexts.
func (rt *refmvsTile) find(mvstack *[8]refmvsCandidate, ref refmvsRefpair, bs levels.BlockSize,
	edgeFlags ipred.EdgeFlags, by4, bx4 int) (cnt, ctx int) {
	rf := rt.rf
	bDim := &levels.BlockDimensions[bs]
	bw4 := int(bDim[0])
	w4 := min(min(bw4, 16), rt.tileCol.end-bx4)
	bh4 := int(bDim[1])
	h4 := min(min(bh4, 16), rt.tileRow.end-by4)
	var gmv, tgmv [2]levels.Mv
	if ref[0] > 0 {
		g := &rf.frmHdr.Gmv[ref[0]-1]
		tgmv[0] = getGmv2d(g, bx4, by4, bw4, bh4, rf.frmHdr)
		gmv[0] = levels.InvalidMv
		if g.Type > levels.WMTypeTranslation {
			gmv[0] = tgmv[0]
		}
	} else {
		gmv[0] = levels.InvalidMv
	}
	if ref[1] > 0 {
		g := &rf.frmHdr.Gmv[ref[1]-1]
		tgmv[1] = getGmv2d(g, bx4, by4, bw4, bh4, rf.frmHdr)
		gmv[1] = levels.InvalidMv
		if g.Type > levels.WMTypeTranslation {
			gmv[1] = tgmv[1]
		}
	}

	haveNewmv, haveColMvs, haveRowMvs := 0, 0, 0
	maxRows, nRows := 0, -1
	var bTop []refmvsBlock
	topRow := (by4 & 31) - 1 + 5
	if by4 > rt.tileRow.start {
		maxRows = min((by4-rt.tileRow.start+1)>>1, 2+b2i(bh4 > 1))
		bTop = rt.row(topRow)[bx4:]
		step := 1
		if bw4 >= 16 {
			step = 4
		}
		nRows = scanRow(mvstack, &cnt, ref, &gmv, bTop, bw4, w4, maxRows, step, &haveNewmv, &haveRowMvs)
	}

	maxCols, nCols := 0, -1
	leftRow := (by4 & 31) + 5
	if bx4 > rt.tileCol.start {
		maxCols = min((bx4-rt.tileCol.start+1)>>1, 2+b2i(bw4 > 1))
		step := 1
		if bh4 >= 16 {
			step = 4
		}
		nCols = scanCol(rt, mvstack, &cnt, ref, &gmv, leftRow, bh4, h4, bx4-1, maxCols, step, &haveNewmv, &haveColMvs)
	}

	if nRows != -1 && edgeFlags&ipred.EdgeI444TopHasRight != 0 && max(bw4, bh4) <= 16 && bw4+bx4 < rt.tileCol.end {
		addSpatialCandidate(mvstack, &cnt, 4, &bTop[bw4], ref, &gmv, &haveNewmv, &haveRowMvs)
	}

	nearestMatch := haveColMvs + haveRowMvs
	nearestCnt := cnt
	for n := range nearestCnt {
		mvstack[n].weight += 640
	}

	globalmvCtx := b2i(rf.frmHdr.UseRefFrameMvs)
	if rf.useRefFrameMvs {
		stride := rf.rpStride
		by8, bx8 := by4>>1, bx4>>1
		rbi := rt.rpProj + (by8&15)*stride + bx8
		rb := rbi
		stepH, stepV := 1, 1
		if bw4 >= 16 {
			stepH = 2
		}
		if bh4 >= 16 {
			stepV = 2
		}
		w8, h8 := min((w4+1)>>1, 8), min((h4+1)>>1, 8)
		for y := 0; y < h8; y += stepV {
			for x := 0; x < w8; x += stepH {
				var gctx *int
				if x|y == 0 {
					gctx = &globalmvCtx
				}
				addTemporalCandidate(rf, mvstack, &cnt, &rf.rpProj[rb+x], ref, gctx, &tgmv)
			}
			rb += stride * stepV
		}
		if min(bw4, bh4) >= 2 && max(bw4, bh4) < 16 {
			bh8, bw8 := bh4>>1, bw4>>1
			rb = rbi + bh8*stride
			hasBottom := by8+bh8 < min(rt.tileRow.end>>1, (by8&^7)+8)
			if hasBottom && bx8-1 >= max(rt.tileCol.start>>1, bx8&^7) {
				addTemporalCandidate(rf, mvstack, &cnt, &rf.rpProj[rb-1], ref, nil, nil)
			}
			if bx8+bw8 < min(rt.tileCol.end>>1, (bx8&^7)+8) {
				if hasBottom {
					addTemporalCandidate(rf, mvstack, &cnt, &rf.rpProj[rb+bw8], ref, nil, nil)
				}
				if by8+bh8-1 < min(rt.tileRow.end>>1, (by8&^7)+8) {
					addTemporalCandidate(rf, mvstack, &cnt, &rf.rpProj[rb+bw8-stride], ref, nil, nil)
				}
			}
		}
	}

	var haveDummyNewmvMatch int
	if nRows != -1 && nCols != -1 {
		addSpatialCandidate(mvstack, &cnt, 4, &rt.row(topRow)[bx4-1], ref, &gmv, &haveDummyNewmvMatch, &haveRowMvs)
	}

	for n := 2; n <= 3; n++ {
		if nRows != -1 && n > nRows && n <= maxRows {
			step := 2
			if bw4 >= 16 {
				step = 4
			}
			row := rt.row((((by4 & 31) - 2*n + 1) | 1) + 5)[bx4|1:]
			nRows += scanRow(mvstack, &cnt, ref, &gmv, row, bw4, w4, 1+maxRows-n, step, &haveDummyNewmvMatch, &haveRowMvs)
		}
		if nCols != -1 && n > nCols && n <= maxCols {
			step := 2
			if bh4 >= 16 {
				step = 4
			}
			nCols += scanCol(rt, mvstack, &cnt, ref, &gmv, ((by4&31)|1)+5, bh4, h4, (bx4-n*2+1)|1,
				1+maxCols-n, step, &haveDummyNewmvMatch, &haveColMvs)
		}
	}

	refMatchCount := haveColMvs + haveRowMvs
	var refmvCtx, newmvCtx int
	switch nearestMatch {
	case 0:
		refmvCtx = min(2, refMatchCount)
		newmvCtx = b2i(refMatchCount > 0)
	case 1:
		refmvCtx = min(refMatchCount*3, 4)
		newmvCtx = 3 - haveNewmv
	case 2:
		refmvCtx = 5
		newmvCtx = 5 - haveNewmv
	}

	for length := nearestCnt; length != 0; {
		last := 0
		for n := 1; n < length; n++ {
			if mvstack[n-1].weight < mvstack[n].weight {
				mvstack[n-1], mvstack[n] = mvstack[n], mvstack[n-1]
				last = n
			}
		}
		length = last
	}
	for length := cnt; length > nearestCnt; {
		last := nearestCnt
		for n := nearestCnt + 1; n < length; n++ {
			if mvstack[n-1].weight < mvstack[n].weight {
				mvstack[n-1], mvstack[n] = mvstack[n], mvstack[n-1]
				last = n
			}
		}
		length = last
	}

	left := -(bx4 + bw4 + 4) * 4 * 8
	right := (rf.iw4 - bx4 + 4) * 4 * 8
	top := -(by4 + bh4 + 4) * 4 * 8
	bottom := (rf.ih4 - by4 + 4) * 4 * 8

	if ref[1] > 0 {
		if cnt < 2 {
			sign0 := rf.signBias[ref[0]-1]
			sign1 := rf.signBias[ref[1]-1]
			sz4 := min(w4, h4)
			same := mvstack[cnt:]
			var sameCount [4]int
			if nRows != -1 {
				for x := 0; x < sz4; {
					candB := &bTop[x]
					addCompoundExtendedCandidate(same, &sameCount, candB, sign0, sign1, ref, &rf.signBias)
					x += int(levels.BlockDimensions[candB.bs][0])
				}
			}
			if nCols != -1 {
				for y := 0; y < sz4; {
					candB := &rt.row(leftRow + y)[bx4-1]
					addCompoundExtendedCandidate(same, &sameCount, candB, sign0, sign1, ref, &rf.signBias)
					y += int(levels.BlockDimensions[candB.bs][1])
				}
			}
			diff := same[2:]
			for n := range 2 {
				m := sameCount[n]
				if m >= 2 {
					continue
				}
				l := sameCount[2+n]
				if l != 0 {
					same[m].mv[n] = diff[0].mv[n]
					m++
					if m == 2 {
						continue
					}
					if l == 2 {
						same[1].mv[n] = diff[1].mv[n]
						continue
					}
				}
				for ; m < 2; m++ {
					same[m].mv[n] = tgmv[n]
				}
			}
			n := cnt
			if n == 1 && mvstack[0].mv == same[0].mv {
				mvstack[1].mv = mvstack[2].mv
			}
			for ; n < 2; n++ {
				mvstack[n].weight = 2
			}
			cnt = 2
		}
		for n := range cnt {
			clipMv(&mvstack[n].mv[0], left, right, top, bottom)
			clipMv(&mvstack[n].mv[1], left, right, top, bottom)
		}
		switch refmvCtx >> 1 {
		case 0:
			ctx = min(newmvCtx, 1)
		case 1:
			ctx = 1 + min(newmvCtx, 3)
		case 2:
			ctx = iclip(3+newmvCtx, 4, 7)
		}
		return cnt, ctx
	}
	if cnt < 2 && ref[0] > 0 {
		sign := rf.signBias[ref[0]-1]
		sz4 := min(w4, h4)
		if nRows != -1 {
			for x := 0; x < sz4 && cnt < 2; {
				candB := &bTop[x]
				addSingleExtendedCandidate(mvstack, &cnt, candB, sign, &rf.signBias)
				x += int(levels.BlockDimensions[candB.bs][0])
			}
		}
		if nCols != -1 {
			for y := 0; y < sz4 && cnt < 2; {
				candB := &rt.row(leftRow + y)[bx4-1]
				addSingleExtendedCandidate(mvstack, &cnt, candB, sign, &rf.signBias)
				y += int(levels.BlockDimensions[candB.bs][1])
			}
		}
	}
	for n := range cnt {
		clipMv(&mvstack[n].mv[0], left, right, top, bottom)
	}
	for n := cnt; n < 2; n++ {
		mvstack[n].mv[0] = tgmv[0]
	}
	ctx = refmvCtx<<4 | globalmvCtx<<3 | newmvCtx
	return cnt, ctx
}

// tileSbrowInit is dav1d_refmvs_tile_sbrow_init for one tile thread.
func (rt *refmvsTile) tileSbrowInit(rf *refmvsFrame, tileColStart4, tileColEnd4, tileRowStart4, tileRowEnd4, sby, tileRowIdx int) {
	if rf.nTileThreads == 1 {
		tileRowIdx = 0
	}
	rt.rpProj = 16 * rf.rpStride * tileRowIdx
	rStride := rf.rpStride * 2
	r := 35 * rStride * tileRowIdx
	sbsz := rf.sbsz
	off := (sbsz * sby) & 16
	for i := 0; i < sbsz; i++ {
		rt.r[off+5+i] = r
		r += rStride
	}
	rt.r[off+0] = r
	r += rStride
	rt.r[off+1] = -1
	rt.r[off+2] = r
	r += rStride
	rt.r[off+3] = -1
	rt.r[off+4] = r
	if sby&1 != 0 {
		rt.r[off+0], rt.r[off+sbsz+0] = rt.r[off+sbsz+0], rt.r[off+0]
		rt.r[off+2], rt.r[off+sbsz+2] = rt.r[off+sbsz+2], rt.r[off+2]
		rt.r[off+4], rt.r[off+sbsz+4] = rt.r[off+sbsz+4], rt.r[off+4]
	}
	rt.rf = rf
	rt.tileRow.start = tileRowStart4
	rt.tileRow.end = min(tileRowEnd4, rf.ih4)
	rt.tileCol.start = tileColStart4
	rt.tileCol.end = min(tileColEnd4, rf.iw4)
}

// loadTmvs is dav1d's load_tmvs_c: projects the reference frames' motion
// into the current frame for one tile row's superblock row.
func (rf *refmvsFrame) loadTmvs(tileRowIdx, colStart8, colEnd8, rowStart8, rowEnd8 int) {
	if rf.nTileThreads == 1 {
		tileRowIdx = 0
	}
	rowEnd8 = min(rowEnd8, rf.ih8)
	colStart8i := max(colStart8-8, 0)
	colEnd8i := min(colEnd8+8, rf.iw8)
	stride := rf.rpStride
	base := 16 * stride * tileRowIdx
	rpProj := base + (rowStart8&15)*stride
	for y := rowStart8; y < rowEnd8; y++ {
		for x := colStart8; x < colEnd8; x++ {
			rf.rpProj[rpProj+x].mv = levels.InvalidMv
		}
		rpProj += stride
	}
	proj := rf.rpProj[base:]
	for n := range rf.nMfmvs {
		ref2cur := int(rf.mfmvRef2cur[n])
		if ref2cur == invalidRef2Cur {
			continue
		}
		ref := int(rf.mfmvRef[n])
		refSign := ref - 4
		rr := rf.rpRef[ref]
		ri := rowStart8 * stride
		for y := rowStart8; y < rowEnd8; y++ {
			ySbAlign := y &^ 7
			yProjStart := max(ySbAlign, rowStart8)
			yProjEnd := min(ySbAlign+8, rowEnd8)
			for x := colStart8i; x < colEnd8i; x++ {
				rb := ri + x
				bRef := rr[rb].ref
				if bRef == 0 {
					continue
				}
				ref2ref := int(rf.mfmvRef2ref[n][bRef-1])
				if ref2ref == 0 {
					continue
				}
				bMv := rr[rb].mv
				offset := mvProjection(bMv, ref2cur, ref2ref)
				posX := x + applySign(iabs(int(offset.X))>>6, int(offset.X)^refSign)
				posY := y + applySign(iabs(int(offset.Y))>>6, int(offset.Y)^refSign)
				if posY >= yProjStart && posY < yProjEnd {
					pos := (posY & 15) * stride
					for {
						xSbAlign := x &^ 7
						if posX >= max(xSbAlign-8, colStart8) && posX < min(xSbAlign+16, colEnd8) {
							proj[pos+posX].mv = rr[rb].mv
							proj[pos+posX].ref = uint8(ref2ref)
						}
						x++
						if x >= colEnd8i {
							break
						}
						rb++
						if rr[rb].ref != bRef || rr[rb].mv != bMv {
							break
						}
						posX++
					}
				} else {
					for {
						x++
						if x >= colEnd8i {
							break
						}
						rb++
						if rr[rb].ref != bRef || rr[rb].mv != bMv {
							break
						}
					}
				}
				x--
			}
			ri += stride
		}
	}
}

func absI16(v int16) int { return iabs(int(v)) }

// saveTmvs is dav1d_refmvs_save_tmvs with save_tmvs_c.
func (rt *refmvsTile) saveTmvs(colStart8, colEnd8, rowStart8, rowEnd8 int) {
	rf := rt.rf
	rowEnd8 = min(rowEnd8, rf.ih8)
	colEnd8 = min(colEnd8, rf.iw8)
	stride := rf.rpStride
	rp := rf.rp[rowStart8*stride:]
	refSign := &rf.mfmvSign
	for y := rowStart8; y < rowEnd8; y++ {
		b := rt.row(6 + (y&15)*2)
		for x := colStart8; x < colEnd8; {
			candB := &b[x*2+1]
			bw8 := (int(levels.BlockDimensions[candB.bs][0]) + 1) >> 1
			var tb refmvsTemporalBlock
			switch {
			case candB.ref[1] > 0 && refSign[candB.ref[1]-1] != 0 && (absI16(candB.mv[1].Y)|absI16(candB.mv[1].X)) < 4096:
				tb = refmvsTemporalBlock{mv: candB.mv[1], ref: uint8(candB.ref[1])}
			case candB.ref[0] > 0 && refSign[candB.ref[0]-1] != 0 && (absI16(candB.mv[0].Y)|absI16(candB.mv[0].X)) < 4096:
				tb = refmvsTemporalBlock{mv: candB.mv[0], ref: uint8(candB.ref[0])}
			}
			for range bw8 {
				rp[x] = tb
				x++
			}
		}
		rp = rp[stride:]
	}
}

// initFrame is dav1d_refmvs_init_frame.
func (rf *refmvsFrame) initFrame(seq *obu.SequenceHeader, hdr *obu.FrameHeader, refPoc *[7]uint8,
	rp []refmvsTemporalBlock, refRefPoc *[7][7]uint8, rpRef *[7][]refmvsTemporalBlock, nTileThreads int) {
	rpStride := ((hdr.Width[0] + 127) &^ 127) >> 3
	nTileRows := 1
	if nTileThreads > 1 {
		nTileRows = hdr.Tiling.Rows
	}
	nBlocks := rpStride * nTileRows
	sb128 := 0
	if seq.SB128 {
		sb128 = 1
	}
	rf.sbsz = 16 << sb128
	rf.frmHdr = hdr
	rf.iw8 = (hdr.Width[0] + 7) >> 3
	rf.ih8 = (hdr.Height + 7) >> 3
	rf.iw4 = rf.iw8 << 1
	rf.ih4 = rf.ih8 << 1
	rf.rp = rp
	rf.rpStride = rpStride
	rf.nTileThreads = nTileThreads
	if nBlocks != rf.nBlocks {
		rf.r = make([]refmvsBlock, 35*2*nBlocks)
		rf.rpProj = make([]refmvsTemporalBlock, 16*nBlocks)
		rf.nBlocks = nBlocks
	}
	nb := seq.OrderHintNBits
	poc := hdr.FrameOffset
	for i := range 7 {
		pd := obu.PocDiff(nb, int(refPoc[i]), poc)
		rf.signBias[i] = b2u8(pd > 0)
		rf.mfmvSign[i] = b2u8(pd < 0)
		rf.pocdiff[i] = int8(iclip(obu.PocDiff(nb, poc, int(refPoc[i])), -31, 31))
	}
	rf.nMfmvs = 0
	rf.rpRef = rpRef
	if hdr.UseRefFrameMvs && nb != 0 {
		total := 2
		if rpRef[0] != nil && refRefPoc[0][6] != refPoc[3] {
			rf.mfmvRef[rf.nMfmvs] = 0
			rf.nMfmvs++
			total = 3
		}
		if rpRef[4] != nil && obu.PocDiff(nb, int(refPoc[4]), poc) > 0 {
			rf.mfmvRef[rf.nMfmvs] = 4
			rf.nMfmvs++
		}
		if rpRef[5] != nil && obu.PocDiff(nb, int(refPoc[5]), poc) > 0 {
			rf.mfmvRef[rf.nMfmvs] = 5
			rf.nMfmvs++
		}
		if rf.nMfmvs < total && rpRef[6] != nil && obu.PocDiff(nb, int(refPoc[6]), poc) > 0 {
			rf.mfmvRef[rf.nMfmvs] = 6
			rf.nMfmvs++
		}
		if rf.nMfmvs < total && rpRef[1] != nil {
			rf.mfmvRef[rf.nMfmvs] = 1
			rf.nMfmvs++
		}
		for n := range rf.nMfmvs {
			rpoc := int(refPoc[rf.mfmvRef[n]])
			diff1 := obu.PocDiff(nb, rpoc, poc)
			if iabs(diff1) > 31 {
				rf.mfmvRef2cur[n] = invalidRef2Cur
				continue
			}
			if rf.mfmvRef[n] < 4 {
				rf.mfmvRef2cur[n] = int8(-diff1)
			} else {
				rf.mfmvRef2cur[n] = int8(diff1)
			}
			for m := range 7 {
				rrpoc := int(refRefPoc[rf.mfmvRef[n]][m])
				diff2 := obu.PocDiff(nb, rpoc, rrpoc)
				if uint(diff2) > 31 {
					rf.mfmvRef2ref[n][m] = 0
				} else {
					rf.mfmvRef2ref[n][m] = uint8(diff2)
				}
			}
		}
	}
	rf.useRefFrameMvs = rf.nMfmvs > 0
}

// splatMv is dav1d's splat_mv_c over the rows from (by & 31) + 5.
func (rt *refmvsTile) splatMv(row0 int, rmv *refmvsBlock, bx4, bw4, bh4 int) {
	for y := range bh4 {
		r := rt.row(row0 + y)[bx4 : bx4+bw4]
		for x := range r {
			r[x] = *rmv
		}
	}
}
