package levels

// The limits of include/dav1d/headers.h.
const (
	MaxCdefStrengths   = 8
	MaxOperatingPoints = 32
	MaxTileCols        = 64
	MaxTileRows        = 64
	MaxSegments        = 8
	NumRefFrames       = 8
	PrimaryRefNone     = 7
	RefsPerFrame       = 7
	TotalRefsPerFrame  = RefsPerFrame + 1
)

// ObuType is dav1d's enum Dav1dObuType.
type ObuType uint8

// The OBU types.
const (
	ObuSeqHdr            ObuType = 1
	ObuTD                ObuType = 2
	ObuFrameHdr          ObuType = 3
	ObuTileGrp           ObuType = 4
	ObuMetadata          ObuType = 5
	ObuFrame             ObuType = 6
	ObuRedundantFrameHdr ObuType = 7
	ObuPadding           ObuType = 15
)

// ObuMetaType is dav1d's enum ObuMetaType.
type ObuMetaType uint8

// The metadata OBU types.
const (
	ObuMetaHdrCll      ObuMetaType = 1
	ObuMetaHdrMdcv     ObuMetaType = 2
	ObuMetaScalability ObuMetaType = 3
	ObuMetaItutT35     ObuMetaType = 4
	ObuMetaTimecode    ObuMetaType = 5
)

// FrameType is dav1d's enum Dav1dFrameType.
type FrameType uint8

// The frame types.
const (
	FrameTypeKey FrameType = iota
	FrameTypeInter
	FrameTypeIntra
	FrameTypeSwitch
)

// IsInterOrSwitch reports whether a frame of this type may predict from references.
func (t FrameType) IsInterOrSwitch() bool { return t&1 != 0 }

// IsKeyOrIntra reports whether a frame of this type is coded without references.
func (t FrameType) IsKeyOrIntra() bool { return t&1 == 0 }

// PixelLayout is dav1d's enum Dav1dPixelLayout.
type PixelLayout uint8

// The chroma layouts.
const (
	PixelLayoutI400 PixelLayout = iota
	PixelLayoutI420
	PixelLayoutI422
	PixelLayoutI444
)

// TxfmMode is dav1d's enum Dav1dTxfmMode.
type TxfmMode uint8

// The transform modes of a frame.
const (
	Tx4x4Only TxfmMode = iota
	TxLargest
	TxSwitchable
	NTxModes
)

// FilterMode is dav1d's enum Dav1dFilterMode: an interpolation filter.
type FilterMode uint8

// The interpolation filters; FilterSwitchable is a frame header's "per block".
const (
	Filter8TapRegular FilterMode = iota
	Filter8TapSmooth
	Filter8TapSharp
	NSwitchableFilters
	FilterBilinear   = NSwitchableFilters
	NFilters         = FilterBilinear + 1
	FilterSwitchable = NFilters
)

// AdaptiveBoolean is dav1d's enum Dav1dAdaptiveBoolean.
type AdaptiveBoolean uint8

// The adaptive booleans.
const (
	Off AdaptiveBoolean = iota
	On
	Adaptive
)

// RestorationType is dav1d's enum Dav1dRestorationType.
type RestorationType uint8

// The loop restoration types.
const (
	RestorationNone RestorationType = iota
	RestorationSwitchable
	RestorationWiener
	RestorationSgrproj
)

// ColorPrimaries is dav1d's enum Dav1dColorPrimaries.
type ColorPrimaries uint8

// The colour primaries the decoder names.
const (
	ColorPriBT709    ColorPrimaries = 1
	ColorPriUnknown  ColorPrimaries = 2
	ColorPriBT470M   ColorPrimaries = 4
	ColorPriBT470BG  ColorPrimaries = 5
	ColorPriBT601    ColorPrimaries = 6
	ColorPriSMPTE240 ColorPrimaries = 7
	ColorPriFilm     ColorPrimaries = 8
	ColorPriBT2020   ColorPrimaries = 9
	ColorPriXYZ      ColorPrimaries = 10
	ColorPriSMPTE431 ColorPrimaries = 11
	ColorPriSMPTE432 ColorPrimaries = 12
	ColorPriEBU3213  ColorPrimaries = 22
)

// TransferCharacteristics is dav1d's enum Dav1dTransferCharacteristics.
type TransferCharacteristics uint8

// The transfer characteristics the decoder names.
const (
	TrcBT709     TransferCharacteristics = 1
	TrcUnknown   TransferCharacteristics = 2
	TrcSRGB      TransferCharacteristics = 13
	TrcSMPTE2084 TransferCharacteristics = 16
	TrcHLG       TransferCharacteristics = 18
)

// MatrixCoefficients is dav1d's enum Dav1dMatrixCoefficients.
type MatrixCoefficients uint8

// The matrix coefficients the decoder names.
const (
	MCIdentity MatrixCoefficients = 0
	MCBT709    MatrixCoefficients = 1
	MCUnknown  MatrixCoefficients = 2
	MCBT601    MatrixCoefficients = 6
)

// ChromaSamplePosition is dav1d's enum Dav1dChromaSamplePosition.
type ChromaSamplePosition uint8

// The chroma sample positions.
const (
	ChrUnknown ChromaSamplePosition = iota
	ChrVertical
	ChrColocated
)
