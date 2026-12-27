package mpeg2

import "github.com/stubbedev/lys/lib/media/internal/msb"

const (
	// maxPlainRows is the height in lines beyond which a slice header
	// carries three more bits of its row.
	maxPlainRows = 2800
	// sliceEnd is the zero bits that end a slice's macroblocks, the
	// start of the next start code.
	sliceEnd = 23
	// maxBlocks is a macroblock's blocks in 4:2:2.
	maxBlocks = 8
	// lumaBlocks is the macroblock's luma blocks, which come first.
	lumaBlocks = 4
)

// The prediction types, frame_motion_type and field_motion_type of
// Tables 6-17 and 6-18. The code of two vectors a direction is
// motionField in a frame picture and motion16x8 in a field picture.
const (
	motionField     = 1
	motionFrame     = 2
	motion16x8      = 2
	motionDualPrime = 3
)

// vector is a motion vector or its predictor in half samples.
type vector struct{ x, y int }

// slice decodes a picture's slices one at a time.
type slice struct {
	r msb.Reader
	t *tables
	p *picture

	// scale is quantiser_scale.
	scale int
	// dc are the DC predictors of Y, Cb and Cr.
	dc [3]int
	// predictors are PMV by index r and direction s.
	predictors [2][2]vector
	// col and row are the macroblock's place.
	col, row int
	// directions is the last macroblock's mbForward and mbBackward,
	// which a skipped one of a B picture repeats.
	directions int
	// motion is the macroblock's motion type; vectors, selects and
	// differential are its vectors with the fields they refer to, by
	// index r and direction s, and the dual prime difference.
	motion       int
	vectors      [2][2]vector
	selects      [2][2]int
	differential vector

	block block
	edge  edgeBuffer
}

func (s *slice) start(t *tables, p *picture) { s.t, s.p = t, p }

// decode decodes the slice that starts in macroblock row row.
func (s *slice) decode(row int, data []byte) error {
	r, p := &s.r, s.p
	r.Reset(data)
	if !p.mpeg1 && p.layout.height > maxPlainRows {
		const rowBits = 7
		row += r.Int(3) << rowBits
	}
	if row >= p.mbRows {
		return invalid("slice in row %d of %d", row, p.mbRows)
	}
	if err := s.readScale(); err != nil {
		return err
	}
	for r.Flag() {
		const extraInformation = 8
		r.Skip(extraInformation)
		if r.Overrun() {
			return invalid("slice header of %d bytes", len(data))
		}
	}
	s.resetDC()
	s.predictors = [2][2]vector{}
	s.directions = 0
	at := row*p.layout.mbWidth - 1
	for first := true; ; first = false {
		increment, err := s.increment()
		if err != nil {
			return err
		}
		if at+increment >= p.macroblocks {
			return invalid("macroblock %d of %d", at+increment, p.macroblocks)
		}
		if !first {
			for ; increment > 1; increment-- {
				at++
				if err := s.skip(at); err != nil {
					return err
				}
			}
		}
		at += increment
		s.place(at)
		if err := s.macroblock(); err != nil {
			return err
		}
		if r.Overrun() {
			return invalid("macroblock %d beyond the slice's %d bytes", at, len(data))
		}
		s.done(at)
		if r.Peek(sliceEnd) == 0 {
			return nil
		}
	}
}

func (s *slice) place(at int) { s.col, s.row = at%s.p.layout.mbWidth, at/s.p.layout.mbWidth }

func (s *slice) done(at int) {
	if !s.p.done[at] {
		s.p.done[at] = true
		s.p.decoded++
	}
}

func (s *slice) resetDC() {
	reset := 128 << s.p.dcPrecision
	s.dc = [3]int{reset, reset, reset}
}

func (s *slice) readScale() error {
	code := s.r.Int(5)
	switch {
	case code == 0:
		return invalid("quantiser scale 0")
	case s.p.nonLinearQuantiser:
		s.scale = int(nonLinearScale[code])
	default:
		s.scale = 2 * code
	}
	return nil
}

// increment reads how far the next macroblock is from the last.
func (s *slice) increment() (int, error) {
	n := 0
	for {
		v, ok := s.t.increment.next(&s.r)
		switch {
		case !ok || v == incrementStuffing && !s.p.mpeg1 || s.r.Overrun():
			return 0, invalid("macroblock address increment")
		case v == incrementEscape:
			n += escapeIncrement
		case v != incrementStuffing:
			return n + v, nil
		}
	}
}

// skip predicts a skipped macroblock: in a P picture from the same place,
// in a B picture as the last one was, with its vectors.
func (s *slice) skip(at int) error {
	s.place(at)
	s.resetDC()
	switch s.p.coding {
	case codingP:
		s.predictFromSamePlace()
	case codingB:
		if s.directions == 0 {
			return invalid("macroblock %d skipped after an intra one", at)
		}
		s.useWholeVectors(s.predictors[0])
		s.predict()
	default:
		return invalid("macroblock %d skipped in an I picture", at)
	}
	s.done(at)
	return nil
}

func (s *slice) predictFromSamePlace() {
	s.directions = mbForward
	s.predictors = [2][2]vector{}
	s.useWholeVectors([2]vector{})
	s.predict()
}

// useWholeVectors sets one vector a direction for the whole macroblock,
// of the frame in a frame picture and of the field of the same parity in
// a field picture.
func (s *slice) useWholeVectors(v [2]vector) {
	s.vectors[0] = v
	if s.p.structure == frameStructure {
		s.motion = motionFrame
		return
	}
	s.motion = motionField
	own := s.p.structure.parity()
	s.selects[0] = [2]int{own, own}
}

func (s *slice) macroblock() error {
	r, p := &s.r, s.p
	flags, ok := s.t.types[p.coding].next(r)
	if !ok {
		return invalid("macroblock type")
	}
	s.motion = motionFrame
	if p.structure != frameStructure {
		s.motion = motionField
	}
	directions := flags & (mbForward | mbBackward)
	if directions != 0 && (p.structure != frameStructure || !p.framePredFrameDCT) {
		if s.motion = r.Int(2); s.motion == 0 {
			return invalid("reserved motion type")
		}
	}
	fieldDCT := false
	if !p.framePredFrameDCT && p.structure == frameStructure && flags&(mbIntra|mbPattern) != 0 {
		fieldDCT = r.Flag()
	}
	if flags&mbQuant != 0 {
		if err := s.readScale(); err != nil {
			return err
		}
	}
	if err := s.readVectors(flags); err != nil {
		return err
	}
	s.directions = directions
	if flags&mbIntra != 0 {
		if !p.concealmentVectors {
			s.predictors = [2][2]vector{}
		}
		return s.intraBlocks(fieldDCT)
	}
	s.resetDC()
	pattern := 0
	if flags&mbPattern != 0 {
		var err error
		if pattern, err = s.pattern(); err != nil {
			return err
		}
	}
	if directions == 0 {
		s.predictFromSamePlace()
	} else {
		s.predict()
	}
	return s.interBlocks(pattern, fieldDCT)
}

// readVectors reads the vectors of the macroblock type flags: those of
// its directions, or an intra macroblock's concealment vector, which is
// read for the predictors it leaves.
func (s *slice) readVectors(flags int) error {
	concealment := flags&mbIntra != 0 && s.p.concealmentVectors
	if flags&mbForward != 0 || concealment {
		if err := s.readDirection(forward); err != nil {
			return err
		}
	}
	if flags&mbBackward != 0 {
		if err := s.readDirection(backward); err != nil {
			return err
		}
	}
	if concealment && !s.r.Flag() {
		return invalid("no marker after a concealment vector")
	}
	return nil
}

// pattern reads which blocks are coded, the first in bit maxBlocks-1.
func (s *slice) pattern() (int, error) {
	pattern, ok := s.t.pattern.next(&s.r)
	if !ok {
		return 0, invalid("coded block pattern")
	}
	const more = 2
	pattern <<= more
	if s.p.layout.chroma422 {
		pattern |= s.r.Int(more)
	}
	return pattern, nil
}

// readDirection reads the vectors of one direction, motion_vectors(s).
func (s *slice) readDirection(dir int) error {
	r := &s.r
	field := s.p.structure != frameStructure
	two := s.motion == motionField && !field || s.motion == motion16x8 && field
	switch {
	case two:
		for i := range 2 {
			s.selects[i][dir] = r.Int(1)
			if err := s.readVector(i, dir, !field, false); err != nil {
				return err
			}
		}
		return nil
	case s.motion == motionDualPrime:
		if dir == backward || s.p.coding != codingP {
			return invalid("dual prime prediction in a B picture")
		}
		if err := s.readVector(0, dir, !field, true); err != nil {
			return err
		}
	default:
		if field {
			s.selects[0][dir] = r.Int(1)
		}
		if err := s.readVector(0, dir, false, false); err != nil {
			return err
		}
	}
	s.predictors[1][dir] = s.predictors[0][dir]
	return nil
}

// readVector reads vector i of a direction, 7.6.3.1, halving its vertical
// predictor for a field's vector in a frame picture, and with the
// difference of a dual prime one.
func (s *slice) readVector(i, dir int, halved, differential bool) error {
	predictor := &s.predictors[i][dir]
	x, ok := s.component(s.p.fCode[dir][0], predictor.x)
	if !ok {
		return invalid("motion vector")
	}
	if differential {
		s.differential.x = s.readDifferential()
	}
	from := predictor.y
	if halved {
		from >>= 1
	}
	y, ok := s.component(s.p.fCode[dir][1], from)
	if !ok {
		return invalid("motion vector")
	}
	if differential {
		s.differential.y = s.readDifferential()
	}
	s.vectors[i][dir] = vector{x, y}
	if halved {
		y *= 2
	}
	*predictor = vector{x, y}
	return nil
}

// maxFCode is the largest f_code; 15 stands where no vector is coded.
const maxFCode = 9

func (s *slice) component(fCode, predictor int) (int, bool) {
	if fCode < 1 || fCode > maxFCode {
		return 0, false
	}
	code, ok := s.t.motion.next(&s.r)
	if !ok {
		return 0, false
	}
	size := fCode - 1
	delta := code
	if size > 0 && code != 0 {
		residual := s.r.Int(uint(size)) + 1
		if code > 0 {
			delta = (code-1)<<size + residual
		} else {
			delta = (code+1)<<size - residual
		}
	}
	limit := 16 << size
	switch v := predictor + delta; {
	case v < -limit:
		return v + 2*limit, true
	case v >= limit:
		return v - 2*limit, true
	default:
		return v, true
	}
}

// readDifferential reads a component of dmvector, Table B.11.
func (s *slice) readDifferential() int {
	switch {
	case !s.r.Flag():
		return 0
	case s.r.Flag():
		return -1
	}
	return 1
}
