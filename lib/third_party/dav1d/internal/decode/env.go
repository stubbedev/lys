package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
)

// blockContext is dav1d's BlockContext: the above or left edge state of
// the blocks decoded so far, per 4x4 unit.
type blockContext struct {
	mode      [32]uint8
	lcoef     [32]uint8
	ccoef     [2][32]uint8
	segPred   [32]uint8
	skip      [32]uint8
	skipMode  [32]uint8
	intra     [32]uint8
	compType  [32]levels.CompInterType
	ref       [2][32]int8
	filter    [2][32]uint8
	txIntra   [32]int8
	tx        [32]int8
	txLpfY    [32]uint8
	txLpfUV   [32]uint8
	partition [16]uint8
	uvmode    [32]uint8
	palSz     [32]uint8
}

func fill[T any](s []T, v T) {
	for i := range s {
		s[i] = v
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func b2u8(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func iclip(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func applySign(v, s int) int {
	if s < 0 {
		return -v
	}
	return v
}

func ulog2(v uint32) int {
	n := -1
	for v != 0 {
		v >>= 1
		n++
	}
	return n
}

func getIntraCtx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	if haveLeft {
		if haveTop {
			ctx := int(l.intra[yb4]) + int(a.intra[xb4])
			return ctx + b2i(ctx == 2)
		}
		return int(l.intra[yb4]) * 2
	}
	if haveTop {
		return int(a.intra[xb4]) * 2
	}
	return 0
}

func getTxCtx(a, l *blockContext, maxTx *levels.TxfmInfo, yb4, xb4 int) int {
	return b2i(int(l.txIntra[yb4]) >= int(maxTx.Lh)) + b2i(int(a.txIntra[xb4]) >= int(maxTx.Lw))
}

func getPartitionCtx(a, l *blockContext, bl levels.BlockLevel, yb8, xb8 int) int {
	return int((a.partition[xb8]>>(4-bl))&1) + int((l.partition[yb8]>>(4-bl))&1)<<1
}

func gatherLeftPartitionProb(in []uint16, bl levels.BlockLevel) uint32 {
	out := uint32(in[levels.PartitionH-1]) - uint32(in[levels.PartitionH])
	out += uint32(in[levels.PartitionSplit-1]) - uint32(in[levels.PartitionTLeftSplit])
	if bl != levels.BL128x128 {
		out += uint32(in[levels.PartitionH4-1]) - uint32(in[levels.PartitionH4])
	}
	return out
}

func gatherTopPartitionProb(in []uint16, bl levels.BlockLevel) uint32 {
	out := uint32(in[levels.PartitionV-1]) - uint32(in[levels.PartitionTTopSplit])
	out += uint32(in[levels.PartitionTLeftSplit-1])
	if bl != levels.BL128x128 {
		out += uint32(in[levels.PartitionV4-1]) - uint32(in[levels.PartitionTRightSplit])
	}
	return out
}

func getUVInterTxtp(uvtDim *levels.TxfmInfo, ytxtp levels.TxfmType) levels.TxfmType {
	if levels.TxfmSize(uvtDim.Max) == levels.Tx32x32 {
		if ytxtp == levels.Idtx {
			return levels.Idtx
		}
		return levels.DctDct
	}
	if levels.TxfmSize(uvtDim.Min) == levels.Tx16x16 &&
		(1<<ytxtp)&(1<<levels.HFlipadst|1<<levels.VFlipadst|1<<levels.HAdst|1<<levels.VAdst) != 0 {
		return levels.DctDct
	}
	return ytxtp
}

func getFilterCtx(a, l *blockContext, comp, dir int, ref int8, yb4, xb4 int) int {
	aFilter := int(levels.NSwitchableFilters)
	if a.ref[0][xb4] == ref || a.ref[1][xb4] == ref {
		aFilter = int(a.filter[dir][xb4])
	}
	lFilter := int(levels.NSwitchableFilters)
	if l.ref[0][yb4] == ref || l.ref[1][yb4] == ref {
		lFilter = int(l.filter[dir][yb4])
	}
	switch {
	case aFilter == lFilter:
		return comp*4 + aFilter
	case aFilter == int(levels.NSwitchableFilters):
		return comp*4 + lFilter
	case lFilter == int(levels.NSwitchableFilters):
		return comp*4 + aFilter
	default:
		return comp*4 + int(levels.NSwitchableFilters)
	}
}

func isBwdOrIntra(ref int8) int { return b2i(uint32(int32(ref)) >= 4) }

func getCompCtx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	switch {
	case haveTop && haveLeft:
		switch {
		case a.compType[xb4] != 0:
			if l.compType[yb4] != 0 {
				return 4
			}
			return 2 + isBwdOrIntra(l.ref[0][yb4])
		case l.compType[yb4] != 0:
			return 2 + isBwdOrIntra(a.ref[0][xb4])
		default:
			return b2i(l.ref[0][yb4] >= 4) ^ b2i(a.ref[0][xb4] >= 4)
		}
	case haveTop:
		if a.compType[xb4] != 0 {
			return 3
		}
		return b2i(a.ref[0][xb4] >= 4)
	case haveLeft:
		if l.compType[yb4] != 0 {
			return 3
		}
		return b2i(l.ref[0][yb4] >= 4)
	default:
		return 1
	}
}

func hasUniComp(e *blockContext, off int) bool { return (e.ref[0][off] < 4) == (e.ref[1][off] < 4) }

func getCompDirCtx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	if haveTop && haveLeft {
		aIntra, lIntra := a.intra[xb4] != 0, l.intra[yb4] != 0
		if aIntra && lIntra {
			return 2
		}
		if aIntra || lIntra {
			edge, off := a, xb4
			if aIntra {
				edge, off = l, yb4
			}
			if edge.compType[off] == levels.CompInterNone {
				return 2
			}
			return 1 + 2*b2i(hasUniComp(edge, off))
		}
		aComp := a.compType[xb4] != levels.CompInterNone
		lComp := l.compType[yb4] != levels.CompInterNone
		aRef0, lRef0 := a.ref[0][xb4], l.ref[0][yb4]
		switch {
		case !aComp && !lComp:
			return 1 + 2*b2i((aRef0 >= 4) == (lRef0 >= 4))
		case !aComp || !lComp:
			edge, off := l, yb4
			if aComp {
				edge, off = a, xb4
			}
			if !hasUniComp(edge, off) {
				return 1
			}
			return 3 + b2i((aRef0 >= 4) == (lRef0 >= 4))
		default:
			aUni, lUni := hasUniComp(a, xb4), hasUniComp(l, yb4)
			if !aUni && !lUni {
				return 0
			}
			if !aUni || !lUni {
				return 2
			}
			return 3 + b2i((aRef0 == 4) == (lRef0 == 4))
		}
	}
	if haveTop || haveLeft {
		edge, off := a, xb4
		if haveLeft {
			edge, off = l, yb4
		}
		if edge.intra[off] != 0 {
			return 2
		}
		if edge.compType[off] == levels.CompInterNone {
			return 2
		}
		return 4 * b2i(hasUniComp(edge, off))
	}
	return 2
}

func getJntCompCtx(orderHintNBits, poc, ref0poc, ref1poc int, a, l *blockContext, yb4, xb4 int) int {
	d0 := iabs(obu.PocDiff(orderHintNBits, ref0poc, poc))
	d1 := iabs(obu.PocDiff(orderHintNBits, poc, ref1poc))
	offset := b2i(d0 == d1)
	aCtx := b2i(a.compType[xb4] >= levels.CompInterAvg || a.ref[0][xb4] == 6)
	lCtx := b2i(l.compType[yb4] >= levels.CompInterAvg || l.ref[0][yb4] == 6)
	return 3*offset + aCtx + lCtx
}

func getMaskCompCtx(a, l *blockContext, yb4, xb4 int) int {
	ctxOf := func(e *blockContext, off int) int {
		switch {
		case e.compType[off] >= levels.CompInterSeg:
			return 1
		case e.ref[0][off] == 6:
			return 3
		default:
			return 0
		}
	}
	return min(ctxOf(a, xb4)+ctxOf(l, yb4), 5)
}

func refCtx3(cnt0, cnt1 int) int {
	switch {
	case cnt0 == cnt1:
		return 1
	case cnt0 < cnt1:
		return 0
	default:
		return 2
	}
}

// refCount is which references countRefs counts, and in which bins.
type refCount uint8

const (
	countFwdBwd refCount = iota
	countFwd
	countLast
	countLast3Gold
	countBwd
	countLast2Gold
)

func (k refCount) add(cnt *[4]int, r int8) {
	switch k {
	case countFwdBwd:
		cnt[b2i(r >= 4)]++
	case countFwd:
		if r < 4 {
			cnt[r]++
		}
	case countLast:
		if r < 2 {
			cnt[r]++
		}
	case countLast3Gold:
		if uint32(int32(r))^2 < 2 {
			cnt[r-2]++
		}
	case countBwd:
		if r >= 4 {
			cnt[r-4]++
		}
	case countLast2Gold:
		if uint32(int32(r)-1) < 3 {
			cnt[r-1]++
		}
	}
}

func countRefs(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool, k refCount) [4]int {
	var cnt [4]int
	if haveTop && a.intra[xb4] == 0 {
		k.add(&cnt, a.ref[0][xb4])
		if a.compType[xb4] != 0 {
			k.add(&cnt, a.ref[1][xb4])
		}
	}
	if haveLeft && l.intra[yb4] == 0 {
		k.add(&cnt, l.ref[0][yb4])
		if l.compType[yb4] != 0 {
			k.add(&cnt, l.ref[1][yb4])
		}
	}
	return cnt
}

func getRefCtx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countFwdBwd)
	return refCtx3(cnt[0], cnt[1])
}

func getFwdRefCtx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countFwd)
	return refCtx3(cnt[0]+cnt[1], cnt[2]+cnt[3])
}

func getFwdRef1Ctx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countLast)
	return refCtx3(cnt[0], cnt[1])
}

func getFwdRef2Ctx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countLast3Gold)
	return refCtx3(cnt[0], cnt[1])
}

func getBwdRefCtx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countBwd)
	return refCtx3(cnt[0]+cnt[1], cnt[2])
}

func getBwdRef1Ctx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countBwd)
	return refCtx3(cnt[0], cnt[1])
}

func getUniP1Ctx(a, l *blockContext, yb4, xb4 int, haveTop, haveLeft bool) int {
	cnt := countRefs(a, l, yb4, xb4, haveTop, haveLeft, countLast2Gold)
	return refCtx3(cnt[0], cnt[1]+cnt[2])
}

func getDrlContext(stack *[8]refmvsCandidate, refIdx int) int {
	if stack[refIdx].weight >= 640 {
		return b2i(stack[refIdx+1].weight < 640)
	}
	if stack[refIdx+1].weight < 640 {
		return 2
	}
	return 0
}

func getCurFrameSegid(by, bx int, haveTop, haveLeft bool, segmap []uint8, stride int) (segID uint8, segCtx int) {
	i := bx + by*stride
	if haveLeft && haveTop {
		l := segmap[i-1]
		a := segmap[i-stride]
		al := segmap[i-stride-1]
		switch {
		case l == a && al == l:
			segCtx = 2
		case l == a || al == l || a == al:
			segCtx = 1
		}
		if a == al {
			return a, segCtx
		}
		return l, segCtx
	}
	switch {
	case haveLeft:
		return segmap[i-1], 0
	case haveTop:
		return segmap[i-stride], 0
	default:
		return 0, 0
	}
}

func fixIntMvComp(v int16) int16 {
	x := int(v)
	return int16((x - (x >> 15) + 3) &^ 7)
}

func fixIntMvPrecision(mv *levels.Mv) {
	mv.X = fixIntMvComp(mv.X)
	mv.Y = fixIntMvComp(mv.Y)
}

func fixMvPrecision(hdr *obu.FrameHeader, mv *levels.Mv) {
	switch {
	case hdr.ForceIntegerMv:
		fixIntMvPrecision(mv)
	case !hdr.Hp:
		x, y := int(mv.X), int(mv.Y)
		mv.X = int16((x - (x >> 15)) &^ 1)
		mv.Y = int16((y - (y >> 15)) &^ 1)
	}
}

func getGmv2d(gmv *levels.WarpedMotionParams, bx4, by4, bw4, bh4 int, hdr *obu.FrameHeader) levels.Mv {
	switch gmv.Type {
	case levels.WMTypeTranslation:
		res := levels.Mv{Y: int16(gmv.Matrix[0] >> 13), X: int16(gmv.Matrix[1] >> 13)}
		if hdr.ForceIntegerMv {
			fixIntMvPrecision(&res)
		}
		return res
	case levels.WMTypeIdentity:
		return levels.Mv{}
	}
	x := bx4*4 + bw4*2 - 1
	y := by4*4 + bh4*2 - 1
	m := &gmv.Matrix
	xc := int32((m[2]-(1<<16))*int32(x) + m[3]*int32(y) + m[0])
	yc := int32((m[5]-(1<<16))*int32(y) + m[4]*int32(x) + m[1])
	nhp := b2i(!hdr.Hp)
	shift := 16 - (3 - nhp)
	round := (1 << shift) >> 1
	res := levels.Mv{
		Y: int16(applySign(((iabs(int(yc))+round)>>shift)<<nhp, int(yc))),
		X: int16(applySign(((iabs(int(xc))+round)>>shift)<<nhp, int(xc))),
	}
	if hdr.ForceIntegerMv {
		fixIntMvPrecision(&res)
	}
	return res
}
