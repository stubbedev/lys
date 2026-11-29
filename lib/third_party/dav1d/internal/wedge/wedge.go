// Package wedge is dav1d 1.5.3's src/wedge.c: the wedge masks of the wedge
// compound and wedge inter-intra predictions and the smooth masks of
// inter-intra blending, for every block size and chroma subsampling that
// uses them. They are built once, on first use, and shared.
package wedge

import (
	"sync"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// nSizes is the block sizes from BS32x32 to BS8x8 that dav1d's offsets
// table covers; the ones without wedges stay empty.
const nSizes = levels.BS8x8 - levels.BS32x32 + 1

// Masks is dav1d's Dav1dMasks: the masks, by layout and block size.
type Masks struct {
	wedge [levels.NMaskLayouts][nSizes][2][16][]uint8
	ii    [levels.NMaskLayouts][nSizes][levels.NInterIntraPredModes][]uint8
}

// Get returns the masks, building them on the first call
// (dav1d_init_ii_wedge_masks).
var Get = sync.OnceValue(build)

// WedgeMask is dav1d's WEDGE_MASK: wedge idx (0..15) of block size bs, for
// layout c and mask sign 0 or 1, row by row at the plane's block width. It
// is nil for a block size without wedges.
func (m *Masks) WedgeMask(c levels.MaskLayout, bs levels.BlockSize, sign, idx int) []uint8 {
	if bs < levels.BS32x32 || bs > levels.BS8x8 {
		return nil
	}
	return m.wedge[c][bs-levels.BS32x32][sign][idx]
}

// IIMask is dav1d's II_MASK: the inter-intra mask of block size bs for
// layout c, the smooth mask of mode for InterIntraBlend and wedge wedgeIdx
// otherwise. It is nil for a block size without inter-intra masks.
func (m *Masks) IIMask(c levels.MaskLayout, bs levels.BlockSize, typ levels.InterIntraType, mode levels.InterIntraPredMode, wedgeIdx int) []uint8 {
	if typ != levels.InterIntraBlend {
		return m.WedgeMask(c, bs, 0, wedgeIdx)
	}
	if bs < levels.BS32x32 || bs > levels.BS8x8 {
		return nil
	}
	return m.ii[c][bs-levels.BS32x32][mode]
}

// wedgeDirection is dav1d's enum WedgeDirectionType.
type wedgeDirection uint8

const (
	wedgeHorizontal wedgeDirection = iota
	wedgeVertical
	wedgeOblique27
	wedgeOblique63
	wedgeOblique117
	wedgeOblique153
	nWedgeDirections
)

// wedgeCode is dav1d's wedge_code_type: a wedge's direction and the
// position of its edge, in eighths of the block.
type wedgeCode struct {
	direction        wedgeDirection
	xOffset, yOffset int
}

var wedgeCodebook16Hgtw = [16]wedgeCode{
	{wedgeOblique27, 4, 4},
	{wedgeOblique63, 4, 4},
	{wedgeOblique117, 4, 4},
	{wedgeOblique153, 4, 4},
	{wedgeHorizontal, 4, 2},
	{wedgeHorizontal, 4, 4},
	{wedgeHorizontal, 4, 6},
	{wedgeVertical, 4, 4},
	{wedgeOblique27, 4, 2},
	{wedgeOblique27, 4, 6},
	{wedgeOblique153, 4, 2},
	{wedgeOblique153, 4, 6},
	{wedgeOblique63, 2, 4},
	{wedgeOblique63, 6, 4},
	{wedgeOblique117, 2, 4},
	{wedgeOblique117, 6, 4},
}

var wedgeCodebook16Hltw = [16]wedgeCode{
	{wedgeOblique27, 4, 4},
	{wedgeOblique63, 4, 4},
	{wedgeOblique117, 4, 4},
	{wedgeOblique153, 4, 4},
	{wedgeVertical, 2, 4},
	{wedgeVertical, 4, 4},
	{wedgeVertical, 6, 4},
	{wedgeHorizontal, 4, 4},
	{wedgeOblique27, 4, 2},
	{wedgeOblique27, 4, 6},
	{wedgeOblique153, 4, 2},
	{wedgeOblique153, 4, 6},
	{wedgeOblique63, 2, 4},
	{wedgeOblique63, 6, 4},
	{wedgeOblique117, 2, 4},
	{wedgeOblique117, 6, 4},
}

var wedgeCodebook16Heqw = [16]wedgeCode{
	{wedgeOblique27, 4, 4},
	{wedgeOblique63, 4, 4},
	{wedgeOblique117, 4, 4},
	{wedgeOblique153, 4, 4},
	{wedgeHorizontal, 4, 2},
	{wedgeHorizontal, 4, 6},
	{wedgeVertical, 2, 4},
	{wedgeVertical, 6, 4},
	{wedgeOblique27, 4, 2},
	{wedgeOblique27, 4, 6},
	{wedgeOblique153, 4, 2},
	{wedgeOblique153, 4, 6},
	{wedgeOblique63, 2, 4},
	{wedgeOblique63, 6, 4},
	{wedgeOblique117, 2, 4},
	{wedgeOblique117, 6, 4},
}

// master is a 64×64 template of each wedge direction.
type master [nWedgeDirections][64 * 64]uint8

func insertBorder(dst []uint8, src *[8]uint8, ctr int) {
	if ctr > 4 {
		clear(dst[:ctr-4])
	}
	copy(dst[max(ctr, 4)-4:], src[max(4-ctr, 0):][:min(64-ctr, 8)])
	if ctr < 64-4 {
		for i := range dst[ctr+4 : 64] {
			dst[ctr+4+i] = 64
		}
	}
}

func transpose(dst, src *[64 * 64]uint8) {
	for y := range 64 {
		for x := range 64 {
			dst[x*64+y] = src[y*64+x]
		}
	}
}

func hflip(dst, src *[64 * 64]uint8) {
	for y := range 64 {
		for x := range 64 {
			dst[y*64+64-1-x] = src[y*64+x]
		}
	}
}

func copy2d(dst []uint8, src *[64 * 64]uint8, sign bool, w, h, xOff, yOff int) {
	s := src[yOff*64+xOff:]
	for y := range h {
		d, r := dst[y*w:y*w+w], s[y*64:y*64+w]
		if !sign {
			copy(d, r)
			continue
		}
		for x := range d {
			d[x] = 64 - r[x]
		}
	}
}

// initChroma subsamples the w×h luma mask into chroma and returns the
// chroma mask, rounding the other way when sign is 1.
func initChroma(chroma, luma []uint8, sign, w, h int, ssVer bool) []uint8 {
	sv := 0
	if ssVer {
		sv = 1
	}
	n := (w >> 1) * (h >> sv)
	out := chroma[:n:n]
	for y := 0; y < h; y += 1 + sv {
		l, c := luma[y*w:], out[(y>>sv)*(w>>1):]
		for x := 0; x < w; x += 2 {
			sum := int(l[x]) + int(l[x+1]) + 1
			if ssVer {
				sum += int(l[w+x]) + int(l[w+x+1]) + 1
			}
			c[x>>1] = uint8((sum - sign) >> (1 + sv))
		}
	}
	return out
}

// fill2d16x2 builds the sixteen wedges of the w×h block size bs from the
// templates and the codebook, flipping those whose bit of signs is set, and
// their 4:2:2 and 4:2:0 subsamplings of either sign.
func (m *Masks) fill2d16x2(w, h int, bs levels.BlockSize, mt *master, cb *[16]wedgeCode, signs uint) {
	n444 := w * h
	n422, n420 := n444>>1, n444>>2
	masks444 := make([]uint8, 16*n444)
	masks422 := make([]uint8, 2*16*n422)
	masks420 := make([]uint8, 2*16*n420)
	b := bs - levels.BS32x32
	for n, code := range cb {
		sign := int(signs & 1)
		luma := masks444[n*n444 : (n+1)*n444 : (n+1)*n444]
		copy2d(luma, &mt[code.direction], sign == 1, w, h, 32-(w*code.xOffset>>3), 32-(h*code.yOffset>>3))
		m.wedge[levels.MaskLayout444][b][0][n] = luma
		m.wedge[levels.MaskLayout444][b][1][n] = luma
		m.wedge[levels.MaskLayout422][b][0][n] = initChroma(masks422[sign*16*n422+n*n422:], luma, 0, w, h, false)
		m.wedge[levels.MaskLayout422][b][1][n] = initChroma(masks422[(1-sign)*16*n422+n*n422:], luma, 1, w, h, false)
		m.wedge[levels.MaskLayout420][b][0][n] = initChroma(masks420[sign*16*n420+n*n420:], luma, 0, w, h, true)
		m.wedge[levels.MaskLayout420][b][1][n] = initChroma(masks420[(1-sign)*16*n420+n*n420:], luma, 1, w, h, true)
		signs >>= 1
	}
}

var iiWeights1d = [32]uint8{
	60, 52, 45, 39, 34, 30, 26, 22, 19, 17, 15, 13, 11, 10, 8, 7,
	6, 6, 5, 4, 4, 3, 3, 2, 2, 2, 2, 1, 1, 1, 1, 1,
}

// nondcIIMasks is build_nondc_ii_masks: the vertical, horizontal and
// smooth inter-intra masks of a w×h plane, the weights stepping step
// entries per sample.
func nondcIIMasks(w, h, step int) [3][]uint8 {
	n := w * h
	mask := make([]uint8, 3*n)
	maskV, maskH, maskSm := mask[:n:n], mask[n:2*n:2*n], mask[2*n:]
	for y := range h {
		off := y * w
		for x := range w {
			maskV[off+x] = iiWeights1d[y*step]
			maskSm[off+x] = iiWeights1d[min(x, y)*step]
			maskH[off+x] = iiWeights1d[x*step]
		}
	}
	return [3][]uint8{maskV, maskH, maskSm}
}

func build() *Masks {
	var mt master
	vert := [8]uint8{0, 2, 7, 21, 43, 57, 62, 64}
	odd := [8]uint8{1, 2, 6, 18, 37, 53, 60, 63}
	even := [8]uint8{1, 4, 11, 27, 46, 58, 62, 63}
	for y := range 64 {
		insertBorder(mt[wedgeVertical][y*64:], &vert, 32)
	}
	for y, ctr := 0, 48; y < 64; y, ctr = y+2, ctr-1 {
		insertBorder(mt[wedgeOblique63][y*64:], &even, ctr)
		insertBorder(mt[wedgeOblique63][(y+1)*64:], &odd, ctr-1)
	}
	transpose(&mt[wedgeOblique27], &mt[wedgeOblique63])
	transpose(&mt[wedgeHorizontal], &mt[wedgeVertical])
	hflip(&mt[wedgeOblique117], &mt[wedgeOblique63])
	hflip(&mt[wedgeOblique153], &mt[wedgeOblique27])

	m := new(Masks)
	m.fill2d16x2(32, 32, levels.BS32x32, &mt, &wedgeCodebook16Heqw, 0x7bfb)
	m.fill2d16x2(32, 16, levels.BS32x16, &mt, &wedgeCodebook16Hltw, 0x7beb)
	m.fill2d16x2(32, 8, levels.BS32x8, &mt, &wedgeCodebook16Hltw, 0x6beb)
	m.fill2d16x2(16, 32, levels.BS16x32, &mt, &wedgeCodebook16Hgtw, 0x7beb)
	m.fill2d16x2(16, 16, levels.BS16x16, &mt, &wedgeCodebook16Heqw, 0x7bfb)
	m.fill2d16x2(16, 8, levels.BS16x8, &mt, &wedgeCodebook16Hltw, 0x7beb)
	m.fill2d16x2(8, 32, levels.BS8x32, &mt, &wedgeCodebook16Hgtw, 0x7aeb)
	m.fill2d16x2(8, 16, levels.BS8x16, &mt, &wedgeCodebook16Hgtw, 0x7beb)
	m.fill2d16x2(8, 8, levels.BS8x8, &mt, &wedgeCodebook16Heqw, 0x7bfb)

	iiDC := make([]uint8, 32*32)
	for i := range iiDC {
		iiDC[i] = 32
	}
	nondc := map[[2]int][3][]uint8{
		{32, 32}: nondcIIMasks(32, 32, 1),
		{16, 32}: nondcIIMasks(16, 32, 1),
		{16, 16}: nondcIIMasks(16, 16, 2),
		{8, 32}:  nondcIIMasks(8, 32, 1),
		{8, 16}:  nondcIIMasks(8, 16, 2),
		{8, 8}:   nondcIIMasks(8, 8, 4),
		{4, 16}:  nondcIIMasks(4, 16, 2),
		{4, 8}:   nondcIIMasks(4, 8, 4),
		{4, 4}:   nondcIIMasks(4, 4, 8),
	}
	for _, a := range [...]struct {
		bs    levels.BlockSize
		sizes [levels.NMaskLayouts][2]int
	}{
		{levels.BS32x32, [3][2]int{{32, 32}, {16, 32}, {16, 16}}},
		{levels.BS32x16, [3][2]int{{32, 32}, {16, 16}, {16, 16}}},
		{levels.BS16x32, [3][2]int{{16, 32}, {8, 32}, {8, 16}}},
		{levels.BS16x16, [3][2]int{{16, 16}, {8, 16}, {8, 8}}},
		{levels.BS16x8, [3][2]int{{16, 16}, {8, 8}, {8, 8}}},
		{levels.BS8x16, [3][2]int{{8, 16}, {4, 16}, {4, 8}}},
		{levels.BS8x8, [3][2]int{{8, 8}, {4, 8}, {4, 4}}},
	} {
		for c, size := range a.sizes {
			ii := &m.ii[c][a.bs-levels.BS32x32]
			ii[levels.IIDCPred] = iiDC
			for p, mask := range nondc[size] {
				ii[levels.IIVertPred+levels.InterIntraPredMode(p)] = mask
			}
		}
	}
	return m
}
