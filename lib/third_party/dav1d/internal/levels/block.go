package levels

// BlockSize is dav1d's enum BlockSize: a block's width and height, largest first.
type BlockSize uint8

// The block sizes, numbered as dav1d numbers them.
const (
	BS128x128 BlockSize = iota
	BS128x64
	BS64x128
	BS64x64
	BS64x32
	BS64x16
	BS32x64
	BS32x32
	BS32x16
	BS32x8
	BS16x64
	BS16x32
	BS16x16
	BS16x8
	BS16x4
	BS8x32
	BS8x16
	BS8x8
	BS8x4
	BS4x16
	BS4x8
	BS4x4
	NBSSizes
)

// BlockLevel is dav1d's enum BlockLevel: the square level a partition is read at.
type BlockLevel uint8

// The block levels.
const (
	BL128x128 BlockLevel = iota
	BL64x64
	BL32x32
	BL16x16
	BL8x8
	NBLLevels
)

// BlockPartition is dav1d's enum BlockPartition.
type BlockPartition uint8

// The partitions; the first NSub8x8Partitions are those of an 8x8 level.
const (
	PartitionNone BlockPartition = iota
	PartitionH
	PartitionV
	PartitionSplit
	PartitionTTopSplit
	PartitionTBottomSplit
	PartitionTLeftSplit
	PartitionTRightSplit
	PartitionH4
	PartitionV4
	NPartitions
	NSub8x8Partitions = PartitionTTopSplit
)

// BlockDimensions is dav1d_block_dimensions: width and height in 4-pixel
// units, then their log2.
var BlockDimensions = [NBSSizes][4]uint8{
	BS128x128: {32, 32, 5, 5},
	BS128x64:  {32, 16, 5, 4},
	BS64x128:  {16, 32, 4, 5},
	BS64x64:   {16, 16, 4, 4},
	BS64x32:   {16, 8, 4, 3},
	BS64x16:   {16, 4, 4, 2},
	BS32x64:   {8, 16, 3, 4},
	BS32x32:   {8, 8, 3, 3},
	BS32x16:   {8, 4, 3, 2},
	BS32x8:    {8, 2, 3, 1},
	BS16x64:   {4, 16, 2, 4},
	BS16x32:   {4, 8, 2, 3},
	BS16x16:   {4, 4, 2, 2},
	BS16x8:    {4, 2, 2, 1},
	BS16x4:    {4, 1, 2, 0},
	BS8x32:    {2, 8, 1, 3},
	BS8x16:    {2, 4, 1, 2},
	BS8x8:     {2, 2, 1, 1},
	BS8x4:     {2, 1, 1, 0},
	BS4x16:    {1, 4, 0, 2},
	BS4x8:     {1, 2, 0, 1},
	BS4x4:     {1, 1, 0, 0},
}
