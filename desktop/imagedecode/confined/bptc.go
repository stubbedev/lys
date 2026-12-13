package confined

// bitsAt is n bits of block from bit offset on, the first bit lowest.
//
// BPTC: BC7 blocks of eight-bit RGBA and BC6H blocks of half-float RGB
// (the Khronos Data Format Specification's BPTC chapter, with Direct3D
// 11's names), each 16 bytes of a 4 x 4 texel block read as a little
// endian bit stream.
func bitsAt(block []byte, offset, n int) int {
	v := 0
	for i := range n {
		bit := offset + i
		v |= int(block[bit>>3]>>(bit&7)&1) << i
	}
	return v
}

// bc7Mode is how a BC7 mode lays a block out: its subsets, the bits of
// its partition, whether it has a rotation and an index selection, the
// bits of each colour and alpha endpoint, whether each endpoint or each
// subset carries a p-bit (a low bit common to its components), and the
// bits of its primary and secondary indices.
type bc7Mode struct {
	subsets, partitionBits    int
	rotation, indexSelection  bool
	colourBits, alphaBits     int
	endpointPBits, sharedPBit bool
	indexBits, secondaryBits  int
}

var bc7Modes = [8]bc7Mode{
	{3, 4, false, false, 4, 0, true, false, 3, 0},
	{2, 6, false, false, 6, 0, false, true, 3, 0},
	{3, 6, false, false, 5, 0, false, false, 2, 0},
	{2, 6, false, false, 7, 0, true, false, 2, 0},
	{1, 0, true, true, 5, 6, false, false, 2, 3},
	{1, 0, true, false, 7, 8, false, false, 2, 2},
	{1, 0, false, false, 7, 7, true, false, 4, 0},
	{2, 6, false, false, 5, 5, true, false, 2, 0},
}

// bptcPartitions2 and bptcPartitions3 are the partitions of two and
// three subsets: two bits a texel, texel 0 lowest, its subset.
var bptcPartitions2 = [64]uint32{
	0x50505050, 0x40404040, 0x54545454, 0x54505040,
	0x50404000, 0x55545450, 0x55545040, 0x54504000,
	0x50400000, 0x55555450, 0x55544000, 0x54400000,
	0x55555440, 0x55550000, 0x55555500, 0x55000000,
	0x55150100, 0x00004054, 0x15010000, 0x00405054,
	0x00004050, 0x15050100, 0x05010000, 0x40505054,
	0x00404050, 0x05010100, 0x14141414, 0x05141450,
	0x01155440, 0x00555500, 0x15014054, 0x05414150,
	0x44444444, 0x55005500, 0x11441144, 0x05055050,
	0x05500550, 0x11114444, 0x41144114, 0x44111144,
	0x15055054, 0x01055040, 0x05041050, 0x05455150,
	0x14414114, 0x50050550, 0x41411414, 0x00141400,
	0x00041504, 0x00105410, 0x10541000, 0x04150400,
	0x50410514, 0x41051450, 0x05415014, 0x14054150,
	0x41050514, 0x41505014, 0x40011554, 0x54150140,
	0x50505500, 0x00555050, 0x15151010, 0x54540404,
}

var bptcPartitions3 = [64]uint32{
	0xaa685050, 0x6a5a5040, 0x5a5a4200, 0x5450a0a8,
	0xa5a50000, 0xa0a05050, 0x5555a0a0, 0x5a5a5050,
	0xaa550000, 0xaa555500, 0xaaaa5500, 0x90909090,
	0x94949494, 0xa4a4a4a4, 0xa9a59450, 0x2a0a4250,
	0xa5945040, 0x0a425054, 0xa5a5a500, 0x55a0a0a0,
	0xa8a85454, 0x6a6a4040, 0xa4a45000, 0x1a1a0500,
	0x0050a4a4, 0xaaa59090, 0x14696914, 0x69691400,
	0xa08585a0, 0xaa821414, 0x50a4a450, 0x6a5a0200,
	0xa9a58000, 0x5090a0a8, 0xa8a09050, 0x24242424,
	0x00aa5500, 0x24924924, 0x24499224, 0x50a50a50,
	0x500aa550, 0xaaaa4444, 0x66660000, 0xa5a0a5a0,
	0x50a050a0, 0x69286928, 0x44aaaa44, 0x66666600,
	0xaa444444, 0x54a854a8, 0x95809580, 0x96969600,
	0xa85454a8, 0x80959580, 0xaa141414, 0x96960000,
	0xaaaa1414, 0xa05050a0, 0xa0a5a5a0, 0x96000000,
	0x40804080, 0xa9a8a9a8, 0xaaaaaa44, 0x2a4a5254,
}

// bptcAnchors are, for each partition, the anchor texel (whose index
// drops its top bit, as it is known to be 0) of the second subset of
// two, and of the second and third subsets of three; texel 0 anchors
// the first.
var bptcAnchors = [3][64]uint8{
	{
		15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15,
		15, 2, 8, 2, 2, 8, 8, 15, 2, 8, 2, 2, 8, 8, 2, 2,
		15, 15, 6, 8, 2, 8, 15, 15, 2, 8, 2, 2, 2, 15, 15, 6,
		6, 2, 6, 8, 15, 15, 2, 2, 15, 15, 15, 15, 15, 2, 2, 15,
	},
	{
		3, 3, 15, 15, 8, 3, 15, 15, 8, 8, 6, 6, 6, 5, 3, 3,
		3, 3, 8, 15, 3, 3, 6, 10, 5, 8, 8, 6, 8, 5, 15, 15,
		8, 15, 3, 5, 6, 10, 8, 15, 15, 3, 15, 5, 15, 15, 15, 15,
		3, 15, 5, 5, 5, 8, 5, 10, 5, 10, 8, 13, 15, 12, 3, 3,
	},
	{
		15, 8, 8, 3, 15, 15, 3, 8, 15, 15, 15, 15, 15, 15, 15, 8,
		15, 8, 15, 3, 15, 8, 15, 8, 3, 15, 6, 10, 15, 15, 10, 8,
		15, 3, 15, 10, 10, 8, 9, 10, 6, 15, 8, 15, 3, 6, 6, 8,
		15, 3, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 3, 15, 15, 8,
	},
}

// bptcWeights are the interpolation weights, out of 64, for indices of
// two, three and four bits.
var bptcWeights = [5][]int{
	2: {0, 21, 43, 64},
	3: {0, 9, 18, 27, 37, 46, 55, 64},
	4: {0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64},
}

// bptcInterpolate is the value index of bits picks between a and b.
func bptcInterpolate(a, b, index, bits int) int {
	w := bptcWeights[bits][index]
	return ((64-w)*a + w*b + 32) >> 6
}

// bptcPartition is the subsets and anchors of a partition: each texel's
// subset, and whether it is an anchor.
type bptcPartition struct {
	subset [16]int
	anchor [16]bool
}

// partitionOf is partition p of n subsets.
func partitionOf(n, p int) bptcPartition {
	var out bptcPartition
	out.anchor[0] = true
	switch n {
	case 2:
		for t := range 16 {
			out.subset[t] = int(bptcPartitions2[p] >> (2 * t) & 3)
		}
		out.anchor[bptcAnchors[0][p]] = true
	case 3:
		for t := range 16 {
			out.subset[t] = int(bptcPartitions3[p] >> (2 * t) & 3)
		}
		out.anchor[bptcAnchors[1][p]] = true
		out.anchor[bptcAnchors[2][p]] = true
	}
	return out
}

// readIndices reads 16 indices of bits from offset, an anchor's one bit
// fewer, and is the offset past them.
func readIndices(block []byte, offset, bits int, part bptcPartition, out *[16]int) int {
	for t := range 16 {
		n := bits
		if part.anchor[t] {
			n--
		}
		out[t] = bitsAt(block, offset, n)
		offset += n
	}
	return offset
}

// decodeBC7 decodes a BC7 block into 16 texels of RGBA; the reserved
// mode (a first byte of 0) is transparent black.
func decodeBC7(block []byte, out *[16][4]uint8) {
	m := 0
	for m < 8 && block[0]>>m&1 == 0 {
		m++
	}
	if m == 8 {
		*out = [16][4]uint8{}
		return
	}
	mode := bc7Modes[m]
	at := m + 1
	partition := bitsAt(block, at, mode.partitionBits)
	at += mode.partitionBits
	part := partitionOf(mode.subsets, partition)
	rotation, selection := 0, 0
	if mode.rotation {
		rotation = bitsAt(block, at, 2)
		at += 2
	}
	if mode.indexSelection {
		selection = bitsAt(block, at, 1)
		at++
	}
	var ends [6][4]int
	n := 2 * mode.subsets
	for c := range 3 {
		for e := range n {
			ends[e][c] = bitsAt(block, at, mode.colourBits)
			at += mode.colourBits
		}
	}
	for e := range n {
		ends[e][3] = 255
		if mode.alphaBits > 0 {
			ends[e][3] = bitsAt(block, at, mode.alphaBits)
			at += mode.alphaBits
		}
	}
	colourBits, alphaBits := mode.colourBits, mode.alphaBits
	if mode.endpointPBits || mode.sharedPBit {
		for e := range n {
			if mode.sharedPBit && e%2 == 1 {
				continue
			}
			p := bitsAt(block, at, 1)
			at++
			for _, k := range []int{e, e + 1} {
				if k != e && !mode.sharedPBit {
					continue
				}
				for c := range 3 {
					ends[k][c] = ends[k][c]<<1 | p
				}
				if alphaBits > 0 {
					ends[k][3] = ends[k][3]<<1 | p
				}
			}
		}
		colourBits++
		if alphaBits > 0 {
			alphaBits++
		}
	}
	for e := range n {
		for c := range 3 {
			ends[e][c] = expandBits(ends[e][c], colourBits)
		}
		if alphaBits > 0 {
			ends[e][3] = expandBits(ends[e][3], alphaBits)
		}
	}
	var primary, secondary [16]int
	at = readIndices(block, at, mode.indexBits, part, &primary)
	if mode.secondaryBits > 0 {
		readIndices(block, at, mode.secondaryBits, bptcPartition{anchor: [16]bool{true}}, &secondary)
	}
	colourIdx, colourBitsIdx, alphaIdx, alphaBitsIdx := &primary, mode.indexBits, &primary, mode.indexBits
	if mode.secondaryBits > 0 {
		alphaIdx, alphaBitsIdx = &secondary, mode.secondaryBits
		if selection == 1 {
			colourIdx, colourBitsIdx, alphaIdx, alphaBitsIdx = &secondary, mode.secondaryBits, &primary, mode.indexBits
		}
	}
	for t := range 16 {
		s := part.subset[t]
		var px [4]uint8
		for c := range 3 {
			px[c] = uint8(bptcInterpolate(ends[2*s][c], ends[2*s+1][c], colourIdx[t], colourBitsIdx)) //nolint:gosec // within 0..255
		}
		px[3] = uint8(bptcInterpolate(ends[2*s][3], ends[2*s+1][3], alphaIdx[t], alphaBitsIdx)) //nolint:gosec // within 0..255
		if rotation > 0 {
			px[rotation-1], px[3] = px[3], px[rotation-1]
		}
		out[t] = px
	}
}

// expandBits is an n-bit value as eight bits, its top bits repeated
// below it.
func expandBits(v, n int) int {
	return v<<(8-n) | v>>(2*n-8)
}

// bc6Field is where a BC6H mode keeps some bits of an endpoint: which
// endpoint and component, from which bit of it, how many, and whether
// they are stored reversed.
type bc6Field struct {
	endpoint, component, offset, bits int
	reversed                          bool
}

// bc6Mode is a BC6H mode: whether it is reserved, whether its later
// endpoints are deltas from the first (of deltaBits each component),
// the bits of its partition, its endpoints and its indices, and where
// its endpoints' bits lie in the block.
type bc6Mode struct {
	reserved, transformed                  bool
	partitionBits, endpointBits, indexBits int
	deltaBits                              [3]int
	fields                                 []bc6Field
}

// bc6Modes are BC6H's modes, by the mode number bc6ModeOf reads.
var bc6Modes = [...]bc6Mode{
	{transformed: true, partitionBits: 5, endpointBits: 10, indexBits: 3, deltaBits: [3]int{5, 5, 5}, fields: []bc6Field{{2, 1, 4, 1, false}, {2, 2, 4, 1, false}, {3, 2, 4, 1, false}, {0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 5, false}, {3, 1, 4, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 5, false}, {3, 2, 0, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 5, false}, {3, 2, 1, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 5, false}, {3, 2, 2, 1, false}, {3, 0, 0, 5, false}, {3, 2, 3, 1, false}}},
	{transformed: true, partitionBits: 5, endpointBits: 7, indexBits: 3, deltaBits: [3]int{6, 6, 6}, fields: []bc6Field{{2, 1, 5, 1, false}, {3, 1, 4, 1, false}, {3, 1, 5, 1, false}, {0, 0, 0, 7, false}, {3, 2, 0, 1, false}, {3, 2, 1, 1, false}, {2, 2, 4, 1, false}, {0, 1, 0, 7, false}, {2, 2, 5, 1, false}, {3, 2, 2, 1, false}, {2, 1, 4, 1, false}, {0, 2, 0, 7, false}, {3, 2, 3, 1, false}, {3, 2, 5, 1, false}, {3, 2, 4, 1, false}, {1, 0, 0, 6, false}, {2, 1, 0, 4, false}, {1, 1, 0, 6, false}, {3, 1, 0, 4, false}, {1, 2, 0, 6, false}, {2, 2, 0, 4, false}, {2, 0, 0, 6, false}, {3, 0, 0, 6, false}}},
	{transformed: true, partitionBits: 5, endpointBits: 11, indexBits: 3, deltaBits: [3]int{5, 4, 4}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 5, false}, {0, 0, 10, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 4, false}, {0, 1, 10, 1, false}, {3, 2, 0, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 4, false}, {0, 2, 10, 1, false}, {3, 2, 1, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 5, false}, {3, 2, 2, 1, false}, {3, 0, 0, 5, false}, {3, 2, 3, 1, false}}},
	{transformed: false, partitionBits: 0, endpointBits: 10, indexBits: 4, deltaBits: [3]int{10, 10, 10}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 10, false}, {1, 1, 0, 10, false}, {1, 2, 0, 10, false}}},
	{transformed: true, partitionBits: 5, endpointBits: 11, indexBits: 3, deltaBits: [3]int{4, 5, 4}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 4, false}, {0, 0, 10, 1, false}, {3, 1, 4, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 5, false}, {0, 1, 10, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 4, false}, {0, 2, 10, 1, false}, {3, 2, 1, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 4, false}, {3, 2, 0, 1, false}, {3, 2, 2, 1, false}, {3, 0, 0, 4, false}, {2, 1, 4, 1, false}, {3, 2, 3, 1, false}}},
	{transformed: true, partitionBits: 0, endpointBits: 11, indexBits: 4, deltaBits: [3]int{9, 9, 9}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 9, false}, {0, 0, 10, 1, false}, {1, 1, 0, 9, false}, {0, 1, 10, 1, false}, {1, 2, 0, 9, false}, {0, 2, 10, 1, false}}},
	{transformed: true, partitionBits: 5, endpointBits: 11, indexBits: 3, deltaBits: [3]int{4, 4, 5}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 4, false}, {0, 0, 10, 1, false}, {2, 2, 4, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 4, false}, {0, 1, 10, 1, false}, {3, 2, 0, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 5, false}, {0, 2, 10, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 4, false}, {3, 2, 1, 1, false}, {3, 2, 2, 1, false}, {3, 0, 0, 4, false}, {3, 2, 4, 1, false}, {3, 2, 3, 1, false}}},
	{transformed: true, partitionBits: 0, endpointBits: 12, indexBits: 4, deltaBits: [3]int{8, 8, 8}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 8, false}, {0, 0, 10, 2, true}, {1, 1, 0, 8, false}, {0, 1, 10, 2, true}, {1, 2, 0, 8, false}, {0, 2, 10, 2, true}}},
	{transformed: true, partitionBits: 5, endpointBits: 9, indexBits: 3, deltaBits: [3]int{5, 5, 5}, fields: []bc6Field{{0, 0, 0, 9, false}, {2, 2, 4, 1, false}, {0, 1, 0, 9, false}, {2, 1, 4, 1, false}, {0, 2, 0, 9, false}, {3, 2, 4, 1, false}, {1, 0, 0, 5, false}, {3, 1, 4, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 5, false}, {3, 2, 0, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 5, false}, {3, 2, 1, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 5, false}, {3, 2, 2, 1, false}, {3, 0, 0, 5, false}, {3, 2, 3, 1, false}}},
	{transformed: true, partitionBits: 0, endpointBits: 16, indexBits: 4, deltaBits: [3]int{4, 4, 4}, fields: []bc6Field{{0, 0, 0, 10, false}, {0, 1, 0, 10, false}, {0, 2, 0, 10, false}, {1, 0, 0, 4, false}, {0, 0, 10, 6, true}, {1, 1, 0, 4, false}, {0, 1, 10, 6, true}, {1, 2, 0, 4, false}, {0, 2, 10, 6, true}}},
	{transformed: true, partitionBits: 5, endpointBits: 8, indexBits: 3, deltaBits: [3]int{6, 5, 5}, fields: []bc6Field{{0, 0, 0, 8, false}, {3, 1, 4, 1, false}, {2, 2, 4, 1, false}, {0, 1, 0, 8, false}, {3, 2, 2, 1, false}, {2, 1, 4, 1, false}, {0, 2, 0, 8, false}, {3, 2, 3, 1, false}, {3, 2, 4, 1, false}, {1, 0, 0, 6, false}, {2, 1, 0, 4, false}, {1, 1, 0, 5, false}, {3, 2, 0, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 5, false}, {3, 2, 1, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 6, false}, {3, 0, 0, 6, false}}},
	{reserved: true},
	{transformed: true, partitionBits: 5, endpointBits: 8, indexBits: 3, deltaBits: [3]int{5, 6, 5}, fields: []bc6Field{{0, 0, 0, 8, false}, {3, 2, 0, 1, false}, {2, 2, 4, 1, false}, {0, 1, 0, 8, false}, {2, 1, 5, 1, false}, {2, 1, 4, 1, false}, {0, 2, 0, 8, false}, {3, 1, 5, 1, false}, {3, 2, 4, 1, false}, {1, 0, 0, 5, false}, {3, 1, 4, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 6, false}, {3, 1, 0, 4, false}, {1, 2, 0, 5, false}, {3, 2, 1, 1, false}, {2, 2, 0, 4, false}, {2, 0, 0, 5, false}, {3, 2, 2, 1, false}, {3, 0, 0, 5, false}, {3, 2, 3, 1, false}}},
	{reserved: true},
	{transformed: true, partitionBits: 5, endpointBits: 8, indexBits: 3, deltaBits: [3]int{5, 5, 6}, fields: []bc6Field{{0, 0, 0, 8, false}, {3, 2, 1, 1, false}, {2, 2, 4, 1, false}, {0, 1, 0, 8, false}, {2, 2, 5, 1, false}, {2, 1, 4, 1, false}, {0, 2, 0, 8, false}, {3, 2, 5, 1, false}, {3, 2, 4, 1, false}, {1, 0, 0, 5, false}, {3, 1, 4, 1, false}, {2, 1, 0, 4, false}, {1, 1, 0, 5, false}, {3, 2, 0, 1, false}, {3, 1, 0, 4, false}, {1, 2, 0, 6, false}, {2, 2, 0, 4, false}, {2, 0, 0, 5, false}, {3, 2, 2, 1, false}, {3, 0, 0, 5, false}, {3, 2, 3, 1, false}}},
	{reserved: true},
	{transformed: false, partitionBits: 5, endpointBits: 6, indexBits: 3, deltaBits: [3]int{6, 6, 6}, fields: []bc6Field{{0, 0, 0, 6, false}, {3, 1, 4, 1, false}, {3, 2, 0, 1, false}, {3, 2, 1, 1, false}, {2, 2, 4, 1, false}, {0, 1, 0, 6, false}, {2, 1, 5, 1, false}, {2, 2, 5, 1, false}, {3, 2, 2, 1, false}, {2, 1, 4, 1, false}, {0, 2, 0, 6, false}, {3, 1, 5, 1, false}, {3, 2, 3, 1, false}, {3, 2, 5, 1, false}, {3, 2, 4, 1, false}, {1, 0, 0, 6, false}, {2, 1, 0, 4, false}, {1, 1, 0, 6, false}, {3, 1, 0, 4, false}, {1, 2, 0, 6, false}, {2, 2, 0, 4, false}, {2, 0, 0, 6, false}, {3, 0, 0, 6, false}}},
	{reserved: true},
}

// bc6ModeOf is a BC6H block's mode and the bits it takes: two where its
// second bit is clear, else five.
func bc6ModeOf(block []byte) (int, int) {
	b := int(block[0])
	if b&2 == 0 {
		return b & 1, 2
	}
	return (b>>1&0xe | b&1) + 2, 5
}

// signExtend is the bits-bit value v as signed.
func signExtend(v, bits int) int {
	shift := 64 - bits
	return int(int64(v) << shift >> shift)
}

// bc6Unquantize scales an endpoint of bits to the 16-bit range the
// interpolation works in, signed or not.
func bc6Unquantize(v, bits int, sign channelSign) int {
	if sign == unsignedChannel {
		switch {
		case bits >= 15 || v == 0:
			return v
		case v == 1<<bits-1:
			return 0xffff
		}
		return (v<<15 + 0x4000) >> (bits - 1)
	}
	if bits >= 16 || v == 0 {
		return v
	}
	neg := v < 0
	if neg {
		v = -v
	}
	if v >= 1<<(bits-1)-1 {
		v = 0x7fff
	} else {
		v = (v<<15 + 0x4000) >> (bits - 1)
	}
	if neg {
		v = -v
	}
	return v
}

// decodeBC6 decodes a BC6H block, signed or not, into 16 texels of
// linear RGB; a reserved mode is black.
func decodeBC6(block []byte, sign channelSign, out *[16][3]float32) {
	m, at := bc6ModeOf(block)
	mode := bc6Modes[m]
	if mode.reserved {
		*out = [16][3]float32{}
		return
	}
	var ends [4][3]int
	for _, f := range mode.fields {
		v := bitsAt(block, at, f.bits)
		at += f.bits
		if f.reversed {
			r := 0
			for i := range f.bits {
				r |= (v >> i & 1) << (f.bits - 1 - i)
			}
			v = r
		}
		ends[f.endpoint][f.component] |= v << f.offset
	}
	n := 2
	if mode.partitionBits > 0 {
		n = 4
	}
	mask := 1<<mode.endpointBits - 1
	if mode.transformed {
		for e := 1; e < n; e++ {
			for c := range 3 {
				ends[e][c] = (ends[0][c] + signExtend(ends[e][c], mode.deltaBits[c])) & mask
			}
		}
	}
	for e := range n {
		for c := range 3 {
			v := ends[e][c]
			if sign == signedChannel {
				v = signExtend(v, mode.endpointBits)
			}
			ends[e][c] = bc6Unquantize(v, mode.endpointBits, sign)
		}
	}
	part := bptcPartition{anchor: [16]bool{true}}
	if mode.partitionBits > 0 {
		part = partitionOf(2, bitsAt(block, at, mode.partitionBits))
		at += mode.partitionBits
	}
	var idx [16]int
	readIndices(block, at, mode.indexBits, part, &idx)
	for t := range 16 {
		s := part.subset[t]
		for c := range 3 {
			v := bptcInterpolate(ends[2*s][c], ends[2*s+1][c], idx[t], mode.indexBits)
			var half uint16
			switch {
			case sign == unsignedChannel:
				half = uint16(v * 31 / 64) //nolint:gosec // within 16 bits
			case v < 0:
				half = uint16(-v*31/32) | 0x8000 //nolint:gosec // within 16 bits
			default:
				half = uint16(v * 31 / 32) //nolint:gosec // within 16 bits
			}
			out[t][c] = halfToFloat(half)
		}
	}
}
