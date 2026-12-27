package vc1

import "math/bits"

// transform is how an 8x8 block of residual is transformed: its shape in
// bits 4 and 5, and in bits 0 to 3 which of its four quadrants, left to
// right and top to bottom, a coded coefficient reaches. The codes of a
// macroblock's transform add mbLevel when the shape holds for all of its
// blocks.
type transform uint8

const (
	quadrants     transform = 0xf
	quadsTop      transform = 0x3
	quadsBottom   transform = 0xc
	quadsLeft     transform = 0x5
	quadsRight    transform = 0xa
	shapeMask     transform = 0x30
	transform8x8  transform = 0x00
	transform8x4  transform = 0x10
	transform4x8  transform = 0x20
	transform4x4  transform = 0x30
	mbLevel       transform = 0x40
	shapeBitShift           = 4
)

func (t transform) shape() transform { return t & shapeMask }

// ttmbTypes are what the codes of a macroblock's transform type (TTMB)
// stand for, in the order of tables 54 to 56. The first ttblkCount are
// those of a block's (TTBLK).
var ttmbTypes = [...]transform{
	transform8x8 | quadrants,
	transform8x4 | quadsBottom, transform8x4 | quadsTop, transform8x4 | quadrants,
	transform4x8 | quadsRight, transform4x8 | quadsLeft, transform4x8 | quadrants,
	transform4x4,
	mbLevel | transform8x8 | quadrants,
	mbLevel | transform8x4 | quadsBottom, mbLevel | transform8x4 | quadsTop, mbLevel | transform8x4 | quadrants,
	mbLevel | transform4x8 | quadsRight, mbLevel | transform4x8 | quadsLeft, mbLevel | transform4x8 | quadrants,
	mbLevel | transform4x4,
}

// ttmbCodes are tables 54 to 56, by rateClass.
var ttmbCodes = [...][]code{
	{
		{0b11, 2},
		{0b101110, 6},
		{0b1011111, 7},
		{0b00, 2},
		{0b10110, 5},
		{0b10101, 5},
		{0b01, 2},
		{0b100, 3},
		{0b10100, 5},
		{0b1011110001, 10},
		{0b101111001, 9},
		{0b101111011, 9},
		{0b101111000000, 12},
		{0b101111000001, 12},
		{0b10111100001, 11},
		{0b101111010, 9},
	},
	{
		{0b110, 3},
		{0b0110, 4},
		{0b0011, 4},
		{0b0111, 4},
		{0b1111, 4},
		{0b1110, 4},
		{0b000, 3},
		{0b010, 3},
		{0b10, 2},
		{0b0010100, 7},
		{0b0010001, 7},
		{0b001011, 6},
		{0b001001, 6},
		{0b00100001, 8},
		{0b0010101, 7},
		{0b00100000, 8},
	},
	{
		{0b110, 3},
		{0b000, 3},
		{0b1110, 4},
		{0b00101, 5},
		{0b010, 3},
		{0b011, 3},
		{0b0011, 4},
		{0b1111, 4},
		{0b10, 2},
		{0b0010000001, 10},
		{0b00100001, 8},
		{0b001001, 6},
		{0b00100000001, 11},
		{0b001000001, 9},
		{0b0010001, 7},
		{0b00100000000, 11},
	},
}

// ttblkCodes are tables 62 to 64, by rateClass.
var ttblkCodes = [...][]code{
	{{0b11, 2}, {0b10001, 5}, {0b10000, 5}, {0b00, 2}, {0b10010, 5}, {0b10011, 5}, {0b01, 2}, {0b101, 3}},
	{{0b11, 2}, {0b1000, 4}, {0b1001, 4}, {0b011, 3}, {0b000, 3}, {0b001, 3}, {0b101, 3}, {0b010, 3}},
	{{0b01, 2}, {0b100, 3}, {0b1011, 4}, {0b1010, 4}, {0b110, 3}, {0b111, 3}, {0b000, 3}, {0b001, 3}},
}

// subblkCodes are tables 65 to 67, by rateClass: the codes of the coded
// quadrants of a 4x4 transform, from the pattern 1 to 15 whose highest
// bit is the first quadrant.
var subblkCodes = [...][]code{
	{
		{0b01110, 5},
		{0b01100, 5},
		{0b00111, 5},
		{0b01011, 5},
		{0b01001, 5},
		{0b011010, 6},
		{0b0010, 4},
		{0b01010, 5},
		{0b011011, 6},
		{0b01000, 5},
		{0b0000, 4},
		{0b00110, 5},
		{0b0001, 4},
		{0b01111, 5},
		{0b1, 1},
	},
	{
		{0b1110, 4},
		{0b000, 3},
		{0b1000, 4},
		{0b1111, 4},
		{0b1010, 4},
		{0b00100, 5},
		{0b10111, 5},
		{0b1101, 4},
		{0b00101, 5},
		{0b1001, 4},
		{0b11001, 5},
		{0b0011, 4},
		{0b11000, 5},
		{0b10110, 5},
		{0b01, 2},
	},
	{
		{0b101, 3},
		{0b110, 3},
		{0b0010, 4},
		{0b010, 3},
		{0b1000, 4},
		{0b00000, 5},
		{0b11100, 5},
		{0b011, 3},
		{0b00001, 5},
		{0b0011, 4},
		{0b11101, 5},
		{0b0001, 4},
		{0b10011, 5},
		{0b10010, 5},
		{0b1111, 4},
	},
}

// subblkTransform is the transform of symbol s of subblkCodes.
func subblkTransform(s int) transform {
	return transform4x4 | transform(bits.Reverse8(uint8(s+1))>>4) //nolint:gosec // at most 15
}

// rateClass picks among the tables of transform types by PQUANT.
func rateClass(pquant int) int {
	switch {
	case pquant < 5:
		return 0
	case pquant < 13:
		return 1
	}
	return 2
}

const (
	tileSymbols  = 6
	tileHalf     = tileSymbols / 2
	tileFull     = 1<<tileSymbols - 1
	tileHalfCode = 0b00010
	tileMostCode = 0b00011
	tileEscape   = 5
)

// tile6Codes is table 81, the code of a tile of six symbols by its bits
// k: tiles of one and two set bits are numbered in the order of k, a tile
// of three follows an escape in five bits, and one of more follows another
// as its complement.
func tile6Codes() []code {
	codes := make([]code, tileFull+1)
	codes[0] = code{1, 1}
	next := [...]code{1: {0b0010, 4}, 2: {0, 8}}
	for k := 1; k < tileFull; k++ {
		n := bits.OnesCount(uint(k))
		if n < tileHalf {
			codes[k] = next[n]
			next[n].bits++
		}
	}
	for k := range codes {
		low := uint32(k) & (1<<tileEscape - 1)
		switch n := bits.OnesCount(uint(k)); {
		case n == tileHalf:
			codes[k] = code{tileHalfCode<<tileEscape | low, 2 * tileEscape}
		case n > tileHalf:
			c := codes[tileFull-k]
			codes[k] = code{tileMostCode<<c.size | c.bits, tileEscape + c.size}
		}
	}
	return codes
}
