package vc1

import "github.com/stubbedev/lys/lib/media/internal/msb"

// The headers of the interlaced pictures of the Advanced profile (9.1.1).

const (
	fieldTypeBits = 3
	// farDist is the first REFDIST coded by ones and a zero, and maxDist
	// the last.
	farDist = 3
	maxDist = 16
)

// fieldTypes are the types of a frame's fields by FPTYPE (table 105).
var fieldTypes = [1 << fieldTypeBits][2]pictureType{
	{pictureI, pictureI},
	{pictureI, pictureP},
	{pictureP, pictureI},
	{pictureP, pictureP},
	{pictureB, pictureB},
	{pictureB, pictureBI},
	{pictureBI, pictureB},
	{pictureBI, pictureBI},
}

// readFields reads the header of a frame of two fields behind FCM (table
// 85), leaving the type that of its first.
func (h *header) readFields(r *msb.Reader, s *sequence) error {
	h.fieldTypes = fieldTypes[r.Read(fieldTypeBits)]
	h.typ = h.fieldTypes[0]
	if s.frameCounter {
		r.Skip(8)
	}
	h.readDisplay(r, s)
	h.rnd = r.Int(1)
	r.Skip(1)
	h.refDist = 0
	switch {
	case !h.typ.anchor():
		return h.readPlace(r)
	case s.refDist:
		h.refDist = r.Int(2)
		for h.refDist >= farDist && h.refDist < maxDist && r.Flag() {
			h.refDist++
		}
	}
	return nil
}

// order is the index of a frame's field in coding order.
func (f field) order() int {
	if f.second {
		return 1
	}
	return 0
}

// readField reads the header of one field (tables 87 to 89).
func (h *header) readField(r *msb.Reader, t *vlcs, s *sequence, f field) error {
	h.typ = h.fieldTypes[f.order()]
	if err := h.readAdvancedQuant(r, s); err != nil {
		return err
	}
	if h.typ.intra() {
		return h.readAdvancedIntra(r, t, s)
	}
	h.twoFields, h.oneOpposite = true, false
	if h.typ == pictureP {
		if h.twoFields = r.Flag(); !h.twoFields {
			h.oneOpposite = !r.Flag()
		}
	}
	h.readRanges(r, s)
	h.intensities = [2]intensity{}
	if h.typ == pictureP {
		if h.readMode(r) {
			h.readIntensities(r)
		}
	} else {
		h.mode, _ = h.readModeCode(r)
		mbw, mbh := h.macroblocks(s)
		if err := h.forward.read(r, t, mbw, mbh); err != nil {
			return err
		}
	}
	h.modeTable = r.Int(3)
	if h.twoFields {
		h.mvTable = r.Int(3)
	} else {
		h.mvTable = r.Int(2)
	}
	h.cbpTable = r.Int(3)
	if h.mode == mvMixed {
		h.fourTable = r.Int(2)
	}
	return h.readResidualCoding(r, s)
}

// readIntensities reads which of the reference's fields are compensated,
// and how (INTCOMPFIELD, table 109).
func (h *header) readIntensities(r *msb.Reader) {
	if r.Flag() {
		h.intensities[0] = readIntensity(r)
		h.intensities[1] = readIntensity(r)
		return
	}
	h.intensities[r.Read(1)] = readIntensity(r)
}

// readRanges reads MVRANGE and DMVRANGE (tables 96 and 97).
func (h *header) readRanges(r *msb.Reader, s *sequence) {
	h.readRange(r, s.extendedMV)
	h.extendedX, h.extendedY = false, false
	if !s.extendedDMV || !r.Flag() {
		return
	}
	switch {
	case !r.Flag():
		h.extendedX = true
	case !r.Flag():
		h.extendedY = true
	default:
		h.extendedX, h.extendedY = true, true
	}
}

// readFrame reads the rest of the header of an interlaced P or B frame
// (tables 83 and 84), from BFRACTION or MVRANGE on.
func (h *header) readFrame(r *msb.Reader, t *vlcs, s *sequence) error {
	if h.typ == pictureB {
		if err := h.readPlace(r); err != nil {
			return err
		}
	}
	h.readRanges(r, s)
	mbw, mbh := h.macroblocks(s)
	h.intensities = [2]intensity{}
	four := h.typ == pictureP && r.Flag()
	if r.Flag() {
		if h.typ == pictureB {
			return invalid("a B frame with INTCOMP set")
		}
		h.compensate(readIntensity(r))
	}
	h.mode = mvQuarter
	if four {
		h.mode = mvMixed
	}
	if h.typ == pictureB {
		if err := h.direct.read(r, t, mbw, mbh); err != nil {
			return err
		}
	}
	if err := h.skipped.read(r, t, mbw, mbh); err != nil {
		return err
	}
	h.modeTable = r.Int(2)
	h.mvTable = r.Int(2)
	h.cbpTable = r.Int(3)
	h.twoTable = r.Int(2)
	if four || h.typ == pictureB {
		h.fourTable = r.Int(2)
	}
	return h.readResidualCoding(r, s)
}

// readResidualCoding reads what ends the header of an interlaced P or B
// picture: VOPDQUANT, the transforms and the coding sets.
func (h *header) readResidualCoding(r *msb.Reader, s *sequence) error {
	if err := h.readVariedQuant(r, s.dquant); err != nil {
		return err
	}
	h.readTransform(r, s.vsTransform)
	h.readSets(r)
	return nil
}
