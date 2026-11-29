package levels

// Mv is dav1d's union mv: a motion vector in 1/8 pixels.
type Mv struct {
	Y, X int16
}

// InvalidMv is dav1d's INVALID_MV.
var InvalidMv = Mv{Y: -0x8000, X: -0x8000}

// MVJoint is dav1d's enum MVJoint: which components of a vector are coded.
type MVJoint uint8

// The joints.
const (
	MVJointZero MVJoint = iota
	MVJointH
	MVJointV
	MVJointHV
	NMVJoints
)

// InterPredMode is dav1d's enum InterPredMode.
type InterPredMode uint8

// The single-reference inter modes.
const (
	NearestMv InterPredMode = iota
	NearMv
	GlobalMv
	NewMv
	NInterPredModes
)

// DRLProximity is dav1d's enum DRL_PROXIMITY.
type DRLProximity uint8

// The dynamic reference list positions.
const (
	NearestDRL DRLProximity = iota
	NearerDRL
	NearDRL
	NearishDRL
)

// CompInterPredMode is dav1d's enum CompInterPredMode.
type CompInterPredMode uint8

// The compound inter modes.
const (
	NearestMvNearestMv CompInterPredMode = iota
	NearMvNearMv
	NearestMvNewMv
	NewMvNearestMv
	NearMvNewMv
	NewMvNearMv
	GlobalMvGlobalMv
	NewMvNewMv
	NCompInterPredModes
)
