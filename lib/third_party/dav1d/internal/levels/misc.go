package levels

// TxClass is dav1d's enum TxClass: the scan class of a transform type.
type TxClass uint8

// The transform classes.
const (
	TxClass2D TxClass = iota
	TxClassH
	TxClassV
)

// InterIntraPredMode is dav1d's enum InterIntraPredMode.
type InterIntraPredMode uint8

// The inter-intra prediction modes.
const (
	IIDCPred InterIntraPredMode = iota
	IIVertPred
	IIHorPred
	IISmoothPred
	NInterIntraPredModes
)
