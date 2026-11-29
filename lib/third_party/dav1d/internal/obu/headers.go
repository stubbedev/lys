package obu

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// OperatingPoint is dav1d's Dav1dSequenceHeaderOperatingPoint.
type OperatingPoint struct {
	MajorLevel, MinorLevel   uint8
	InitialDisplayDelay      uint8
	Idc                      uint16
	Tier                     uint8
	DecoderModelParamPresent bool
	DisplayModelParamPresent bool
}

// OperatingParameterInfo is dav1d's Dav1dSequenceHeaderOperatingParameterInfo.
type OperatingParameterInfo struct {
	DecoderBufferDelay uint32
	EncoderBufferDelay uint32
	LowDelayMode       bool
}

// SequenceHeader is dav1d's Dav1dSequenceHeader. Every field before
// OperatingParameterInfo must be identical across the sequence headers of
// one coded video sequence, which SameSequence compares.
type SequenceHeader struct {
	Profile                         uint8
	MaxWidth, MaxHeight             int
	Layout                          levels.PixelLayout
	Pri                             levels.ColorPrimaries
	Trc                             levels.TransferCharacteristics
	Mtrx                            levels.MatrixCoefficients
	Chr                             levels.ChromaSamplePosition
	Hbd                             uint8
	ColorRange                      bool
	NumOperatingPoints              int
	OperatingPoints                 [levels.MaxOperatingPoints]OperatingPoint
	StillPicture                    bool
	ReducedStillPictureHeader       bool
	TimingInfoPresent               bool
	NumUnitsInTick                  uint32
	TimeScale                       uint32
	EqualPictureInterval            bool
	NumTicksPerPicture              uint32
	DecoderModelInfoPresent         bool
	EncoderDecoderBufferDelayLength int
	NumUnitsInDecodingTick          uint32
	BufferRemovalDelayLength        int
	FramePresentationDelayLength    int
	DisplayModelInfoPresent         bool
	WidthNBits, HeightNBits         int
	FrameIDNumbersPresent           bool
	DeltaFrameIDNBits               int
	FrameIDNBits                    int
	SB128                           bool
	FilterIntra                     bool
	IntraEdgeFilter                 bool
	InterIntra                      bool
	MaskedCompound                  bool
	WarpedMotion                    bool
	DualFilter                      bool
	OrderHint                       bool
	JntComp                         bool
	RefFrameMvs                     bool
	ScreenContentTools              levels.AdaptiveBoolean
	ForceIntegerMv                  levels.AdaptiveBoolean
	OrderHintNBits                  int
	SuperRes                        bool
	Cdef                            bool
	Restoration                     bool
	SsHor, SsVer                    int
	Monochrome                      bool
	ColorDescriptionPresent         bool
	SeparateUVDeltaQ                bool
	FilmGrainPresent                bool

	OperatingParameterInfo [levels.MaxOperatingPoints]OperatingParameterInfo
}

// SameSequence reports whether h and o belong to one coded video sequence:
// equal in everything but OperatingParameterInfo (AV1 7.5).
func (h *SequenceHeader) SameSequence(o *SequenceHeader) bool {
	a, b := *h, *o
	a.OperatingParameterInfo = [levels.MaxOperatingPoints]OperatingParameterInfo{}
	b.OperatingParameterInfo = a.OperatingParameterInfo
	return a == b
}

// BitDepth is the sequence's bits per component: 8, 10 or 12.
func (h *SequenceHeader) BitDepth() int { return 8 + 2*int(h.Hbd) }

// FilmGrain is a frame header's film grain parameters.
type FilmGrain struct {
	Data    levels.FilmGrainData
	Present bool
	Update  bool
}

// SuperRes is a frame header's super-resolution parameters.
type SuperRes struct {
	WidthScaleDenominator int
	Enabled               bool
}

// Tiling is a frame header's tile layout; ColStartSB and RowStartSB hold
// Cols+1 and Rows+1 superblock positions.
type Tiling struct {
	Uniform                                  bool
	NBytes                                   int
	MinLog2Cols, MaxLog2Cols, Log2Cols, Cols int
	MinLog2Rows, MaxLog2Rows, Log2Rows, Rows int
	ColStartSB                               [levels.MaxTileCols + 1]uint16
	RowStartSB                               [levels.MaxTileRows + 1]uint16
	Update                                   int
}

// Quant is a frame header's quantizer parameters.
type Quant struct {
	Yac                                    int
	YdcDelta                               int
	UdcDelta, UacDelta, VdcDelta, VacDelta int
	Qm                                     bool
	QmY, QmU, QmV                          int
}

// Segmentation is a frame header's segmentation parameters.
type Segmentation struct {
	Enabled, UpdateMap, Temporal, UpdateData bool
	SegData                                  levels.SegmentationDataSet
	Lossless                                 [levels.MaxSegments]bool
	Qidx                                     [levels.MaxSegments]uint8
}

// DeltaQ is a frame header's delta quantizer signalling.
type DeltaQ struct {
	Present bool
	ResLog2 int
}

// DeltaLf is a frame header's delta loop filter signalling.
type DeltaLf struct {
	Present bool
	ResLog2 int
	Multi   bool
}

// Loopfilter is a frame header's deblocking parameters.
type Loopfilter struct {
	LevelY              [2]uint8
	LevelU, LevelV      uint8
	ModeRefDeltaEnabled bool
	ModeRefDeltaUpdate  bool
	ModeRefDeltas       levels.LoopfilterModeRefDeltas
	Sharpness           uint8
}

// Cdef is a frame header's CDEF parameters.
type Cdef struct {
	Damping    int
	NBits      int
	YStrength  [levels.MaxCdefStrengths]uint8
	UVStrength [levels.MaxCdefStrengths]uint8
}

// Restoration is a frame header's loop restoration parameters; UnitSize is
// the log2 of the unit size for luma and chroma.
type Restoration struct {
	Type     [3]levels.RestorationType
	UnitSize [2]int
}

// FrameHeader is dav1d's Dav1dFrameHeader. Width[0] is the coded width,
// Width[1] the width after super-resolution upscaling.
type FrameHeader struct {
	FilmGrain                 FilmGrain
	FrameType                 levels.FrameType
	Width                     [2]int
	Height                    int
	FrameOffset               int
	TemporalID                int
	SpatialID                 int
	ShowExistingFrame         bool
	ExistingFrameIdx          int
	FrameID                   uint32
	FramePresentationDelay    uint32
	ShowFrame                 bool
	ShowableFrame             bool
	ErrorResilientMode        bool
	DisableCdfUpdate          bool
	AllowScreenContentTools   bool
	ForceIntegerMv            bool
	FrameSizeOverride         bool
	PrimaryRefFrame           int
	BufferRemovalTimePresent  bool
	BufferRemovalTime         [levels.MaxOperatingPoints]uint32
	RefreshFrameFlags         uint8
	RenderWidth, RenderHeight int
	SuperRes                  SuperRes
	HaveRenderSize            bool
	AllowIntrabc              bool
	FrameRefShortSignaling    bool
	Refidx                    [levels.RefsPerFrame]int8
	Hp                        bool
	SubpelFilterMode          levels.FilterMode
	SwitchableMotionMode      bool
	UseRefFrameMvs            bool
	RefreshContext            bool
	Tiling                    Tiling
	Quant                     Quant
	Segmentation              Segmentation
	DeltaQ                    DeltaQ
	DeltaLf                   DeltaLf
	AllLossless               bool
	Loopfilter                Loopfilter
	Cdef                      Cdef
	Restoration               Restoration
	TxfmMode                  levels.TxfmMode
	SwitchableCompRefs        bool
	SkipModeAllowed           bool
	SkipModeEnabled           bool
	SkipModeRefs              [2]int8
	WarpMotion                bool
	ReducedTxtpSet            bool
	Gmv                       [levels.RefsPerFrame]levels.WarpedMotionParams
}
