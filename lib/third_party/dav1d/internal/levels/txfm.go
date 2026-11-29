package levels

// TxfmSize is dav1d's enum TxfmSize and enum RectTxfmSize in one type: the
// first NTxSizes values are the square sizes, the rest the rectangular ones.
type TxfmSize uint8

// The transform sizes, in dav1d's order.
const (
	Tx4x4 TxfmSize = iota
	Tx8x8
	Tx16x16
	Tx32x32
	Tx64x64
	Rtx4x8
	Rtx8x4
	Rtx8x16
	Rtx16x8
	Rtx16x32
	Rtx32x16
	Rtx32x64
	Rtx64x32
	Rtx4x16
	Rtx16x4
	Rtx8x32
	Rtx32x8
	Rtx16x64
	Rtx64x16
	NRectTxSizes
)

// NTxSizes is the number of square transform sizes, Tx4x4 to Tx64x64.
const NTxSizes = int(Rtx4x8)

// TxfmType is dav1d's enum TxfmType: the vertical and horizontal 1-D
// transforms of a block, and WhtWht for lossless blocks.
type TxfmType uint8

// The transform types, in dav1d's order.
const (
	DctDct TxfmType = iota
	AdstDct
	DctAdst
	AdstAdst
	FlipadstDct
	DctFlipadst
	FlipadstFlipadst
	AdstFlipadst
	FlipadstAdst
	Idtx
	VDct
	HDct
	VAdst
	HAdst
	VFlipadst
	HFlipadst
	NTxTypes
)

// WhtWht and NTxTypesPlusLL extend TxfmType with the lossless
// Walsh-Hadamard transform, as dav1d does.
const (
	WhtWht         = NTxTypes
	NTxTypesPlusLL = NTxTypes + 1
)

// TxfmInfo is dav1d's TxfmInfo: a transform size's width and height in 4px
// units (W, H), their log2 (Lw, Lh), the smaller and larger of those (Min,
// Max), the next smaller size a split gives (Sub) and its context index.
type TxfmInfo struct {
	W, H, Lw, Lh, Min, Max uint8
	Sub                    TxfmSize
	Ctx                    uint8
}

// TxfmDimensions is dav1d_txfm_dimensions.
var TxfmDimensions = [NRectTxSizes]TxfmInfo{
	Tx4x4:    {W: 1, H: 1, Lw: 0, Lh: 0, Min: 0, Max: 0, Ctx: 0},
	Tx8x8:    {W: 2, H: 2, Lw: 1, Lh: 1, Min: 1, Max: 1, Sub: Tx4x4, Ctx: 1},
	Tx16x16:  {W: 4, H: 4, Lw: 2, Lh: 2, Min: 2, Max: 2, Sub: Tx8x8, Ctx: 2},
	Tx32x32:  {W: 8, H: 8, Lw: 3, Lh: 3, Min: 3, Max: 3, Sub: Tx16x16, Ctx: 3},
	Tx64x64:  {W: 16, H: 16, Lw: 4, Lh: 4, Min: 4, Max: 4, Sub: Tx32x32, Ctx: 4},
	Rtx4x8:   {W: 1, H: 2, Lw: 0, Lh: 1, Min: 0, Max: 1, Sub: Tx4x4, Ctx: 1},
	Rtx8x4:   {W: 2, H: 1, Lw: 1, Lh: 0, Min: 0, Max: 1, Sub: Tx4x4, Ctx: 1},
	Rtx8x16:  {W: 2, H: 4, Lw: 1, Lh: 2, Min: 1, Max: 2, Sub: Tx8x8, Ctx: 2},
	Rtx16x8:  {W: 4, H: 2, Lw: 2, Lh: 1, Min: 1, Max: 2, Sub: Tx8x8, Ctx: 2},
	Rtx16x32: {W: 4, H: 8, Lw: 2, Lh: 3, Min: 2, Max: 3, Sub: Tx16x16, Ctx: 3},
	Rtx32x16: {W: 8, H: 4, Lw: 3, Lh: 2, Min: 2, Max: 3, Sub: Tx16x16, Ctx: 3},
	Rtx32x64: {W: 8, H: 16, Lw: 3, Lh: 4, Min: 3, Max: 4, Sub: Tx32x32, Ctx: 4},
	Rtx64x32: {W: 16, H: 8, Lw: 4, Lh: 3, Min: 3, Max: 4, Sub: Tx32x32, Ctx: 4},
	Rtx4x16:  {W: 1, H: 4, Lw: 0, Lh: 2, Min: 0, Max: 2, Sub: Rtx4x8, Ctx: 1},
	Rtx16x4:  {W: 4, H: 1, Lw: 2, Lh: 0, Min: 0, Max: 2, Sub: Rtx8x4, Ctx: 1},
	Rtx8x32:  {W: 2, H: 8, Lw: 1, Lh: 3, Min: 1, Max: 3, Sub: Rtx8x16, Ctx: 2},
	Rtx32x8:  {W: 8, H: 2, Lw: 3, Lh: 1, Min: 1, Max: 3, Sub: Rtx16x8, Ctx: 2},
	Rtx16x64: {W: 4, H: 16, Lw: 2, Lh: 4, Min: 2, Max: 4, Sub: Rtx16x32, Ctx: 3},
	Rtx64x16: {W: 16, H: 4, Lw: 4, Lh: 2, Min: 2, Max: 4, Sub: Rtx32x16, Ctx: 3},
}
