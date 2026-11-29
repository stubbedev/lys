package decode

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/cdef"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/looprestoration"
)

const (
	lrRestoreY = 1 << iota
	lrRestoreU
	lrRestoreV
)

// linePad is the room left before and after the saved lines of CDEF and
// loop restoration, which the kernels read a few columns to the left of.
const linePad = 16

var sgrParams = [16][2]uint16{
	{140, 3236}, {112, 2158}, {93, 1618}, {80, 1438},
	{70, 1295}, {58, 1177}, {47, 1079}, {37, 996},
	{30, 925}, {25, 863}, {0, 2589}, {0, 1618},
	{0, 1177}, {0, 925}, {56, 0}, {22, 0},
}

// sbrowOffsets are dav1d's p[3]: the offsets of superblock row sby in each
// plane of pic.
func (f *frameContext[P]) sbrowOffsets(pic *picture[P], sby int) [3]int {
	y := sby * f.sbStep * 4
	ssVer := b2i(pic.layout == levels.PixelLayoutI420)
	off := [3]int{y * pic.stride[0]}
	if pic.layout != levels.PixelLayoutI400 {
		off[1] = y * pic.stride[1] >> ssVer
		off[2] = off[1]
	}
	return off
}

func (f *frameContext[P]) backupLpf(dst []P, dstOff, dstStride int, src []P, srcOff, srcStride int,
	ssVer, sb128, row, rowH, srcW, h, ssHor int) {
	dstW := srcW
	if f.frameHdr.SuperRes.Enabled {
		dstW = (f.frameHdr.Width[1] + ssHor) >> ssHor
	}
	stripeH := (64 - 8*b2i(row == 0)) >> ssVer
	srcOff += (stripeH - 2) * srcStride
	if row != 0 {
		top := 4 << sb128
		for i := range 4 {
			copy(dst[dstOff+i*dstStride:dstOff+i*dstStride+dstW], dst[dstOff+(top+i)*dstStride:])
		}
	}
	dstOff += 4 * dstStride
	if f.frameHdr.Width[0] != f.frameHdr.Width[1] {
		for row+stripeH <= rowH {
			nLines := 4 - b2i(row+stripeH+1 == h)
			f.dsp.mc.Resize(dst[dstOff:], dstStride, src[srcOff:], srcStride, dstW, nLines, srcW,
				f.resizeStep[ssHor], f.resizeStart[ssHor], f.bitdepthMax)
			row += stripeH
			stripeH = 64 >> ssVer
			srcOff += stripeH * srcStride
			dstOff += nLines * dstStride
			if nLines == 3 {
				copy(dst[dstOff:dstOff+dstW], dst[dstOff-dstStride:])
				dstOff += dstStride
			}
		}
		return
	}
	for row+stripeH <= rowH {
		nLines := 4 - b2i(row+stripeH+1 == h)
		for i := range 4 {
			if i == nLines {
				copy(dst[dstOff:dstOff+srcW], dst[dstOff-dstStride:])
			} else {
				copy(dst[dstOff:dstOff+srcW], src[srcOff:srcOff+srcW])
			}
			dstOff += dstStride
			srcOff += srcStride
		}
		row += stripeH
		stripeH = 64 >> ssVer
		srcOff += (stripeH - 4) * srcStride
	}
}

// copyLpf is dav1d_copy_lpf: it keeps the deblocked rows loop restoration
// needs around each stripe.
func (f *frameContext[P]) copyLpf(p [3]int, sby int) {
	cur, sr := f.cur, f.srCur
	resize := f.frameHdr.Width[0] != f.frameHdr.Width[1]
	offset := 8 * b2i(sby != 0)
	sb128 := b2i(f.seqHdr.SB128)
	rp := f.lf.restorePlanes
	if f.seqHdr.Cdef || rp&lrRestoreY != 0 {
		h := cur.h
		w := f.bw << 2
		rowH := min((sby+1)<<(6+sb128), h-1)
		yStripe := (sby << (6 + sb128)) - offset
		if rp&lrRestoreY != 0 || !resize {
			f.backupLpf(f.lf.lrLpfLine[0], linePad, sr.stride[0], cur.data[0], p[0]-offset*cur.stride[0], cur.stride[0],
				0, sb128, yStripe, rowH, w, h, 0)
		}
	}
	if (f.seqHdr.Cdef || rp&(lrRestoreU|lrRestoreV) != 0) && cur.layout != levels.PixelLayoutI400 {
		ssVer := b2i(sr.layout == levels.PixelLayoutI420)
		ssHor := b2i(sr.layout != levels.PixelLayoutI444)
		h := (cur.h + ssVer) >> ssVer
		w := f.bw << (2 - ssHor)
		rowH := min((sby+1)<<((6-ssVer)+sb128), h-1)
		offsetUV := offset >> ssVer
		yStripe := (sby << ((6 - ssVer) + sb128)) - offsetUV
		for pl := 1; pl <= 2; pl++ {
			if f.seqHdr.Cdef || rp&(1<<pl) != 0 {
				if rp&(1<<pl) != 0 || !resize {
					f.backupLpf(f.lf.lrLpfLine[pl], linePad, sr.stride[1], cur.data[pl], p[pl]-offsetUV*cur.stride[1], cur.stride[1],
						ssVer, sb128, yStripe, rowH, w, h, ssHor)
				}
			}
		}
	}
}

func (f *frameContext[P]) lfSb(fn int, dir int, dst []P, dstOff, stride int, mask *[3]uint32, lvlOff, w int) {
	f.dsp.lf.LoopFilterSb[fn][dir](dst, dstOff, stride, mask, f.lf.level, lvlOff, f.b4Stride, &f.lf.limLut, w, f.bitdepthMax)
}

// loopfilterSbrowCols is dav1d_loopfilter_sbrow_cols.
func (f *frameContext[P]) loopfilterSbrowCols(p [3]int, lflvl []av1Filter, sby, startOfTileRow int) {
	cur := f.cur
	isSb64 := 1 - b2i(f.seqHdr.SB128)
	starty4 := (sby & isSb64) << 4
	sbsz := 32 >> isSb64
	sbl2 := 5 - isSb64
	halign := (f.bh + 31) &^ 31
	ssVer := b2i(cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(cur.layout != levels.PixelLayoutI444)
	vmask, hmask := 16>>ssVer, 16>>ssHor
	vmax, hmax := uint32(1)<<vmask, uint32(1)<<hmask
	endy4 := starty4 + min(f.h4-sby*sbsz, sbsz)
	uvEndy4 := (endy4 + ssVer) >> ssVer

	lpfY := sby << sbl2
	lpfUV := sby << (sbl2 - ssVer)
	for tileCol := 1; ; tileCol++ {
		x := int(f.frameHdr.Tiling.ColStartSB[tileCol])
		if x<<sbl2 >= f.bw {
			break
		}
		bx4 := 0
		if x&isSb64 != 0 {
			bx4 = 16
		}
		cbx4 := bx4 >> ssHor
		x >>= isSb64
		yHmask := &lflvl[x].filterY[0][bx4]
		for y, mask := starty4, uint32(1)<<starty4; y < endy4; y, mask = y+1, mask<<1 {
			sidx, smask := sideMask(mask)
			idx := 2*b2i(yHmask[2][sidx]&smask != 0) + b2i(yHmask[1][sidx]&smask != 0)
			yHmask[2][sidx] &^= smask
			yHmask[1][sidx] &^= smask
			yHmask[0][sidx] &^= smask
			yHmask[min(idx, int(f.lf.txLpfRightEdge[0][lpfY+y-starty4]))][sidx] |= smask
		}
		if cur.layout != levels.PixelLayoutI400 {
			uvHmask := &lflvl[x].filterUV[0][cbx4]
			for y, uvMask := starty4>>ssVer, uint32(1)<<(starty4>>ssVer); y < uvEndy4; y, uvMask = y+1, uvMask<<1 {
				sidx := b2i(uvMask >= vmax)
				smask := uint16(uvMask >> (sidx << (4 - ssVer)))
				idx := b2i(uvHmask[1][sidx]&smask != 0)
				uvHmask[1][sidx] &^= smask
				uvHmask[0][sidx] &^= smask
				uvHmask[min(idx, int(f.lf.txLpfRightEdge[1][lpfUV+y-(starty4>>ssVer)]))][sidx] |= smask
			}
		}
		lpfY += halign
		lpfUV += halign >> ssVer
	}

	if startOfTileRow != 0 {
		for x := range f.sb128w {
			a := &f.a[f.sb128w*(startOfTileRow-1)+x]
			yVmask := &lflvl[x].filterY[1][starty4]
			w := min(32, f.w4-(x<<5))
			for i, mask := 0, uint32(1); i < w; i, mask = i+1, mask<<1 {
				sidx, smask := sideMask(mask)
				idx := 2*b2i(yVmask[2][sidx]&smask != 0) + b2i(yVmask[1][sidx]&smask != 0)
				yVmask[2][sidx] &^= smask
				yVmask[1][sidx] &^= smask
				yVmask[0][sidx] &^= smask
				yVmask[min(idx, int(a.txLpfY[i]))][sidx] |= smask
			}
			if cur.layout != levels.PixelLayoutI400 {
				cw := (w + ssHor) >> ssHor
				uvVmask := &lflvl[x].filterUV[1][starty4>>ssVer]
				for i, uvMask := 0, uint32(1); i < cw; i, uvMask = i+1, uvMask<<1 {
					sidx := b2i(uvMask >= hmax)
					smask := uint16(uvMask >> (sidx << (4 - ssHor)))
					idx := b2i(uvVmask[1][sidx]&smask != 0)
					uvVmask[1][sidx] &^= smask
					uvVmask[0][sidx] &^= smask
					uvVmask[min(idx, int(a.txLpfUV[i]))][sidx] |= smask
				}
			}
		}
	}

	levelOff := f.b4Stride * sby * sbsz
	ptr := p[0]
	for x := range f.sb128w {
		mask := &lflvl[x].filterY[0]
		w := min(32, f.w4-x*32)
		for xx := range w {
			if x == 0 && xx == 0 {
				continue
			}
			hm := &f.lfMaskScratch
			*hm = [3]uint32{}
			if starty4 == 0 {
				for k := range 3 {
					hm[k] = uint32(mask[xx][k][0])
					if endy4 > 16 {
						hm[k] |= uint32(mask[xx][k][1]) << 16
					}
				}
			} else {
				for k := range 3 {
					hm[k] = uint32(mask[xx][k][1])
				}
			}
			f.lfSb(0, 0, cur.data[0], ptr+xx*4, cur.stride[0], hm, (levelOff+x*32+xx)*4, endy4-starty4)
		}
		ptr += 128
	}

	if f.frameHdr.Loopfilter.LevelU == 0 && f.frameHdr.Loopfilter.LevelV == 0 {
		return
	}
	levelOff = f.b4Stride * (sby * sbsz >> ssVer)
	uvOff := 0
	for x := range f.sb128w {
		mask := &lflvl[x].filterUV[0]
		w := (min(32, f.w4-x*32) + ssHor) >> ssHor
		for xx := range w {
			if x == 0 && xx == 0 {
				continue
			}
			hm := &f.lfMaskScratch
			*hm = [3]uint32{}
			if starty4 == 0 {
				for k := range 2 {
					hm[k] = uint32(mask[xx][k][0])
					if uvEndy4 > 16>>ssVer {
						hm[k] |= uint32(mask[xx][k][1]) << (16 >> ssVer)
					}
				}
			} else {
				for k := range 2 {
					hm[k] = uint32(mask[xx][k][1])
				}
			}
			lv := (levelOff + x*(32>>ssHor) + xx) * 4
			f.lfSb(1, 0, cur.data[1], p[1]+uvOff+xx*4, cur.stride[1], hm, lv+2, uvEndy4-(starty4>>ssVer))
			f.lfSb(1, 0, cur.data[2], p[2]+uvOff+xx*4, cur.stride[1], hm, lv+3, uvEndy4-(starty4>>ssVer))
		}
		uvOff += 128 >> ssHor
	}
}

// loopfilterSbrowRows is dav1d_loopfilter_sbrow_rows.
func (f *frameContext[P]) loopfilterSbrowRows(p [3]int, lflvl []av1Filter, sby int) {
	cur := f.cur
	haveTop := sby > 0
	isSb64 := 1 - b2i(f.seqHdr.SB128)
	starty4 := (sby & isSb64) << 4
	sbsz := 32 >> isSb64
	ssVer := b2i(cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(cur.layout != levels.PixelLayoutI444)
	endy4 := starty4 + min(f.h4-sby*sbsz, sbsz)
	uvEndy4 := (endy4 + ssVer) >> ssVer
	ls := cur.stride[0]

	levelOff := f.b4Stride * sby * sbsz
	for x := range f.sb128w {
		mask := &lflvl[x].filterY[1]
		w := min(32, f.w4-x*32)
		dst := p[0] + x*128
		lv := levelOff + x*32
		for y := starty4; y < endy4; y, dst, lv = y+1, dst+4*ls, lv+f.b4Stride {
			if !haveTop && y == 0 {
				continue
			}
			vm := &f.lfMaskScratch
			*vm = [3]uint32{
				uint32(mask[y][0][0]) | uint32(mask[y][0][1])<<16,
				uint32(mask[y][1][0]) | uint32(mask[y][1][1])<<16,
				uint32(mask[y][2][0]) | uint32(mask[y][2][1])<<16,
			}
			f.lfSb(0, 1, cur.data[0], dst, ls, vm, lv*4+1, w)
		}
	}

	if f.frameHdr.Loopfilter.LevelU == 0 && f.frameHdr.Loopfilter.LevelV == 0 {
		return
	}
	levelOff = f.b4Stride * (sby * sbsz >> ssVer)
	uls := cur.stride[1]
	for x := range f.sb128w {
		mask := &lflvl[x].filterUV[1]
		w := (min(32, f.w4-x*32) + ssHor) >> ssHor
		offL := x * (128 >> ssHor)
		lv := levelOff + x*(32>>ssHor)
		for y := starty4 >> ssVer; y < uvEndy4; y, offL, lv = y+1, offL+4*uls, lv+f.b4Stride {
			if !haveTop && y == 0 {
				continue
			}
			vm := &f.lfMaskScratch
			*vm = [3]uint32{
				uint32(mask[y][0][0]) | uint32(mask[y][0][1])<<(16>>ssHor),
				uint32(mask[y][1][0]) | uint32(mask[y][1][1])<<(16>>ssHor),
			}
			f.lfSb(1, 1, cur.data[1], p[1]+offL, uls, vm, lv*4+2, w)
			f.lfSb(1, 1, cur.data[2], p[2]+offL, uls, vm, lv*4+3, w)
		}
	}
}

func (f *frameContext[P]) lfMaskRow(sby int) []av1Filter {
	shift := 1 - b2i(f.seqHdr.SB128)
	return f.lf.mask[(sby>>shift)*f.sb128w:]
}

func (f *frameContext[P]) filterSbrowDeblockCols(sby int) {
	if f.frameHdr.Loopfilter.LevelY[0] == 0 && f.frameHdr.Loopfilter.LevelY[1] == 0 {
		return
	}
	f.loopfilterSbrowCols(f.sbrowOffsets(f.cur, sby), f.lfMaskRow(sby), sby, int(f.lf.startOfTileRow[sby]))
}

func (f *frameContext[P]) filterSbrowDeblockRows(sby int) {
	p := f.sbrowOffsets(f.cur, sby)
	if f.frameHdr.Loopfilter.LevelY[0] != 0 || f.frameHdr.Loopfilter.LevelY[1] != 0 {
		f.loopfilterSbrowRows(p, f.lfMaskRow(sby), sby)
	}
	if f.seqHdr.Cdef || f.lf.restorePlanes != 0 {
		f.copyLpf(p, sby)
	}
}

func adjustStrength(strength int, v uint32) int {
	if v == 0 {
		return 0
	}
	i := 0
	if v>>6 != 0 {
		i = min(bits.Len32(v>>6)-1, 12)
	}
	return (strength*(4+i) + 8) >> 4
}

var uvDirs = [2][8]uint8{{0, 1, 2, 3, 4, 5, 6, 7}, {7, 0, 2, 4, 5, 6, 6, 6}}

func backup2x8[P levels.Pixel](dst *[3][8][2]P, cur *picture[P], src [3]int, xOff, flag int) {
	if flag&1 != 0 {
		o := src[0] + xOff - 2
		for y := range 8 {
			dst[0][y] = [2]P{cur.data[0][o], cur.data[0][o+1]}
			o += cur.stride[0]
		}
	}
	if cur.layout == levels.PixelLayoutI400 || flag&2 == 0 {
		return
	}
	ssVer := b2i(cur.layout == levels.PixelLayoutI420)
	ssHor := b2i(cur.layout != levels.PixelLayoutI444)
	xOff >>= ssHor
	o := xOff - 2
	for y := range 8 >> ssVer {
		dst[1][y] = [2]P{cur.data[1][src[1]+o], cur.data[1][src[1]+o+1]}
		dst[2][y] = [2]P{cur.data[2][src[2]+o], cur.data[2][src[2]+o+1]}
		o += cur.stride[1]
	}
}

// cdefBrow is dav1d_cdef_brow for single-threaded decoding.
func (f *frameContext[P]) cdefBrow(p [3]int, lflvl []av1Filter, byStart, byEnd int) {
	cur := f.cur
	bitdepthMin8 := cur.bpc - 8
	edges := cdef.HaveBottom
	if byStart > 0 {
		edges |= cdef.HaveTop
	}
	ptrs := p
	const sbsz = 16
	sb64w := f.sb128w << 1
	damping := f.frameHdr.Cdef.Damping + bitdepthMin8
	layout := cur.layout
	uvIdx := int(levels.PixelLayoutI444 - layout)
	ssVer := b2i(layout == levels.PixelLayoutI420)
	ssHor := b2i(layout != levels.PixelLayoutI444)
	uvDir := &uvDirs[b2i(layout == levels.PixelLayoutI422)]
	yStride, uvStride := cur.stride[0], cur.stride[1]
	lrBak := &f.cdefLrBak
	bdMax := f.bitdepthMax

	bit := 0
	for by := byStart; by < byEnd; by, edges = by+2, edges|cdef.HaveTop {
		tf := f.topPreCdefToggle
		byIdx := (by & 30) >> 1
		if by+2 >= f.bh {
			edges &^= cdef.HaveBottom
		}
		if edges&cdef.HaveBottom != 0 {
			bak := &f.lf.cdefLine[1-tf]
			copy(bak[0][linePad:linePad+2*yStride], cur.data[0][ptrs[0]+6*yStride:])
			if layout != levels.PixelLayoutI400 {
				uvOff := 6
				if layout == levels.PixelLayoutI420 {
					uvOff = 2
				}
				copy(bak[1][linePad:linePad+2*uvStride], cur.data[1][ptrs[1]+uvOff*uvStride:])
				copy(bak[2][linePad:linePad+2*uvStride], cur.data[2][ptrs[2]+uvOff*uvStride:])
			}
		}
		iptrs := ptrs
		edges &^= cdef.HaveLeft
		edges |= cdef.HaveRight
		prevFlag := 0
		for sbx := 0; sbx < sb64w; sbx, edges = sbx+1, edges|cdef.HaveLeft {
			sb128x := sbx >> 1
			sb64Idx := ((by & sbsz) >> 3) + (sbx & 1)
			cdefIdx := int(lflvl[sb128x].cdefIdx[sb64Idx])
			if cdefIdx == -1 || (f.frameHdr.Cdef.YStrength[cdefIdx] == 0 && f.frameHdr.Cdef.UVStrength[cdefIdx] == 0) {
				prevFlag = 0
				iptrs[0] += sbsz * 4
				iptrs[1] += sbsz * 4 >> ssHor
				iptrs[2] += sbsz * 4 >> ssHor
				continue
			}
			noskipRow := &lflvl[sb128x].noskipMask[byIdx]
			noskipMask := uint32(noskipRow[1])<<16 | uint32(noskipRow[0])
			yLvl := int(f.frameHdr.Cdef.YStrength[cdefIdx])
			uvLvl := int(f.frameHdr.Cdef.UVStrength[cdefIdx])
			flag := b2i(yLvl != 0) + b2i(uvLvl != 0)<<1
			yPriLvl := (yLvl >> 2) << bitdepthMin8
			ySecLvl := yLvl & 3
			ySecLvl += b2i(ySecLvl == 3)
			ySecLvl <<= bitdepthMin8
			uvPriLvl := (uvLvl >> 2) << bitdepthMin8
			uvSecLvl := uvLvl & 3
			uvSecLvl += b2i(uvSecLvl == 3)
			uvSecLvl <<= bitdepthMin8

			bptrs := iptrs
			for bx := sbx * sbsz; bx < min((sbx+1)*sbsz, f.bw); bx, edges = bx+2, edges|cdef.HaveLeft {
				if bx+2 >= f.bw {
					edges &^= cdef.HaveRight
				}
				bxMask := uint32(3) << (bx & 30)
				if noskipMask&bxMask == 0 {
					prevFlag = 0
				} else {
					doLeft := (prevFlag ^ flag) & flag
					prevFlag = flag
					if doLeft != 0 && edges&cdef.HaveLeft != 0 {
						backup2x8(&lrBak[bit], cur, bptrs, 0, doLeft)
					}
					if edges&cdef.HaveRight != 0 {
						backup2x8(&lrBak[1-bit], cur, bptrs, 8, flag)
					}
					var dir int
					var variance uint32
					if yPriLvl != 0 || uvPriLvl != 0 {
						dir, variance = f.dsp.cdef.Dir(cur.data[0][bptrs[0]:], yStride, bdMax)
					}
					top := f.lf.cdefLine[tf][0]
					topOff := linePad + bx*4
					bot, botOff := cur.data[0], bptrs[0]+8*yStride
					if yPriLvl != 0 {
						adj := adjustStrength(yPriLvl, variance)
						if adj != 0 || ySecLvl != 0 {
							f.dsp.cdef.Fb[0](cur.data[0][bptrs[0]:], yStride, lrBak[bit][0][:], top, topOff, bot, botOff,
								adj, ySecLvl, dir, damping, edges, bdMax)
						}
					} else if ySecLvl != 0 {
						f.dsp.cdef.Fb[0](cur.data[0][bptrs[0]:], yStride, lrBak[bit][0][:], top, topOff, bot, botOff,
							0, ySecLvl, 0, damping, edges, bdMax)
					}
					if uvLvl != 0 {
						uvdir := 0
						if uvPriLvl != 0 {
							uvdir = int(uvDir[dir])
						}
						for pl := 1; pl <= 2; pl++ {
							top := f.lf.cdefLine[tf][pl]
							topOff := linePad + (bx * 4 >> ssHor)
							bot, botOff := cur.data[pl], bptrs[pl]+(8>>ssVer)*uvStride
							f.dsp.cdef.Fb[uvIdx](cur.data[pl][bptrs[pl]:], uvStride, lrBak[bit][pl][:], top, topOff, bot, botOff,
								uvPriLvl, uvSecLvl, uvdir, damping-1, edges, bdMax)
						}
					}
					bit ^= 1
				}
				bptrs[0] += 8
				bptrs[1] += 8 >> ssHor
				bptrs[2] += 8 >> ssHor
			}
			iptrs[0] += sbsz * 4
			iptrs[1] += sbsz * 4 >> ssHor
			iptrs[2] += sbsz * 4 >> ssHor
		}
		ptrs[0] += 8 * yStride
		ptrs[1] += 8 * uvStride >> ssVer
		ptrs[2] += 8 * uvStride >> ssVer
		f.topPreCdefToggle ^= 1
	}
}

func (f *frameContext[P]) filterSbrowCdef(sby int) {
	sbsz := f.sbStep
	p := f.sbrowOffsets(f.cur, sby)
	start := sby * sbsz
	if sby != 0 {
		ssVer := b2i(f.cur.layout == levels.PixelLayoutI420)
		pUp := [3]int{p[0] - 8*f.cur.stride[0], p[1] - (8 * f.cur.stride[1] >> ssVer), p[2] - (8 * f.cur.stride[1] >> ssVer)}
		f.cdefBrow(pUp, f.lfMaskRow(sby-1), start-2, start)
	}
	nBlks := sbsz - 2*b2i(sby+1 < f.sbh)
	end := min(start+nBlks, f.bh)
	f.cdefBrow(p, f.lfMaskRow(sby), start, end)
}

func (f *frameContext[P]) filterSbrowResize(sby int) {
	sbsz := f.sbStep
	cur, sr := f.cur, f.srCur
	p := f.sbrowOffsets(cur, sby)
	srp := f.sbrowOffsets(sr, sby)
	nPl := 1
	if cur.layout != levels.PixelLayoutI400 {
		nPl = 3
	}
	for pl := range nPl {
		ssVer := b2i(pl != 0 && cur.layout == levels.PixelLayoutI420)
		ssHor := b2i(pl != 0 && cur.layout != levels.PixelLayoutI444)
		hStart := 8 * b2i(sby != 0) >> ssVer
		c := b2i(pl != 0)
		dstStride, srcStride := sr.stride[c], cur.stride[c]
		dst := srp[pl] - hStart*dstStride
		src := p[pl] - hStart*srcStride
		hEnd := 4 * (sbsz - 2*b2i(sby+1 < f.sbh)) >> ssVer
		dstW := (sr.w + ssHor) >> ssHor
		srcW := (4*f.bw + ssHor) >> ssHor
		imgH := (cur.h - sbsz*4*sby + ssVer) >> ssVer
		f.dsp.mc.Resize(sr.data[pl][dst:], dstStride, cur.data[pl][src:], srcStride, dstW, min(imgH, hEnd)+hStart, srcW,
			f.resizeStep[c], f.resizeStart[c], f.bitdepthMax)
	}
}

func (f *frameContext[P]) lrStripe(pl int, pOff int, left [][4]P, x, y, unitW, rowH int, lr *av1RestorationUnit, edges looprestoration.EdgeFlags) {
	sr := f.srCur
	chroma := b2i(pl != 0)
	ssVer := chroma & b2i(sr.layout == levels.PixelLayoutI420)
	stride := sr.stride[chroma]
	sb128 := b2i(f.seqHdr.SB128)
	yy := y
	if y != 0 {
		yy += 8 << ssVer
	}
	sby := yy >> (6 - ssVer + sb128)
	lpfOff := linePad + x
	stripeH := min((64-8*b2i(y == 0))>>ssVer, rowH-y)
	params := &f.lrParams
	*params = looprestoration.Params{}
	var fn looprestoration.Func[P]
	if levels.RestorationType(lr.typ) == levels.RestorationWiener {
		fl := &params.Filter
		fl[0][0], fl[0][6] = int16(lr.filterH[0]), int16(lr.filterH[0])
		fl[0][1], fl[0][5] = int16(lr.filterH[1]), int16(lr.filterH[1])
		fl[0][2], fl[0][4] = int16(lr.filterH[2]), int16(lr.filterH[2])
		fl[0][3] = -(fl[0][0] + fl[0][1] + fl[0][2]) * 2
		if isWide[P]() {
			fl[0][3] += 128
		}
		fl[1][0], fl[1][6] = int16(lr.filterV[0]), int16(lr.filterV[0])
		fl[1][1], fl[1][5] = int16(lr.filterV[1]), int16(lr.filterV[1])
		fl[1][2], fl[1][4] = int16(lr.filterV[2]), int16(lr.filterV[2])
		fl[1][3] = 128 - (fl[1][0]+fl[1][1]+fl[1][2])*2
		fn = f.dsp.lr.Wiener[b2i(fl[0][0]|fl[1][0] == 0)]
	} else {
		sgrIdx := int(lr.typ) - int(levels.RestorationSgrproj)
		sp := &sgrParams[sgrIdx]
		params.Sgr.S0 = uint32(sp[0])
		params.Sgr.S1 = uint32(sp[1])
		params.Sgr.W0 = int16(lr.sgrWeights[0])
		params.Sgr.W1 = int16(128 - (int(lr.sgrWeights[0]) + int(lr.sgrWeights[1])))
		fn = f.dsp.lr.Sgr[b2i(sp[0] != 0)+b2i(sp[1] != 0)*2-1]
	}
	data := sr.data[pl]
	for y+stripeH <= rowH {
		if sby+1 != f.sbh || y+stripeH != rowH {
			edges |= looprestoration.HaveBottom
		} else {
			edges &^= looprestoration.HaveBottom
		}
		fn(data[pOff:], stride, left, f.lf.lrLpfLine[pl], lpfOff, unitW, stripeH, params, edges, f.bitdepthMax)
		left = left[stripeH:]
		y += stripeH
		pOff += stripeH * stride
		edges |= looprestoration.HaveTop
		stripeH = min(64>>ssVer, rowH-y)
		if stripeH == 0 {
			break
		}
		lpfOff += 4 * stride
	}
}

func isWide[P levels.Pixel]() bool {
	var v P = 1 << 7
	v <<= 1
	return v != 0
}

func (f *frameContext[P]) lrSbrow(pl, pOff, y, w, h, rowH int) {
	sr := f.srCur
	chroma := b2i(pl != 0)
	ssVer := chroma & b2i(sr.layout == levels.PixelLayoutI420)
	ssHor := chroma & b2i(sr.layout != levels.PixelLayoutI444)
	pStride := sr.stride[chroma]
	unitSizeLog2 := f.frameHdr.Restoration.UnitSize[chroma]
	unitSize := 1 << unitSizeLog2
	halfUnitSize := unitSize >> 1
	maxUnitSize := unitSize + halfUnitSize
	rowY := y + (8>>ssVer)*b2i(y != 0)
	shiftHor := 7 - ssHor
	border := &f.lrBorder
	var lr [2]*av1RestorationUnit
	edges := looprestoration.HaveRight
	if y > 0 {
		edges |= looprestoration.HaveTop
	}
	alignedUnitPos := rowY &^ (unitSize - 1)
	if alignedUnitPos != 0 && alignedUnitPos+halfUnitSize > h {
		alignedUnitPos -= unitSize
	}
	alignedUnitPos <<= ssVer
	sbIdx := (alignedUnitPos >> 7) * f.srSb128w
	unitIdx := ((alignedUnitPos >> 6) & 1) << 1
	lr[0] = &f.lf.lrMask[sbIdx].lr[pl][unitIdx]
	restore := lr[0].typ != uint8(levels.RestorationNone)
	data := sr.data[pl]
	x, bit := 0, 0
	for ; x+maxUnitSize <= w; pOff, edges, bit = pOff+unitSize, edges|looprestoration.HaveLeft, bit^1 {
		nextX := x + unitSize
		nextUIdx := unitIdx + ((nextX >> (shiftHor - 1)) & 1)
		lr[1-bit] = &f.lf.lrMask[sbIdx+(nextX>>shiftHor)].lr[pl][nextUIdx]
		restoreNext := lr[1-bit].typ != uint8(levels.RestorationNone)
		if restoreNext {
			src := pOff + unitSize - 4
			for u := 0; u < rowH-y; u++ {
				copy(border[bit][u][:], data[src:src+4])
				src += pStride
			}
		}
		if restore {
			f.lrStripe(pl, pOff, border[1-bit][:], x, y, unitSize, rowH, lr[bit], edges)
		}
		x = nextX
		restore = restoreNext
	}
	if restore {
		edges &^= looprestoration.HaveRight
		f.lrStripe(pl, pOff, border[1-bit][:], x, y, w-x, rowH, lr[bit], edges)
	}
}

func (f *frameContext[P]) filterSbrowLr(sby int) {
	sr := f.srCur
	dst := f.sbrowOffsets(sr, sby)
	offsetY := 8 * b2i(sby != 0)
	rp := f.lf.restorePlanes
	notLast := b2i(sby+1 < f.sbh)
	sb128 := b2i(f.seqHdr.SB128)
	if rp&lrRestoreY != 0 {
		h, w := sr.h, sr.w
		nextRowY := (sby + 1) << (6 + sb128)
		rowH := min(nextRowY-8*notLast, h)
		yStripe := (sby << (6 + sb128)) - offsetY
		f.lrSbrow(0, dst[0]-offsetY*sr.stride[0], yStripe, w, h, rowH)
	}
	if rp&(lrRestoreU|lrRestoreV) != 0 {
		ssVer := b2i(sr.layout == levels.PixelLayoutI420)
		ssHor := b2i(sr.layout != levels.PixelLayoutI444)
		h := (sr.h + ssVer) >> ssVer
		w := (sr.w + ssHor) >> ssHor
		nextRowY := (sby + 1) << ((6 - ssVer) + sb128)
		rowH := min(nextRowY-(8>>ssVer)*notLast, h)
		offsetUV := offsetY >> ssVer
		yStripe := (sby << ((6 - ssVer) + sb128)) - offsetUV
		for pl := 1; pl <= 2; pl++ {
			if rp&(1<<pl) != 0 {
				f.lrSbrow(pl, dst[pl]-offsetUV*sr.stride[1], yStripe, w, h, rowH)
			}
		}
	}
}

// filterSbrow is dav1d_filter_sbrow: deblocking, CDEF, superres and loop
// restoration of one superblock row.
func (f *frameContext[P]) filterSbrow(sby int) {
	f.filterSbrowDeblockCols(sby)
	f.filterSbrowDeblockRows(sby)
	if f.seqHdr.Cdef {
		f.filterSbrowCdef(sby)
	}
	if f.frameHdr.Width[0] != f.frameHdr.Width[1] {
		f.filterSbrowResize(sby)
	}
	if f.lf.restorePlanes != 0 {
		f.filterSbrowLr(sby)
	}
}
