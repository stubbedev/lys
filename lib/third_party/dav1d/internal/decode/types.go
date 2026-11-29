package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/cdef"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/cdf"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/filmgrain"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/ipred"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/itx"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/loopfilter"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/looprestoration"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/mc"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/msac"
)

// dspContext is dav1d's Dav1dDSPContext for one pixel type.
type dspContext[P levels.Pixel] struct {
	fg    filmgrain.Context[P]
	ipred ipred.Context[P]
	mc    mc.Context[P]
	itx   itx.Context[P]
	lf    loopfilter.Context[P]
	cdef  cdef.Context[P]
	lr    looprestoration.Context[P]
}

func (d *dspContext[P]) init() {
	filmgrain.Init(&d.fg)
	ipred.Init(&d.ipred)
	mc.Init(&d.mc)
	itx.Init(&d.itx)
	loopfilter.Init(&d.lf)
	cdef.Init(&d.cdef)
	looprestoration.Init(&d.lr)
}

// av1Block is dav1d's Av1Block: the syntax of one coded block. dav1d keeps
// the intra and inter halves in a union; here both are fields.
type av1Block struct {
	bl       levels.BlockLevel
	bs       levels.BlockSize
	bp       levels.BlockPartition
	intra    bool
	segID    uint8
	skipMode bool
	skip     bool
	uvtx     levels.TxfmSize

	yMode    levels.IntraPredMode
	uvMode   levels.IntraPredMode
	tx       levels.TxfmSize
	palSz    [2]uint8
	yAngle   int8
	uvAngle  int8
	cflAlpha [2]int8

	mv             [2]levels.Mv
	wedgeIdx       uint8
	maskSign       uint8
	interintraMode levels.InterIntraPredMode
	compType       levels.CompInterType
	interMode      uint8
	motionMode     levels.MotionMode
	drlIdx         levels.DRLProximity
	ref            [2]int8
	maxYtx         levels.TxfmSize
	filter2d       levels.Filter2d
	interintraType levels.InterIntraType
	txSplit0       uint8
	txSplit1       uint16
}

// av1Filter is dav1d's Av1Filter: the deblocking masks and CDEF indices of
// one 128x128 area, before superres.
type av1Filter struct {
	filterY    [2][32][3][2]uint16
	filterUV   [2][32][2][2]uint16
	cdefIdx    [4]int8
	noskipMask [16][2]uint16
}

// av1RestorationUnit is dav1d's Av1RestorationUnit.
type av1RestorationUnit struct {
	typ        uint8
	filterH    [3]int8
	filterV    [3]int8
	sgrWeights [2]int8
}

// av1Restoration is dav1d's Av1Restoration: the units of one 128x128 area,
// after superres.
type av1Restoration struct {
	lr [3][4]av1RestorationUnit
}

type scalableMotionParams struct {
	scale int
	step  int
}

type tiling struct {
	colStart, colEnd, rowStart, rowEnd int
	col, row                           int
}

// tileState is dav1d's Dav1dTileState.
type tileState struct {
	cdf         cdf.Context
	msac        msac.Context
	tiling      tiling
	dqmem       [levels.MaxSegments][3][2]uint16
	dq          *[levels.MaxSegments][3][2]uint16
	lastQidx    int
	lastDeltaLf [4]int8
	lflvlmem    [8][4][8][2]uint8
	lflvl       *[8][4][8][2]uint8
	lrRef       [3]*av1RestorationUnit
	data        []byte
}

// taskContext is dav1d's Dav1dTaskContext: the state of one tile decoding
// thread. Its scratch is dav1d's union, unshared.
type taskContext[P levels.Pixel] struct {
	f       *frameContext[P]
	ts      *tileState
	bx, by  int
	l       blockContext
	a       *blockContext
	rt      refmvsTile
	cf      [32 * 32]int32
	alPal   [2][32][3][8]P
	palSzUV [2][32]uint8

	lap        [128 * 32]P
	compinter  [2][128 * 128]int16
	segMask    [128 * 128]uint8
	emuEdge    [320 * (256 + 7)]P
	levels     [32 * 34]uint8
	palOrder   [64][8]uint8
	palCtx     [64]uint8
	ac         [32 * 32]int16
	txtpMap    [32 * 32]levels.TxfmType
	palIdxY    [32 * 64]uint8
	palIdxUV   [64 * 64]uint8
	interintra [64 * 64]P
	edge       [257]P
	pal        [3][8]P

	warpmv           levels.WarpedMotionParams
	lfMask           *av1Filter
	topPreCdefToggle int
	curSbCdefIdx     []int8
	tl4x4Filter      levels.Filter2d
}
