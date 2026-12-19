package dv

import (
	"fmt"
	"image"
	"sync"
)

const (
	difBlockBytes     = 80
	difSequenceBlocks = 150
	difSequenceBytes  = difBlockBytes * difSequenceBlocks
	leadingBlocks     = 6
	audioRun          = 15

	segmentMacroblocks    = 5
	superblockMacroblocks = 27
	superblockColumns     = 5
	superblockWidth       = 144
	frameWidth            = 720
	lines525              = 480
	lines625              = 576
	sequences60Hz         = 10
	sequences50Hz         = 12
	blockSize             = 8
)

// System is the television system a frame is of.
type System uint8

// The systems: 525 lines at 59.94 fields a second and 625 at 50, which
// DV25 and DVCPRO50 code, and the 1080/60i (1035/60i coded on the same
// 1080 lines), 1080/50i, 720/60p and 720/50p of DVCPRO HD.
const (
	System525 System = iota + 1
	System625
	System1080i60
	System1035i60
	System1080i50
	System720p60
	System720p50
)

var systemNames = [...]string{
	System525:     "525/60",
	System625:     "625/50",
	System1080i60: "1080/60i",
	System1035i60: "1035/60i",
	System1080i50: "1080/50i",
	System720p60:  "720/60p",
	System720p50:  "720/50p",
}

func (s System) String() string {
	if int(s) < len(systemNames) && systemNames[s] != "" {
		return systemNames[s]
	}
	return fmt.Sprintf("System(%d)", uint8(s))
}

// systemSpec is a system's picture, the DIF sequences of a channel, the
// fewest and most channels a video frame takes, the video frames a DIF
// frame carries, and for DVCPRO HD its shuffling and weights.
type systemSpec struct {
	width, lines int
	sequences    int
	channels     [2]int
	videoFrames  int
	shuffle      hdShuffle
	weights      *[2][blockCoefficients]float32
}

func (s systemSpec) hd() bool { return s.shuffle != nil }

const (
	width1080i60 = 1280
	width1080i50 = 1440
	width720     = 960
	lines1080    = 1080
	lines720     = 720
	hdChannels   = 4
)

var systems = [...]systemSpec{
	System525:     {width: frameWidth, lines: lines525, sequences: sequences60Hz, channels: [2]int{1, 2}, videoFrames: 1},
	System625:     {width: frameWidth, lines: lines625, sequences: sequences50Hz, channels: [2]int{1, 2}, videoFrames: 1},
	System1080i60: {width: width1080i60, lines: lines1080, sequences: sequences60Hz, channels: [2]int{hdChannels, hdChannels}, videoFrames: 1, shuffle: raster1080i60{}, weights: weights1080},
	System1035i60: {width: width1080i60, lines: lines1080, sequences: sequences60Hz, channels: [2]int{hdChannels, hdChannels}, videoFrames: 1, shuffle: raster1080i60{}, weights: weights1080},
	System1080i50: {width: width1080i50, lines: lines1080, sequences: sequences50Hz, channels: [2]int{hdChannels, hdChannels}, videoFrames: 1, shuffle: raster1080i50{}, weights: weights1080},
	System720p60:  {width: width720, lines: lines720, sequences: sequences60Hz, channels: [2]int{hdChannels / 2, hdChannels / 2}, videoFrames: 2, shuffle: raster720{}, weights: weights720},
	System720p50:  {width: width720, lines: lines720, sequences: sequences50Hz, channels: [2]int{hdChannels / 2, hdChannels / 2}, videoFrames: 2, shuffle: raster720{}, weights: weights720},
}

type format struct {
	system          System
	ratio           image.YCbCrSubsampleRatio
	channels, first int
}

type plane uint8

const (
	planeY plane = iota
	planeCb
	planeCr
)

// BT.1618-1 Fig. 16: the 4x16 chroma block of a rightmost 4:1:1 macroblock.
type placement struct {
	plane  plane
	dx, dy int
	folded bool
}

type blockArea struct {
	start, end           int
	extraStart, extraEnd int
}

type macroblockKind struct {
	blocks     []placement
	fieldPairs bool
}

var (
	luma2x2    = []placement{{planeY, 0, 0, false}, {planeY, 8, 0, false}, {planeY, 0, 8, false}, {planeY, 8, 8, false}}
	chromaPair = []placement{{planeCr, 0, 0, false}, {planeCb, 0, 0, false}}

	kind411 = macroblockKind{blocks: []placement{
		{planeY, 0, 0, false},
		{planeY, 8, 0, false},
		{planeY, 16, 0, false},
		{planeY, 24, 0, false},
		chromaPair[0], chromaPair[1],
	}}
	kind411Edge = macroblockKind{blocks: append(luma2x2[:4:4], placement{planeCr, 0, 0, true}, placement{planeCb, 0, 0, true})}
	kind420     = macroblockKind{blocks: append(luma2x2[:4:4], chromaPair...)}
	kind422     = macroblockKind{blocks: []placement{{planeY, 0, 0, false}, {planeY, 8, 0, false}, chromaPair[0], chromaPair[1]}}

	areas6 = []blockArea{{4, 18, 0, 0}, {18, 32, 0, 0}, {32, 46, 0, 0}, {46, 60, 0, 0}, {60, 70, 0, 0}, {70, 80, 0, 0}}
	areas4 = []blockArea{{4, 18, 20, 32}, {32, 46, 48, 60}, {60, 70, 0, 0}, {70, 80, 0, 0}}
)

const maxBlocks = 8

type macroblock struct {
	offset int
	x, y   int
	kind   *macroblockKind
}

type layout struct {
	macroblocks []macroblock
	coding      coding
}

// BT.1618-1 § 2.1.6, Table 19.
var (
	segmentRowOffsets = [segmentMacroblocks]int{2, 6, 8, 0, 4}
	segmentColumns    = [segmentMacroblocks]int{2, 1, 3, 0, 4}
)

func newLayout(f format) *layout {
	if systems[f.system].hd() {
		return newHDLayout(f)
	}
	seqs := systems[f.system].sequences
	l := &layout{macroblocks: make([]macroblock, 0, f.channels*seqs*superblockMacroblocks*segmentMacroblocks), coding: sdCoding{areas6}}
	if f.ratio == image.YCbCrSubsampleRatio422 {
		l.coding = sdCoding{areas4}
	}
	for c := range f.channels {
		for s := range seqs {
			for k := range superblockMacroblocks {
				for q := range segmentMacroblocks {
					row := f.channels*((s+segmentRowOffsets[q])%seqs) + c
					x, y, kind := f.place(row, segmentColumns[q], k)
					l.macroblocks = append(l.macroblocks, macroblock{offset: videoBlockOffset(c*seqs+s, segmentMacroblocks*k+q), x: x, y: y, kind: kind})
				}
			}
		}
	}
	return l
}

func videoBlockOffset(sequence, block int) int {
	return (sequence*difSequenceBlocks + leadingBlocks + block/audioRun*(audioRun+1) + 1 + block%audioRun) * difBlockBytes
}

// BT.1618-1 Figs 21 to 26; 4:2:0 as US 5,585,930 Fig. 11.
func (f format) place(row, col, k int) (x, y int, kind *macroblockKind) {
	if f.ratio == image.YCbCrSubsampleRatio411 {
		return place411(row, col, k)
	}
	height, kind := 8, &kind422
	if f.ratio == image.YCbCrSubsampleRatio420 {
		height, kind = 16, &kind420
	}
	c, r := k/3, k%3
	if c%2 == 1 {
		r = 2 - r
	}
	return col*superblockWidth + c*16, (row*3 + r) * height, kind
}

// BT.1618-1 Fig. 26.
func place411(row, col, k int) (x, y int, kind *macroblockKind) {
	const (
		width     = 32
		rows      = 6
		fullLines = rows * blockSize
		half      = superblockMacroblocks - 3
	)
	top := row * fullLines
	snake := func(base, i int, downFirst bool) (int, int, *macroblockKind) {
		c, r := i/rows, i%rows
		if (c%2 == 1) == downFirst {
			r = rows - 1 - r
		}
		return (base + c) * width, top + r*blockSize, &kind411
	}
	base := col / 2 * 9
	switch {
	case col%2 == 1 && k < 3:
		return (base + 4) * width, top + (3+k)*blockSize, &kind411
	case col%2 == 1:
		return snake(base+5, k-3, false)
	case k < half:
		return snake(base, k, true)
	case col == superblockColumns-1:
		return frameWidth - 16, top + (k-half)*16, &kind411Edge
	}
	return (base + 4) * width, top + (k-half)*blockSize, &kind411
}

var (
	layoutsMu sync.Mutex
	layouts   = map[format]*layout{}
)

func layoutOf(f format) *layout {
	layoutsMu.Lock()
	defer layoutsMu.Unlock()
	l, ok := layouts[f]
	if !ok {
		l = newLayout(f)
		layouts[f] = l
	}
	return l
}
