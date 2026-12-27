package theora

// zigzag is the natural index of each coefficient in zig-zag order
// (Theora I specification section 2.6).
var zigzag = [blockCoeffs]uint8{
	0, 1, 8, 16, 9, 2, 3, 10,
	17, 24, 32, 25, 18, 11, 4, 5,
	12, 19, 26, 33, 40, 48, 41, 34,
	27, 20, 13, 6, 7, 14, 21, 28,
	35, 42, 49, 56, 57, 50, 43, 36,
	29, 22, 15, 23, 30, 37, 44, 51,
	58, 59, 52, 45, 38, 31, 39, 46,
	53, 60, 61, 54, 47, 55, 62, 63,
}

// runLength is a run length code's least run and extra bits.
type runLength struct {
	start int
	extra uint
}

// runCode is a code of the runs of equal bits in a bit string: a length
// is coded in as many one bits as its index here, ended by a zero but
// for the last. After a run of reread bits the next run's bit is read
// rather than the other one taken.
type runCode struct {
	lengths []runLength
	reread  int
}

// The codes of sections 7.2.1 and 7.2.2.
var (
	longRuns  = runCode{lengths: []runLength{{1, 0}, {2, 1}, {4, 1}, {6, 2}, {10, 3}, {18, 4}, {34, 12}}, reread: 4129}
	shortRuns = runCode{lengths: []runLength{{1, 1}, {3, 1}, {5, 1}, {7, 2}, {11, 2}, {15, 4}}}
)

// mode is a macro block's coding mode (section 7.4).
type mode uint8

const (
	interNoMV mode = iota
	intra
	interMV
	interMVLast
	interMVLast2
	interGoldenNoMV
	interGoldenMV
	interMVFour
	modeCount
)

// reference is the frame a block is predicted from.
type reference uint8

const (
	refNone reference = iota
	refPrevious
	refGolden
	refCount
)

// modeReference is each mode's reference (section 7.8.1).
var modeReference = [modeCount]reference{
	interNoMV:       refPrevious,
	intra:           refNone,
	interMV:         refPrevious,
	interMVLast:     refPrevious,
	interMVLast2:    refPrevious,
	interGoldenNoMV: refGolden,
	interGoldenMV:   refGolden,
	interMVFour:     refPrevious,
}

const (
	modeBits         = 3
	schemeInStream   = 0
	schemeDirect     = 7
	longestModeUnary = int(modeCount) - 1
)

// modeSchemes are the modes schemes 1 to 6 give the codes, the most
// frequent first (section 7.4).
var modeSchemes = [schemeDirect][modeCount]mode{
	1: {interMVLast, interMVLast2, interMV, interNoMV, intra, interGoldenNoMV, interGoldenMV, interMVFour},
	2: {interMVLast, interMVLast2, interNoMV, interMV, intra, interGoldenNoMV, interGoldenMV, interMVFour},
	3: {interMVLast, interMV, interMVLast2, interNoMV, intra, interGoldenNoMV, interGoldenMV, interMVFour},
	4: {interMVLast, interMV, interNoMV, interMVLast2, intra, interGoldenNoMV, interGoldenMV, interMVFour},
	5: {interNoMV, interMVLast, interMVLast2, interMV, intra, interGoldenNoMV, interGoldenMV, interMVFour},
	6: {interNoMV, interGoldenNoMV, interMVLast, interMVLast2, interMV, intra, interGoldenMV, interMVFour},
}

// The DCT tokens (sections 7.7.1 and 7.7.2): endTokens end the block and
// others after it, the next two are runs of zeros, and the rest a value
// after a run of zeros.
const (
	endTokens   = 7
	firstValue  = 9
	tokenValues = 1<<tokenBits - firstValue
)

// endToken is a run of blocks that end: its least length and the extra
// bits past it.
type endToken struct {
	start int
	extra uint
}

var endRuns = [endTokens]endToken{{1, 0}, {2, 0}, {3, 0}, {4, 2}, {8, 3}, {16, 4}, {0, 12}}

// zeroRunBits are the extra bits of the tokens for runs of zeros.
var zeroRunBits = [firstValue - endTokens]uint{3, 6}

// valueToken is a value after a run of zeros: its sign bit where it has
// one, then the extra bits of its magnitude and of its run, past their
// least.
type valueToken struct {
	magnitude     int16
	signed        bool
	magnitudeBits uint
	run           uint8
	runBits       uint
}

var valueTokens = [tokenValues]valueToken{
	{magnitude: 1},
	{magnitude: -1},
	{magnitude: 2},
	{magnitude: -2},
	{magnitude: 3, signed: true},
	{magnitude: 4, signed: true},
	{magnitude: 5, signed: true},
	{magnitude: 6, signed: true},
	{magnitude: 7, signed: true, magnitudeBits: 1},
	{magnitude: 9, signed: true, magnitudeBits: 2},
	{magnitude: 13, signed: true, magnitudeBits: 3},
	{magnitude: 21, signed: true, magnitudeBits: 4},
	{magnitude: 37, signed: true, magnitudeBits: 5},
	{magnitude: 69, signed: true, magnitudeBits: 9},
	{magnitude: 1, signed: true, run: 1},
	{magnitude: 1, signed: true, run: 2},
	{magnitude: 1, signed: true, run: 3},
	{magnitude: 1, signed: true, run: 4},
	{magnitude: 1, signed: true, run: 5},
	{magnitude: 1, signed: true, run: 6, runBits: 2},
	{magnitude: 1, signed: true, run: 10, runBits: 3},
	{magnitude: 2, signed: true, magnitudeBits: 1, run: 1},
	{magnitude: 2, signed: true, magnitudeBits: 1, run: 2, runBits: 1},
}

// The Huffman tables come in groups of 16, chosen by the token's index
// (section 7.7.3).
const (
	tableIndexBits = 4
	tablesPerGroup = 1 << tableIndexBits
)

// groupEnds are the token indices each group ends before.
var groupEnds = [...]int{1, 6, 15, 28, blockCoeffs}

// The neighbours a DC coefficient is predicted from.
const (
	left = 1 << iota
	downLeft
	down
	downRight
	neighbours = iota
)

// dcWeight weighs the neighbours in a DC predictor, in that order.
type dcWeight struct {
	weights [neighbours]int32
	divisor int32
}

// dcWeights are the weights by the set of neighbours there are (section
// 7.8.1).
var dcWeights = [1 << neighbours]dcWeight{
	left:                               {[neighbours]int32{1, 0, 0, 0}, 1},
	downLeft:                           {[neighbours]int32{0, 1, 0, 0}, 1},
	left | downLeft:                    {[neighbours]int32{1, 0, 0, 0}, 1},
	down:                               {[neighbours]int32{0, 0, 1, 0}, 1},
	left | down:                        {[neighbours]int32{1, 0, 1, 0}, 2},
	downLeft | down:                    {[neighbours]int32{0, 0, 1, 0}, 1},
	left | downLeft | down:             {[neighbours]int32{29, -26, 29, 0}, 32},
	downRight:                          {[neighbours]int32{0, 0, 0, 1}, 1},
	left | downRight:                   {[neighbours]int32{75, 0, 0, 53}, 128},
	downLeft | downRight:               {[neighbours]int32{0, 1, 0, 1}, 2},
	left | downLeft | downRight:        {[neighbours]int32{75, 0, 0, 53}, 128},
	down | downRight:                   {[neighbours]int32{0, 0, 1, 0}, 1},
	left | down | downRight:            {[neighbours]int32{75, 0, 0, 53}, 128},
	downLeft | down | downRight:        {[neighbours]int32{0, 3, 10, 3}, 16},
	left | downLeft | down | downRight: {[neighbours]int32{29, -26, 29, 0}, 32},
}
