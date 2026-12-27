package vc1

import "github.com/stubbedev/lys/lib/media/internal/msb"

type pictureType uint8

const (
	pictureI pictureType = iota
	pictureP
	pictureB
	pictureBI
	pictureSkipped
)

// intra reports whether every macroblock of the type is.
func (t pictureType) intra() bool { return t == pictureI || t == pictureBI }

// anchor reports whether later pictures refer to one of the type.
func (t pictureType) anchor() bool { return t != pictureB && t != pictureBI }

// mvMode is how a picture's motion vectors are coded and its reference
// filtered (7.1.1.32).
type mvMode uint8

const (
	mvHalfBilinear mvMode = iota
	mvQuarter
	mvHalf
	mvMixed
	mvIntensity
)

func (m mvMode) half() bool { return m == mvHalfBilinear || m == mvHalf }

// mvModes are the modes by the zeros before their code's one: tables 46
// and 47, the second for PQUANT up to 12, the entry after the last being
// what follows as many zeros without a one.
var mvModes = [2][4]mvMode{
	{mvHalfBilinear, mvQuarter, mvHalf, mvMixed},
	{mvQuarter, mvMixed, mvHalf, mvHalfBilinear},
}

const mvModeLowRate = 12

// mvRange is how far motion vectors reach, in quarter samples each way,
// by MVRANGE (table 75), and the bits of a difference coded whole.
type mvRange struct {
	bitsX, bitsY uint
}

var mvRanges = [...]mvRange{{9, 8}, {10, 9}, {12, 10}, {13, 11}}

// edges are sides of a picture.
type edges uint8

const (
	edgeLeft edges = 1 << iota
	edgeTop
	edgeRight
	edgeBottom
	allEdges = edgeLeft | edgeTop | edgeRight | edgeBottom
)

// The sides DQSBEDGE and DQDBEDGE name (tables 44 and 45).
var (
	singleEdges = [4]edges{edgeLeft, edgeTop, edgeRight, edgeBottom}
	doubleEdges = [4]edges{edgeLeft | edgeTop, edgeTop | edgeRight, edgeRight | edgeBottom, edgeBottom | edgeLeft}
)

// macroblockQuant is what a macroblock says of its quantizer.
type macroblockQuant uint8

const (
	quantNotCoded macroblockQuant = iota
	quantTwoLevels
	quantAnyLevel
)

// overlapping is which blocks of an I picture are smoothed into their
// neighbours (CONDOVER).
type overlapping uint8

const (
	overlapNone overlapping = iota
	overlapAll
	overlapFlagged
)

// intensity is a remapping of a reference's samples (8.3.8).
type intensity struct {
	on           bool
	scale, shift int
}

// header is what a picture's header says.
type header struct {
	typ pictureType
	// coding is how the frame is coded, and for one of fields fieldTypes
	// those of the two, in coding order, bottomFirst whether the bottom
	// one is first and refDist how many frames back the first one's
	// reference is (REFDIST).
	coding      frameCoding
	fieldTypes  [2]pictureType
	bottomFirst bool
	refDist     int
	// rnd is the rounding control, 0 or 1.
	rnd      int
	rangeRed bool
	respic   int

	pqindex, pquant int
	// halfStep is HALFQP, 0 or 1, and uniform the quantizer.
	halfStep int
	uniform  bool

	// varies is whether the quantizer can vary in the picture.
	varies   bool
	altQuant int
	altEdges edges
	perMB    macroblockQuant
	mode     mvMode
	reach    mvRange
	// extendedX and extendedY are whether vector differences reach
	// farther (DMVRANGE).
	extendedX, extendedY bool
	// intensities are those of the reference's top and bottom rows.
	intensities [2]intensity
	// twoFields is whether a field is predicted from two others, and
	// oneOpposite, where it is not, whether the one is of opposite parity.
	twoFields, oneOpposite bool

	// scale is BFRACTION in 256ths, and late whether it is half or more.
	scale int
	late  bool

	// The tables of codes: of vector differences, coded block patterns and
	// for interlaced pictures macroblock modes and which vectors of two
	// and four have differences.
	mvTable, cbpTable              int
	modeTable, twoTable, fourTable int
	// transform is every block's where fixed, else each macroblock says.
	transform      transform
	fixedTransform bool

	// lumaSet and chromaSet index acSpecs for intra blocks; an inter
	// block uses chromaSet. dcTable is that of luma, chroma's the next.
	lumaSet, chromaSet int
	dcTable            int

	overlap overlapping

	fourMV, skipped, direct, acPred, overlapped bitplane
	// fieldRows is FIELDTX of an interlaced I frame, and forward whether a
	// B field's macroblocks are predicted from before it (FORWARDMB).
	fieldRows, forward bitplane
}

// macroblocks is the size of the picture in macroblocks.
func (h *header) macroblocks(s *sequence) (mbw, mbh int) {
	mbw, mbh = s.macroblocks(h.respic)
	if h.coding == codedFieldInterlaced {
		mbh = fieldRows(mbh)
	}
	return mbw, mbh
}

// fieldRows is the rows of macroblocks of each field of a frame of mbh.
func fieldRows(mbh int) int { return (mbh + 1) / 2 }

const (
	maxPQIndexHalf    = 8
	overlapPQuant     = 9
	escapePQuant      = 7
	fractionUnit      = 256
	maxBlockQuant     = 31
	quantEscape       = 7
	biFraction        = 127
	reservedFraction  = 126
	longFraction      = 112
	shortFractionBits = 3
	longFractionBits  = 4
	pquantIndexSplit  = 8
)

// The fractions BFRACTION's short and long codes stand for (table 40),
// and the reciprocals the standard scales by (figure 70).
var (
	shortFractions = [...][2]uint8{{1, 2}, {1, 3}, {2, 3}, {1, 4}, {3, 4}, {1, 5}, {2, 5}}
	longFractions  = [...][2]uint8{
		{3, 5}, {4, 5}, {1, 6}, {5, 6}, {1, 7}, {2, 7}, {3, 7}, {4, 7}, {5, 7}, {6, 7}, {1, 8}, {3, 8}, {5, 8}, {7, 8},
	}
	fractionInverse = [...]int{256, 128, 85, 64, 51, 43, 37, 32}
)

// readFraction reads BFRACTION and reports whether it is the code that
// makes a B picture of the Main profile BI.
func (h *header) readFraction(r *msb.Reader) (bi bool, err error) {
	c := r.Int(shortFractionBits)
	var f [2]uint8
	if c < len(shortFractions) {
		f = shortFractions[c]
	} else {
		switch c = c<<longFractionBits | r.Int(longFractionBits); c {
		case biFraction:
			return true, nil
		case reservedFraction:
			return false, invalid("the reserved BFRACTION")
		}
		f = longFractions[c-longFraction]
	}
	h.scale = int(f[0]) * fractionInverse[f[1]-1]
	h.late = 2*f[0] >= f[1]
	return false, nil
}

// pquantByIndex is PQUANT where PQINDEX also states the quantizer (table
// 36): the uniform one up to index 8.
func pquantByIndex(index int) int {
	switch {
	case index <= pquantIndexSplit:
		return index
	case index < 29:
		return index - 3
	}
	return 2*index - maxBlockQuant
}

// readQuant reads PQINDEX, HALFQP and PQUANTIZER.
func (h *header) readQuant(r *msb.Reader, q quantizer) error {
	h.pqindex = r.Int(5)
	if h.pqindex == 0 {
		return invalid("the reserved PQINDEX 0")
	}
	h.halfStep = 0
	if h.pqindex <= maxPQIndexHalf {
		h.halfStep = r.Int(1)
	}
	h.pquant = h.pqindex
	switch q {
	case quantizerByIndex:
		h.pquant = pquantByIndex(h.pqindex)
		h.uniform = h.pqindex <= pquantIndexSplit
	case quantizerByPicture:
		h.uniform = r.Flag()
	case quantizerNonuniform:
		h.uniform = false
	case quantizerUniform:
		h.uniform = true
	}
	return nil
}

// readRange reads MVRANGE where the sequence has it.
func (h *header) readRange(r *msb.Reader, extended bool) {
	n := 0
	for extended && n < len(mvRanges)-1 && r.Flag() {
		n++
	}
	h.reach = mvRanges[n]
}

// readMode reads MVMODE of a P picture and reports whether its reference
// is compensated for its intensity.
func (h *header) readMode(r *msb.Reader) (compensated bool) {
	h.mode, compensated = h.readModeCode(r)
	if compensated = compensated && r.Flag(); compensated {
		h.mode, _ = h.readModeCode(r)
	}
	return compensated
}

// readModeCode reads the code of a mode and reports whether it was the
// longest, behind which a P picture tells of compensation.
func (h *header) readModeCode(r *msb.Reader) (mode mvMode, longest bool) {
	modes := &mvModes[0]
	if h.pquant <= mvModeLowRate {
		modes = &mvModes[1]
	}
	last := len(modes) - 1
	n := 0
	for n < last && !r.Flag() {
		n++
	}
	return modes[n], n == last
}

func readIntensity(r *msb.Reader) intensity {
	return intensity{on: true, scale: r.Int(6), shift: r.Int(6)}
}

// compensate makes c that of the whole reference.
func (h *header) compensate(c intensity) { h.intensities = [2]intensity{c, c} }

// readVariedQuant reads VOPDQUANT (table 24).
func (h *header) readVariedQuant(r *msb.Reader, dquant uint8) error {
	h.varies, h.altEdges, h.perMB, h.altQuant = false, 0, quantNotCoded, h.pquant
	switch {
	case dquant == 0:
		return nil
	case dquant == maxDQuant:
		h.altEdges = allEdges
	case !r.Flag():
		return nil
	default:
		switch r.Read(2) {
		case 0:
			h.altEdges = allEdges
		case 1:
			h.altEdges = doubleEdges[r.Read(2)]
		case 2:
			h.altEdges = singleEdges[r.Read(2)]
		case 3:
			h.perMB = quantAnyLevel
			if r.Flag() {
				h.perMB = quantTwoLevels
			}
		}
	}
	h.varies = true
	if h.perMB == quantAnyLevel {
		return nil
	}
	if d := r.Int(3); d != quantEscape {
		h.altQuant = h.pquant + d + 1
	} else {
		h.altQuant = r.Int(5)
	}
	if h.altQuant < 1 || h.altQuant > maxBlockQuant {
		return invalid("ALTPQUANT %d", h.altQuant)
	}
	return nil
}

// readTransform reads TTMBF and TTFRM.
func (h *header) readTransform(r *msb.Reader, variable bool) {
	h.fixedTransform, h.transform = true, transform8x8
	if !variable {
		return
	}
	if h.fixedTransform = r.Flag(); h.fixedTransform {
		h.transform = transform(r.Read(2)) << shapeBitShift //nolint:gosec // 2 bits
	}
}

// The coding sets of index 0, 1 and 2 by PQINDEX: intra ones, each
// followed in acSpecs by its inter one (tables 71 and 72).
var codingSets = [2][3]int{
	{lowMotionIntra, highMotionIntra, midRateIntra},
	{highRateIntra, highMotionIntra, midRateIntra},
}

// readCodingSet reads TRANSACFRM or TRANSACFRM2.
func (h *header) readCodingSet(r *msb.Reader) int {
	sets := &codingSets[0]
	if h.pqindex <= maxPQIndexHalf {
		sets = &codingSets[1]
	}
	if !r.Flag() {
		return sets[0]
	}
	return sets[1+r.Read(1)]
}

// readSets reads the coding sets of a picture and its DC tables, the luma
// set coded apart in an I picture.
func (h *header) readSets(r *msb.Reader) {
	set := h.readCodingSet(r)
	h.chromaSet, h.lumaSet = set+1, set
	if h.typ.intra() {
		h.lumaSet = h.readCodingSet(r)
	}
	h.dcTable = 2 * r.Int(1)
}

// readMain reads the header of a Simple or Main profile picture (tables
// 16, 17, 19 and 21).
func (h *header) readMain(r *msb.Reader, t *vlcs, s *sequence) error {
	if s.interpFlag {
		r.Skip(1)
	}
	r.Skip(2)
	h.rangeRed = s.rangeRed && r.Flag()
	switch {
	case r.Flag():
		h.typ = pictureP
	case s.maxBFrames == 0 || r.Flag():
		h.typ = pictureI
	default:
		h.typ = pictureB
		bi, err := h.readFraction(r)
		if err != nil {
			return err
		}
		if bi {
			h.typ = pictureBI
		}
	}
	if h.typ.intra() {
		r.Skip(7)
	}
	if err := h.readQuant(r, s.quantizer); err != nil {
		return err
	}
	h.readRange(r, s.extendedMV)
	if s.multires && h.typ.anchor() {
		h.respic = r.Int(2)
	}
	h.overlap = overlapNone
	if s.overlap && h.pquant >= overlapPQuant && h.typ != pictureB {
		h.overlap = overlapAll
	}
	if h.typ.intra() {
		h.varies, h.altEdges, h.perMB = false, 0, quantNotCoded
	} else if err := h.readInter(r, t, s); err != nil {
		return err
	}
	h.readSets(r)
	return nil
}

// readInter reads what the headers of progressive P and B pictures share,
// from MVMODE to TTFRM.
func (h *header) readInter(r *msb.Reader, t *vlcs, s *sequence) error {
	mbw, mbh := h.macroblocks(s)
	h.intensities = [2]intensity{}
	h.fourMV.clear(mbw, mbh)
	if h.typ == pictureB {
		h.mode = mvHalfBilinear
		if r.Flag() {
			h.mode = mvQuarter
		}
		if err := h.direct.read(r, t, mbw, mbh); err != nil {
			return err
		}
	} else {
		if h.readMode(r) {
			h.compensate(readIntensity(r))
		}
		if h.mode == mvMixed {
			if err := h.fourMV.read(r, t, mbw, mbh); err != nil {
				return err
			}
		}
	}
	if err := h.skipped.read(r, t, mbw, mbh); err != nil {
		return err
	}
	h.mvTable = r.Int(2)
	h.cbpTable = r.Int(2)
	if err := h.readVariedQuant(r, s.dquant); err != nil {
		return err
	}
	h.readTransform(r, s.vsTransform)
	return nil
}

// frameCoding is how a frame of the Advanced profile is coded (table 41).
type frameCoding uint8

const (
	codedProgressive frameCoding = iota
	codedFrameInterlaced
	codedFieldInterlaced
)

func readFrameCoding(r *msb.Reader) frameCoding {
	if !r.Flag() {
		return codedProgressive
	}
	if !r.Flag() {
		return codedFrameInterlaced
	}
	return codedFieldInterlaced
}

// readAdvancedType reads PTYPE of the Advanced profile (table 35).
func readAdvancedType(r *msb.Reader) pictureType {
	types := [...]pictureType{pictureP, pictureB, pictureI, pictureBI, pictureSkipped}
	n := 0
	for n < len(types)-1 && r.Flag() {
		n++
	}
	return types[n]
}

// readAdvanced reads the header of an Advanced profile picture (tables 18,
// 20, 22 and 23).
func (h *header) readAdvanced(r *msb.Reader, t *vlcs, s *sequence) error {
	h.coding = codedProgressive
	if s.interlace {
		h.coding = readFrameCoding(r)
	}
	if h.coding == codedFieldInterlaced {
		return h.readFields(r, s)
	}
	h.typ = readAdvancedType(r)
	if h.typ == pictureSkipped {
		return nil
	}
	if s.frameCounter {
		r.Skip(8)
	}
	h.readDisplay(r, s)
	h.rnd = r.Int(1)
	if s.interlace {
		r.Skip(1)
	}
	if s.interpFlag && h.coding == codedProgressive {
		r.Skip(1)
	}
	if h.typ == pictureB && h.coding == codedProgressive {
		if err := h.readPlace(r); err != nil {
			return err
		}
	}
	if err := h.readAdvancedQuant(r, s); err != nil {
		return err
	}
	if h.typ.intra() {
		return h.readAdvancedIntra(r, t, s)
	}
	if h.coding == codedFrameInterlaced {
		return h.readFrame(r, t, s)
	}
	h.readRange(r, s.extendedMV)
	if err := h.readInter(r, t, s); err != nil {
		return err
	}
	h.readSets(r)
	return nil
}

// readPlace reads BFRACTION of the Advanced profile, which has a picture
// type for BI.
func (h *header) readPlace(r *msb.Reader) error {
	bi, err := h.readFraction(r)
	if err == nil && bi {
		err = invalid("the reserved BFRACTION")
	}
	return err
}

// readAdvancedQuant reads the quantizer of a picture of the Advanced
// profile, whether it is smoothed for that, and passes POSTPROC.
func (h *header) readAdvancedQuant(r *msb.Reader, s *sequence) error {
	if err := h.readQuant(r, s.quantizer); err != nil {
		return err
	}
	if s.postprocFlag {
		r.Skip(2)
	}
	h.overlap = overlapNone
	if h.typ == pictureP && s.overlap && h.pquant >= overlapPQuant {
		h.overlap = overlapAll
	}
	return nil
}

// readDisplay passes what a header says for the display: the repeated
// fields or frames and the pan scan windows (8.9.1), but for which field is
// first.
func (h *header) readDisplay(r *msb.Reader, s *sequence) {
	h.bottomFirst = false
	repeated := 0
	windows := 1
	fields := s.interlace && !s.segmented
	if fields {
		windows = 2
	}
	if s.pulldown {
		if fields {
			h.bottomFirst = !r.Flag()
			repeated = r.Int(1)
		} else {
			repeated = r.Int(2)
		}
	}
	if s.panScan && r.Flag() {
		r.Skip(panScanWindow * uint(windows+repeated))
	}
}

const panScanWindow = 64

// readAdvancedIntra reads the rest of the header of an I or BI picture of
// the Advanced profile, from ACPRED on.
func (h *header) readAdvancedIntra(r *msb.Reader, t *vlcs, s *sequence) error {
	mbw, mbh := h.macroblocks(s)
	if h.coding == codedFrameInterlaced {
		if err := h.fieldRows.read(r, t, mbw, mbh); err != nil {
			return err
		}
	}
	if err := h.acPred.read(r, t, mbw, mbh); err != nil {
		return err
	}
	switch {
	case !s.overlap:
	case h.pquant >= overlapPQuant:
		h.overlap = overlapAll
	case r.Flag():
		h.overlap = overlapAll
		if r.Flag() {
			h.overlap = overlapFlagged
			if err := h.overlapped.read(r, t, mbw, mbh); err != nil {
				return err
			}
		}
	}
	h.readSets(r)
	return h.readVariedQuant(r, s.dquant)
}
