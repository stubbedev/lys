package ipred

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// EdgeFlags is dav1d's enum EdgeFlags: which of a block's top-right and
// bottom-left edges are already decoded, per chroma layout.
type EdgeFlags uint8

// The edge flags, as dav1d numbers them.
const (
	EdgeI444TopHasRight EdgeFlags = 1 << iota
	EdgeI422TopHasRight
	EdgeI420TopHasRight
	EdgeI444LeftHasBottom
	EdgeI422LeftHasBottom
	EdgeI420LeftHasBottom

	EdgeAllTopHasRight   = EdgeI444TopHasRight | EdgeI422TopHasRight | EdgeI420TopHasRight
	EdgeAllLeftHasBottom = EdgeI444LeftHasBottom | EdgeI422LeftHasBottom | EdgeI420LeftHasBottom
	EdgeAllTrAndBl       = EdgeAllTopHasRight | EdgeAllLeftHasBottom
)

var av1ModeConv = [levels.NIntraPredModes][2][2]levels.IntraPredMode{
	levels.DcPred: {
		{levels.Dc128Pred, levels.TopDcPred},
		{levels.LeftDcPred, levels.DcPred},
	},
	levels.PaethPred: {
		{levels.Dc128Pred, levels.VertPred},
		{levels.HorPred, levels.PaethPred},
	},
}

var av1ModeToAngleMap = [8]int{90, 180, 45, 135, 113, 157, 203, 67}

type edgeNeeds uint8

const (
	needsLeft edgeNeeds = 1 << iota
	needsTop
	needsTopLeft
	needsTopRight
	needsBottomLeft
)

var av1IntraPredictionEdges = [levels.NImplIntraPredModes]edgeNeeds{
	levels.DcPred:      needsTop | needsLeft,
	levels.VertPred:    needsTop,
	levels.HorPred:     needsLeft,
	levels.LeftDcPred:  needsLeft,
	levels.TopDcPred:   needsTop,
	levels.Dc128Pred:   0,
	levels.Z1Pred:      needsTop | needsTopRight | needsTopLeft,
	levels.Z2Pred:      needsLeft | needsTop | needsTopLeft,
	levels.Z3Pred:      needsLeft | needsBottomLeft | needsTopLeft,
	levels.SmoothPred:  needsLeft | needsTop,
	levels.SmoothVPred: needsLeft | needsTop,
	levels.SmoothHPred: needsLeft | needsTop,
	levels.PaethPred:   needsLeft | needsTop | needsTopLeft,
	levels.FilterPred:  needsLeft | needsTop | needsTopLeft,
}

func fill[P levels.Pixel](s []P, v P) {
	for i := range s {
		s[i] = v
	}
}

// PrepareIntraEdge is dav1d_prepare_intra_edges. It fills the edge pixels
// that the prediction mode needs around edge[edgeOff], as the kernels
// expect them: edge[edgeOff] is the top-left pixel, edge[edgeOff+1 ...] the
// top row and then the top-right, edge[edgeOff-1 ...] downwards the left
// column and then the bottom-left. edge must allow indices edgeOff-2*sz to
// edgeOff+2*sz, with sz the block's larger side in pixels (at most 64).
// Edges that are unavailable are extended from their neighbours as the AV1
// specification says.
//
// x, y, w and h are in 4px units: the block's position, the tile's end
// column and the picture's end row. dst[dstOff] is the block's top-left
// pixel in its plane, stride in pixels. topSbEdge is the row of pixels
// above the superblock, before loop filtering, starting at column 0 (dav1d's
// top_sb_edge, nil when the block is not on a superblock's top row). mode
// is the coded mode and *angle the coded angle delta. It returns the DSP
// mode to predict with, and leaves the absolute angle in *angle for the
// directional modes. tw and th are the transform block's size in 4px units.
func PrepareIntraEdge[P levels.Pixel](x int, haveLeft bool, y int, haveTop bool, w, h int,
	edgeFlags EdgeFlags, dst []P, dstOff, stride int, topSbEdge []P,
	mode levels.IntraPredMode, angle *int, tw, th int, filterEdge bool,
	edge []P, edgeOff, bitdepthMax int,
) levels.IntraPredMode {
	half := 128
	if !is8bit[P]() {
		half = 1 << (bits.Len(uint(bitdepthMax)) - 1)
	}

	switch mode {
	case levels.VertPred, levels.HorPred, levels.DiagDownLeftPred, levels.DiagDownRightPred,
		levels.VertRightPred, levels.HorDownPred, levels.HorUpPred, levels.VertLeftPred:
		*angle = av1ModeToAngleMap[mode-levels.VertPred] + 3**angle
		switch {
		case *angle <= 90:
			mode = levels.VertPred
			if *angle < 90 && haveTop {
				mode = levels.Z1Pred
			}
		case *angle < 180:
			mode = levels.Z2Pred
		default:
			mode = levels.HorPred
			if *angle > 180 && haveLeft {
				mode = levels.Z3Pred
			}
		}
	case levels.DcPred, levels.PaethPred:
		mode = av1ModeConv[mode][b2i(haveLeft)][b2i(haveTop)]
	}

	needs := av1IntraPredictionEdges[mode]
	var top []P
	topOff := 0
	if haveTop && (needs&(needsTop|needsTopLeft) != 0 || (needs&needsLeft != 0 && !haveLeft)) {
		if topSbEdge != nil {
			top, topOff = topSbEdge, x*4
		} else {
			top, topOff = dst, dstOff-stride
		}
	}

	if needs&needsLeft != 0 {
		sz := th << 2
		left := edgeOff - sz
		if haveLeft {
			pxHave := min(sz, (h-y)<<2)
			for i := range pxHave {
				edge[left+sz-1-i] = dst[dstOff+stride*i-1]
			}
			if pxHave < sz {
				fill(edge[left:left+sz-pxHave], edge[left+sz-pxHave])
			}
		} else {
			v := P(half + 1)
			if haveTop {
				v = top[topOff]
			}
			fill(edge[left:left+sz], v)
		}

		if needs&needsBottomLeft != 0 {
			haveBottomLeft := haveLeft && y+th < h && edgeFlags&EdgeI444LeftHasBottom != 0
			if haveBottomLeft {
				pxHave := min(sz, (h-y-th)<<2)
				for i := range pxHave {
					edge[left-(i+1)] = dst[dstOff+(sz+i)*stride-1]
				}
				if pxHave < sz {
					fill(edge[left-sz:left-pxHave], edge[left-pxHave])
				}
			} else {
				fill(edge[left-sz:left], edge[left])
			}
		}
	}

	if needs&needsTop != 0 {
		sz := tw << 2
		t := edgeOff + 1
		if haveTop {
			pxHave := min(sz, (w-x)<<2)
			copy(edge[t:t+pxHave], top[topOff:topOff+pxHave])
			if pxHave < sz {
				fill(edge[t+pxHave:t+sz], edge[t+pxHave-1])
			}
		} else {
			v := P(half - 1)
			if haveLeft {
				v = dst[dstOff-1]
			}
			fill(edge[t:t+sz], v)
		}

		if needs&needsTopRight != 0 {
			haveTopRight := haveTop && x+tw < w && edgeFlags&EdgeI444TopHasRight != 0
			if haveTopRight {
				pxHave := min(sz, (w-x-tw)<<2)
				copy(edge[t+sz:t+sz+pxHave], top[topOff+sz:topOff+sz+pxHave])
				if pxHave < sz {
					fill(edge[t+sz+pxHave:t+2*sz], edge[t+sz+pxHave-1])
				}
			} else {
				fill(edge[t+sz:t+2*sz], edge[t+sz-1])
			}
		}
	}

	if needs&needsTopLeft != 0 {
		switch {
		case haveLeft && haveTop:
			edge[edgeOff] = top[topOff-1]
		case haveLeft:
			edge[edgeOff] = dst[dstOff-1]
		case haveTop:
			edge[edgeOff] = top[topOff]
		default:
			edge[edgeOff] = P(half)
		}
		if mode == levels.Z2Pred && tw+th >= 6 && filterEdge {
			edge[edgeOff] = P(((int(edge[edgeOff-1])+int(edge[edgeOff+1]))*5 + int(edge[edgeOff])*6 + 8) >> 4)
		}
	}

	return mode
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
