package decode

import (
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/cdf"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/loopfilter"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/looprestoration"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
)

// tileGroup is dav1d's Dav1dTileGroup: the data of tiles start..end.
type tileGroup struct {
	data       []byte
	start, end int
}

type lfState[P levels.Pixel] struct {
	level          []uint8
	mask           []av1Filter
	lrMask         []av1Restoration
	lvl            [8][4][8][2]uint8
	limLut         loopfilter.FilterLUT
	lastSharpness  int
	txLpfRightEdge [2][]uint8
	cdefLine       [2][3][]P
	lrLpfLine      [3][]P
	startOfTileRow []uint8
	restorePlanes  int
}

// frameContext is dav1d's Dav1dFrameContext: the state of the frame being
// decoded. Its buffers are kept from frame to frame and grown when needed.
type frameContext[P levels.Pixel] struct {
	seqHdr           *obu.SequenceHeader
	frameHdr         *obu.FrameHeader
	refp             [7]*picture[P]
	cur              *picture[P]
	srCur            *picture[P]
	mvs              *refBuf[refmvsTemporalBlock]
	refMvs           [7][]refmvsTemporalBlock
	curSegmap        []uint8
	prevSegmap       []uint8
	curSegmapBuf     *refBuf[uint8]
	refpoc           [7]uint8
	refrefpoc        [7][7]uint8
	gmvWarpAllowed   [7]bool
	inCdf            *cdf.Context
	outCdf           *cdf.Context
	svc              [7][2]scalableMotionParams
	resizeStep       [2]int
	resizeStart      [2]int
	ts               []tileState
	dsp              *dspContext[P]
	ipredEdge        [3][]P
	b4Stride         int
	w4, h4           int
	bw, bh           int
	sb128w, sb128h   int
	sbh              int
	sbShift          int
	sbStep           int
	srSb128w         int
	dq               [levels.MaxSegments][3][2]uint16
	qm               [levels.NRectTxSizes][3][]uint8
	a                []blockContext
	rf               refmvsFrame
	jntWeights       [7][7]uint8
	bitdepthMax      int
	lf               lfState[P]
	tiles            []tileGroup
	cdefLrBak        [2][3][8][2]P
	lrBorder         [2][128 + 8][4]P
	lfMaskScratch    [3]uint32
	lrParams         looprestoration.Params
	topPreCdefToggle int
	threads          int
	tileTasks        []*taskContext[P]
}

func grow[T any](s []T, n int) []T {
	if cap(s) >= n {
		return s[:n]
	}
	return make([]T, n)
}

var quantDistWeight = [3][2]uint8{{2, 3}, {2, 5}, {2, 7}}
var quantDistLookup = [4][2]uint8{{9, 7}, {11, 5}, {12, 4}, {13, 3}}

// frameInit is dav1d_decode_frame_init.
func (f *frameContext[P]) frameInit() {
	hdr := f.frameHdr
	f.lf.startOfTileRow = grow(f.lf.startOfTileRow, f.sbh)
	sby := 0
	for tileRow := 0; tileRow < hdr.Tiling.Rows; tileRow++ {
		f.lf.startOfTileRow[sby] = uint8(tileRow)
		sby++
		for sby < int(hdr.Tiling.RowStartSB[tileRow+1]) {
			f.lf.startOfTileRow[sby] = 0
			sby++
		}
	}
	nTs := hdr.Tiling.Cols * hdr.Tiling.Rows
	if len(f.ts) != nTs {
		f.ts = make([]tileState, nTs)
	}
	f.a = grow(f.a, f.sb128w*hdr.Tiling.Rows)

	yStride, uvStride := f.cur.stride[0], f.cur.stride[1]
	for i := range 2 {
		f.lf.cdefLine[i][0] = grow(f.lf.cdefLine[i][0], 2*linePad+2*yStride)
		f.lf.cdefLine[i][1] = grow(f.lf.cdefLine[i][1], 2*linePad+2*uvStride)
		f.lf.cdefLine[i][2] = grow(f.lf.cdefLine[i][2], 2*linePad+2*uvStride)
	}
	const numLines = 12
	srY, srUV := f.srCur.stride[0], f.srCur.stride[1]
	f.lf.lrLpfLine[0] = grow(f.lf.lrLpfLine[0], 2*linePad+srY*numLines)
	f.lf.lrLpfLine[1] = grow(f.lf.lrLpfLine[1], 2*linePad+srUV*numLines)
	f.lf.lrLpfLine[2] = grow(f.lf.lrLpfLine[2], 2*linePad+srUV*numLines)

	numSb128 := f.sb128w * f.sb128h
	f.lf.mask = grow(f.lf.mask, numSb128)
	f.lf.level = grow(f.lf.level, numSb128*32*32*4)
	f.srSb128w = (f.srCur.w + 127) >> 7
	f.lf.lrMask = grow(f.lf.lrMask, f.srSb128w*f.sb128h)
	r := &hdr.Restoration
	f.lf.restorePlanes = b2i(r.Type[0] != levels.RestorationNone) | b2i(r.Type[1] != levels.RestorationNone)<<1 |
		b2i(r.Type[2] != levels.RestorationNone)<<2
	if int(hdr.Loopfilter.Sharpness) != f.lf.lastSharpness {
		calcEih(&f.lf.limLut, int(hdr.Loopfilter.Sharpness))
		f.lf.lastSharpness = int(hdr.Loopfilter.Sharpness)
	}
	calcLfValues(&f.lf.lvl, hdr, &[4]int8{})
	clear(f.lf.mask)

	ipredEdgeSz := f.sbh * f.sb128w * 128
	for pl := range 3 {
		f.ipredEdge[pl] = grow(f.ipredEdge[pl], ipredEdgeSz)
	}
	reSz := f.sb128h * hdr.Tiling.Cols
	f.lf.txLpfRightEdge[0] = grow(f.lf.txLpfRightEdge[0], reSz*32)
	f.lf.txLpfRightEdge[1] = grow(f.lf.txLpfRightEdge[1], reSz*32)

	if hdr.FrameType.IsInterOrSwitch() || hdr.AllowIntrabc {
		var mvs []refmvsTemporalBlock
		if f.mvs != nil {
			mvs = f.mvs.data
		}
		f.rf.initFrame(f.seqHdr, hdr, &f.refpoc, mvs, &f.refrefpoc, &f.refMvs, 1)
	}

	initQuantTables(f.seqHdr, hdr, hdr.Quant.Yac, &f.dq)
	if hdr.Quant.Qm {
		for i := range levels.NRectTxSizes {
			f.qm[i][0] = qmTable(hdr.Quant.QmY, 0, levels.TxfmSize(i))
			f.qm[i][1] = qmTable(hdr.Quant.QmU, 1, levels.TxfmSize(i))
			f.qm[i][2] = qmTable(hdr.Quant.QmV, 1, levels.TxfmSize(i))
		}
	} else {
		f.qm = [levels.NRectTxSizes][3][]uint8{}
	}

	if hdr.SwitchableCompRefs {
		nb := f.seqHdr.OrderHintNBits
		poc := f.cur.frameHdr.FrameOffset
		for i := range 7 {
			ref0poc := f.refp[i].frameHdr.FrameOffset
			for j := i + 1; j < 7; j++ {
				ref1poc := f.refp[j].frameHdr.FrameOffset
				d1 := min(iabs(obu.PocDiff(nb, ref0poc, poc)), 31)
				d0 := min(iabs(obu.PocDiff(nb, ref1poc, poc)), 31)
				order := b2i(d0 <= d1)
				k := 0
				for ; k < 3; k++ {
					c0 := int(quantDistWeight[k][order])
					c1 := int(quantDistWeight[k][1-order])
					d0c0, d1c1 := d0*c0, d1*c1
					if (d0 > d1 && d0c0 < d1c1) || (d0 <= d1 && d0c0 > d1c1) {
						break
					}
				}
				f.jntWeights[i][j] = quantDistLookup[k][order]
			}
		}
	}
}

const errTileSize = Error("tile size past the end of its tile group")

// frameInitCdf is dav1d_decode_frame_init_cdf: it splits the tile groups
// into tiles and sets each tile's state up.
func (f *frameContext[P]) frameInitCdf() error {
	hdr := f.frameHdr
	if hdr.RefreshContext {
		*f.outCdf = *f.inCdf
	}
	tileRow, tileCol := 0, 0
	for _, tg := range f.tiles {
		data := tg.data
		for j := tg.start; j <= tg.end; j++ {
			var tileSz int
			if j == tg.end {
				tileSz = len(data)
			} else {
				if hdr.Tiling.NBytes > len(data) {
					return fmt.Errorf("tile %d: %w", j, errTileSize)
				}
				for k := range hdr.Tiling.NBytes {
					tileSz |= int(data[k]) << (k * 8)
				}
				data = data[hdr.Tiling.NBytes:]
				tileSz++
				if tileSz > len(data) {
					return fmt.Errorf("tile %d: %w", j, errTileSize)
				}
			}
			f.setupTile(&f.ts[j], data[:tileSz], tileRow, tileCol)
			tileCol++
			if tileCol == hdr.Tiling.Cols {
				tileCol = 0
				tileRow++
			}
			data = data[tileSz:]
		}
	}
	return nil
}

var ssSizeMul = [4][2]uint8{{4, 4}, {6, 5}, {8, 6}, {12, 8}}

func (f *frameContext[P]) setupTile(ts *tileState, data []byte, tileRow, tileCol int) {
	hdr := f.frameHdr
	colSbStart := int(hdr.Tiling.ColStartSB[tileCol])
	colSb128Start := colSbStart >> (1 - b2i(f.seqHdr.SB128))
	colSbEnd := int(hdr.Tiling.ColStartSB[tileCol+1])
	rowSbStart := int(hdr.Tiling.RowStartSB[tileRow])
	rowSbEnd := int(hdr.Tiling.RowStartSB[tileRow+1])
	sbShift := f.sbShift

	ts.cdf = *f.inCdf
	ts.lastQidx = hdr.Quant.Yac
	ts.lastDeltaLf = [4]int8{}
	ts.dq = &f.dq
	ts.lflvl = &f.lf.lvl
	ts.data = data
	ts.msac.Init(data, hdr.DisableCdfUpdate)
	ts.tiling = tiling{
		row: tileRow, col: tileCol,
		colStart: colSbStart << sbShift,
		colEnd:   min(colSbEnd<<sbShift, f.bw),
		rowStart: rowSbStart << sbShift,
		rowEnd:   min(rowSbEnd<<sbShift, f.bh),
	}

	var sbIdx, unitIdx int
	resized := hdr.Width[0] != hdr.Width[1]
	if resized {
		sbIdx = (ts.tiling.rowStart >> 5) * f.srSb128w
		unitIdx = (ts.tiling.rowStart & 16) >> 3
	} else {
		sbIdx = (ts.tiling.rowStart>>5)*f.sb128w + colSb128Start
		unitIdx = (ts.tiling.rowStart&16)>>3 + (ts.tiling.colStart&16)>>4
	}
	for p := range 3 {
		ts.lrRef[p] = nil
		if (f.lf.restorePlanes>>p)&1 == 0 {
			continue
		}
		if resized {
			ssHor := b2i(p != 0 && f.cur.layout != levels.PixelLayoutI444)
			d := hdr.SuperRes.WidthScaleDenominator
			unitSizeLog2 := hdr.Restoration.UnitSize[b2i(p != 0)]
			rnd := (8 << unitSizeLog2) - 1
			shift := unitSizeLog2 + 3
			x := ((4 * ts.tiling.colStart * d >> ssHor) + rnd) >> shift
			pxX := x << (unitSizeLog2 + ssHor)
			uIdx := unitIdx + ((pxX & 64) >> 6)
			sb128x := pxX >> 7
			if sb128x >= f.srSb128w {
				continue
			}
			ts.lrRef[p] = &f.lf.lrMask[sbIdx+sb128x].lr[p][uIdx]
		} else {
			ts.lrRef[p] = &f.lf.lrMask[sbIdx].lr[p][unitIdx]
		}
		r := ts.lrRef[p]
		r.filterV = [3]int8{3, -7, 15}
		r.filterH = [3]int8{3, -7, 15}
		r.sgrWeights = [2]int8{-32, 31}
	}
}

func resetContext(ctx *blockContext, keyframe bool) {
	fill(ctx.intra[:], b2u8(keyframe))
	fill(ctx.uvmode[:], uint8(levels.DcPred))
	if keyframe {
		fill(ctx.mode[:], uint8(levels.DcPred))
	}
	ctx.partition = [16]uint8{}
	ctx.skip = [32]uint8{}
	ctx.skipMode = [32]uint8{}
	fill(ctx.txLpfY[:], 2)
	fill(ctx.txLpfUV[:], 1)
	fill(ctx.txIntra[:], -1)
	fill(ctx.tx[:], int8(levels.Tx64x64))
	if !keyframe {
		fill(ctx.ref[0][:], -1)
		fill(ctx.ref[1][:], -1)
		ctx.compType = [32]levels.CompInterType{}
		fill(ctx.mode[:], uint8(levels.NearestMv))
	}
	fill(ctx.lcoef[:], 0x40)
	fill(ctx.ccoef[0][:], 0x40)
	fill(ctx.ccoef[1][:], 0x40)
	fill(ctx.filter[0][:], uint8(levels.NSwitchableFilters))
	fill(ctx.filter[1][:], uint8(levels.NSwitchableFilters))
	ctx.segPred = [32]uint8{}
	ctx.palSz = [32]uint8{}
}

func (t *taskContext[P]) readRestorationInfo(lr *av1RestorationUnit, p int, frameType levels.RestorationType) {
	ts := t.ts
	m := &ts.msac
	if frameType == levels.RestorationSwitchable {
		filter := m.SymbolAdapt(ts.cdf.M.RestoreSwitchable[:], 2)
		lr.typ = uint8(filter + b2i(filter != 0))
	} else {
		cdfv := ts.cdf.M.RestoreSgrproj[:]
		if frameType == levels.RestorationWiener {
			cdfv = ts.cdf.M.RestoreWiener[:]
		}
		if m.BoolAdapt(cdfv) {
			lr.typ = uint8(frameType)
		} else {
			lr.typ = uint8(levels.RestorationNone)
		}
	}
	ref := ts.lrRef[p]
	switch {
	case lr.typ == uint8(levels.RestorationWiener):
		if p != 0 {
			lr.filterV[0] = 0
		} else {
			lr.filterV[0] = int8(m.Subexp(int(ref.filterV[0])+5, 16, 1) - 5)
		}
		lr.filterV[1] = int8(m.Subexp(int(ref.filterV[1])+23, 32, 2) - 23)
		lr.filterV[2] = int8(m.Subexp(int(ref.filterV[2])+17, 64, 3) - 17)
		if p != 0 {
			lr.filterH[0] = 0
		} else {
			lr.filterH[0] = int8(m.Subexp(int(ref.filterH[0])+5, 16, 1) - 5)
		}
		lr.filterH[1] = int8(m.Subexp(int(ref.filterH[1])+23, 32, 2) - 23)
		lr.filterH[2] = int8(m.Subexp(int(ref.filterH[2])+17, 64, 3) - 17)
		lr.sgrWeights = ref.sgrWeights
		ts.lrRef[p] = lr
	case lr.typ == uint8(levels.RestorationSgrproj):
		idx := m.Bools(4)
		sp := &sgrParams[idx]
		lr.typ += uint8(idx)
		if sp[0] != 0 {
			lr.sgrWeights[0] = int8(m.Subexp(int(ref.sgrWeights[0])+96, 128, 4) - 96)
		} else {
			lr.sgrWeights[0] = 0
		}
		if sp[1] != 0 {
			lr.sgrWeights[1] = int8(m.Subexp(int(ref.sgrWeights[1])+32, 128, 4) - 32)
		} else {
			lr.sgrWeights[1] = 95
		}
		lr.filterV = ref.filterV
		lr.filterH = ref.filterH
		ts.lrRef[p] = lr
	}
}

const errOverread = Error("symbol decoder read past the end of the tile")

// decodeTileSbrow is dav1d_decode_tile_sbrow for single-pass decoding.
func (t *taskContext[P]) decodeTileSbrow() error {
	f := t.f
	hdr := f.frameHdr
	rootBl := levels.BL64x64
	if f.seqHdr.SB128 {
		rootBl = levels.BL128x128
	}
	ts := t.ts
	sbStep := f.sbStep
	tileRow, tileCol := ts.tiling.row, ts.tiling.col
	colSbStart := int(hdr.Tiling.ColStartSB[tileCol])
	colSb128Start := colSbStart >> (1 - b2i(f.seqHdr.SB128))

	if hdr.FrameType.IsInterOrSwitch() || hdr.AllowIntrabc {
		t.rt.tileSbrowInit(&f.rf, ts.tiling.colStart, ts.tiling.colEnd, ts.tiling.rowStart, ts.tiling.rowEnd,
			t.by>>f.sbShift, ts.tiling.row)
	}
	resetContext(&t.l, hdr.FrameType.IsKeyOrIntra())
	t.palSzUV[1] = [32]uint8{}
	sb128y := t.by >> 5
	aIdx := colSb128Start + tileRow*f.sb128w
	maskIdx := sb128y*f.sb128w + colSb128Start
	resized := hdr.Width[0] != hdr.Width[1]
	for t.bx = ts.tiling.colStart; t.bx < ts.tiling.colEnd; t.bx += sbStep {
		t.a = &f.a[aIdx]
		t.lfMask = &f.lf.mask[maskIdx]
		if rootBl == levels.BL128x128 {
			t.curSbCdefIdx = t.lfMask.cdefIdx[:]
			t.curSbCdefIdx[0], t.curSbCdefIdx[1], t.curSbCdefIdx[2], t.curSbCdefIdx[3] = -1, -1, -1, -1
		} else {
			t.curSbCdefIdx = t.lfMask.cdefIdx[(t.bx&16)>>4+(t.by&16)>>3:]
			t.curSbCdefIdx[0] = -1
		}
		for p := range 3 {
			if (f.lf.restorePlanes>>p)&1 == 0 {
				continue
			}
			ssVer := b2i(p != 0 && f.cur.layout == levels.PixelLayoutI420)
			ssHor := b2i(p != 0 && f.cur.layout != levels.PixelLayoutI444)
			unitSizeLog2 := hdr.Restoration.UnitSize[b2i(p != 0)]
			y := t.by * 4 >> ssVer
			h := (f.cur.h + ssVer) >> ssVer
			unitSize := 1 << unitSizeLog2
			mask := unitSize - 1
			if y&mask != 0 {
				continue
			}
			halfUnit := unitSize >> 1
			if y != 0 && y+halfUnit > h {
				continue
			}
			frameType := hdr.Restoration.Type[p]
			if resized {
				w := (f.srCur.w + ssHor) >> ssHor
				nUnits := max(1, (w+halfUnit)>>unitSizeLog2)
				d := hdr.SuperRes.WidthScaleDenominator
				rnd := unitSize*8 - 1
				shift := unitSizeLog2 + 3
				x0 := ((4 * t.bx * d >> ssHor) + rnd) >> shift
				x1 := ((4 * (t.bx + sbStep) * d >> ssHor) + rnd) >> shift
				for x := x0; x < min(x1, nUnits); x++ {
					pxX := x << (unitSizeLog2 + ssHor)
					sbIdx := (t.by>>5)*f.srSb128w + (pxX >> 7)
					unitIdx := (t.by&16)>>3 + (pxX&64)>>6
					t.readRestorationInfo(&f.lf.lrMask[sbIdx].lr[p][unitIdx], p, frameType)
				}
			} else {
				x := 4 * t.bx >> ssHor
				if x&mask != 0 {
					continue
				}
				w := (f.cur.w + ssHor) >> ssHor
				if x != 0 && x+halfUnit > w {
					continue
				}
				sbIdx := (t.by>>5)*f.srSb128w + (t.bx >> 5)
				unitIdx := (t.by&16)>>3 + (t.bx&16)>>4
				t.readRestorationInfo(&f.lf.lrMask[sbIdx].lr[p][unitIdx], p, frameType)
			}
		}
		if err := t.decodeSb(rootBl, rootEdgeNode(rootBl)); err != nil {
			return err
		}
		if t.bx&16 != 0 || f.seqHdr.SB128 {
			aIdx++
			maskIdx++
		}
	}

	t.backupIpredEdge()

	alignH := (f.bh + 31) &^ 31
	copy(f.lf.txLpfRightEdge[0][alignH*tileCol+t.by:alignH*tileCol+t.by+sbStep], t.l.txLpfY[t.by&16:])
	ssVer := b2i(f.cur.layout == levels.PixelLayoutI420)
	alignH >>= ssVer
	o := alignH*tileCol + (t.by >> ssVer)
	copy(f.lf.txLpfRightEdge[1][o:o+(sbStep>>ssVer)], t.l.txLpfUV[(t.by&16)>>ssVer:])

	if t.ts.msac.Overread() {
		return errOverread
	}
	return nil
}

// decodeFrameMain is dav1d_decode_frame_main: tiles and filters of every
// superblock row in turn. With more than one thread the filters of a row
// run on a goroutine of their own while the next rows decode: a row's
// filters touch only that row and the bottom of the one above, while
// decoding reads the pre-filter top edge from ipredEdge, never the pixels
// of the rows above.
func (t *taskContext[P]) decodeFrameMain() error {
	f := t.f
	hdr := f.frameHdr
	for n := range f.sb128w * hdr.Tiling.Rows {
		resetContext(&f.a[n], hdr.FrameType.IsKeyOrIntra())
	}
	var rows chan int
	var done chan struct{}
	if f.threads > 1 {
		rows = make(chan int, f.sbh)
		done = make(chan struct{})
		go func() {
			defer close(done)
			for sby := range rows {
				f.filterSbrow(sby)
			}
		}()
	}
	err := t.decodeRows(rows, f.tileTasks)
	if rows != nil {
		close(rows)
		<-done
	}
	return err
}

// tileWorker decodes the tile columns col, col+step, ... of each
// superblock row it is handed.
type tileWorker[P levels.Pixel] struct {
	t    *taskContext[P]
	jobs chan int
	errs chan error
}

func (t *taskContext[P]) decodeTileCols(by, first, step int) error {
	f := t.f
	hdr := f.frameHdr
	sby := by >> f.sbShift
	row := 0
	for row+1 < hdr.Tiling.Rows && int(hdr.Tiling.RowStartSB[row+1]) <= sby {
		row++
	}
	for tileCol := first; tileCol < hdr.Tiling.Cols; tileCol += step {
		t.by = by
		t.ts = &f.ts[row*hdr.Tiling.Cols+tileCol]
		if err := t.decodeTileSbrow(); err != nil {
			return fmt.Errorf("tile %d: %w", row*hdr.Tiling.Cols+tileCol, err)
		}
	}
	return nil
}

func (t *taskContext[P]) decodeRows(rows chan<- int, extra []*taskContext[P]) error {
	f := t.f
	hdr := f.frameHdr
	sb128 := b2i(f.seqHdr.SB128)
	step := 1 + len(extra)
	workers := make([]tileWorker[P], len(extra))
	for i, wt := range extra {
		w := &workers[i]
		w.t, w.jobs, w.errs = wt, make(chan int), make(chan error)
		go func() {
			for by := range w.jobs {
				w.errs <- w.t.decodeTileCols(by, i+1, step)
			}
		}()
	}
	defer func() {
		for i := range workers {
			close(workers[i].jobs)
		}
	}()
	for tileRow := 0; tileRow < hdr.Tiling.Rows; tileRow++ {
		sbhEnd := min(int(hdr.Tiling.RowStartSB[tileRow+1]), f.sbh)
		for sby := int(hdr.Tiling.RowStartSB[tileRow]); sby < sbhEnd; sby++ {
			by := sby << (4 + sb128)
			byEnd := (by + f.sbStep) >> 1
			if hdr.UseRefFrameMvs {
				f.rf.loadTmvs(tileRow, 0, f.bw>>1, by>>1, byEnd)
			}
			for i := range workers {
				workers[i].jobs <- by
			}
			err := t.decodeTileCols(by, 0, step)
			for i := range workers {
				if werr := <-workers[i].errs; err == nil {
					err = werr
				}
			}
			if err != nil {
				return err
			}
			t.by = by
			if hdr.FrameType.IsInterOrSwitch() {
				t.rt.saveTmvs(0, f.bw>>1, by>>1, byEnd)
			}
			if rows != nil {
				rows <- sby
			} else {
				f.filterSbrow(sby)
			}
		}
	}
	return nil
}
