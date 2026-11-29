package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/ipred"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/wedge"
)

func smFlag(b *blockContext, idx int) int {
	if b.intra[idx] == 0 {
		return 0
	}
	switch levels.IntraPredMode(b.mode[idx]) {
	case levels.SmoothPred, levels.SmoothHPred, levels.SmoothVPred:
		return ipred.AngleSmoothEdgeFlag
	}
	return 0
}

func smUVFlag(b *blockContext, idx int) int {
	switch levels.IntraPredMode(b.uvmode[idx]) {
	case levels.SmoothPred, levels.SmoothHPred, levels.SmoothVPred:
		return ipred.AngleSmoothEdgeFlag
	}
	return 0
}

func (f *frameContext[P]) topSbEdge(pl, by int) []P {
	sby := by >> f.sbShift
	if sby == 0 {
		return nil
	}
	return f.ipredEdge[pl][f.sb128w*128*(sby-1):]
}

// reconBIntra is dav1d_recon_b_intra.
func (t *taskContext[P]) reconBIntra(bs levels.BlockSize, intraEdgeFlags ipred.EdgeFlags, b *av1Block) {
	ts := t.ts
	f := t.f
	dsp := f.dsp
	cur := f.cur
	bx4, by4 := t.bx&31, t.by&31
	layout := cur.layout
	ssVer := b2i(layout == levels.PixelLayoutI420)
	ssHor := b2i(layout != levels.PixelLayoutI444)
	cbx4, cby4 := bx4>>ssHor, by4>>ssVer
	bDim := &levels.BlockDimensions[bs]
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	w4, h4 := min(bw4, f.bw-t.bx), min(bh4, f.bh-t.by)
	cw4, ch4 := (w4+ssHor)>>ssHor, (h4+ssVer)>>ssVer
	hasChroma := layout != levels.PixelLayoutI400 && (bw4 > ssHor || t.bx&1 != 0) && (bh4 > ssVer || t.by&1 != 0)
	tDim := &levels.TxfmDimensions[b.tx]
	uvTDim := &levels.TxfmDimensions[b.uvtx]
	edge := t.edge[:]
	const edgeOff = 128
	cbw4, cbh4 := (bw4+ssHor)>>ssHor, (bh4+ssVer)>>ssVer
	intraEdgeFilterFlag := 0
	if f.seqHdr.IntraEdgeFilter {
		intraEdgeFilterFlag = ipred.AngleUseEdgeFilterFlag
	}
	bdMax := f.bitdepthMax
	ystride := cur.stride[0]
	ydata := cur.data[0]

	for initY := 0; initY < h4; initY += 16 {
		subH4 := min(h4, 16+initY)
		subCh4 := min(ch4, (initY+16)>>ssVer)
		for initX := 0; initX < w4; initX += 16 {
			if b.palSz[0] != 0 {
				off := 4 * (t.by*ystride + t.bx)
				dsp.ipred.PalPred(ydata[off:], ystride, t.pal[0][:], t.palIdxY[:], bw4*4, bh4*4)
			}
			intraFlags := smFlag(t.a, bx4) | smFlag(&t.l, by4) | intraEdgeFilterFlag
			var sbHasTr, sbHasBl bool
			switch {
			case initX+16 < w4:
				sbHasTr = true
			case initY != 0:
				sbHasTr = false
			default:
				sbHasTr = intraEdgeFlags&ipred.EdgeI444TopHasRight != 0
			}
			switch {
			case initX != 0:
				sbHasBl = false
			case initY+16 < h4:
				sbHasBl = true
			default:
				sbHasBl = intraEdgeFlags&ipred.EdgeI444LeftHasBottom != 0
			}
			subW4 := min(w4, initX+16)
			y := initY
			t.by += initY
			for ; y < subH4; y, t.by = y+int(tDim.H), t.by+int(tDim.H) {
				dstOff := 4 * (t.by*ystride + t.bx + initX)
				x := initX
				t.bx += initX
				for ; x < subW4; x, t.bx = x+int(tDim.W), t.bx+int(tDim.W) {
					if b.palSz[0] == 0 {
						angle := int(b.yAngle)
						var ef ipred.EdgeFlags
						if !((y > initY || !sbHasTr) && x+int(tDim.W) >= subW4) {
							ef |= ipred.EdgeI444TopHasRight
						}
						if !(x > initX || (!sbHasBl && y+int(tDim.H) >= subH4)) {
							ef |= ipred.EdgeI444LeftHasBottom
						}
						var topSb []P
						if t.by&(f.sbStep-1) == 0 {
							topSb = f.topSbEdge(0, t.by)
						}
						m := ipred.PrepareIntraEdge(t.bx, t.bx > ts.tiling.colStart, t.by, t.by > ts.tiling.rowStart,
							ts.tiling.colEnd, ts.tiling.rowEnd, ef, ydata, dstOff, ystride, topSb, b.yMode, &angle,
							int(tDim.W), int(tDim.H), f.seqHdr.IntraEdgeFilter, edge, edgeOff, bdMax)
						dsp.ipred.IntraPred[m](ydata[dstOff:], ystride, edge, edgeOff, int(tDim.W)*4, int(tDim.H)*4,
							angle|intraFlags, 4*f.bw-4*t.bx, 4*f.bh-4*t.by, bdMax)
					}
					if !b.skip {
						var txtp levels.TxfmType
						eob, cfCtx := t.decodeCoefs(t.a.lcoef[bx4+x:], t.l.lcoef[by4+y:], b.tx, bs, b, true, 0, t.cf[:], &txtp)
						fill(t.a.lcoef[bx4+x:bx4+x+min(int(tDim.W), f.bw-t.bx)], cfCtx)
						fill(t.l.lcoef[by4+y:by4+y+min(int(tDim.H), f.bh-t.by)], cfCtx)
						if eob >= 0 {
							dsp.itx.ItxfmAdd[b.tx][txtp](ydata[dstOff:], ystride, t.cf[:], eob, bdMax)
						}
					} else {
						fill(t.a.lcoef[bx4+x:bx4+x+int(tDim.W)], 0x40)
						fill(t.l.lcoef[by4+y:by4+y+int(tDim.H)], 0x40)
					}
					dstOff += 4 * int(tDim.W)
				}
				t.bx -= x
			}
			t.by -= y

			if !hasChroma {
				continue
			}
			stride := cur.stride[1]
			if b.uvMode == levels.CflPred {
				ac := t.ac[:]
				ySrc := 4*(t.bx&^ssHor) + 4*(t.by&^ssVer)*ystride
				uvOff := 4 * ((t.bx >> ssHor) + (t.by>>ssVer)*stride)
				furthestR := ((cw4 << ssHor) + int(tDim.W) - 1) &^ (int(tDim.W) - 1)
				furthestB := ((ch4 << ssVer) + int(tDim.H) - 1) &^ (int(tDim.H) - 1)
				dsp.ipred.CflAc[layout-1](ac, ydata[ySrc:], ystride, cbw4-(furthestR>>ssHor), cbh4-(furthestB>>ssVer), cbw4*4, cbh4*4)
				for pl := range 2 {
					if b.cflAlpha[pl] == 0 {
						continue
					}
					angle := 0
					var topSb []P
					if (t.by&^ssVer)&(f.sbStep-1) == 0 {
						topSb = f.topSbEdge(pl+1, t.by)
					}
					xpos, ypos := t.bx>>ssHor, t.by>>ssVer
					xstart, ystart := ts.tiling.colStart>>ssHor, ts.tiling.rowStart>>ssVer
					uvData := cur.data[1+pl]
					m := ipred.PrepareIntraEdge(xpos, xpos > xstart, ypos, ypos > ystart,
						ts.tiling.colEnd>>ssHor, ts.tiling.rowEnd>>ssVer, 0, uvData, uvOff, stride, topSb,
						levels.DcPred, &angle, int(uvTDim.W), int(uvTDim.H), false, edge, edgeOff, bdMax)
					dsp.ipred.CflPred[m](uvData[uvOff:], stride, edge, edgeOff, int(uvTDim.W)*4, int(uvTDim.H)*4,
						ac, int(b.cflAlpha[pl]), bdMax)
				}
			} else if b.palSz[1] != 0 {
				uvOff := 4 * ((t.bx >> ssHor) + (t.by>>ssVer)*stride)
				dsp.ipred.PalPred(cur.data[1][uvOff:], stride, t.pal[1][:], t.palIdxUV[:], cbw4*4, cbh4*4)
				dsp.ipred.PalPred(cur.data[2][uvOff:], stride, t.pal[2][:], t.palIdxUV[:], cbw4*4, cbh4*4)
			}

			smUVFl := smUVFlag(t.a, cbx4) | smUVFlag(&t.l, cby4)
			var uvSbHasTr, uvSbHasBl bool
			switch {
			case (initX+16)>>ssHor < cw4:
				uvSbHasTr = true
			case initY != 0:
				uvSbHasTr = false
			default:
				uvSbHasTr = intraEdgeFlags&(ipred.EdgeI420TopHasRight>>(layout-1)) != 0
			}
			switch {
			case initX != 0:
				uvSbHasBl = false
			case (initY+16)>>ssVer < ch4:
				uvSbHasBl = true
			default:
				uvSbHasBl = intraEdgeFlags&(ipred.EdgeI420LeftHasBottom>>(layout-1)) != 0
			}
			subCw4 := min(cw4, (initX+16)>>ssHor)
			for pl := range 2 {
				uvData := cur.data[1+pl]
				y := initY >> ssVer
				t.by += initY
				for ; y < subCh4; y, t.by = y+int(uvTDim.H), t.by+int(uvTDim.H)<<ssVer {
					dstOff := 4 * ((t.by>>ssVer)*stride + ((t.bx + initX) >> ssHor))
					x := initX >> ssHor
					t.bx += initX
					for ; x < subCw4; x, t.bx = x+int(uvTDim.W), t.bx+int(uvTDim.W)<<ssHor {
						if !((b.uvMode == levels.CflPred && b.cflAlpha[pl] != 0) || b.palSz[1] != 0) {
							angle := int(b.uvAngle)
							var ef ipred.EdgeFlags
							if !((y > initY>>ssVer || !uvSbHasTr) && x+int(uvTDim.W) >= subCw4) {
								ef |= ipred.EdgeI444TopHasRight
							}
							if !(x > initX>>ssHor || (!uvSbHasBl && y+int(uvTDim.H) >= subCh4)) {
								ef |= ipred.EdgeI444LeftHasBottom
							}
							var topSb []P
							if (t.by&^ssVer)&(f.sbStep-1) == 0 {
								topSb = f.topSbEdge(1+pl, t.by)
							}
							uvMode := b.uvMode
							if uvMode == levels.CflPred {
								uvMode = levels.DcPred
							}
							xpos, ypos := t.bx>>ssHor, t.by>>ssVer
							xstart, ystart := ts.tiling.colStart>>ssHor, ts.tiling.rowStart>>ssVer
							m := ipred.PrepareIntraEdge(xpos, xpos > xstart, ypos, ypos > ystart,
								ts.tiling.colEnd>>ssHor, ts.tiling.rowEnd>>ssVer, ef, uvData, dstOff, stride, topSb,
								uvMode, &angle, int(uvTDim.W), int(uvTDim.H), f.seqHdr.IntraEdgeFilter, edge, edgeOff, bdMax)
							angle |= intraEdgeFilterFlag
							dsp.ipred.IntraPred[m](uvData[dstOff:], stride, edge, edgeOff, int(uvTDim.W)*4, int(uvTDim.H)*4,
								angle|smUVFl, (4*f.bw+ssHor-4*(t.bx&^ssHor))>>ssHor, (4*f.bh+ssVer-4*(t.by&^ssVer))>>ssVer, bdMax)
						}
						if !b.skip {
							var txtp levels.TxfmType
							eob, cfCtx := t.decodeCoefs(t.a.ccoef[pl][cbx4+x:], t.l.ccoef[pl][cby4+y:], b.uvtx, bs, b, true, 1+pl, t.cf[:], &txtp)
							ctw := min(int(uvTDim.W), (f.bw-t.bx+ssHor)>>ssHor)
							cth := min(int(uvTDim.H), (f.bh-t.by+ssVer)>>ssVer)
							fill(t.a.ccoef[pl][cbx4+x:cbx4+x+ctw], cfCtx)
							fill(t.l.ccoef[pl][cby4+y:cby4+y+cth], cfCtx)
							if eob >= 0 {
								dsp.itx.ItxfmAdd[b.uvtx][txtp](uvData[dstOff:], stride, t.cf[:], eob, bdMax)
							}
						} else {
							fill(t.a.ccoef[pl][cbx4+x:cbx4+x+int(uvTDim.W)], 0x40)
							fill(t.l.ccoef[pl][cby4+y:cby4+y+int(uvTDim.H)], 0x40)
						}
						dstOff += int(uvTDim.W) * 4
					}
					t.bx -= x << ssHor
				}
				t.by -= y << ssVer
			}
		}
	}
}

// mcDst is mc()'s destination: pixels or the int16 intermediate.
type mcDst[P levels.Pixel] struct {
	px     []P
	tmp    []int16
	stride int
}

// mc is recon_tmpl.c's mc(): one block's motion compensated prediction from
// refp, unscaled or scaled.
func (t *taskContext[P]) mc(dst mcDst[P], bw4, bh4, bx, by, pl int, mv levels.Mv, refp *picture[P], refidx int, filter levels.Filter2d) {
	f := t.f
	m := &f.dsp.mc
	ssVer := b2i(pl != 0 && f.cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(pl != 0 && f.cur.layout != levels.PixelLayoutI444)
	hMul, vMul := 4>>ssHor, 4>>ssVer
	mvx, mvy := int(mv.X), int(mv.Y)
	mx := mvx & (15 >> (1 - ssHor))
	my := mvy & (15 >> (1 - ssVer))
	refStride := refp.stride[b2i(pl != 0)]
	refData := refp.data[pl]
	bdMax := f.bitdepthMax
	var ref []P
	var refOff int

	if refp.w == f.cur.w && refp.h == f.cur.h {
		dx := bx*hMul + mvx>>(3+ssHor)
		dy := by*vMul + mvy>>(3+ssVer)
		var w, h int
		if refp != f.cur {
			w = (f.cur.w + ssHor) >> ssHor
			h = (f.cur.h + ssVer) >> ssVer
		} else {
			w = f.bw * 4 >> ssHor
			h = f.bh * 4 >> ssVer
		}
		mxn, myn := b2i(mx != 0), b2i(my != 0)
		if dx < mxn*3 || dy < myn*3 || dx+bw4*hMul+mxn*4 > w || dy+bh4*vMul+myn*4 > h {
			m.EmuEdge(bw4*hMul+mxn*7, bh4*vMul+myn*7, w, h, dx-mxn*3, dy-myn*3, t.emuEdge[:], 192, refData, refStride)
			ref, refOff, refStride = t.emuEdge[:], 192*myn*3+mxn*3, 192
		} else {
			ref, refOff = refData, refStride*dy+dx
		}
		if dst.px != nil {
			m.MC[filter](dst.px, dst.stride, ref, refOff, refStride, bw4*hMul, bh4*vMul, mx<<(1-ssHor), my<<(1-ssVer), bdMax)
		} else {
			m.MCT[filter](dst.tmp, ref, refOff, refStride, bw4*hMul, bh4*vMul, mx<<(1-ssHor), my<<(1-ssVer), bdMax)
		}
		return
	}
	svc := &f.svc[refidx]
	origPosY := (by * vMul << 4) + mvy*(1<<(1-ssVer))
	origPosX := (bx * hMul << 4) + mvx*(1<<(1-ssHor))
	scaleMv := func(val, scale int) int {
		tmp := int64(val)*int64(scale) + int64(scale-0x4000)*8
		a := tmp
		if a < 0 {
			a = -a
		}
		v := int((a + 128) >> 8)
		if tmp < 0 {
			v = -v
		}
		return v + 32
	}
	posX := scaleMv(origPosX, svc[0].scale)
	posY := scaleMv(origPosY, svc[1].scale)
	left := posX >> 10
	top := posY >> 10
	right := ((posX + (bw4*hMul-1)*svc[0].step) >> 10) + 1
	bottom := ((posY + (bh4*vMul-1)*svc[1].step) >> 10) + 1
	w := (refp.w + ssHor) >> ssHor
	h := (refp.h + ssVer) >> ssVer
	if left < 3 || top < 3 || right+4 > w || bottom+4 > h {
		m.EmuEdge(right-left+7, bottom-top+7, w, h, left-3, top-3, t.emuEdge[:], 320, refData, refStride)
		ref, refOff, refStride = t.emuEdge[:], 320*3+3, 320
	} else {
		ref, refOff = refData, refStride*top+left
	}
	if dst.px != nil {
		m.MCScaled[filter](dst.px, dst.stride, ref, refOff, refStride, bw4*hMul, bh4*vMul, posX&0x3ff, posY&0x3ff, svc[0].step, svc[1].step, bdMax)
	} else {
		m.MCTScaled[filter](dst.tmp, ref, refOff, refStride, bw4*hMul, bh4*vMul, posX&0x3ff, posY&0x3ff, svc[0].step, svc[1].step, bdMax)
	}
}

func (t *taskContext[P]) obmc(dst []P, dstStride int, bDim *[4]uint8, pl, bx4, by4, w4, h4 int) {
	f := t.f
	rt := &t.rt
	r0 := (t.by & 31) + 5
	lap := t.lap[:]
	ssVer := b2i(pl != 0 && f.cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(pl != 0 && f.cur.layout != levels.PixelLayoutI444)
	hMul, vMul := 4>>ssHor, 4>>ssVer
	if t.by > t.ts.tiling.rowStart && (pl == 0 || int(bDim[0])*hMul+int(bDim[1])*vMul >= 16) {
		top := rt.row(r0 - 1)
		for i, x := 0, 0; x < w4 && i < min(int(bDim[2]), 4); {
			aR := &top[t.bx+x+1]
			aBDim := &levels.BlockDimensions[aR.bs]
			step4 := iclip(int(aBDim[0]), 2, 16)
			if aR.ref[0] > 0 {
				ow4 := min(step4, int(bDim[0]))
				oh4 := min(int(bDim[1]), 16) >> 1
				filt := filter2dOf[t.a.filter[1][bx4+x+1]][t.a.filter[0][bx4+x+1]]
				t.mc(mcDst[P]{px: lap, stride: ow4 * hMul}, ow4, (oh4*3+3)>>2, t.bx+x, t.by, pl, aR.mv[0],
					f.refp[aR.ref[0]-1], int(aR.ref[0]-1), filt)
				f.dsp.mc.BlendH(dst[x*hMul:], dstStride, lap, hMul*ow4, vMul*oh4)
				i++
			}
			x += step4
		}
	}
	if t.bx > t.ts.tiling.colStart {
		for i, y := 0, 0; y < h4 && i < min(int(bDim[3]), 4); {
			lR := &rt.row(r0 + y + 1)[t.bx-1]
			lBDim := &levels.BlockDimensions[lR.bs]
			step4 := iclip(int(lBDim[1]), 2, 16)
			if lR.ref[0] > 0 {
				ow4 := min(int(bDim[0]), 16) >> 1
				oh4 := min(step4, int(bDim[1]))
				filt := filter2dOf[t.l.filter[1][by4+y+1]][t.l.filter[0][by4+y+1]]
				t.mc(mcDst[P]{px: lap, stride: hMul * ow4}, ow4, oh4, t.bx, t.by+y, pl, lR.mv[0],
					f.refp[lR.ref[0]-1], int(lR.ref[0]-1), filt)
				f.dsp.mc.BlendV(dst[y*vMul*dstStride:], dstStride, lap, hMul*ow4, vMul*oh4)
				i++
			}
			y += step4
		}
	}
}

func (t *taskContext[P]) warpAffine(dst mcDst[P], bDim *[4]uint8, pl int, refp *picture[P], wmp *levels.WarpedMotionParams) {
	f := t.f
	m := &f.dsp.mc
	ssVer := b2i(pl != 0 && f.cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(pl != 0 && f.cur.layout != levels.PixelLayoutI444)
	hMul, vMul := 4>>ssHor, 4>>ssVer
	mat := &wmp.Matrix
	width := (refp.w + ssHor) >> ssHor
	height := (refp.h + ssVer) >> ssVer
	refData := refp.data[pl]
	bdMax := f.bitdepthMax
	dstOff := 0
	for y := 0; y < int(bDim[1])*vMul; y += 8 {
		srcY := t.by*4 + ((y + 4) << ssVer)
		mat3y := int64(mat[3])*int64(srcY) + int64(mat[0])
		mat5y := int64(mat[5])*int64(srcY) + int64(mat[1])
		for x := 0; x < int(bDim[0])*hMul; x += 8 {
			srcX := t.bx*4 + ((x + 4) << ssHor)
			mvx := (int64(mat[2])*int64(srcX) + mat3y) >> ssHor
			mvy := (int64(mat[4])*int64(srcX) + mat5y) >> ssVer
			dx := int(mvx>>16) - 4
			mx := ((int(int32(mvx)) & 0xffff) - int(wmp.Abcd[0])*4 - int(wmp.Abcd[1])*7) &^ 0x3f
			dy := int(mvy>>16) - 4
			my := ((int(int32(mvy)) & 0xffff) - int(wmp.Abcd[2])*4 - int(wmp.Abcd[3])*4) &^ 0x3f
			refStride := refp.stride[b2i(pl != 0)]
			var ref []P
			var refOff int
			if dx < 3 || dx+8+4 > width || dy < 3 || dy+8+4 > height {
				m.EmuEdge(15, 15, width, height, dx-3, dy-3, t.emuEdge[:], 32, refData, refStride)
				ref, refOff, refStride = t.emuEdge[:], 32*3+3, 32
			} else {
				ref, refOff = refData, refStride*dy+dx
			}
			if dst.tmp != nil {
				m.Warp8x8t(dst.tmp[dstOff+x:], dst.stride, ref, refOff, refStride, wmp.Abcd, mx, my, bdMax)
			} else {
				m.Warp8x8(dst.px[dstOff+x:], dst.stride, ref, refOff, refStride, wmp.Abcd, mx, my, bdMax)
			}
		}
		dstOff += 8 * dst.stride
	}
}

func (t *taskContext[P]) interintraPred(dst []P, dstOff, dstStride, pl, cbw4, cbh4 int, mask []uint8, b *av1Block) {
	f := t.f
	ts := t.ts
	ssVer := b2i(pl != 0 && f.cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(pl != 0 && f.cur.layout != levels.PixelLayoutI444)
	tmp := t.interintra[:]
	const tlOff = 32
	m := levels.IntraPredMode(b.interintraMode)
	if b.interintraMode == levels.IISmoothPred {
		m = levels.SmoothPred
	}
	angle := 0
	var topSb []P
	if t.by&(f.sbStep-1) == 0 {
		topSb = f.topSbEdge(pl, t.by)
	}
	x, y := t.bx>>ssHor, t.by>>ssVer
	m = ipred.PrepareIntraEdge(x, x > ts.tiling.colStart>>ssHor, y, y > ts.tiling.rowStart>>ssVer,
		ts.tiling.colEnd>>ssHor, ts.tiling.rowEnd>>ssVer, 0, dst, dstOff, dstStride, topSb, m, &angle,
		cbw4, cbh4, false, t.edge[:], tlOff, f.bitdepthMax)
	f.dsp.ipred.IntraPred[m](tmp, 4*cbw4, t.edge[:], tlOff, cbw4*4, cbh4*4, 0, 0, 0, f.bitdepthMax)
	f.dsp.mc.Blend(dst[dstOff:], dstStride, tmp, cbw4*4, cbh4*4, mask)
}

func (t *taskContext[P]) readCoefTree(bs levels.BlockSize, b *av1Block, ytx levels.TxfmSize, depth int, txSplit *[2]uint16,
	xOff, yOff int, dst []P, dstOff int) {
	f := t.f
	tDim := &levels.TxfmDimensions[ytx]
	txw, txh := int(tDim.W), int(tDim.H)
	if depth < 2 && txSplit[depth] != 0 && txSplit[depth]&(1<<(yOff*4+xOff)) != 0 {
		sub := tDim.Sub
		subDim := &levels.TxfmDimensions[sub]
		txsw, txsh := int(subDim.W), int(subDim.H)
		stride := f.cur.stride[0]
		t.readCoefTree(bs, b, sub, depth+1, txSplit, xOff*2, yOff*2, dst, dstOff)
		t.bx += txsw
		if txw >= txh && t.bx < f.bw {
			t.readCoefTree(bs, b, sub, depth+1, txSplit, xOff*2+1, yOff*2, dst, dstOff+4*txsw)
		}
		t.bx -= txsw
		t.by += txsh
		if txh >= txw && t.by < f.bh {
			dstOff += 4 * txsh * stride
			t.readCoefTree(bs, b, sub, depth+1, txSplit, xOff*2, yOff*2+1, dst, dstOff)
			t.bx += txsw
			if txw >= txh && t.bx < f.bw {
				t.readCoefTree(bs, b, sub, depth+1, txSplit, xOff*2+1, yOff*2+1, dst, dstOff+4*txsw)
			}
			t.bx -= txsw
		}
		t.by -= txsh
		return
	}
	bx4, by4 := t.bx&31, t.by&31
	var txtp levels.TxfmType
	eob, cfCtx := t.decodeCoefs(t.a.lcoef[bx4:], t.l.lcoef[by4:], ytx, bs, b, false, 0, t.cf[:], &txtp)
	fill(t.a.lcoef[bx4:bx4+min(txw, f.bw-t.bx)], cfCtx)
	fill(t.l.lcoef[by4:by4+min(txh, f.bh-t.by)], cfCtx)
	for y := range txh {
		fill(t.txtpMap[(by4+y)*32+bx4:(by4+y)*32+bx4+txw], txtp)
	}
	if eob >= 0 {
		f.dsp.itx.ItxfmAdd[ytx][txtp](dst[dstOff:], f.cur.stride[0], t.cf[:], eob, f.bitdepthMax)
	}
}

// reconBInter is dav1d_recon_b_inter.
func (t *taskContext[P]) reconBInter(bs levels.BlockSize, b *av1Block) error {
	f := t.f
	dsp := f.dsp
	hdr := f.frameHdr
	cur := f.cur
	bx4, by4 := t.bx&31, t.by&31
	layout := cur.layout
	ssVer := b2i(layout == levels.PixelLayoutI420)
	ssHor := b2i(layout != levels.PixelLayoutI444)
	cbx4, cby4 := bx4>>ssHor, by4>>ssVer
	bDim := &levels.BlockDimensions[bs]
	bw4, bh4 := int(bDim[0]), int(bDim[1])
	w4, h4 := min(bw4, f.bw-t.bx), min(bh4, f.bh-t.by)
	hasChroma := layout != levels.PixelLayoutI400 && (bw4 > ssHor || t.bx&1 != 0) && (bh4 > ssVer || t.by&1 != 0)
	chrLayout := levels.MaskLayoutOf(layout)
	cbh4, cbw4 := (bh4+ssVer)>>ssVer, (bw4+ssHor)>>ssHor
	ystride, uvstride := cur.stride[0], cur.stride[1]
	dstOff := 4 * (t.by*ystride + t.bx)
	uvdstoff := 4 * ((t.bx >> ssHor) + (t.by>>ssVer)*uvstride)
	ydata := cur.data[0]
	bdMax := f.bitdepthMax
	masks := wedge.Get()

	switch {
	case hdr.FrameType.IsKeyOrIntra():
		t.mc(mcDst[P]{px: ydata[dstOff:], stride: ystride}, bw4, bh4, t.bx, t.by, 0, b.mv[0], f.srCur, 0, levels.Filter2dBilinear)
		if hasChroma {
			for pl := 1; pl < 3; pl++ {
				t.mc(mcDst[P]{px: cur.data[pl][uvdstoff:], stride: uvstride}, bw4<<b2i(bw4 == ssHor), bh4<<b2i(bh4 == ssVer),
					t.bx&^ssHor, t.by&^ssVer, pl, b.mv[0], f.srCur, 0, levels.Filter2dBilinear)
			}
		}
	case b.compType == levels.CompInterNone:
		refp := f.refp[b.ref[0]]
		filter := b.filter2d
		warp := func(cw, ch int) bool {
			return min(cw, ch) > 1 && ((levels.InterPredMode(b.interMode) == levels.GlobalMv && f.gmvWarpAllowed[b.ref[0]]) ||
				(b.motionMode == levels.MMWarp && t.warpmv.Type > levels.WMTypeTranslation))
		}
		wmp := func() *levels.WarpedMotionParams {
			if b.motionMode == levels.MMWarp {
				return &t.warpmv
			}
			return &hdr.Gmv[b.ref[0]]
		}
		if warp(bw4, bh4) {
			t.warpAffine(mcDst[P]{px: ydata[dstOff:], stride: ystride}, bDim, 0, refp, wmp())
		} else {
			t.mc(mcDst[P]{px: ydata[dstOff:], stride: ystride}, bw4, bh4, t.bx, t.by, 0, b.mv[0], refp, int(b.ref[0]), filter)
			if b.motionMode == levels.MMObmc {
				t.obmc(ydata[dstOff:], ystride, bDim, 0, bx4, by4, w4, h4)
			}
		}
		if b.interintraType != levels.InterIntraNone {
			t.interintraPred(ydata, dstOff, ystride, 0, bw4, bh4, masks.IIMask(0, bs, b.interintraType, b.interintraMode, int(b.wedgeIdx)), b)
		}
		if hasChroma {
			isSub8x8 := bw4 == ssHor || bh4 == ssVer
			rt := &t.rt
			r0 := (t.by & 31) + 5
			if isSub8x8 {
				if bw4 == 1 {
					isSub8x8 = isSub8x8 && rt.row(r0)[t.bx-1].ref[0] > 0
				}
				if bh4 == ssVer {
					isSub8x8 = isSub8x8 && rt.row(r0 - 1)[t.bx].ref[0] > 0
				}
				if bw4 == 1 && bh4 == ssVer {
					isSub8x8 = isSub8x8 && rt.row(r0 - 1)[t.bx-1].ref[0] > 0
				}
			}
			if isSub8x8 {
				hOff, vOff := 0, 0
				if bw4 == 1 && bh4 == ssVer {
					rr := &rt.row(r0 - 1)[t.bx-1]
					for pl := range 2 {
						t.mc(mcDst[P]{px: cur.data[1+pl][uvdstoff:], stride: uvstride}, bw4, bh4, t.bx-1, t.by-1, 1+pl,
							rr.mv[0], f.refp[rr.ref[0]-1], int(rr.ref[0]-1), t.tl4x4Filter)
					}
					vOff = 2 * uvstride
					hOff = 2
				}
				if bw4 == 1 {
					leftFilter := filter2dOf[t.l.filter[1][by4]][t.l.filter[0][by4]]
					rr := &rt.row(r0)[t.bx-1]
					for pl := range 2 {
						t.mc(mcDst[P]{px: cur.data[1+pl][uvdstoff+vOff:], stride: uvstride}, bw4, bh4, t.bx-1, t.by, 1+pl,
							rr.mv[0], f.refp[rr.ref[0]-1], int(rr.ref[0]-1), leftFilter)
					}
					hOff = 2
				}
				if bh4 == ssVer {
					topFilter := filter2dOf[t.a.filter[1][bx4]][t.a.filter[0][bx4]]
					rr := &rt.row(r0 - 1)[t.bx]
					for pl := range 2 {
						t.mc(mcDst[P]{px: cur.data[1+pl][uvdstoff+hOff:], stride: uvstride}, bw4, bh4, t.bx, t.by-1, 1+pl,
							rr.mv[0], f.refp[rr.ref[0]-1], int(rr.ref[0]-1), topFilter)
					}
					vOff = 2 * uvstride
				}
				for pl := range 2 {
					t.mc(mcDst[P]{px: cur.data[1+pl][uvdstoff+hOff+vOff:], stride: uvstride}, bw4, bh4, t.bx, t.by, 1+pl,
						b.mv[0], refp, int(b.ref[0]), filter)
				}
			} else {
				if warp(cbw4, cbh4) {
					for pl := range 2 {
						t.warpAffine(mcDst[P]{px: cur.data[1+pl][uvdstoff:], stride: uvstride}, bDim, 1+pl, refp, wmp())
					}
				} else {
					for pl := range 2 {
						t.mc(mcDst[P]{px: cur.data[1+pl][uvdstoff:], stride: uvstride}, bw4<<b2i(bw4 == ssHor), bh4<<b2i(bh4 == ssVer),
							t.bx&^ssHor, t.by&^ssVer, 1+pl, b.mv[0], refp, int(b.ref[0]), filter)
						if b.motionMode == levels.MMObmc {
							t.obmc(cur.data[1+pl][uvdstoff:], uvstride, bDim, 1+pl, bx4, by4, w4, h4)
						}
					}
				}
				if b.interintraType != levels.InterIntraNone {
					iiMask := masks.IIMask(chrLayout, bs, b.interintraType, b.interintraMode, int(b.wedgeIdx))
					for pl := range 2 {
						t.interintraPred(cur.data[1+pl], uvdstoff, uvstride, 1+pl, cbw4, cbh4, iiMask, b)
					}
				}
			}
		}
		t.tl4x4Filter = filter
	default:
		filter := b.filter2d
		tmp := &t.compinter
		var jntWeight int
		segMask := t.segMask[:]
		var mask []uint8
		for i := range 2 {
			refp := f.refp[b.ref[i]]
			if levels.CompInterPredMode(b.interMode) == levels.GlobalMvGlobalMv && f.gmvWarpAllowed[b.ref[i]] {
				t.warpAffine(mcDst[P]{tmp: tmp[i][:], stride: bw4 * 4}, bDim, 0, refp, &hdr.Gmv[b.ref[i]])
			} else {
				t.mc(mcDst[P]{tmp: tmp[i][:]}, bw4, bh4, t.bx, t.by, 0, b.mv[i], refp, int(b.ref[i]), filter)
			}
		}
		ms := int(b.maskSign)
		switch b.compType {
		case levels.CompInterAvg:
			dsp.mc.Avg(ydata[dstOff:], ystride, tmp[0][:], tmp[1][:], bw4*4, bh4*4, bdMax)
		case levels.CompInterWeightedAvg:
			jntWeight = int(f.jntWeights[b.ref[0]][b.ref[1]])
			dsp.mc.WAvg(ydata[dstOff:], ystride, tmp[0][:], tmp[1][:], bw4*4, bh4*4, jntWeight, bdMax)
		case levels.CompInterSeg:
			dsp.mc.WMask[chrLayout](ydata[dstOff:], ystride, tmp[ms][:], tmp[1-ms][:], bw4*4, bh4*4, segMask, ms, bdMax)
			mask = segMask
		case levels.CompInterWedge:
			mask = masks.WedgeMask(0, bs, 0, int(b.wedgeIdx))
			dsp.mc.Mask(ydata[dstOff:], ystride, tmp[ms][:], tmp[1-ms][:], bw4*4, bh4*4, mask, bdMax)
			if hasChroma {
				mask = masks.WedgeMask(chrLayout, bs, ms, int(b.wedgeIdx))
			}
		}
		if hasChroma {
			for pl := range 2 {
				for i := range 2 {
					refp := f.refp[b.ref[i]]
					if levels.CompInterPredMode(b.interMode) == levels.GlobalMvGlobalMv && min(cbw4, cbh4) > 1 && f.gmvWarpAllowed[b.ref[i]] {
						t.warpAffine(mcDst[P]{tmp: tmp[i][:], stride: bw4 * 4 >> ssHor}, bDim, 1+pl, refp, &hdr.Gmv[b.ref[i]])
					} else {
						t.mc(mcDst[P]{tmp: tmp[i][:]}, bw4, bh4, t.bx, t.by, 1+pl, b.mv[i], refp, int(b.ref[i]), filter)
					}
				}
				uvdst := cur.data[1+pl][uvdstoff:]
				switch b.compType {
				case levels.CompInterAvg:
					dsp.mc.Avg(uvdst, uvstride, tmp[0][:], tmp[1][:], bw4*4>>ssHor, bh4*4>>ssVer, bdMax)
				case levels.CompInterWeightedAvg:
					dsp.mc.WAvg(uvdst, uvstride, tmp[0][:], tmp[1][:], bw4*4>>ssHor, bh4*4>>ssVer, jntWeight, bdMax)
				case levels.CompInterWedge, levels.CompInterSeg:
					dsp.mc.Mask(uvdst, uvstride, tmp[ms][:], tmp[1-ms][:], bw4*4>>ssHor, bh4*4>>ssVer, mask, bdMax)
				}
			}
		}
	}

	cw4, ch4 := (w4+ssHor)>>ssHor, (h4+ssVer)>>ssVer
	if b.skip {
		fill(t.a.lcoef[bx4:bx4+bw4], 0x40)
		fill(t.l.lcoef[by4:by4+bh4], 0x40)
		if hasChroma {
			fill(t.a.ccoef[0][cbx4:cbx4+cbw4], 0x40)
			fill(t.a.ccoef[1][cbx4:cbx4+cbw4], 0x40)
			fill(t.l.ccoef[0][cby4:cby4+cbh4], 0x40)
			fill(t.l.ccoef[1][cby4:cby4+cbh4], 0x40)
		}
		return nil
	}

	uvtx := &levels.TxfmDimensions[b.uvtx]
	ytx := &levels.TxfmDimensions[b.maxYtx]
	txSplit := [2]uint16{uint16(b.txSplit0), b.txSplit1}
	for initY := 0; initY < bh4; initY += 16 {
		for initX := 0; initX < bw4; initX += 16 {
			yOff := b2i(initY != 0)
			dstOff += ystride * 4 * initY
			y := initY
			t.by += initY
			for ; y < min(h4, initY+16); y, yOff = y+int(ytx.H), yOff+1 {
				x := initX
				xOff := b2i(initX != 0)
				t.bx += initX
				for ; x < min(w4, initX+16); x, xOff = x+int(ytx.W), xOff+1 {
					t.readCoefTree(bs, b, b.maxYtx, 0, &txSplit, xOff, yOff, ydata, dstOff+x*4)
					t.bx += int(ytx.W)
				}
				dstOff += ystride * 4 * int(ytx.H)
				t.bx -= x
				t.by += int(ytx.H)
			}
			dstOff -= ystride * 4 * y
			t.by -= y

			if !hasChroma {
				continue
			}
			for pl := range 2 {
				uvData := cur.data[1+pl]
				uvOff := uvdstoff + (uvstride * initY * 4 >> ssVer)
				y := initY >> ssVer
				t.by += initY
				for ; y < min(ch4, (initY+16)>>ssVer); y += int(uvtx.H) {
					x := initX >> ssHor
					t.bx += initX
					for ; x < min(cw4, (initX+16)>>ssHor); x += int(uvtx.W) {
						txtp := t.txtpMap[(by4+(y<<ssVer))*32+bx4+(x<<ssHor)]
						eob, cfCtx := t.decodeCoefs(t.a.ccoef[pl][cbx4+x:], t.l.ccoef[pl][cby4+y:], b.uvtx, bs, b, false, 1+pl, t.cf[:], &txtp)
						ctw := min(int(uvtx.W), (f.bw-t.bx+ssHor)>>ssHor)
						cth := min(int(uvtx.H), (f.bh-t.by+ssVer)>>ssVer)
						fill(t.a.ccoef[pl][cbx4+x:cbx4+x+ctw], cfCtx)
						fill(t.l.ccoef[pl][cby4+y:cby4+y+cth], cfCtx)
						if eob >= 0 {
							dsp.itx.ItxfmAdd[b.uvtx][txtp](uvData[uvOff+4*x:], uvstride, t.cf[:], eob, bdMax)
						}
						t.bx += int(uvtx.W) << ssHor
					}
					uvOff += uvstride * 4 * int(uvtx.H)
					t.bx -= x << ssHor
					t.by += int(uvtx.H) << ssVer
				}
				t.by -= y << ssVer
			}
		}
	}
	return nil
}

// backupIpredEdge is dav1d_backup_ipred_edge: the last pre-filter row of
// the superblock row, for the intra edges of the next one.
func (t *taskContext[P]) backupIpredEdge() {
	f := t.f
	ts := t.ts
	cur := f.cur
	sby := t.by >> f.sbShift
	sbyOff := f.sb128w * 128 * sby
	xOff := ts.tiling.colStart
	src := xOff*4 + ((t.by+f.sbStep)*4-1)*cur.stride[0]
	n := 4 * (ts.tiling.colEnd - xOff)
	copy(f.ipredEdge[0][sbyOff+xOff*4:sbyOff+xOff*4+n], cur.data[0][src:src+n])
	if cur.layout == levels.PixelLayoutI400 {
		return
	}
	ssVer := b2i(cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(cur.layout != levels.PixelLayoutI444)
	uvOff := (xOff * 4 >> ssHor) + (((t.by+f.sbStep)*4>>ssVer)-1)*cur.stride[1]
	n = 4 * (ts.tiling.colEnd - xOff) >> ssHor
	for pl := 1; pl <= 2; pl++ {
		d := sbyOff + (xOff * 4 >> ssHor)
		copy(f.ipredEdge[pl][d:d+n], cur.data[pl][uvOff:uvOff+n])
	}
}

func (t *taskContext[P]) copyPalBlockY(bx4, by4, bw4, bh4 int) {
	for x := range bw4 {
		t.alPal[0][bx4+x][0] = t.pal[0]
	}
	for y := range bh4 {
		t.alPal[1][by4+y][0] = t.pal[0]
	}
}

func (t *taskContext[P]) copyPalBlockUV(bx4, by4, bw4, bh4 int) {
	for pl := 1; pl <= 2; pl++ {
		for x := range bw4 {
			t.alPal[0][bx4+x][pl] = t.pal[pl]
		}
		for y := range bh4 {
			t.alPal[1][by4+y][pl] = t.pal[pl]
		}
	}
}

// readPalPlane is dav1d_read_pal_plane.
func (t *taskContext[P]) readPalPlane(b *av1Block, pl, szCtx, bx4, by4 int) {
	ts := t.ts
	f := t.f
	m := &ts.msac
	palSz := m.SymbolAdapt(ts.cdf.M.PalSz[pl][szCtx][:], 6) + 2
	b.palSz[pl] = uint8(palSz)
	var cache [16]P
	var usedCache [8]P
	var lCache, aCache int
	if pl != 0 {
		lCache = int(t.palSzUV[1][by4])
	} else {
		lCache = int(t.l.palSz[by4])
	}
	if by4&15 != 0 {
		if pl != 0 {
			aCache = int(t.palSzUV[0][bx4])
		} else {
			aCache = int(t.a.palSz[bx4])
		}
	}
	lp := t.alPal[1][by4][pl][:]
	ap := t.alPal[0][bx4][pl][:]
	li, ai, nCache := 0, 0, 0
	push := func(v P) {
		if nCache == 0 || cache[nCache-1] != v {
			cache[nCache] = v
			nCache++
		}
	}
	for lCache != 0 && aCache != 0 {
		if lp[li] < ap[ai] {
			push(lp[li])
			li++
			lCache--
		} else {
			if ap[ai] == lp[li] {
				li++
				lCache--
			}
			push(ap[ai])
			ai++
			aCache--
		}
	}
	for ; lCache > 0; lCache-- {
		push(lp[li])
		li++
	}
	for ; aCache > 0; aCache-- {
		push(ap[ai])
		ai++
	}

	i := 0
	for n := 0; n < nCache && i < palSz; n++ {
		if m.BoolEqui() {
			usedCache[i] = cache[n]
			i++
		}
	}
	nUsedCache := i
	pal := t.pal[pl][:]
	if i < palSz {
		bpc := f.cur.bpc
		prev := int(m.Bools(uint(bpc)))
		pal[i] = P(prev)
		i++
		if i < palSz {
			nbits := bpc - 3 + int(m.Bools(2))
			maxV := 1<<bpc - 1
			notPl := 1 - b2i(pl != 0)
			for i < palSz {
				delta := int(m.Bools(uint(nbits)))
				prev = min(prev+delta+notPl, maxV)
				pal[i] = P(prev)
				i++
				if prev+notPl >= maxV {
					for ; i < palSz; i++ {
						pal[i] = P(maxV)
					}
					break
				}
				nbits = min(nbits, 1+ulog2(uint32(maxV-prev-notPl)))
			}
		}
		n, mm := 0, nUsedCache
		for i = 0; i < palSz; i++ {
			if n < nUsedCache && (mm >= palSz || usedCache[n] <= pal[mm]) {
				pal[i] = usedCache[n]
				n++
			} else {
				pal[i] = pal[mm]
				mm++
			}
		}
	} else {
		copy(pal, usedCache[:nUsedCache])
	}
}

// readPalUV is dav1d_read_pal_uv.
func (t *taskContext[P]) readPalUV(b *av1Block, szCtx, bx4, by4 int) {
	t.readPalPlane(b, 1, szCtx, bx4, by4)
	m := &t.ts.msac
	pal := t.pal[2][:]
	bpc := t.f.cur.bpc
	if m.BoolEqui() {
		nbits := bpc - 4 + int(m.Bools(2))
		prev := int(m.Bools(uint(bpc)))
		pal[0] = P(prev)
		maxV := 1<<bpc - 1
		for i := 1; i < int(b.palSz[1]); i++ {
			delta := int(m.Bools(uint(nbits)))
			if delta != 0 && m.BoolEqui() {
				delta = -delta
			}
			prev = (prev + delta) & maxV
			pal[i] = P(prev)
		}
	} else {
		for i := range int(b.palSz[1]) {
			pal[i] = P(m.Bools(uint(bpc)))
		}
	}
}
