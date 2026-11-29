// Package cdf is dav1d 1.5.3's src/cdf.c: the adaptive symbol CDFs of a
// tile, their defaults and their carrying over from frame to frame. Each
// array holds the inverse CDF in Q15, padded as dav1d pads it, with the
// adaptation count after the last value.
package cdf

// MvContext is dav1d's CdfMvContext.
type MvContext struct {
	Comp  [2]MvComponent
	Joint [4]uint16
}

// Context is dav1d's CdfContext: every CDF a tile adapts.
type Context struct {
	Coef CoefContext
	M    ModeContext
	Mv   MvContext
	Kfym [5][5][16]uint16
}

type defaultContext struct {
	M       ModeContext
	MvComp  MvComponent
	MvJoint [4]uint16
	Kfym    [5][5][16]uint16
}

// Qcat is the coefficient CDF category of a base quantizer index, as
// dav1d_cdf_thread_init_static derives it.
func Qcat(qidx int) int {
	q := 0
	if qidx > 20 {
		q++
	}
	if qidx > 60 {
		q++
	}
	if qidx > 120 {
		q++
	}
	return q
}

// InitDefault sets c to the default CDFs for base quantizer index qidx, as
// dav1d_cdf_thread_copy does from a static CdfThreadContext.
func (c *Context) InitDefault(qidx int) {
	c.Coef = defaultCoefCdf[Qcat(qidx)]
	c.M = defaultCdf.M
	c.Mv.Comp[0] = defaultCdf.MvComp
	c.Mv.Comp[1] = defaultCdf.MvComp
	c.Mv.Joint = defaultCdf.MvJoint
	c.Kfym = defaultCdf.Kfym
}

func reset1(cdf []uint16, n int) { cdf[n] = 0 }

type cdfRow interface {
	~[2]uint16 | ~[4]uint16 | ~[8]uint16 | ~[16]uint16
}

func reset2[A cdfRow](cdf []A, n int) {
	for i := range cdf {
		cdf[i][n] = 0
	}
}

// Update is dav1d_cdf_thread_update: dst, which holds the CDFs the frame
// started from, takes what the frame's context-update tile adapted, with
// every adaptation count reset. As in dav1d, the intrabc and key frame
// y mode CDFs are never taken from the tile, and after a key or intra
// frame neither are the inter CDFs.
func Update(dst, src *Context, keyOrIntra bool) {
	keep := *dst
	*dst = *src
	dst.M.Intrabc = keep.M.Intrabc
	dst.Kfym = keep.Kfym
	if keyOrIntra {
		keepInterModes(&dst.M, &keep.M)
		dst.Mv = keep.Mv
	}
	co := &dst.Coef
	for i := range 2 {
		reset2(co.EobBin16[i][:], 4)
		reset2(co.EobBin32[i][:], 5)
		reset2(co.EobBin64[i][:], 6)
		reset2(co.EobBin128[i][:], 7)
		reset2(co.EobBin256[i][:], 8)
	}
	reset2(co.EobBin512[:], 9)
	reset2(co.EobBin1024[:], 10)
	for t := range co.EobBaseTok {
		for i := range 2 {
			reset2(co.EobBaseTok[t][i][:], 2)
			reset2(co.BaseTok[t][i][:], 3)
			reset2(co.EobHiBit[t][i][:], 1)
		}
		reset2(co.Skip[t][:], 1)
	}
	for t := range co.BrTok {
		for i := range 2 {
			reset2(co.BrTok[t][i][:], 3)
		}
	}
	for i := range 2 {
		reset2(co.DcSign[i][:], 1)
	}

	m := &dst.M
	reset2(m.UvMode[0][:], 12)
	reset2(m.UvMode[1][:], 13)
	reset2(m.Partition[0][:], 7)
	for k := 1; k < 4; k++ {
		reset2(m.Partition[k][:], 9)
	}
	reset2(m.Partition[4][:], 3)
	reset2(m.CflAlpha[:], 15)
	reset2(m.TxtpInter1[:], 15)
	reset1(m.TxtpInter2[:], 11)
	for i := range 2 {
		reset2(m.TxtpIntra1[i][:], 6)
	}
	for i := range 3 {
		reset2(m.TxtpIntra2[i][:], 4)
	}
	reset1(m.CflSign[:], 7)
	reset2(m.AngleDelta[:], 6)
	reset1(m.FilterIntra[:], 4)
	reset2(m.SegID[:], 7)
	for i := range 2 {
		reset2(m.PalSz[i][:], 6)
		for k := range 7 {
			reset2(m.ColorMap[i][k][:], k+1)
		}
	}
	for k := range m.Txsz {
		reset2(m.Txsz[k][:], min(k+1, 2))
	}
	reset1(m.DeltaQ[:], 3)
	reset2(m.DeltaLf[:], 3)
	reset1(m.RestoreSwitchable[:], 2)
	reset1(m.RestoreWiener[:], 1)
	reset1(m.RestoreSgrproj[:], 1)
	reset2(m.TxtpInter3[:], 1)
	reset2(m.UseFilterIntra[:], 1)
	for k := range 7 {
		reset2(m.Txpart[k][:], 1)
		reset2(m.PalY[k][:], 1)
	}
	reset2(m.Skip[:], 1)
	reset2(m.PalUv[:], 1)
	if keyOrIntra {
		return
	}

	reset2(m.YMode[:], 12)
	reset2(m.WedgeIdx[:], 15)
	reset2(m.CompInterMode[:], 7)
	for i := range 2 {
		reset2(m.Filter[i][:], 2)
	}
	reset2(m.InterintraMode[:], 3)
	reset2(m.MotionMode[:], 2)
	reset2(m.SkipMode[:], 1)
	reset2(m.NewmvMode[:], 1)
	reset2(m.GlobalmvMode[:], 1)
	reset2(m.RefmvMode[:], 1)
	reset2(m.DrlBit[:], 1)
	reset2(m.Intra[:], 1)
	reset2(m.Comp[:], 1)
	reset2(m.CompDir[:], 1)
	reset2(m.JntComp[:], 1)
	reset2(m.MaskComp[:], 1)
	reset2(m.WedgeComp[:], 1)
	for k := range 6 {
		reset2(m.Ref[k][:], 1)
	}
	for k := range 3 {
		reset2(m.CompFwdRef[k][:], 1)
		reset2(m.CompUniRef[k][:], 1)
	}
	for k := range 2 {
		reset2(m.CompBwdRef[k][:], 1)
	}
	reset2(m.SegPred[:], 1)
	reset2(m.Interintra[:4], 1)
	reset2(m.InterintraWedge[:], 1)
	reset2(m.Obmc[:], 1)
	for k := range 2 {
		c := &dst.Mv.Comp[k]
		reset1(c.Classes[:], 10)
		reset1(c.Sign[:], 1)
		reset1(c.Class0[:], 1)
		reset2(c.Class0Fp[:], 3)
		reset1(c.Class0Hp[:], 1)
		reset2(c.ClassN[:], 1)
		reset1(c.ClassNFp[:], 3)
		reset1(c.ClassNHp[:], 1)
	}
	reset1(dst.Mv.Joint[:], 3)
}

func keepInterModes(dst, keep *ModeContext) {
	dst.YMode = keep.YMode
	dst.WedgeIdx = keep.WedgeIdx
	dst.CompInterMode = keep.CompInterMode
	dst.Filter = keep.Filter
	dst.InterintraMode = keep.InterintraMode
	dst.MotionMode = keep.MotionMode
	dst.SkipMode = keep.SkipMode
	dst.NewmvMode = keep.NewmvMode
	dst.GlobalmvMode = keep.GlobalmvMode
	dst.RefmvMode = keep.RefmvMode
	dst.DrlBit = keep.DrlBit
	dst.Intra = keep.Intra
	dst.Comp = keep.Comp
	dst.CompDir = keep.CompDir
	dst.JntComp = keep.JntComp
	dst.MaskComp = keep.MaskComp
	dst.WedgeComp = keep.WedgeComp
	dst.Ref = keep.Ref
	dst.CompFwdRef = keep.CompFwdRef
	dst.CompBwdRef = keep.CompBwdRef
	dst.CompUniRef = keep.CompUniRef
	dst.SegPred = keep.SegPred
	dst.Interintra = keep.Interintra
	dst.InterintraWedge = keep.InterintraWedge
	dst.Obmc = keep.Obmc
}
