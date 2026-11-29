package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/msac"
)

func readGolomb(m *msac.Context) uint32 {
	n := 0
	val := uint32(1)
	for !m.BoolEqui() && n < 32 {
		n++
	}
	for range n {
		val <<= 1
		if m.BoolEqui() {
			val++
		}
	}
	return val - 1
}

func anyNot40(s []uint8) uint32 {
	for _, v := range s {
		if v != 0x40 {
			return 1
		}
	}
	return 0
}

func orBytes(s []uint8) uint32 {
	var v uint8
	for _, b := range s {
		v |= b
	}
	return uint32(v)
}

func getSkipCtx(tDim *levels.TxfmInfo, bs levels.BlockSize, a, l []uint8, chroma bool, layout levels.PixelLayout) int {
	bDim := &levels.BlockDimensions[bs]
	if chroma {
		ssVer := b2i(layout == levels.PixelLayoutI420)
		ssHor := b2i(layout != levels.PixelLayoutI444)
		notOneBlk := int(bDim[2])-b2i(bDim[2] != 0 && ssHor != 0) > int(tDim.Lw) ||
			int(bDim[3])-b2i(bDim[3] != 0 && ssVer != 0) > int(tDim.Lh)
		ca := anyNot40(a[:1<<tDim.Lw])
		cl := anyNot40(l[:1<<tDim.Lh])
		return 7 + b2i(notOneBlk)*3 + int(ca) + int(cl)
	}
	if bDim[2] == tDim.Lw && bDim[3] == tDim.Lh {
		return 0
	}
	la := orBytes(a[:1<<tDim.Lw])
	ll := orBytes(l[:1<<tDim.Lh])
	return int(skipCtx[min(la&0x3f, 4)][min(ll&0x3f, 4)])
}

func getDcSignCtx(tDim *levels.TxfmInfo, a, l []uint8) int {
	s := -int(tDim.W) - int(tDim.H)
	for _, v := range a[:tDim.W] {
		s += int(v >> 6)
	}
	for _, v := range l[:tDim.H] {
		s += int(v >> 6)
	}
	return b2i(s != 0) + b2i(s > 0)
}

func getLoCtx(levels []uint8, li int, txClass levels.TxClass, ctxOffsets *[5][5]uint8, x, y, stride int) (ctx int, hiMag uint32) {
	mag := uint32(levels[li+1]) + uint32(levels[li+stride])
	var offset int
	if txClass == 0 {
		mag += uint32(levels[li+stride+1])
		hiMag = mag
		mag += uint32(levels[li+2]) + uint32(levels[li+2*stride])
		offset = int(ctxOffsets[min(y, 4)][min(x, 4)])
	} else {
		mag += uint32(levels[li+2])
		hiMag = mag
		mag += uint32(levels[li+3]) + uint32(levels[li+4])
		switch {
		case y > 1:
			offset = 26 + 10
		default:
			offset = 26 + y*5
		}
	}
	if mag > 512 {
		return offset + 4, hiMag
	}
	return offset + int((mag+64)>>7), hiMag
}

// decodeCoefs is dav1d's decode_coefs: the coefficients of one transform
// block into cf, with their transform type; it returns the eob, -1 for an
// all-zero block, and the context the block leaves for its neighbours.
func (t *taskContext[P]) decodeCoefs(a, l []uint8, tx levels.TxfmSize, bs levels.BlockSize, b *av1Block,
	intra bool, plane int, cf []int32, txtp *levels.TxfmType) (eob int, resCtx uint8) {
	ts := t.ts
	f := t.f
	hdr := f.frameHdr
	chroma := plane != 0
	chromaI := b2i(chroma)
	lossless := hdr.Segmentation.Lossless[b.segID]
	tDim := &levels.TxfmDimensions[tx]
	m := &ts.msac
	cd := &ts.cdf

	sctx := getSkipCtx(tDim, bs, a, l, chroma, f.cur.layout)
	if m.BoolAdapt(cd.Coef.Skip[tDim.Ctx][sctx][:]) {
		if lossless {
			*txtp = levels.WhtWht
		} else {
			*txtp = levels.DctDct
		}
		return -1, 0x40
	}

	switch {
	case lossless:
		*txtp = levels.WhtWht
	case int(tDim.Max)+b2i(intra) >= int(levels.Tx64x64):
		*txtp = levels.DctDct
	case chroma:
		if intra {
			*txtp = txtpFromUVMode[b.uvMode]
		} else {
			*txtp = getUVInterTxtp(tDim, *txtp)
		}
	case hdr.Segmentation.Qidx[b.segID] == 0:
		*txtp = levels.DctDct
	case intra:
		yModeNofilt := b.yMode
		if yModeNofilt == levels.FilterPred {
			yModeNofilt = filterModeToYMode[b.yAngle]
		}
		if hdr.ReducedTxtpSet || levels.TxfmSize(tDim.Min) == levels.Tx16x16 {
			idx := m.SymbolAdapt(cd.M.TxtpIntra2[tDim.Min][yModeNofilt][:], 4)
			*txtp = txTypesPerSet[idx]
		} else {
			idx := m.SymbolAdapt(cd.M.TxtpIntra1[tDim.Min][yModeNofilt][:], 6)
			*txtp = txTypesPerSet[idx+5]
		}
	default:
		switch {
		case hdr.ReducedTxtpSet || levels.TxfmSize(tDim.Max) == levels.Tx32x32:
			if m.BoolAdapt(cd.M.TxtpInter3[tDim.Min][:]) {
				*txtp = levels.DctDct
			} else {
				*txtp = levels.Idtx
			}
		case levels.TxfmSize(tDim.Min) == levels.Tx16x16:
			idx := m.SymbolAdapt(cd.M.TxtpInter2[:], 11)
			*txtp = txTypesPerSet[idx+12]
		default:
			idx := m.SymbolAdapt(cd.M.TxtpInter1[tDim.Min][:], 15)
			*txtp = txTypesPerSet[idx+24]
		}
	}

	slw, slh := min(int(tDim.Lw), 3), min(int(tDim.Lh), 3)
	tx2dszctx := slw + slh
	txClass := txTypeClass[*txtp]
	is1d := b2i(txClass != levels.TxClass2D)
	co := &cd.Coef
	switch tx2dszctx {
	case 0:
		eob = m.SymbolAdapt(co.EobBin16[chromaI][is1d][:], 4)
	case 1:
		eob = m.SymbolAdapt(co.EobBin32[chromaI][is1d][:], 5)
	case 2:
		eob = m.SymbolAdapt(co.EobBin64[chromaI][is1d][:], 6)
	case 3:
		eob = m.SymbolAdapt(co.EobBin128[chromaI][is1d][:], 7)
	case 4:
		eob = m.SymbolAdapt(co.EobBin256[chromaI][is1d][:], 8)
	case 5:
		eob = m.SymbolAdapt(co.EobBin512[chromaI][:], 9)
	case 6:
		eob = m.SymbolAdapt(co.EobBin1024[chromaI][:], 10)
	}
	if eob > 1 {
		eobBin := eob - 2
		hi := b2i(m.BoolAdapt(co.EobHiBit[tDim.Ctx][chromaI][eobBin][:]))
		eob = (hi|2)<<eobBin | int(m.Bools(uint(eobBin)))
	}

	eobCdf := &co.EobBaseTok[tDim.Ctx][chromaI]
	hiCdf := &co.BrTok[min(tDim.Ctx, 3)][chromaI]
	var rc, dcTok uint32

	if eob != 0 {
		loCdf := &co.BaseTok[tDim.Ctx][chromaI]
		lv := t.levels[:]
		ctx := 1 + b2i(eob > 2<<tx2dszctx) + b2i(eob > 4<<tx2dszctx)
		eobTok := m.SymbolAdapt(eobCdf[ctx][:], 2)
		tok := uint32(eobTok + 1)
		levelTok := tok * 0x41
		var mag uint32

		var scan []uint16
		var ctxOffsets *[5][5]uint8
		var stride, shift, shift2, mask int
		switch txClass {
		case levels.TxClass2D:
			nonsquare := b2i(tx >= levels.Rtx4x8)
			ctxOffsets = &loCtxOffsets[nonsquare+(int(tx)&nonsquare)]
			scan = levels.Scans[tx]
			stride = 4 << slh
			shift = slh + 2
			mask = 4<<slh - 1
			clear(lv[:stride*(4<<slw+2)])
		case levels.TxClassH:
			stride = 16
			shift = slh + 2
			mask = 4<<slh - 1
			clear(lv[:stride*(4<<slh+2)])
		default:
			stride = 16
			shift = slw + 2
			shift2 = slh + 2
			mask = 4<<slw - 1
			clear(lv[:stride*(4<<slw+2)])
		}
		var x, y, li int
		switch txClass {
		case levels.TxClass2D:
			rc = uint32(scan[eob])
			x, y, li = int(rc)>>shift, int(rc)&mask, int(rc)
		case levels.TxClassH:
			x, y = eob&mask, eob>>shift
			rc, li = uint32(eob), x*stride+y
		default:
			x, y = eob&mask, eob>>shift
			rc, li = uint32(x<<shift2|y), x*stride+y
		}
		if eobTok == 2 {
			hctx := 7
			if (txClass == levels.TxClass2D && (x|y) > 1) || (txClass != levels.TxClass2D && y != 0) {
				hctx = 14
			}
			tok = uint32(m.HiTok(hiCdf[hctx][:]))
			levelTok = tok + 3<<6
		}
		cf[rc] = int32(tok << 11)
		lv[li] = uint8(levelTok)
		is2D := txClass == levels.TxClass2D
		for i := eob - 1; i > 0; i-- {
			var rcI uint32
			var xi, yi, lii int
			switch txClass {
			case levels.TxClass2D:
				rcI = uint32(scan[i])
				xi, yi, lii = int(rcI)>>shift, int(rcI)&mask, int(rcI)
			case levels.TxClassH:
				xi, yi = i&mask, i>>shift
				rcI, lii = uint32(i), xi*stride+yi
			default:
				xi, yi = i&mask, i>>shift
				rcI, lii = uint32(xi<<shift2|yi), xi*stride+yi
			}
			var lctx int
			lctx, mag = getLoCtx(lv, lii, txClass, ctxOffsets, xi, yi, stride)
			if is2D {
				yi |= xi
			}
			tk := uint32(m.SymbolAdapt(loCdf[lctx][:], 3))
			if tk == 3 {
				mag &= 63
				hctx := 7
				if yi > b2i(is2D) {
					hctx = 14
				}
				if mag > 12 {
					hctx += 6
				} else {
					hctx += int((mag + 1) >> 1)
				}
				tk = uint32(m.HiTok(hiCdf[hctx][:]))
				lv[lii] = uint8(tk + 3<<6)
				cf[rcI] = int32(tk<<11 | rc)
				rc = rcI
			} else {
				lv[lii] = uint8(tk * 0x41)
				if tk != 0 {
					cf[rcI] = int32(tk<<11 | rc)
					rc = rcI
				} else {
					cf[rcI] = 0
				}
			}
		}
		dctx := 0
		if txClass != levels.TxClass2D {
			dctx, mag = getLoCtx(lv, 0, txClass, ctxOffsets, 0, 0, stride)
		}
		dcTok = uint32(m.SymbolAdapt(loCdf[dctx][:], 3))
		if dcTok == 3 {
			if txClass == levels.TxClass2D {
				mag = uint32(lv[1]) + uint32(lv[stride]) + uint32(lv[stride+1])
			}
			mag &= 63
			hctx := 6
			if mag <= 12 {
				hctx = int((mag + 1) >> 1)
			}
			dcTok = uint32(m.HiTok(hiCdf[hctx][:]))
		}
	} else {
		tokBr := m.SymbolAdapt(eobCdf[0][:], 2)
		dcTok = uint32(1 + tokBr)
		if tokBr == 2 {
			dcTok = uint32(m.HiTok(hiCdf[0][:]))
		}
		rc = 0
	}

	dqTblP := &ts.dq[b.segID][plane]
	var qmTbl []uint8
	if *txtp < levels.Idtx {
		qmTbl = f.qm[tx][plane]
	}
	dqShift := max(0, int(tDim.Ctx)-2)
	cfMax := ^(^uint32(127) << uint(f.cur.bpc))
	var culLevel, dcSignLevel uint32
	if dcTok == 0 {
		culLevel = 0
		dcSignLevel = 1 << 6
	} else {
		dcSignCtx := getDcSignCtx(tDim, a, l)
		dcSign := m.BoolAdapt(co.DcSign[chromaI][dcSignCtx][:])
		dcDq := uint32(dqTblP[0])
		dcSignLevel = 0
		if !dcSign {
			dcSignLevel = 2 << 6
		}
		ds := uint32(b2i(dcSign))
		if qmTbl != nil {
			dcDq = (dcDq*uint32(qmTbl[0]) + 16) >> 5
			if dcTok == 15 {
				dcTok = readGolomb(m) + 15
				dcTok &= 0xfffff
				dcDq = (dcDq * dcTok) & 0xffffff
			} else {
				dcDq *= dcTok
			}
			culLevel = dcTok
			dcDq >>= dqShift
			dcDq = min(dcDq, cfMax+ds)
		} else {
			if dcTok == 15 {
				dcTok = readGolomb(m) + 15
				dcTok &= 0xfffff
				dcDq = ((dcDq * dcTok) & 0xffffff) >> dqShift
				dcDq = min(dcDq, cfMax+ds)
			} else {
				dcDq = (dcDq * dcTok) >> dqShift
			}
			culLevel = dcTok
		}
		if dcSign {
			cf[0] = -int32(dcDq)
		} else {
			cf[0] = int32(dcDq)
		}
	}
	if rc != 0 {
		acDq := uint32(dqTblP[1])
		for rc != 0 {
			sign := m.BoolEqui()
			rcTok := uint32(cf[rc])
			var tok, dq uint32
			if qmTbl != nil {
				dq = (acDq*uint32(qmTbl[rc]) + 16) >> 5
			} else {
				dq = acDq
			}
			if rcTok >= 15<<11 {
				tok = readGolomb(m) + 15
				tok &= 0xfffff
				dq = ((dq * tok) & 0xffffff) >> dqShift
				dq = min(dq, cfMax+uint32(b2i(sign)))
			} else {
				tok = rcTok >> 11
				dq = (dq * tok) >> dqShift
				if qmTbl != nil {
					dq = min(dq, cfMax+uint32(b2i(sign)))
				}
			}
			culLevel += tok
			if sign {
				cf[rc] = -int32(dq)
			} else {
				cf[rc] = int32(dq)
			}
			rc = rcTok & 0x3ff
		}
	}
	return eob, uint8(min(culLevel, 63) | dcSignLevel)
}
