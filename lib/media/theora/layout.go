package theora

import "github.com/stubbedev/lys/lib/media/internal/theorahead"

const (
	planes          = 3
	blockSize       = 8
	macroblockSize  = 16
	superblockSize  = 4
	lumaBlocks      = 4
	maxMacroBlocks  = 12
	macroPerSuper   = 2
	blockCoeffs     = 64
	macroblockPitch = macroblockSize / blockSize
)

// plane is one colour plane of a frame, its rows top to bottom. The
// specification counts rows from the bottom: row y starts at row(y), the
// one above it at row(y)-width.
type plane struct {
	pix           []uint8
	width, height int
}

func (p *plane) row(y int) int { return (p.height - 1 - y) * p.width }

type frame [planes]plane

// planeLayout is a plane's blocks: indexed from first in raster order,
// the bottom row first.
type planeLayout struct {
	first         int
	width, height int
}

func (p planeLayout) blocks() int { return p.width * p.height }

// macroblock is the blocks of a macro block in raster order, those of
// the luma plane, then of each chroma plane.
type macroblock [maxMacroBlocks]int32

// layout is where the blocks of a frame lie. A block is named by its
// raster index within its plane, the planes one after another.
type layout struct {
	planes [planes]planeLayout
	// order is the blocks in coded order, superblocks where in it each
	// super block ends.
	order       []int32
	superblocks []int32
	// macroblocks are in coded order, each chroma blocks a chroma plane.
	macroblocks []macroblock
	chroma      int
}

// The Hilbert curves blocks take through a super block and macro blocks
// through the luma plane's (Theora I specification sections 2.3 and
// 2.4), as column and row from the lower left.
var (
	blockCurve = [superblockSize * superblockSize][2]int{
		{0, 0},
		{1, 0},
		{1, 1},
		{0, 1},
		{0, 2},
		{0, 3},
		{1, 3},
		{1, 2},
		{2, 2},
		{2, 3},
		{3, 3},
		{3, 2},
		{3, 1},
		{2, 1},
		{2, 0},
		{3, 0},
	}
	macroblockCurve = [macroPerSuper * macroPerSuper][2]int{{0, 0}, {0, 1}, {1, 1}, {1, 0}}
)

func newLayout(info theorahead.Info) layout {
	xs, ys := info.Format.Shifts()
	mbw, mbh := info.CodedWidth/macroblockSize, info.CodedHeight/macroblockSize
	luma := planeLayout{width: mbw * macroblockPitch, height: mbh * macroblockPitch}
	chroma := planeLayout{first: luma.blocks(), width: luma.width >> xs, height: luma.height >> ys}
	second := chroma
	second.first += chroma.blocks()
	l := layout{
		planes:      [planes]planeLayout{luma, chroma, second},
		order:       make([]int32, 0, second.first+second.blocks()),
		macroblocks: make([]macroblock, 0, mbw*mbh),
		chroma:      lumaBlocks >> (xs + ys),
	}
	for _, p := range l.planes {
		for sy := 0; sy < p.height; sy += superblockSize {
			for sx := 0; sx < p.width; sx += superblockSize {
				for _, at := range blockCurve {
					if x, y := sx+at[0], sy+at[1]; x < p.width && y < p.height {
						l.order = append(l.order, int32(p.first+y*p.width+x)) //nolint:gosec // MaxPixels bounds the blocks
					}
				}
				l.superblocks = append(l.superblocks, int32(len(l.order))) //nolint:gosec // MaxPixels bounds the blocks
			}
		}
	}
	for sy := 0; sy < mbh; sy += macroPerSuper {
		for sx := 0; sx < mbw; sx += macroPerSuper {
			for _, at := range macroblockCurve {
				if x, y := sx+at[0], sy+at[1]; x < mbw && y < mbh {
					l.macroblocks = append(l.macroblocks, l.macroblock(x, y, xs, ys))
				}
			}
		}
	}
	return l
}

// macroblock is the blocks of the macro block at column x and row y.
func (l *layout) macroblock(x, y int, xs, ys uint) macroblock {
	var m macroblock
	n := 0
	for i, p := range l.planes {
		w, h := macroblockPitch, macroblockPitch
		if i > 0 {
			w, h = w>>xs, h>>ys
		}
		for by := range h {
			for bx := range w {
				m[n] = int32(p.first + (y*h+by)*p.width + x*w + bx) //nolint:gosec // MaxPixels bounds the blocks
				n++
			}
		}
	}
	return m
}

func (l *layout) newFrame() *frame {
	var f frame
	for i, p := range l.planes {
		w, h := p.width*blockSize, p.height*blockSize
		f[i] = plane{pix: make([]uint8, w*h), width: w, height: h}
	}
	return &f
}
