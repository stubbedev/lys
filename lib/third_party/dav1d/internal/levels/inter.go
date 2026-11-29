package levels

// Filter2d is dav1d's enum Filter2d: the interpolation filter pair of a
// prediction, horizontal first, and the index of its mc kernels.
type Filter2d uint8

// The filter pairs, in dav1d's order.
const (
	Filter2d8TapRegular Filter2d = iota
	Filter2d8TapRegularSmooth
	Filter2d8TapRegularSharp
	Filter2d8TapSharpRegular
	Filter2d8TapSharpSmooth
	Filter2d8TapSharp
	Filter2d8TapSmoothRegular
	Filter2d8TapSmooth
	Filter2d8TapSmoothSharp
	Filter2dBilinear
	N2DFilters
)

// CompInterType is dav1d's enum CompInterType: how a compound prediction
// combines its two references.
type CompInterType uint8

// The compound types.
const (
	CompInterNone CompInterType = iota
	CompInterWeightedAvg
	CompInterAvg
	CompInterSeg
	CompInterWedge
)

// InterIntraType is dav1d's enum InterIntraType.
type InterIntraType uint8

// The inter-intra types.
const (
	InterIntraNone InterIntraType = iota
	InterIntraBlend
	InterIntraWedge
)

// MotionMode is dav1d's enum MotionMode.
type MotionMode uint8

// The motion modes.
const (
	MMTranslation MotionMode = iota
	MMObmc
	MMWarp
)

// MaskLayout is dav1d's chr_layout_idx: the subsampling a compound or
// inter-intra mask is built for, indexing mc's WMask and wedge's masks.
type MaskLayout uint8

// The mask layouts, in dav1d's order.
const (
	MaskLayout444 MaskLayout = iota
	MaskLayout422
	MaskLayout420
	NMaskLayouts
)

// MaskLayoutOf is the chroma mask layout of a picture layout, as dav1d's
// recon computes chr_layout_idx; monochrome pictures have no chroma masks
// and map to MaskLayout444.
func MaskLayoutOf(l PixelLayout) MaskLayout {
	if l == PixelLayoutI400 {
		return MaskLayout444
	}
	return MaskLayout(PixelLayoutI444 - l)
}
