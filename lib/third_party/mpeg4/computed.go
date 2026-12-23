package mpeg4

import "sync"

var (
	lutMCBPCI    lut
	lutMCBPCP    lut
	lutCBPY      lut
	lutDCLuma    lut
	lutDCChroma  lut
	lutMVD       lut
	lutTcoef     [2][]uint32
	lutRVLC      [2][]uint32
	lmaxTable    [2][2][64]int8
	rmaxTable    [2][2][64]int8
	inverseScans [3][64]uint8
	xvidBasis    [4][8][8]int32
)

// tablesOnce guards the tables above: NewDecoder fills them for the
// first decoder, so a program that links the package and decodes
// nothing pays nothing and decoding never checks.
var tablesOnce sync.Once

func computeTables() {
	lutMCBPCI = newLUT(9, mcbpcI)
	lutMCBPCP = newLUT(9, mcbpcP)
	lutCBPY = newLUT(6, cbpyCodes)
	lutDCLuma = newLUT(11, dcSizeLuma)
	lutDCChroma = newLUT(12, dcSizeChroma)
	lutMVD = newLUT(13, mvdCodes[:])
	for table, codes := range [2][]tcoefCode{tcoefIntra[:], tcoefInter[:]} {
		lutTcoef[table] = newTcoefLUT(tcoefLUTBits, codes)
		lmaxTable[table] = makeLmax(codes)
		rmaxTable[table] = makeRmax(codes)
	}
	lutRVLC = [2][]uint32{newTcoefLUT(rvlcLUTBits, rvlcIntra[:]), newTcoefLUT(rvlcLUTBits, rvlcInter[:])}
	inverseScans = makeInverseScans()
	xvidBasis = makeXvidBasis()
}
