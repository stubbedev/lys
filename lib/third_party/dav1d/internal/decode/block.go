package decode

import (
	"fmt"
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/cdf"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/ipred"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/msac"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/warpmv"
)

func initQuantTables(seq *obu.SequenceHeader, hdr *obu.FrameHeader, qidx int, dq *[levels.MaxSegments][3][2]uint16) {
	n := 1
	if hdr.Segmentation.Enabled {
		n = 8
	}
	tbl := &dqTbl[seq.Hbd]
	q := &hdr.Quant
	for i := range n {
		yac := qidx
		if hdr.Segmentation.Enabled {
			yac = iclip(qidx+int(hdr.Segmentation.SegData.D[i].DeltaQ), 0, 255)
		}
		ydc := iclip(yac+q.YdcDelta, 0, 255)
		uac := iclip(yac+q.UacDelta, 0, 255)
		udc := iclip(yac+q.UdcDelta, 0, 255)
		vac := iclip(yac+q.VacDelta, 0, 255)
		vdc := iclip(yac+q.VdcDelta, 0, 255)
		dq[i][0] = [2]uint16{tbl[ydc][0], tbl[yac][1]}
		dq[i][1] = [2]uint16{tbl[udc][0], tbl[uac][1]}
		dq[i][2] = [2]uint16{tbl[vdc][0], tbl[vac][1]}
	}
}

func readMvComponentDiff(m *msac.Context, comp *cdf.MvComponent, mvPrec int) int {
	sign := m.BoolAdapt(comp.Sign[:])
	cl := m.SymbolAdapt(comp.Classes[:], 10)
	up, fp, hp := 0, 3, 1
	if cl == 0 {
		up = b2i(m.BoolAdapt(comp.Class0[:]))
		if mvPrec >= 0 {
			fp = m.SymbolAdapt(comp.Class0Fp[up][:], 3)
			if mvPrec > 0 {
				hp = b2i(m.BoolAdapt(comp.Class0Hp[:]))
			}
		}
	} else {
		up = 1 << cl
		for n := range cl {
			up |= b2i(m.BoolAdapt(comp.ClassN[n][:])) << n
		}
		if mvPrec >= 0 {
			fp = m.SymbolAdapt(comp.ClassNFp[:], 3)
			if mvPrec > 0 {
				hp = b2i(m.BoolAdapt(comp.ClassNHp[:]))
			}
		}
	}
	diff := (up<<3 | fp<<1 | hp) + 1
	if sign {
		return -diff
	}
	return diff
}

func readMvResidual(ts *tileState, refMv *levels.Mv, mvPrec int) {
	joint := levels.MVJoint(ts.msac.SymbolAdapt(ts.cdf.Mv.Joint[:], int(levels.NMVJoints)-1))
	if joint&levels.MVJointV != 0 {
		refMv.Y += int16(readMvComponentDiff(&ts.msac, &ts.cdf.Mv.Comp[0], mvPrec))
	}
	if joint&levels.MVJointH != 0 {
		refMv.X += int16(readMvComponentDiff(&ts.msac, &ts.cdf.Mv.Comp[1], mvPrec))
	}
}

func (t *taskContext[P]) readTxTree(from levels.TxfmSize, depth int, masks *[2]uint16, xOff, yOff int) {
	f := t.f
	bx4, by4 := t.bx&31, t.by&31
	tDim := &levels.TxfmDimensions[from]
	txw, txh := int(tDim.Lw), int(tDim.Lh)
	isSplit := false
	if depth < 2 && from > levels.Tx4x4 {
		cat := 2*(int(levels.Tx64x64)-int(tDim.Max)) - depth
		a := b2i(int(t.a.tx[bx4]) < txw)
		l := b2i(int(t.l.tx[by4]) < txh)
		isSplit = t.ts.msac.BoolAdapt(t.ts.cdf.M.Txpart[cat][a+l][:])
		if isSplit {
			masks[depth] |= 1 << (yOff*4 + xOff)
		}
	}
	if isSplit && levels.TxfmSize(tDim.Max) > levels.Tx8x8 {
		sub := tDim.Sub
		subDim := &levels.TxfmDimensions[sub]
		txsw, txsh := int(subDim.W), int(subDim.H)
		t.readTxTree(sub, depth+1, masks, xOff*2, yOff*2)
		t.bx += txsw
		if txw >= txh && t.bx < f.bw {
			t.readTxTree(sub, depth+1, masks, xOff*2+1, yOff*2)
		}
		t.bx -= txsw
		t.by += txsh
		if txh >= txw && t.by < f.bh {
			t.readTxTree(sub, depth+1, masks, xOff*2, yOff*2+1)
			t.bx += txsw
			if txw >= txh && t.bx < f.bw {
				t.readTxTree(sub, depth+1, masks, xOff*2+1, yOff*2+1)
			}
			t.bx -= txsw
		}
		t.by -= txsh
		return
	}
	aw, lh := int8(txw), int8(txh)
	if isSplit {
		aw, lh = int8(levels.Tx4x4), int8(levels.Tx4x4)
	}
	fill(t.a.tx[bx4:bx4+int(tDim.W)], aw)
	fill(t.l.tx[by4:by4+int(tDim.H)], lh)
}

func negDeinterleave(diff, ref, maxV int) int {
	if ref == 0 {
		return diff
	}
	if ref >= maxV-1 {
		return maxV - diff - 1
	}
	if 2*ref < maxV {
		if diff <= 2*ref {
			if diff&1 != 0 {
				return ref + (diff+1)>>1
			}
			return ref - diff>>1
		}
		return diff
	}
	if diff <= 2*(maxV-ref-1) {
		if diff&1 != 0 {
			return ref + (diff+1)>>1
		}
		return ref - diff>>1
	}
	return maxV - (diff + 1)
}

func (t *taskContext[P]) findMatchingRef(intraEdgeFlags ipred.EdgeFlags, bw4, bh4, w4, h4 int,
	haveLeft, haveTop bool, ref int8, masks *[2]uint64) {
	rt := &t.rt
	r0 := (t.by & 31) + 5
	count := 0
	haveTopleft := haveTop && haveLeft
	haveTopright := max(bw4, bh4) < 32 && haveTop && t.bx+bw4 < t.ts.tiling.colEnd &&
		intraEdgeFlags&ipred.EdgeI444TopHasRight != 0
	matches := func(b *refmvsBlock) bool { return b.ref[0] == ref+1 && b.ref[1] == -1 }
	if haveTop {
		top := rt.row(r0 - 1)
		r2 := t.bx
		if matches(&top[r2]) {
			masks[0] |= 1
			count = 1
		}
		aw4 := int(levels.BlockDimensions[top[r2].bs][0])
		if aw4 >= bw4 {
			off := t.bx & (aw4 - 1)
			if off != 0 {
				haveTopleft = false
			}
			if aw4-off > bw4 {
				haveTopright = false
			}
		} else {
			mask := uint64(1) << aw4
			for x := aw4; x < w4; x += aw4 {
				r2 += aw4
				if matches(&top[r2]) {
					masks[0] |= mask
					count++
					if count >= 8 {
						return
					}
				}
				aw4 = int(levels.BlockDimensions[top[r2].bs][0])
				mask <<= aw4
			}
		}
	}
	if haveLeft {
		r2 := r0
		if matches(&rt.row(r2)[t.bx-1]) {
			masks[1] |= 1
			count++
			if count >= 8 {
				return
			}
		}
		lh4 := int(levels.BlockDimensions[rt.row(r2)[t.bx-1].bs][1])
		if lh4 >= bh4 {
			if t.by&(lh4-1) != 0 {
				haveTopleft = false
			}
		} else {
			mask := uint64(1) << lh4
			for y := lh4; y < h4; y += lh4 {
				r2 += lh4
				if matches(&rt.row(r2)[t.bx-1]) {
					masks[1] |= mask
					count++
					if count >= 8 {
						return
					}
				}
				lh4 = int(levels.BlockDimensions[rt.row(r2)[t.bx-1].bs][1])
				mask <<= lh4
			}
		}
	}
	if haveTopleft && matches(&rt.row(r0 - 1)[t.bx-1]) {
		masks[1] |= 1 << 32
		count++
		if count >= 8 {
			return
		}
	}
	if haveTopright && matches(&rt.row(r0 - 1)[t.bx+bw4]) {
		masks[0] |= 1 << 32
	}
}

func (t *taskContext[P]) deriveWarpmv(bw4, bh4 int, masks *[2]uint64, mv levels.Mv, wmp *levels.WarpedMotionParams) {
	var pts [8][2][2]int
	np := 0
	rt := &t.rt
	r0 := (t.by & 31) + 5
	addSample := func(dx, dy, sx, sy int, rp *refmvsBlock) {
		bd := &levels.BlockDimensions[rp.bs]
		pts[np][0][0] = 16*(2*dx+sx*int(bd[0])) - 8
		pts[np][0][1] = 16*(2*dy+sy*int(bd[1])) - 8
		pts[np][1][0] = pts[np][0][0] + int(rp.mv[0].X)
		pts[np][1][1] = pts[np][0][1] + int(rp.mv[0].Y)
		np++
	}
	if uint32(masks[0]) == 1 && masks[1]>>32 == 0 {
		top := &rt.row(r0 - 1)[t.bx]
		off := t.bx & (int(levels.BlockDimensions[top.bs][0]) - 1)
		addSample(-off, 0, 1, -1, top)
	} else {
		off := 0
		for xmask := uint32(masks[0]); np < 8 && xmask != 0; {
			tz := bits.TrailingZeros32(xmask)
			off += tz
			xmask >>= tz
			addSample(off, 0, 1, -1, &rt.row(r0 - 1)[t.bx+off])
			xmask &^= 1
		}
	}
	if np < 8 && masks[1] == 1 {
		left := &rt.row(r0)[t.bx-1]
		off := t.by & (int(levels.BlockDimensions[left.bs][1]) - 1)
		addSample(0, -off, -1, 1, &rt.row(r0 - off)[t.bx-1])
	} else {
		off := 0
		for ymask := uint32(masks[1]); np < 8 && ymask != 0; {
			tz := bits.TrailingZeros32(ymask)
			off += tz
			ymask >>= tz
			addSample(0, off, -1, 1, &rt.row(r0 + off)[t.bx-1])
			ymask &^= 1
		}
	}
	if np < 8 && masks[1]>>32 != 0 {
		addSample(0, 0, -1, -1, &rt.row(r0 - 1)[t.bx-1])
	}
	if np < 8 && masks[0]>>32 != 0 {
		addSample(bw4, 0, 1, -1, &rt.row(r0 - 1)[t.bx+bw4])
	}

	var mvd [8]int
	ret := 0
	thresh := 4 * iclip(max(bw4, bh4), 4, 28)
	for i := range np {
		mvd[i] = iabs(pts[i][1][0]-pts[i][0][0]-int(mv.X)) + iabs(pts[i][1][1]-pts[i][0][1]-int(mv.Y))
		if mvd[i] > thresh {
			mvd[i] = -1
		} else {
			ret++
		}
	}
	if ret == 0 {
		ret = 1
	} else {
		for i, j, k := 0, np-1, 0; k < np-ret; k, i, j = k+1, i+1, j-1 {
			for mvd[i] != -1 {
				i++
			}
			for mvd[j] == -1 {
				j--
			}
			if i > j {
				break
			}
			mvd[i] = mvd[j]
			pts[i] = pts[j]
		}
	}
	if !warpmv.FindAffineInt(pts[:ret], bw4, bh4, mv, wmp, t.bx, t.by) && !warpmv.GetShearParams(wmp) {
		wmp.Type = levels.WMTypeAffine
	} else {
		wmp.Type = levels.WMTypeIdentity
	}
}

func findOddZero(buf []uint8, n int) bool {
	for i := range n {
		if buf[i*2] == 0 {
			return true
		}
	}
	return false
}

func (t *taskContext[P]) orderPalette(palIdx []uint8, stride, i, first, last int) {
	haveTop := i > first
	pi := first + (i-first)*stride
	for j, n := first, 0; j >= last; j, n, pi = j-1, n+1, pi+stride-1 {
		haveLeft := j > 0
		var mask uint32
		oIdx := 0
		order := &t.palOrder[n]
		add := func(v uint8) {
			order[oIdx] = v
			oIdx++
			mask |= 1 << v
		}
		switch {
		case !haveLeft:
			t.palCtx[n] = 0
			add(palIdx[pi-stride])
		case !haveTop:
			t.palCtx[n] = 0
			add(palIdx[pi-1])
		default:
			l, tp, tl := palIdx[pi-1], palIdx[pi-stride], palIdx[pi-stride-1]
			sameTL := tp == l
			sameTTL := tp == tl
			sameLTL := l == tl
			switch {
			case sameTL && sameTTL && sameLTL:
				t.palCtx[n] = 4
				add(tp)
			case sameTL:
				t.palCtx[n] = 3
				add(tp)
				add(tl)
			case sameTTL || sameLTL:
				t.palCtx[n] = 2
				add(tl)
				if sameTTL {
					add(l)
				} else {
					add(tp)
				}
			default:
				t.palCtx[n] = 1
				add(min(tp, l))
				add(max(tp, l))
				add(tl)
			}
		}
		for bit := range uint8(8) {
			if mask&(1<<bit) == 0 {
				order[oIdx] = bit
				oIdx++
			}
		}
		haveTop = true
	}
}

func (t *taskContext[P]) readPalIndices(palIdx []uint8, palSz, pl, w4, h4, bw4, bh4 int) {
	ts := t.ts
	stride := bw4 * 4
	tmp := t.palIdxUV[:]
	tmp[0] = uint8(ts.msac.Uniform(uint32(palSz)))
	colorMapCdf := &ts.cdf.M.ColorMap[pl][palSz-2]
	for i := 1; i < 4*(w4+h4)-1; i++ {
		first := min(i, w4*4-1)
		last := max(0, i-h4*4+1)
		t.orderPalette(tmp, stride, i, first, last)
		for j, m := first, 0; j >= last; j, m = j-1, m+1 {
			colorIdx := ts.msac.SymbolAdapt(colorMapCdf[t.palCtx[m]][:], palSz-1)
			tmp[(i-j)*stride+j] = t.palOrder[m][colorIdx]
		}
	}
	palIdxFinish(palIdx, tmp, bw4*4, bh4*4, w4*4, h4*4)
}

// palIdxFinish is dav1d's pal_idx_finish_c: it fills the invisible edges and
// packs two indices per byte.
func palIdxFinish(dst, src []uint8, bw, bh, w, h int) {
	dstW, dstBw := w/2, bw/2
	si, di := 0, 0
	for range h {
		for x := range dstW {
			dst[di+x] = src[si+x*2] | src[si+x*2+1]<<4
		}
		if dstW < dstBw {
			fill(dst[di+dstW:di+dstBw], src[si+w-1]*0x11)
		}
		si += bw
		di += dstBw
	}
	if h < bh {
		last := dst[di-dstBw : di]
		for y := h; y < bh; y++ {
			copy(dst[di:di+dstBw], last)
			di += dstBw
		}
	}
}

func (t *taskContext[P]) readVartxTree(b *av1Block, bs levels.BlockSize, bx4, by4 int) {
	f := t.f
	bDim := &levels.BlockDimensions[bs]
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	var txSplit [2]uint16
	b.maxYtx = maxTxfmSizeForBs[bs][0]
	hdr := f.frameHdr
	switch {
	case !b.skip && (hdr.Segmentation.Lossless[b.segID] || b.maxYtx == levels.Tx4x4):
		b.maxYtx, b.uvtx = levels.Tx4x4, levels.Tx4x4
		if hdr.TxfmMode == levels.TxSwitchable {
			fill(t.a.tx[bx4:bx4+bw4], int8(levels.Tx4x4))
			fill(t.l.tx[by4:by4+bh4], int8(levels.Tx4x4))
		}
	case hdr.TxfmMode != levels.TxSwitchable || b.skip:
		if hdr.TxfmMode == levels.TxSwitchable {
			fill(t.a.tx[bx4:bx4+bw4], int8(bDim[2]))
			fill(t.l.tx[by4:by4+bh4], int8(bDim[3]))
		}
		b.uvtx = maxTxfmSizeForBs[bs][f.cur.layout]
	default:
		ytx := &levels.TxfmDimensions[b.maxYtx]
		y, yOff := 0, 0
		for ; y < bh4; y, yOff = y+int(ytx.H), yOff+1 {
			x, xOff := 0, 0
			for ; x < bw4; x, xOff = x+int(ytx.W), xOff+1 {
				t.readTxTree(b.maxYtx, 0, &txSplit, xOff, yOff)
				t.bx += int(ytx.W)
			}
			t.bx -= x
			t.by += int(ytx.H)
		}
		t.by -= y
		b.uvtx = maxTxfmSizeForBs[bs][f.cur.layout]
	}
	b.txSplit0 = uint8(txSplit[0])
	b.txSplit1 = txSplit[1]
}

func getPrevFrameSegid(by, bx, w4, h4 int, refSegMap []uint8, stride int) uint8 {
	segID := uint8(8)
	i := by*stride + bx
	for {
		for x := range w4 {
			segID = min(segID, refSegMap[i+x])
		}
		i += stride
		h4--
		if h4 <= 0 || segID == 0 {
			break
		}
	}
	return segID
}

const errSegID = Error("segment id of the previous frame out of range")

func (t *taskContext[P]) prevSegid(w4, h4 int) (uint8, error) {
	f := t.f
	if f.prevSegmap == nil {
		return 0, nil
	}
	id := getPrevFrameSegid(t.by, t.bx, w4, h4, f.prevSegmap, f.b4Stride)
	if id >= 8 {
		return 0, errSegID
	}
	return id, nil
}

func (t *taskContext[P]) splat(bs levels.BlockSize, rmv refmvsBlock, bw4, bh4 int) {
	t.rt.splatMv((t.by&31)+5, &rmv, t.bx, bw4, bh4)
}

func (t *taskContext[P]) splatOnerefMv(bs levels.BlockSize, b *av1Block, bw4, bh4 int) {
	mode := levels.InterPredMode(b.interMode)
	r1 := int8(-1)
	if b.interintraType != levels.InterIntraNone {
		r1 = 0
	}
	mf := b2u8(mode == levels.GlobalMv && min(bw4, bh4) >= 2) | b2u8(mode == levels.NewMv)*2
	t.splat(bs, refmvsBlock{ref: refmvsRefpair{b.ref[0] + 1, r1}, mv: refmvsMvpair{b.mv[0]}, bs: bs, mf: mf}, bw4, bh4)
}

func (t *taskContext[P]) splatIntrabcMv(bs levels.BlockSize, b *av1Block, bw4, bh4 int) {
	t.splat(bs, refmvsBlock{ref: refmvsRefpair{0, -1}, mv: refmvsMvpair{b.mv[0]}, bs: bs}, bw4, bh4)
}

func (t *taskContext[P]) splatTworefMv(bs levels.BlockSize, b *av1Block, bw4, bh4 int) {
	mode := b.interMode
	mf := b2u8(mode == uint8(levels.GlobalMvGlobalMv)) | b2u8((1<<mode)&0xbc != 0)*2
	t.splat(bs, refmvsBlock{ref: refmvsRefpair{b.ref[0] + 1, b.ref[1] + 1}, mv: refmvsMvpair{b.mv[0], b.mv[1]}, bs: bs, mf: mf}, bw4, bh4)
}

func (t *taskContext[P]) splatIntraref(bs levels.BlockSize, bw4, bh4 int) {
	t.splat(bs, refmvsBlock{ref: refmvsRefpair{0, -1}, mv: refmvsMvpair{levels.InvalidMv}, bs: bs}, bw4, bh4)
}

func readDelta(m *msac.Context, cdfv []uint16) int {
	d := m.SymbolAdapt(cdfv, 3)
	if d == 3 {
		nBits := 1 + m.Bools(3)
		d = int(m.Bools(uint(nBits))) + 1 + 1<<nBits
	}
	if d != 0 && m.BoolEqui() {
		d = -d
	}
	return d
}

const errIntrabcOverlap = Error("intra block copy vector points into the current superblock")

// decodeB is dav1d's decode_b for single-pass decoding: the syntax of one
// block, its reconstruction and its context updates.
func (t *taskContext[P]) decodeB(bl levels.BlockLevel, bs levels.BlockSize, bp levels.BlockPartition, intraEdgeFlags ipred.EdgeFlags) error {
	ts := t.ts
	f := t.f
	hdr := f.frameHdr
	seq := f.seqHdr
	var bmem av1Block
	b := &bmem
	bDim := &levels.BlockDimensions[bs]
	bx4, by4 := t.bx&31, t.by&31
	layout := f.cur.layout
	ssVer := b2i(layout == levels.PixelLayoutI420)
	ssHor := b2i(layout != levels.PixelLayoutI444)
	cbx4, cby4 := bx4>>ssHor, by4>>ssVer
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	w4, h4 := min(bw4, f.bw-t.bx), min(bh4, f.bh-t.by)
	cbw4, cbh4 := (bw4+ssHor)>>ssHor, (bh4+ssVer)>>ssVer
	haveLeft := t.bx > ts.tiling.colStart
	haveTop := t.by > ts.tiling.rowStart
	hasChroma := layout != levels.PixelLayoutI400 && (bw4 > ssHor || t.bx&1 != 0) && (bh4 > ssVer || t.by&1 != 0)
	cw4, ch4 := (w4+ssHor)>>ssHor, (h4+ssVer)>>ssVer
	inter := hdr.FrameType.IsInterOrSwitch()

	b.bl, b.bp, b.bs = bl, bp, bs

	var seg *levels.SegmentationData
	segPred := false
	sd := &hdr.Segmentation.SegData
	if hdr.Segmentation.Enabled {
		switch {
		case !hdr.Segmentation.UpdateMap:
			id, err := t.prevSegid(w4, h4)
			if err != nil {
				return err
			}
			b.segID = id
			seg = &sd.D[b.segID]
		case sd.Preskip:
			if hdr.Segmentation.Temporal {
				segPred = ts.msac.BoolAdapt(ts.cdf.M.SegPred[t.a.segPred[bx4]+t.l.segPred[by4]][:])
			}
			if segPred {
				id, err := t.prevSegid(w4, h4)
				if err != nil {
					return err
				}
				b.segID = id
			} else {
				predSegID, segCtx := getCurFrameSegid(t.by, t.bx, haveTop, haveLeft, f.curSegmap, f.b4Stride)
				diff := ts.msac.SymbolAdapt(ts.cdf.M.SegID[segCtx][:], levels.MaxSegments-1)
				lastActive := int(sd.LastActiveSegID)
				id := negDeinterleave(diff, int(predSegID), lastActive+1)
				if id > lastActive || id >= levels.MaxSegments || id < 0 {
					id = 0
				}
				b.segID = uint8(id)
			}
			seg = &sd.D[b.segID]
		}
	}

	if (seg == nil || (!seg.Globalmv && seg.Ref == -1 && !seg.Skip)) && hdr.SkipModeEnabled && min(bw4, bh4) > 1 {
		smctx := t.a.skipMode[bx4] + t.l.skipMode[by4]
		b.skipMode = ts.msac.BoolAdapt(ts.cdf.M.SkipMode[smctx][:])
	}

	if b.skipMode || (seg != nil && seg.Skip) {
		b.skip = true
	} else {
		sctx := t.a.skip[bx4] + t.l.skip[by4]
		b.skip = ts.msac.BoolAdapt(ts.cdf.M.Skip[sctx][:])
	}

	if hdr.Segmentation.Enabled && hdr.Segmentation.UpdateMap && !sd.Preskip {
		if !b.skip && hdr.Segmentation.Temporal {
			segPred = ts.msac.BoolAdapt(ts.cdf.M.SegPred[t.a.segPred[bx4]+t.l.segPred[by4]][:])
		}
		if segPred {
			id, err := t.prevSegid(w4, h4)
			if err != nil {
				return err
			}
			b.segID = id
		} else {
			predSegID, segCtx := getCurFrameSegid(t.by, t.bx, haveTop, haveLeft, f.curSegmap, f.b4Stride)
			id := int(predSegID)
			if !b.skip {
				diff := ts.msac.SymbolAdapt(ts.cdf.M.SegID[segCtx][:], levels.MaxSegments-1)
				lastActive := int(sd.LastActiveSegID)
				id = negDeinterleave(diff, int(predSegID), lastActive+1)
				if id > lastActive {
					id = 0
				}
			}
			if id >= levels.MaxSegments || id < 0 {
				id = 0
			}
			b.segID = uint8(id)
		}
		seg = &sd.D[b.segID]
	}

	if !b.skip {
		idx := 0
		if seq.SB128 {
			idx = (t.bx&16)>>4 + (t.by&16)>>3
		}
		if t.curSbCdefIdx[idx] == -1 {
			v := int8(ts.msac.Bools(uint(hdr.Cdef.NBits)))
			t.curSbCdefIdx[idx] = v
			if bw4 > 16 {
				t.curSbCdefIdx[idx+1] = v
			}
			if bh4 > 16 {
				t.curSbCdefIdx[idx+2] = v
			}
			if bw4 == 32 && bh4 == 32 {
				t.curSbCdefIdx[idx+3] = v
			}
		}
	}

	sbMask := 31
	if !seq.SB128 {
		sbMask = 15
	}
	if (t.bx|t.by)&sbMask == 0 {
		prevQidx := ts.lastQidx
		rootBs := levels.BS64x64
		if seq.SB128 {
			rootBs = levels.BS128x128
		}
		haveDeltaQ := hdr.DeltaQ.Present && (bs != rootBs || !b.skip)
		prevDeltaLf := ts.lastDeltaLf
		if haveDeltaQ {
			deltaQ := readDelta(&ts.msac, ts.cdf.M.DeltaQ[:]) * (1 << hdr.DeltaQ.ResLog2)
			ts.lastQidx = iclip(ts.lastQidx+deltaQ, 1, 255)
			if hdr.DeltaLf.Present {
				nLfs := 1
				if hdr.DeltaLf.Multi {
					nLfs = 2
					if layout != levels.PixelLayoutI400 {
						nLfs = 4
					}
				}
				for i := range nLfs {
					deltaLf := readDelta(&ts.msac, ts.cdf.M.DeltaLf[i+b2i(hdr.DeltaLf.Multi)][:]) * (1 << hdr.DeltaLf.ResLog2)
					ts.lastDeltaLf[i] = int8(iclip(int(ts.lastDeltaLf[i])+deltaLf, -63, 63))
				}
			}
		}
		if ts.lastQidx == hdr.Quant.Yac {
			ts.dq = &f.dq
		} else if ts.lastQidx != prevQidx {
			initQuantTables(seq, hdr, ts.lastQidx, &ts.dqmem)
			ts.dq = &ts.dqmem
		}
		if ts.lastDeltaLf == [4]int8{} {
			ts.lflvl = &f.lf.lvl
		} else if ts.lastDeltaLf != prevDeltaLf {
			ts.lflvl = &ts.lflvlmem
			calcLfValues(&ts.lflvlmem, hdr, &ts.lastDeltaLf)
		}
	}

	switch {
	case b.skipMode:
		b.intra = false
	case inter:
		if seg != nil && (seg.Ref >= 0 || seg.Globalmv) {
			b.intra = seg.Ref == 0
		} else {
			ictx := getIntraCtx(t.a, &t.l, by4, bx4, haveTop, haveLeft)
			b.intra = !ts.msac.BoolAdapt(ts.cdf.M.Intra[ictx][:])
		}
	case hdr.AllowIntrabc:
		b.intra = !ts.msac.BoolAdapt(ts.cdf.M.Intrabc[:])
	default:
		b.intra = true
	}

	lfOn := hdr.Loopfilter.LevelY[0] != 0 || hdr.Loopfilter.LevelY[1] != 0
	lossless := hdr.Segmentation.Lossless[b.segID]

	switch {
	case b.intra:
		if err := t.decodeIntra(b, bs, bDim, intraEdgeFlags, hasChroma, lossless, lfOn, segPred, w4, h4, cw4, ch4, cbw4, cbh4, bx4, by4, cbx4, cby4); err != nil {
			return err
		}
	case hdr.FrameType.IsKeyOrIntra():
		if err := t.decodeIntrabc(b, bs, intraEdgeFlags, hasChroma, segPred, ssHor, ssVer, cbw4, cbh4, bx4, by4, cbx4, cby4); err != nil {
			return err
		}
	default:
		if err := t.decodeInter(b, bs, seg, intraEdgeFlags, hasChroma, lfOn, lossless, segPred, haveTop, haveLeft, w4, h4, cbw4, cbh4, bx4, by4, cbx4, cby4); err != nil {
			return err
		}
	}

	if hdr.Segmentation.Enabled && hdr.Segmentation.UpdateMap {
		row := t.by*f.b4Stride + t.bx
		for range bh4 {
			fill(f.curSegmap[row:row+bw4], b.segID)
			row += f.b4Stride
		}
	}
	if !b.skip {
		mask := uint16((^uint32(0) >> (32 - bw4)) << (bx4 & 15))
		bxIdx := (bx4 & 16) >> 4
		for y := 0; y < bh4; y += 2 {
			nm := &t.lfMask.noskipMask[(by4>>1)+y/2]
			nm[bxIdx] |= mask
			if bw4 == 32 {
				nm[1] |= mask
			}
		}
	}
	return nil
}

func (t *taskContext[P]) setPalSzUV(i, off, n int, v uint8) { fill(t.palSzUV[i][off:off+n], v) }

func (t *taskContext[P]) decodeIntra(b *av1Block, bs levels.BlockSize, bDim *[4]uint8, intraEdgeFlags ipred.EdgeFlags,
	hasChroma, lossless, lfOn, segPred bool, w4, h4, cw4, ch4, cbw4, cbh4, bx4, by4, cbx4, cby4 int) error {
	ts := t.ts
	f := t.f
	hdr := f.frameHdr
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	inter := hdr.FrameType.IsInterOrSwitch()
	var ymodeCdf []uint16
	if inter {
		ymodeCdf = ts.cdf.M.YMode[ymodeSizeContext[bs]][:]
	} else {
		ymodeCdf = ts.cdf.Kfym[intraModeContext[t.a.mode[bx4]]][intraModeContext[t.l.mode[by4]]][:]
	}
	b.yMode = levels.IntraPredMode(ts.msac.SymbolAdapt(ymodeCdf, int(levels.NIntraPredModes)-1))
	if bDim[2]+bDim[3] >= 2 && b.yMode >= levels.VertPred && b.yMode <= levels.VertLeftPred {
		b.yAngle = int8(ts.msac.SymbolAdapt(ts.cdf.M.AngleDelta[b.yMode-levels.VertPred][:], 6) - 3)
	}
	if hasChroma {
		cflAllowed := cflAllowedMask&(1<<bs) != 0
		if lossless {
			cflAllowed = cbw4 == 1 && cbh4 == 1
		}
		ca := b2i(cflAllowed)
		b.uvMode = levels.IntraPredMode(ts.msac.SymbolAdapt(ts.cdf.M.UvMode[ca][b.yMode][:], int(levels.NUVIntraPredModes)-1-(1-ca)))
		if b.uvMode == levels.CflPred {
			sign := ts.msac.SymbolAdapt(ts.cdf.M.CflSign[:], 7) + 1
			signU := sign * 0x56 >> 8
			signV := sign - signU*3
			if signU != 0 {
				ctx := b2i(signU == 2)*3 + signV
				a := int8(ts.msac.SymbolAdapt(ts.cdf.M.CflAlpha[ctx][:], 15) + 1)
				if signU == 1 {
					a = -a
				}
				b.cflAlpha[0] = a
			}
			if signV != 0 {
				ctx := b2i(signV == 2)*3 + signU
				a := int8(ts.msac.SymbolAdapt(ts.cdf.M.CflAlpha[ctx][:], 15) + 1)
				if signV == 1 {
					a = -a
				}
				b.cflAlpha[1] = a
			}
		} else if bDim[2]+bDim[3] >= 2 && b.uvMode >= levels.VertPred && b.uvMode <= levels.VertLeftPred {
			b.uvAngle = int8(ts.msac.SymbolAdapt(ts.cdf.M.AngleDelta[b.uvMode-levels.VertPred][:], 6) - 3)
		}
	}

	if hdr.AllowScreenContentTools && max(bw4, bh4) <= 16 && bw4+bh4 >= 4 {
		szCtx := int(bDim[2]+bDim[3]) - 2
		if b.yMode == levels.DcPred {
			palCtx := b2i(t.a.palSz[bx4] > 0) + b2i(t.l.palSz[by4] > 0)
			if ts.msac.BoolAdapt(ts.cdf.M.PalY[szCtx][palCtx][:]) {
				t.readPalPlane(b, 0, szCtx, bx4, by4)
			}
		}
		if hasChroma && b.uvMode == levels.DcPred {
			palCtx := b2i(b.palSz[0] > 0)
			if ts.msac.BoolAdapt(ts.cdf.M.PalUv[palCtx][:]) {
				t.readPalUV(b, szCtx, bx4, by4)
			}
		}
	}

	if b.yMode == levels.DcPred && b.palSz[0] == 0 && max(bDim[2], bDim[3]) <= 3 && f.seqHdr.FilterIntra {
		if ts.msac.BoolAdapt(ts.cdf.M.UseFilterIntra[bs][:]) {
			b.yMode = levels.FilterPred
			b.yAngle = int8(ts.msac.SymbolAdapt(ts.cdf.M.FilterIntra[:], 4))
		}
	}

	if b.palSz[0] != 0 {
		t.readPalIndices(t.palIdxY[:], int(b.palSz[0]), 0, w4, h4, bw4, bh4)
	}
	if hasChroma && b.palSz[1] != 0 {
		t.readPalIndices(t.palIdxUV[:], int(b.palSz[1]), 1, cw4, ch4, cbw4, cbh4)
	}

	var tDim *levels.TxfmInfo
	if lossless {
		b.tx, b.uvtx = levels.Tx4x4, levels.Tx4x4
		tDim = &levels.TxfmDimensions[levels.Tx4x4]
	} else {
		b.tx = maxTxfmSizeForBs[bs][0]
		b.uvtx = maxTxfmSizeForBs[bs][f.cur.layout]
		tDim = &levels.TxfmDimensions[b.tx]
		if hdr.TxfmMode == levels.TxSwitchable && tDim.Max > 0 {
			tctx := getTxCtx(t.a, &t.l, tDim, by4, bx4)
			depth := ts.msac.SymbolAdapt(ts.cdf.M.Txsz[tDim.Max-1][tctx][:], min(int(tDim.Max), 2))
			for range depth {
				b.tx = tDim.Sub
				tDim = &levels.TxfmDimensions[b.tx]
			}
		}
	}

	t.reconBIntra(bs, intraEdgeFlags, b)

	if lfOn {
		lv := &ts.lflvl[b.segID]
		m := lfMaskArgs{
			levelCache: f.lf.level, b4Stride: f.b4Stride,
			level: [4]uint8{lv[0][0][0], lv[1][0][0], lv[2][0][0], lv[3][0][0]},
			bx:    t.bx, by: t.by, iw: f.w4, ih: f.h4, bs: bs, uvtx: b.uvtx, layout: f.cur.layout,
			ay: t.a.txLpfY[bx4:], ly: t.l.txLpfY[by4:],
		}
		if hasChroma {
			m.auv, m.luv = t.a.txLpfUV[cbx4:], t.l.txLpfUV[cby4:]
		}
		createLfMaskIntra(t.lfMask, &m, b.tx)
	}

	yModeNofilt := b.yMode
	if yModeNofilt == levels.FilterPred {
		yModeNofilt = levels.DcPred
	}
	inter = hdr.FrameType.IsInterOrSwitch()
	for i, edge, off := 0, t.a, bx4; i < 2; i, edge, off = i+1, &t.l, by4 {
		n := 1 << bDim[2+i]
		tLsz := int8(tDim.Lw)
		if i == 1 {
			tLsz = int8(tDim.Lh)
		}
		fill(edge.txIntra[off:off+n], tLsz)
		fill(edge.tx[off:off+n], tLsz)
		fill(edge.mode[off:off+n], uint8(yModeNofilt))
		fill(edge.palSz[off:off+n], b.palSz[0])
		fill(edge.segPred[off:off+n], b2u8(segPred))
		fill(edge.skipMode[off:off+n], 0)
		fill(edge.intra[off:off+n], 1)
		fill(edge.skip[off:off+n], b2u8(b.skip))
		uvPal := uint8(0)
		if hasChroma {
			uvPal = b.palSz[1]
		}
		t.setPalSzUV(i, off, n, uvPal)
		if inter {
			fill(edge.compType[off:off+n], levels.CompInterNone)
			fill(edge.ref[0][off:off+n], -1)
			fill(edge.ref[1][off:off+n], -1)
			fill(edge.filter[0][off:off+n], uint8(levels.NSwitchableFilters))
			fill(edge.filter[1][off:off+n], uint8(levels.NSwitchableFilters))
		}
	}
	if b.palSz[0] != 0 {
		t.copyPalBlockY(bx4, by4, bw4, bh4)
	}
	if hasChroma {
		fill(t.a.uvmode[cbx4:cbx4+cbw4], uint8(b.uvMode))
		fill(t.l.uvmode[cby4:cby4+cbh4], uint8(b.uvMode))
		if b.palSz[1] != 0 {
			t.copyPalBlockUV(bx4, by4, bw4, bh4)
		}
	}
	if inter || hdr.AllowIntrabc {
		t.splatIntraref(bs, bw4, bh4)
	}
	return nil
}

func (t *taskContext[P]) decodeIntrabc(b *av1Block, bs levels.BlockSize, intraEdgeFlags ipred.EdgeFlags, hasChroma, segPred bool,
	ssHor, ssVer, cbw4, cbh4, bx4, by4, cbx4, cby4 int) error {
	ts := t.ts
	f := t.f
	bDim := &levels.BlockDimensions[bs]
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	sb128 := b2i(f.seqHdr.SB128)
	var mvstack [8]refmvsCandidate
	t.rt.find(&mvstack, refmvsRefpair{0, -1}, bs, intraEdgeFlags, t.by, t.bx)
	switch {
	case mvstack[0].mv[0] != levels.Mv{}:
		b.mv[0] = mvstack[0].mv[0]
	case mvstack[1].mv[0] != levels.Mv{}:
		b.mv[0] = mvstack[1].mv[0]
	case t.by-(16<<sb128) < ts.tiling.rowStart:
		b.mv[0] = levels.Mv{Y: 0, X: int16(-(512 << sb128) - 2048)}
	default:
		b.mv[0] = levels.Mv{Y: int16(-(512 << sb128)), X: 0}
	}
	readMvResidual(ts, &b.mv[0], -1)

	borderLeft := ts.tiling.colStart * 4
	borderTop := ts.tiling.rowStart * 4
	if hasChroma {
		if bw4 < 2 && ssHor != 0 {
			borderLeft += 4
		}
		if bh4 < 2 && ssVer != 0 {
			borderTop += 4
		}
	}
	srcLeft := t.bx*4 + int(b.mv[0].X>>3)
	srcTop := t.by*4 + int(b.mv[0].Y>>3)
	srcRight := srcLeft + bw4*4
	srcBottom := srcTop + bh4*4
	borderRight := ((ts.tiling.colEnd + (bw4 - 1)) &^ (bw4 - 1)) * 4
	if srcLeft < borderLeft {
		srcRight += borderLeft - srcLeft
		srcLeft = borderLeft
	} else if srcRight > borderRight {
		srcLeft -= srcRight - borderRight
		srcRight = borderRight
	}
	if srcTop < borderTop {
		srcBottom += borderTop - srcTop
		srcTop = borderTop
	}
	sbx := (t.bx >> (4 + sb128)) << (6 + sb128)
	sby := (t.by >> (4 + sb128)) << (6 + sb128)
	sbSize := 1 << (6 + sb128)
	if srcBottom > sby && srcRight > sbx {
		if srcTop-borderTop >= srcBottom-sby {
			srcTop -= srcBottom - sby
			srcBottom = sby
		} else if srcLeft-borderLeft >= srcRight-sbx {
			srcLeft -= srcRight - sbx
			srcRight = sbx
		}
	}
	if srcBottom > sby+sbSize {
		srcTop -= srcBottom - (sby + sbSize)
		srcBottom = sby + sbSize
	}
	if srcBottom > sby && srcRight > sbx {
		return errIntrabcOverlap
	}
	b.mv[0].X = int16((srcLeft - t.bx*4) * 8)
	b.mv[0].Y = int16((srcTop - t.by*4) * 8)

	t.readVartxTree(b, bs, bx4, by4)
	if err := t.reconBInter(bs, b); err != nil {
		return err
	}
	t.splatIntrabcMv(bs, b, bw4, bh4)
	for i, edge, off := 0, t.a, bx4; i < 2; i, edge, off = i+1, &t.l, by4 {
		n := 1 << bDim[2+i]
		fill(edge.txIntra[off:off+n], int8(bDim[2+i]))
		fill(edge.mode[off:off+n], uint8(levels.DcPred))
		fill(edge.palSz[off:off+n], 0)
		t.setPalSzUV(i, off, n, 0)
		fill(edge.segPred[off:off+n], b2u8(segPred))
		fill(edge.skipMode[off:off+n], 0)
		fill(edge.intra[off:off+n], 0)
		fill(edge.skip[off:off+n], b2u8(b.skip))
	}
	if hasChroma {
		fill(t.a.uvmode[cbx4:cbx4+cbw4], uint8(levels.DcPred))
		fill(t.l.uvmode[cby4:cby4+cbh4], uint8(levels.DcPred))
	}
	return nil
}

func (t *taskContext[P]) drl(mvstack *[8]refmvsCandidate, first, nMvs int) levels.DRLProximity {
	ts := t.ts
	idx := levels.DRLProximity(first)
	if nMvs > first+1 {
		idx += levels.DRLProximity(b2i(ts.msac.BoolAdapt(ts.cdf.M.DrlBit[getDrlContext(mvstack, first)][:])))
		if int(idx) == first+1 && nMvs > first+2 {
			idx += levels.DRLProximity(b2i(ts.msac.BoolAdapt(ts.cdf.M.DrlBit[getDrlContext(mvstack, first+1)][:])))
		}
	}
	return idx
}

func (t *taskContext[P]) decodeInter(b *av1Block, bs levels.BlockSize, seg *levels.SegmentationData, intraEdgeFlags ipred.EdgeFlags,
	hasChroma, lfOn, lossless, segPred, haveTop, haveLeft bool, w4, h4, cbw4, cbh4, bx4, by4, cbx4, cby4 int) error {
	ts := t.ts
	f := t.f
	hdr := f.frameHdr
	seq := f.seqHdr
	bDim := &levels.BlockDimensions[bs]
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	a, l := t.a, &t.l
	var isComp, hasSubpelFilter bool

	switch {
	case b.skipMode:
		isComp = true
	case (seg == nil || (seg.Ref == -1 && !seg.Globalmv && !seg.Skip)) && hdr.SwitchableCompRefs && min(bw4, bh4) > 1:
		ctx := getCompCtx(a, l, by4, bx4, haveTop, haveLeft)
		isComp = ts.msac.BoolAdapt(ts.cdf.M.Comp[ctx][:])
	}

	var mvstack [8]refmvsCandidate
	switch {
	case b.skipMode:
		b.ref[0] = hdr.SkipModeRefs[0]
		b.ref[1] = hdr.SkipModeRefs[1]
		b.compType = levels.CompInterAvg
		b.interMode = uint8(levels.NearestMvNearestMv)
		b.drlIdx = levels.NearestDRL
		t.rt.find(&mvstack, refmvsRefpair{b.ref[0] + 1, b.ref[1] + 1}, bs, intraEdgeFlags, t.by, t.bx)
		b.mv[0] = mvstack[0].mv[0]
		b.mv[1] = mvstack[0].mv[1]
		fixMvPrecision(hdr, &b.mv[0])
		fixMvPrecision(hdr, &b.mv[1])
	case isComp:
		dirCtx := getCompDirCtx(a, l, by4, bx4, haveTop, haveLeft)
		if ts.msac.BoolAdapt(ts.cdf.M.CompDir[dirCtx][:]) {
			ctx1 := getFwdRefCtx(a, l, by4, bx4, haveTop, haveLeft)
			if ts.msac.BoolAdapt(ts.cdf.M.CompFwdRef[0][ctx1][:]) {
				ctx2 := getFwdRef2Ctx(a, l, by4, bx4, haveTop, haveLeft)
				b.ref[0] = 2 + int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.CompFwdRef[2][ctx2][:])))
			} else {
				ctx2 := getFwdRef1Ctx(a, l, by4, bx4, haveTop, haveLeft)
				b.ref[0] = int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.CompFwdRef[1][ctx2][:])))
			}
			ctx3 := getBwdRefCtx(a, l, by4, bx4, haveTop, haveLeft)
			if ts.msac.BoolAdapt(ts.cdf.M.CompBwdRef[0][ctx3][:]) {
				b.ref[1] = 6
			} else {
				ctx4 := getBwdRef1Ctx(a, l, by4, bx4, haveTop, haveLeft)
				b.ref[1] = 4 + int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.CompBwdRef[1][ctx4][:])))
			}
		} else {
			uctxP := getRefCtx(a, l, by4, bx4, haveTop, haveLeft)
			if ts.msac.BoolAdapt(ts.cdf.M.CompUniRef[0][uctxP][:]) {
				b.ref[0], b.ref[1] = 4, 6
			} else {
				uctxP1 := getUniP1Ctx(a, l, by4, bx4, haveTop, haveLeft)
				b.ref[0] = 0
				b.ref[1] = 1 + int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.CompUniRef[1][uctxP1][:])))
				if b.ref[1] == 2 {
					uctxP2 := getFwdRef2Ctx(a, l, by4, bx4, haveTop, haveLeft)
					b.ref[1] += int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.CompUniRef[2][uctxP2][:])))
				}
			}
		}
		nMvs, ctx := t.rt.find(&mvstack, refmvsRefpair{b.ref[0] + 1, b.ref[1] + 1}, bs, intraEdgeFlags, t.by, t.bx)
		b.interMode = uint8(ts.msac.SymbolAdapt(ts.cdf.M.CompInterMode[ctx][:], int(levels.NCompInterPredModes)-1))
		im := &compInterPredModes[b.interMode]
		b.drlIdx = levels.NearestDRL
		switch {
		case levels.CompInterPredMode(b.interMode) == levels.NewMvNewMv:
			b.drlIdx = t.drl(&mvstack, 0, nMvs)
		case im[0] == levels.NearMv || im[1] == levels.NearMv:
			b.drlIdx = t.drl(&mvstack, 1, nMvs)
		}
		hasSubpelFilter = min(bw4, bh4) == 1 || levels.CompInterPredMode(b.interMode) != levels.GlobalMvGlobalMv
		for idx := range 2 {
			switch im[idx] {
			case levels.NearMv, levels.NearestMv:
				b.mv[idx] = mvstack[b.drlIdx].mv[idx]
				fixMvPrecision(hdr, &b.mv[idx])
			case levels.GlobalMv:
				hasSubpelFilter = hasSubpelFilter || hdr.Gmv[b.ref[idx]].Type == levels.WMTypeTranslation
				b.mv[idx] = getGmv2d(&hdr.Gmv[b.ref[idx]], t.bx, t.by, bw4, bh4, hdr)
			case levels.NewMv:
				b.mv[idx] = mvstack[b.drlIdx].mv[idx]
				readMvResidual(ts, &b.mv[idx], b2i(hdr.Hp)-b2i(hdr.ForceIntegerMv))
			}
		}

		isSegwedge := false
		if seq.MaskedCompound {
			maskCtx := getMaskCompCtx(a, l, by4, bx4)
			isSegwedge = ts.msac.BoolAdapt(ts.cdf.M.MaskComp[maskCtx][:])
		}
		if !isSegwedge {
			if seq.JntComp {
				jntCtx := getJntCompCtx(seq.OrderHintNBits, f.cur.frameHdr.FrameOffset,
					f.refp[b.ref[0]].frameHdr.FrameOffset, f.refp[b.ref[1]].frameHdr.FrameOffset, a, l, by4, bx4)
				b.compType = levels.CompInterWeightedAvg + levels.CompInterType(b2i(ts.msac.BoolAdapt(ts.cdf.M.JntComp[jntCtx][:])))
			} else {
				b.compType = levels.CompInterAvg
			}
		} else {
			if wedgeAllowedMask&(1<<bs) != 0 {
				ctx := wedgeCtxLut[bs]
				b.compType = levels.CompInterWedge - levels.CompInterType(b2i(ts.msac.BoolAdapt(ts.cdf.M.WedgeComp[ctx][:])))
				if b.compType == levels.CompInterWedge {
					b.wedgeIdx = uint8(ts.msac.SymbolAdapt(ts.cdf.M.WedgeIdx[ctx][:], 15))
				}
			} else {
				b.compType = levels.CompInterSeg
			}
			b.maskSign = b2u8(ts.msac.BoolEqui())
		}
	default:
		b.compType = levels.CompInterNone
		switch {
		case seg != nil && seg.Ref > 0:
			b.ref[0] = seg.Ref - 1
		case seg != nil && (seg.Globalmv || seg.Skip):
			b.ref[0] = 0
		default:
			ctx1 := getRefCtx(a, l, by4, bx4, haveTop, haveLeft)
			if ts.msac.BoolAdapt(ts.cdf.M.Ref[0][ctx1][:]) {
				ctx2 := getBwdRefCtx(a, l, by4, bx4, haveTop, haveLeft)
				if ts.msac.BoolAdapt(ts.cdf.M.Ref[1][ctx2][:]) {
					b.ref[0] = 6
				} else {
					ctx3 := getBwdRef1Ctx(a, l, by4, bx4, haveTop, haveLeft)
					b.ref[0] = 4 + int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.Ref[5][ctx3][:])))
				}
			} else {
				ctx2 := getFwdRefCtx(a, l, by4, bx4, haveTop, haveLeft)
				if ts.msac.BoolAdapt(ts.cdf.M.Ref[2][ctx2][:]) {
					ctx3 := getFwdRef2Ctx(a, l, by4, bx4, haveTop, haveLeft)
					b.ref[0] = 2 + int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.Ref[4][ctx3][:])))
				} else {
					ctx3 := getFwdRef1Ctx(a, l, by4, bx4, haveTop, haveLeft)
					b.ref[0] = int8(b2i(ts.msac.BoolAdapt(ts.cdf.M.Ref[3][ctx3][:])))
				}
			}
		}
		b.ref[1] = -1

		nMvs, ctx := t.rt.find(&mvstack, refmvsRefpair{b.ref[0] + 1, -1}, bs, intraEdgeFlags, t.by, t.bx)
		segGlobal := seg != nil && (seg.Skip || seg.Globalmv)
		if segGlobal || ts.msac.BoolAdapt(ts.cdf.M.NewmvMode[ctx&7][:]) {
			if segGlobal || !ts.msac.BoolAdapt(ts.cdf.M.GlobalmvMode[(ctx>>3)&1][:]) {
				b.interMode = uint8(levels.GlobalMv)
				b.mv[0] = getGmv2d(&hdr.Gmv[b.ref[0]], t.bx, t.by, bw4, bh4, hdr)
				hasSubpelFilter = min(bw4, bh4) == 1 || hdr.Gmv[b.ref[0]].Type == levels.WMTypeTranslation
			} else {
				hasSubpelFilter = true
				if ts.msac.BoolAdapt(ts.cdf.M.RefmvMode[(ctx>>4)&15][:]) {
					b.interMode = uint8(levels.NearMv)
					b.drlIdx = levels.NearerDRL
					if nMvs > 2 {
						b.drlIdx += levels.DRLProximity(b2i(ts.msac.BoolAdapt(ts.cdf.M.DrlBit[getDrlContext(&mvstack, 1)][:])))
						if b.drlIdx == levels.NearDRL && nMvs > 3 {
							b.drlIdx += levels.DRLProximity(b2i(ts.msac.BoolAdapt(ts.cdf.M.DrlBit[getDrlContext(&mvstack, 2)][:])))
						}
					}
				} else {
					b.interMode = uint8(levels.NearestMv)
					b.drlIdx = levels.NearestDRL
				}
				b.mv[0] = mvstack[b.drlIdx].mv[0]
				if b.drlIdx < levels.NearDRL {
					fixMvPrecision(hdr, &b.mv[0])
				}
			}
		} else {
			hasSubpelFilter = true
			b.interMode = uint8(levels.NewMv)
			b.drlIdx = t.drl(&mvstack, 0, nMvs)
			if nMvs > 1 {
				b.mv[0] = mvstack[b.drlIdx].mv[0]
			} else {
				b.mv[0] = mvstack[0].mv[0]
				fixMvPrecision(hdr, &b.mv[0])
			}
			readMvResidual(ts, &b.mv[0], b2i(hdr.Hp)-b2i(hdr.ForceIntegerMv))
		}

		iiSzGrp := ymodeSizeContext[bs]
		if seq.InterIntra && interintraAllowedMask&(1<<bs) != 0 && ts.msac.BoolAdapt(ts.cdf.M.Interintra[iiSzGrp][:]) {
			b.interintraMode = levels.InterIntraPredMode(ts.msac.SymbolAdapt(ts.cdf.M.InterintraMode[iiSzGrp][:], int(levels.NInterIntraPredModes)-1))
			wedgeCtx := wedgeCtxLut[bs]
			b.interintraType = levels.InterIntraBlend + levels.InterIntraType(b2i(ts.msac.BoolAdapt(ts.cdf.M.InterintraWedge[wedgeCtx][:])))
			if b.interintraType == levels.InterIntraWedge {
				b.wedgeIdx = uint8(ts.msac.SymbolAdapt(ts.cdf.M.WedgeIdx[wedgeCtx][:], 15))
			}
		} else {
			b.interintraType = levels.InterIntraNone
		}

		if hdr.SwitchableMotionMode && b.interintraType == levels.InterIntraNone && min(bw4, bh4) >= 2 &&
			!(!hdr.ForceIntegerMv && levels.InterPredMode(b.interMode) == levels.GlobalMv && hdr.Gmv[b.ref[0]].Type > levels.WMTypeTranslation) &&
			((haveLeft && findOddZero(l.intra[by4+1:], h4>>1)) || (haveTop && findOddZero(a.intra[bx4+1:], w4>>1))) {
			var mask [2]uint64
			t.findMatchingRef(intraEdgeFlags, bw4, bh4, w4, h4, haveLeft, haveTop, b.ref[0], &mask)
			allowWarp := f.svc[b.ref[0]][0].scale == 0 && !hdr.ForceIntegerMv && hdr.WarpMotion && (mask[0]|mask[1]) != 0
			if allowWarp {
				b.motionMode = levels.MotionMode(ts.msac.SymbolAdapt(ts.cdf.M.MotionMode[bs][:], 2))
			} else {
				b.motionMode = levels.MotionMode(b2i(ts.msac.BoolAdapt(ts.cdf.M.Obmc[bs][:])))
			}
			if b.motionMode == levels.MMWarp {
				hasSubpelFilter = false
				t.deriveWarpmv(bw4, bh4, &mask, b.mv[0], &t.warpmv)
			}
		} else {
			b.motionMode = levels.MMTranslation
		}
	}

	var filter [2]levels.FilterMode
	switch {
	case hdr.SubpelFilterMode != levels.FilterSwitchable:
		filter[0], filter[1] = hdr.SubpelFilterMode, hdr.SubpelFilterMode
	case hasSubpelFilter:
		comp := b2i(b.compType != levels.CompInterNone)
		ctx1 := getFilterCtx(a, l, comp, 0, b.ref[0], by4, bx4)
		filter[0] = levels.FilterMode(ts.msac.SymbolAdapt(ts.cdf.M.Filter[0][ctx1][:], int(levels.NSwitchableFilters)-1))
		if seq.DualFilter {
			ctx2 := getFilterCtx(a, l, comp, 1, b.ref[0], by4, bx4)
			filter[1] = levels.FilterMode(ts.msac.SymbolAdapt(ts.cdf.M.Filter[1][ctx2][:], int(levels.NSwitchableFilters)-1))
		} else {
			filter[1] = filter[0]
		}
	default:
		filter[0], filter[1] = levels.Filter8TapRegular, levels.Filter8TapRegular
	}
	b.filter2d = filter2dOf[filter[1]][filter[0]]

	t.readVartxTree(b, bs, bx4, by4)
	if err := t.reconBInter(bs, b); err != nil {
		return err
	}

	if lfOn {
		isGlobalmv := b.interMode == uint8(levels.GlobalMv)
		if isComp {
			isGlobalmv = b.interMode == uint8(levels.GlobalMvGlobalMv)
		}
		lv := &ts.lflvl[b.segID]
		r, m := b.ref[0]+1, 1-b2i(isGlobalmv)
		txSplit := [2]uint16{uint16(b.txSplit0), b.txSplit1}
		ytx, uvtx := b.maxYtx, b.uvtx
		if lossless {
			ytx, uvtx = levels.Tx4x4, levels.Tx4x4
		}
		ma := lfMaskArgs{
			levelCache: f.lf.level, b4Stride: f.b4Stride,
			level: [4]uint8{lv[0][r][m], lv[1][r][m], lv[2][r][m], lv[3][r][m]},
			bx:    t.bx, by: t.by, iw: f.w4, ih: f.h4, bs: bs, uvtx: uvtx, layout: f.cur.layout,
			ay: a.txLpfY[bx4:], ly: l.txLpfY[by4:],
		}
		if hasChroma {
			ma.auv, ma.luv = a.txLpfUV[cbx4:], l.txLpfUV[cby4:]
		}
		createLfMaskInter(t.lfMask, &ma, b.skip, ytx, &txSplit)
	}

	if isComp {
		t.splatTworefMv(bs, b, bw4, bh4)
	} else {
		t.splatOnerefMv(bs, b, bw4, bh4)
	}
	for i, edge, off := 0, a, bx4; i < 2; i, edge, off = i+1, l, by4 {
		n := 1 << bDim[2+i]
		fill(edge.segPred[off:off+n], b2u8(segPred))
		fill(edge.skipMode[off:off+n], b2u8(b.skipMode))
		fill(edge.intra[off:off+n], 0)
		fill(edge.skip[off:off+n], b2u8(b.skip))
		fill(edge.palSz[off:off+n], 0)
		t.setPalSzUV(i, off, n, 0)
		fill(edge.txIntra[off:off+n], int8(bDim[2+i]))
		fill(edge.compType[off:off+n], b.compType)
		fill(edge.filter[0][off:off+n], uint8(filter[0]))
		fill(edge.filter[1][off:off+n], uint8(filter[1]))
		fill(edge.mode[off:off+n], b.interMode)
		fill(edge.ref[0][off:off+n], b.ref[0])
		fill(edge.ref[1][off:off+n], b.ref[1])
	}
	if hasChroma {
		fill(a.uvmode[cbx4:cbx4+cbw4], uint8(levels.DcPred))
		fill(l.uvmode[cby4:cby4+cbh4], uint8(levels.DcPred))
	}
	return nil
}

const errI422Partition = Error("4:2:2 block partitioned vertically below its chroma size")

// decodeSb is dav1d's decode_sb.
func (t *taskContext[P]) decodeSb(bl levels.BlockLevel, node edgeNode) error {
	f := t.f
	ts := t.ts
	hsz := 16 >> bl
	haveHSplit := f.bw > t.bx+hsz
	haveVSplit := f.bh > t.by+hsz
	if !haveHSplit && !haveVSplit {
		return t.decodeSb(bl+1, node.child(0))
	}
	bx8 := (t.bx & 31) >> 1
	by8 := (t.by & 31) >> 1
	ctx := getPartitionCtx(t.a, &t.l, bl, by8, bx8)
	pc := ts.cdf.M.Partition[bl][ctx][:]
	var bp levels.BlockPartition
	i422 := f.cur.layout == levels.PixelLayoutI422

	switch {
	case haveHSplit && haveVSplit:
		bp = levels.BlockPartition(ts.msac.SymbolAdapt(pc, partitionTypeCount[bl]))
		if i422 && (bp == levels.PartitionV || bp == levels.PartitionV4 || bp == levels.PartitionTLeftSplit || bp == levels.PartitionTRightSplit) {
			return errI422Partition
		}
		b := &blockSizes[bl][bp]
		var err error
		switch bp {
		case levels.PartitionNone:
			err = t.decodeB(bl, b[0], bp, node.o)
		case levels.PartitionH:
			if err = t.decodeB(bl, b[0], bp, node.h[0]); err == nil {
				t.by += hsz
				err = t.decodeB(bl, b[0], bp, node.h[1])
				t.by -= hsz
			}
		case levels.PartitionV:
			if err = t.decodeB(bl, b[0], bp, node.v[0]); err == nil {
				t.bx += hsz
				err = t.decodeB(bl, b[0], bp, node.v[1])
				t.bx -= hsz
			}
		case levels.PartitionSplit:
			if bl == levels.BL8x8 {
				err = t.splitBL8x8(bl, &node)
			} else {
				err = t.splitSb(bl, &node, hsz, true, true)
			}
		case levels.PartitionTTopSplit:
			err = t.decodeBs(bl, bp, []blockPos{{0, 0, b[0], ipred.EdgeAllTrAndBl}, {hsz, 0, b[0], node.v[1]}, {0, hsz, b[1], node.h[1]}})
		case levels.PartitionTBottomSplit:
			err = t.decodeBs(bl, bp, []blockPos{{0, 0, b[0], node.h[0]}, {0, hsz, b[1], node.v[0]}, {hsz, hsz, b[1], 0}})
		case levels.PartitionTLeftSplit:
			err = t.decodeBs(bl, bp, []blockPos{{0, 0, b[0], ipred.EdgeAllTrAndBl}, {0, hsz, b[0], node.h[1]}, {hsz, 0, b[1], node.v[1]}})
		case levels.PartitionTRightSplit:
			err = t.decodeBs(bl, bp, []blockPos{{0, 0, b[0], node.v[0]}, {hsz, 0, b[1], node.h[0]}, {hsz, hsz, b[1], 0}})
		case levels.PartitionH4:
			q := hsz >> 1
			err = t.decodeBs(bl, bp, []blockPos{{0, 0, b[0], node.h[0]}, {0, q, b[0], node.h4}, {0, 2 * q, b[0], ipred.EdgeAllLeftHasBottom}})
			if err == nil && t.by+3*q < f.bh {
				t.by += 3 * q
				err = t.decodeB(bl, b[0], bp, node.h[1])
				t.by -= 3 * q
			}
		case levels.PartitionV4:
			q := hsz >> 1
			err = t.decodeBs(bl, bp, []blockPos{{0, 0, b[0], node.v[0]}, {q, 0, b[0], node.v4}, {2 * q, 0, b[0], ipred.EdgeAllTopHasRight}})
			if err == nil && t.bx+3*q < f.bw {
				t.bx += 3 * q
				err = t.decodeB(bl, b[0], bp, node.v[1])
				t.bx -= 3 * q
			}
		default:
			return fmt.Errorf("partition %d at block level %d", bp, bl)
		}
		if err != nil {
			return err
		}
	case haveHSplit:
		isSplit := ts.msac.Bool(gatherTopPartitionProb(pc, bl))
		if isSplit {
			bp = levels.PartitionSplit
			if err := t.splitSb(bl, &node, hsz, true, false); err != nil {
				return err
			}
		} else {
			bp = levels.PartitionH
			if err := t.decodeB(bl, blockSizes[bl][levels.PartitionH][0], levels.PartitionH, node.h[0]); err != nil {
				return err
			}
		}
	default:
		isSplit := ts.msac.Bool(gatherLeftPartitionProb(pc, bl))
		if i422 && !isSplit {
			return errI422Partition
		}
		if isSplit {
			bp = levels.PartitionSplit
			if err := t.splitSb(bl, &node, hsz, false, true); err != nil {
				return err
			}
		} else {
			bp = levels.PartitionV
			if err := t.decodeB(bl, blockSizes[bl][levels.PartitionV][0], levels.PartitionV, node.v[0]); err != nil {
				return err
			}
		}
	}
	if bp != levels.PartitionSplit || bl == levels.BL8x8 {
		fill(t.a.partition[bx8:bx8+hsz], alPartCtx[0][bl][bp])
		fill(t.l.partition[by8:by8+hsz], alPartCtx[1][bl][bp])
	}
	return nil
}

type blockPos struct {
	dx, dy int
	bs     levels.BlockSize
	edge   ipred.EdgeFlags
}

func (t *taskContext[P]) decodeBs(bl levels.BlockLevel, bp levels.BlockPartition, blocks []blockPos) error {
	for _, p := range blocks {
		t.bx += p.dx
		t.by += p.dy
		err := t.decodeB(bl, p.bs, bp, p.edge)
		t.bx -= p.dx
		t.by -= p.dy
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *taskContext[P]) splitBL8x8(bl levels.BlockLevel, node *edgeNode) error {
	if err := t.decodeB(bl, levels.BS4x4, levels.PartitionSplit, ipred.EdgeAllTrAndBl); err != nil {
		return err
	}
	tlFilter := t.tl4x4Filter
	t.bx++
	if err := t.decodeB(bl, levels.BS4x4, levels.PartitionSplit, node.split[0]); err != nil {
		return err
	}
	t.bx--
	t.by++
	if err := t.decodeB(bl, levels.BS4x4, levels.PartitionSplit, node.split[1]); err != nil {
		return err
	}
	t.bx++
	t.tl4x4Filter = tlFilter
	if err := t.decodeB(bl, levels.BS4x4, levels.PartitionSplit, node.split[2]); err != nil {
		return err
	}
	t.bx--
	t.by--
	return nil
}

func (t *taskContext[P]) splitSb(bl levels.BlockLevel, node *edgeNode, hsz int, right, down bool) error {
	if err := t.decodeSb(bl+1, node.child(0)); err != nil {
		return err
	}
	if right {
		t.bx += hsz
		if err := t.decodeSb(bl+1, node.child(1)); err != nil {
			return err
		}
		t.bx -= hsz
	}
	if down {
		t.by += hsz
		if err := t.decodeSb(bl+1, node.child(2)); err != nil {
			return err
		}
		if right {
			t.bx += hsz
			if err := t.decodeSb(bl+1, node.child(3)); err != nil {
				return err
			}
			t.bx -= hsz
		}
		t.by -= hsz
	}
	return nil
}
