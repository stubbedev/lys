package confined

import "encoding/binary"

// etc1Modifiers are the intensity modifiers of the individual and
// differential modes, by table; a punch-through block that is not
// opaque has 0 for the first two and the third transparent.
var etc1Modifiers = [8][4]int{
	{2, 8, -2, -8},
	{5, 17, -5, -17},
	{9, 29, -9, -29},
	{13, 42, -13, -42},
	{18, 60, -18, -60},
	{24, 80, -24, -80},
	{33, 106, -33, -106},
	{47, 183, -47, -183},
}

// etc2Distances are the distances of the T and H modes.
var etc2Distances = [8]int{3, 6, 11, 16, 23, 32, 41, 64}

// eacModifiers are EAC's modifiers, by table.
var eacModifiers = [16][8]int{
	{-3, -6, -9, -15, 2, 5, 8, 14},
	{-3, -7, -10, -13, 2, 6, 9, 12},
	{-2, -5, -8, -13, 1, 4, 7, 12},
	{-2, -4, -6, -13, 1, 3, 5, 12},
	{-3, -6, -8, -12, 2, 5, 7, 11},
	{-3, -7, -9, -11, 2, 6, 8, 10},
	{-4, -7, -8, -11, 3, 6, 7, 10},
	{-3, -5, -8, -11, 2, 4, 7, 10},
	{-2, -6, -8, -10, 1, 5, 7, 9},
	{-2, -5, -8, -10, 1, 4, 7, 9},
	{-2, -4, -8, -10, 1, 3, 7, 9},
	{-2, -5, -7, -10, 1, 4, 6, 9},
	{-3, -4, -7, -10, 2, 3, 6, 9},
	{-1, -2, -3, -10, 0, 1, 2, 9},
	{-4, -6, -8, -9, 3, 5, 7, 8},
	{-3, -5, -7, -9, 2, 4, 6, 8},
}

// etcDeltas are the differential mode's three-bit signed deltas.
var etcDeltas = [8]int{0, 1, 2, 3, -4, -3, -2, -1}

func ext4(v int) int { return v<<4 | v }
func ext5(v int) int { return v<<3 | v>>2 }
func ext6(v int) int { return v<<2 | v>>4 }
func ext7(v int) int { return v<<1 | v>>6 }

func clamp255(v int) uint8 { return uint8(min(max(v, 0), 255)) }

// decodeETC2 decodes an ETC2 RGB block (punch-through alpha where
// punch says) into 16 texels of RGBA: the individual and differential
// modes of ETC1, and the T, H and planar modes a differential block's
// overflowing red, green or blue select.
//
// ETC1, ETC2 and EAC (the Khronos Data Format Specification's chapters
// of those names): 4 x 4 texel blocks of eight bytes, their texel
// indices column by column. An ETC1 block decodes as the ETC2 block it
// also is.
func decodeETC2(b []byte, alpha blockAlpha, out *[16][4]uint8) {
	punch := alpha == punchThroughBlock
	diff := b[3]&2 != 0
	opaque := !punch || diff
	r, g, bl := int(b[0]>>3)+etcDeltas[b[0]&7], int(b[1]>>3)+etcDeltas[b[1]&7], int(b[2]>>3)+etcDeltas[b[2]&7]
	indices := binary.BigEndian.Uint32(b[4:])
	index := func(x, y int) int {
		bit := y + 4*x
		return int(indices>>(15+bit)&2 | indices>>bit&1)
	}
	set := func(t int, c [3]int, transparent bool) {
		if transparent {
			out[t] = [4]uint8{}
			return
		}
		out[t] = [4]uint8{clamp255(c[0]), clamp255(c[1]), clamp255(c[2]), 255}
	}
	switch {
	case !diff && !punch:
		var base [2][3]int
		for k := range 3 {
			base[0][k], base[1][k] = ext4(int(b[k]>>4)), ext4(int(b[k]&0xf))
		}
		etcSubblocks(b, base, opaque, index, set)
	case r < 0 || r > 31:
		base := [2][3]int{
			{ext4(int(b[0]>>3&3)<<2 | int(b[0]&3)), ext4(int(b[1] >> 4)), ext4(int(b[1] & 0xf))},
			{ext4(int(b[2] >> 4)), ext4(int(b[2] & 0xf)), ext4(int(b[3] >> 4))},
		}
		d := etc2Distances[int(b[3]>>2&3)<<1|int(b[3]&1)]
		paint := [4][3]int{base[0], add(base[1], d), base[1], add(base[1], -d)}
		etcPaint(paint, opaque, index, set)
	case g < 0 || g > 31:
		base := [2][3]int{
			{ext4(int(b[0] >> 3 & 0xf)), ext4(int(b[0]&7)<<1 | int(b[1]>>4&1)), ext4(int(b[1]&8) | int(b[1]&3)<<1 | int(b[2]>>7))},
			{ext4(int(b[2] >> 3 & 0xf)), ext4(int(b[2]&7)<<1 | int(b[3]>>7)), ext4(int(b[3] >> 3 & 0xf))},
		}
		v0 := base[0][0]<<16 | base[0][1]<<8 | base[0][2]
		v1 := base[1][0]<<16 | base[1][1]<<8 | base[1][2]
		k := int(b[3]&4) | int(b[3]&1)<<1
		if v0 >= v1 {
			k |= 1
		}
		d := etc2Distances[k]
		paint := [4][3]int{add(base[0], d), add(base[0], -d), add(base[1], d), add(base[1], -d)}
		etcPaint(paint, opaque, index, set)
	case bl < 0 || bl > 31:
		o := [3]int{ext6(int(b[0] >> 1 & 0x3f)), ext7(int(b[0]&1)<<6 | int(b[1]>>1&0x3f)), ext6(int(b[1]&1)<<5 | int(b[2]&0x18) | int(b[2]&3)<<1 | int(b[3]>>7))}
		hc := [3]int{ext6(int(b[3]&0x7c)>>1 | int(b[3]&1)), ext7(int(b[4] >> 1 & 0x7f)), ext6(int(b[4]&1)<<5 | int(b[5]>>3&0x1f))}
		vc := [3]int{ext6(int(b[5]&7)<<3 | int(b[6]>>5&7)), ext7(int(b[6]&0x1f)<<2 | int(b[7]>>6&3)), ext6(int(b[7] & 0x3f))}
		for y := range 4 {
			for x := range 4 {
				var c [3]int
				for k := range 3 {
					c[k] = (x*(hc[k]-o[k]) + y*(vc[k]-o[k]) + 4*o[k] + 2) >> 2
				}
				set(4*y+x, c, false)
			}
		}
	default:
		var base [2][3]int
		for k, v := range [3]int{r, g, bl} {
			base[0][k], base[1][k] = ext5(int(b[k]>>3)), ext5(v)
		}
		etcSubblocks(b, base, opaque, index, set)
	}
}

// add is c with d added to each component.
func add(c [3]int, d int) [3]int { return [3]int{c[0] + d, c[1] + d, c[2] + d} }

// etcSubblocks draws the individual and differential modes: two
// subblocks (side by side, or one over the other where flipped), each
// its base colour moved by its table's modifier.
func etcSubblocks(b []byte, base [2][3]int, opaque bool, index func(x, y int) int, set func(int, [3]int, bool)) {
	tables := [2]int{int(b[3] >> 5 & 7), int(b[3] >> 2 & 7)}
	flipped := b[3]&1 != 0
	for y := range 4 {
		for x := range 4 {
			sub := 0
			if (flipped && y >= 2) || (!flipped && x >= 2) {
				sub = 1
			}
			i := index(x, y)
			m := etc1Modifiers[tables[sub]][i]
			if !opaque {
				if i == 2 {
					set(4*y+x, [3]int{}, true)
					continue
				}
				if i == 0 {
					m = 0
				}
			}
			set(4*y+x, add(base[sub], m), false)
		}
	}
}

// etcPaint draws the T and H modes: each texel one of four paint
// colours, the third transparent in a punch-through block that is not
// opaque.
func etcPaint(paint [4][3]int, opaque bool, index func(x, y int) int, set func(int, [3]int, bool)) {
	for y := range 4 {
		for x := range 4 {
			i := index(x, y)
			set(4*y+x, paint[i], !opaque && i == 2)
		}
	}
}

// eacChannel is the channel an EAC block holds: eight-bit alpha, or an
// 11-bit channel, unsigned (0..1) or signed (-1..1).
type eacChannel uint8

// The three EAC channels.
const (
	eacAlpha eacChannel = iota
	eacUnsigned11
	eacSigned11
)

// eac11Of is the 11-bit EAC channel of sign.
func eac11Of(sign channelSign) eacChannel {
	if sign == signedChannel {
		return eacSigned11
	}
	return eacUnsigned11
}

// decodeEAC decodes an EAC block holding ch.
func decodeEAC(b []byte, ch eacChannel, out *[16]float32) {
	base, mult, table := int(b[0]), int(b[1]>>4), int(b[1]&0xf)
	if ch == eacSigned11 {
		base = max(int(int8(b[0])), -127) //nolint:gosec // the base's signed byte
	}
	indices := uint64(0)
	for _, c := range b[2:8] {
		indices = indices<<8 | uint64(c)
	}
	for y := range 4 {
		for x := range 4 {
			m := eacModifiers[table][indices>>(3*((3-y)+4*(3-x)))&7]
			var v float32
			switch ch {
			case eacAlpha:
				v = float32(float32(clamp255(base+m*mult)) / 255)
			case eacSigned11:
				c := base<<3 + m
				if mult != 0 {
					c = base<<3 + m*mult<<3
				}
				v = float32(float32(min(max(c, -1023), 1023)) / 1023)
			default:
				c := base<<3 | 4 + m
				if mult != 0 {
					c = base<<3 | 4 + m*mult<<3
				}
				v = float32(float32(min(max(c, 0), 2047)) / 2047)
			}
			out[4*y+x] = v
		}
	}
}
