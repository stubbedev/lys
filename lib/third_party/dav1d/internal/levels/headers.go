package levels

// WarpedMotionType is dav1d's enum Dav1dWarpedMotionType.
type WarpedMotionType uint8

// The warped motion models.
const (
	WMTypeIdentity WarpedMotionType = iota
	WMTypeTranslation
	WMTypeRotZoom
	WMTypeAffine
)

// WarpedMotionParams is dav1d's Dav1dWarpedMotionParams; Abcd holds
// alpha, beta, gamma and delta.
type WarpedMotionParams struct {
	Type   WarpedMotionType
	Matrix [6]int32
	Abcd   [4]int16
}

// DefaultWMParams is dav1d_default_wm_params: the identity.
var DefaultWMParams = WarpedMotionParams{
	Type:   WMTypeIdentity,
	Matrix: [6]int32{0, 0, 1 << 16, 0, 0, 1 << 16},
}

// FilmGrainData is dav1d's Dav1dFilmGrainData: the grain synthesis
// parameters of a frame header.
type FilmGrainData struct {
	Seed                  uint32
	NumYPoints            int
	YPoints               [14][2]uint8
	ChromaScalingFromLuma bool
	NumUVPoints           [2]int
	UVPoints              [2][10][2]uint8
	ScalingShift          int
	ArCoeffLag            int
	ArCoeffsY             [24]int8
	ArCoeffsUV            [2][28]int8
	ArCoeffShift          uint64
	GrainScaleShift       int
	UVMult                [2]int
	UVLumaMult            [2]int
	UVOffset              [2]int
	OverlapFlag           bool
	ClipToRestrictedRange bool
}
