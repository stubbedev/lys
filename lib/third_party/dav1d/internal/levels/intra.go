package levels

// IntraPredMode is dav1d's enum IntraPredMode: the modes coded in the
// bitstream, then the indices of the DSP functions they map to.
type IntraPredMode uint8

// The coded intra prediction modes, in dav1d's order.
const (
	DcPred IntraPredMode = iota
	VertPred
	HorPred
	DiagDownLeftPred
	DiagDownRightPred
	VertRightPred
	HorDownPred
	HorUpPred
	VertLeftPred
	SmoothPred
	SmoothVPred
	SmoothHPred
	PaethPred
	NIntraPredModes
)

// The chroma-only mode and the DSP function indices that reuse the coded
// modes' numbers, as dav1d defines them.
const (
	CflPred             = NIntraPredModes
	NUVIntraPredModes   = CflPred + 1
	NImplIntraPredModes = NUVIntraPredModes
	LeftDcPred          = DiagDownLeftPred
	TopDcPred           = DiagDownRightPred
	Dc128Pred           = VertRightPred
	Z1Pred              = HorDownPred
	Z2Pred              = HorUpPred
	Z3Pred              = VertLeftPred
	FilterPred          = NIntraPredModes
)
