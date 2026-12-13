package confined

import "encoding/binary"

// expand565 is a 5:6:5 colour as eight bits a component.
func expand565(c uint16) [3]int {
	r, g, b := int(c>>11), int(c>>5&0x3f), int(c&0x1f)
	return [3]int{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2}
}

// decodeBC1 decodes a BC1 colour block: two 5:6:5 endpoints and two
// bits a texel choosing them or a third of the way between, or (where
// the first endpoint is not the greater, in a punch-through block)
// halfway between and transparent black. A BC2 or BC3 colour block is
// always of four colours, an opaque block.
//
// BC1 to BC5 (S3TC and RGTC; DXT1 to DXT5, ATI1 and ATI2): 4 x 4 texel
// blocks of eight or 16 bytes.
func decodeBC1(block []byte, alpha blockAlpha, out *[16][4]uint8) {
	opaque := alpha == opaqueBlock
	c0, c1 := binary.LittleEndian.Uint16(block), binary.LittleEndian.Uint16(block[2:])
	e0, e1 := expand565(c0), expand565(c1)
	var palette [4][4]uint8
	for k := range 3 {
		palette[0][k], palette[1][k] = uint8(e0[k]), uint8(e1[k]) //nolint:gosec // eight bits
		if opaque || c0 > c1 {
			palette[2][k] = uint8((2*e0[k] + e1[k]) / 3) //nolint:gosec // eight bits
			palette[3][k] = uint8((e0[k] + 2*e1[k]) / 3) //nolint:gosec // eight bits
		} else {
			palette[2][k] = uint8((e0[k] + e1[k]) / 2) //nolint:gosec // eight bits
		}
	}
	palette[0][3], palette[1][3], palette[2][3] = 255, 255, 255
	if opaque || c0 > c1 {
		palette[3][3] = 255
	}
	bits := binary.LittleEndian.Uint32(block[4:])
	for t := range 16 {
		out[t] = palette[bits>>(2*t)&3]
	}
}

// decodeBC2 decodes a BC2 block: four bits of alpha a texel, then a
// colour block.
func decodeBC2(block []byte, out *[16][4]uint8) {
	decodeBC1(block[8:], opaqueBlock, out)
	for t := range 16 {
		a := block[t/2] >> (4 * (t % 2)) & 0xf
		out[t][3] = a<<4 | a
	}
}

// decodeBC3 decodes a BC3 block: a BC4 block of alpha, then a colour
// block.
func decodeBC3(block []byte, out *[16][4]uint8) {
	decodeBC1(block[8:], opaqueBlock, out)
	var alpha [16]float32
	decodeBC4(block, unsignedChannel, &alpha)
	for t := range 16 {
		out[t][3] = unitByte(alpha[t])
	}
}

// decodeBC4 decodes a BC4 block of one channel, as 0..1 (signed, as
// -1..1): two eight-bit endpoints and three bits a texel choosing them
// or a seventh of the way between, or (where the first is not the
// greater) a fifth of the way between, the least and the greatest; an
// unsigned one's steps in whole bytes, rounded down.
func decodeBC4(block []byte, sign channelSign, out *[16]float32) {
	a, b, scale, least := int(block[0]), int(block[1]), 255, 0
	if sign == signedChannel {
		a, b, scale, least = max(int(int8(block[0])), -127), max(int(int8(block[1])), -127), 127, -127 //nolint:gosec // the endpoints' signed bytes
	}
	palette := [8]int{a, b}
	if a > b {
		for i := 1; i < 7; i++ {
			palette[i+1] = ((7-i)*a + i*b) / 7
		}
	} else {
		for i := 1; i < 5; i++ {
			palette[i+1] = ((5-i)*a + i*b) / 5
		}
		palette[6], palette[7] = least, scale
	}
	bits := uint64(0)
	for i := 7; i >= 2; i-- {
		bits = bits<<8 | uint64(block[i])
	}
	for t := range 16 {
		out[t] = float32(palette[bits>>(3*t)&7]) / float32(scale)
	}
}

// unitByte is a 0..1 value as a byte, rounded.
func unitByte(v float32) uint8 {
	return clampByte(float64(float64(v) * 255))
}
