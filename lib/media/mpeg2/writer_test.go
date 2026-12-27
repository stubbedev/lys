package mpeg2

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
)

// streamWriter writes synthetic streams with what FFmpeg's encoder does
// not code: field pictures and every prediction mode, chosen at random,
// each vector within its picture. It works out no picture, so what a
// stream shows is for another decoder to say.
type streamWriter struct {
	b    []byte
	free int
	rng  *rand.Rand
	// used counts what the macroblocks use, by name.
	used map[string]int
}

func newStreamWriter(seed uint64) *streamWriter {
	return &streamWriter{rng: rand.New(rand.NewPCG(seed, 1)), used: map[string]int{}}
}

func (w *streamWriter) put(v, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.free == 0 {
			w.b = append(w.b, 0)
			w.free = 8
		}
		w.free--
		w.b[len(w.b)-1] |= byte(v>>i&1) << w.free
	}
}

func (w *streamWriter) flag(on bool) {
	v := 0
	if on {
		v = 1
	}
	w.put(v, 1)
}

func (w *streamWriter) code(s string) {
	for _, b := range s {
		w.put(int(b-'0'), 1)
	}
}

func (w *streamWriter) value(codes []code, v int) {
	for _, c := range codes {
		if int(c.value) == v {
			w.code(c.bits)
			return
		}
	}
	panic(fmt.Sprintf("no code for %d", v))
}

func (w *streamWriter) start(code byte) {
	w.free = 0
	w.b = append(w.b, 0, 0, 1, code)
}

func (w *streamWriter) oneIn(n int) bool { return w.rng.IntN(n) == 0 }

// synthSequence is a synthetic stream's sequence header.
type synthSequence struct {
	width, height    int
	mpeg1, chroma422 bool
	progressive      bool
	lowDelay         bool
}

func (w *streamWriter) sequence(s synthSequence) {
	w.start(sequenceStart)
	w.put(s.width, 12)
	w.put(s.height, 12)
	w.put(1, 4)
	w.put(3, 4)
	w.put(20000, 18)
	w.put(1, 1)
	w.put(112, 10)
	w.put(0, 3)
	if s.mpeg1 {
		return
	}
	w.start(extensionStart)
	w.put(sequenceExtension, 4)
	profile, format := 0x48, chroma420
	if s.chroma422 {
		profile, format = 0x85, chroma422
	}
	w.put(profile, 8)
	w.flag(s.progressive)
	w.put(format, 2)
	w.put(0, 4+12)
	w.put(1, 1)
	w.put(0, 8)
	w.flag(s.lowDelay)
	w.put(0, 7)
}

func (w *streamWriter) group(closed, broken bool) {
	w.start(groupStart)
	w.put(1<<12, 25)
	w.flag(closed)
	w.flag(broken)
}

// synthPicture is a synthetic picture: its header, and what its
// macroblocks may use.
type synthPicture struct {
	coding            codingType
	temporalReference int
	structure         structure
	// second is the second field of a frame whose first is an I field.
	second        bool
	topFieldFirst bool
	framePred     bool
	concealment   bool
	nonLinear     bool
	intraTable    int
	alternateScan bool
	dcPrecision   int
	fullPel       bool
	// backwardOnly predicts a B picture from the later anchor alone.
	backwardOnly bool
}

// synthFCode is the f_code of every vector: 32 samples either way.
const synthFCode = 3

// macroblockWriter is the state a slice's macroblocks are coded against.
type macroblockWriter struct {
	*streamWriter
	s          synthSequence
	p          synthPicture
	predictors [2][2]vector
	dc         [3]int
	directions int
	col, row   int
}

func (w *streamWriter) picture(s synthSequence, p synthPicture) {
	w.start(pictureStart)
	w.put(p.temporalReference, 10)
	w.put(int(p.coding), 3)
	w.put(0xffff, 16)
	for range p.coding.directions() {
		if s.mpeg1 {
			w.flag(p.fullPel)
			w.put(synthFCode, 3)
		} else {
			w.put(7, 4)
		}
	}
	w.put(0, 1)
	if !s.mpeg1 {
		w.start(extensionStart)
		w.put(pictureCodingExtension, 4)
		for dir := range 2 {
			fCode := 15
			if dir < p.coding.directions() || dir == forward && p.concealment {
				fCode = synthFCode
			}
			w.put(fCode, 4)
			w.put(fCode, 4)
		}
		w.put(p.dcPrecision, 2)
		w.put(int(p.structure), 2)
		w.flag(p.topFieldFirst)
		w.flag(p.framePred)
		w.flag(p.concealment)
		w.flag(p.nonLinear)
		w.put(p.intraTable, 1)
		w.flag(p.alternateScan)
		w.put(0, 1)
		w.flag(s.progressive)
		w.flag(s.progressive)
		w.put(0, 1)
	}
	rows := s.height / mbSize
	if p.structure != frameStructure {
		rows /= 2
	}
	m := macroblockWriter{streamWriter: w, s: s, p: p}
	for m.row = range rows {
		m.slice()
	}
}

func (m *macroblockWriter) slice() {
	m.start(byte(sliceStartMin + m.row))
	m.put(1+m.rng.IntN(6), 5)
	m.put(0, 1)
	m.resetDC()
	m.predictors = [2][2]vector{}
	m.directions = 0
	columns := m.s.width / mbSize
	increment := 1
	for m.col = range columns {
		if m.col > 0 && m.col < columns-1 && m.oneIn(6) && m.skip() {
			increment++
			continue
		}
		m.value(incrementCodes[:], increment)
		increment = 1
		m.macroblock()
	}
}

func (m *macroblockWriter) resetDC() {
	reset := 128 << m.p.dcPrecision
	m.dc = [3]int{reset, reset, reset}
}

// lines is how many lines the picture has, and a field's prediction in it
// sees.
func (m *macroblockWriter) lines(field bool) int {
	if m.p.structure != frameStructure || field {
		return m.s.height / 2
	}
	return m.s.height
}

// inside reports whether the prediction of a block of the macroblock's
// column, height lines from y on, is within its reference.
func (m *macroblockWriter) inside(v vector, y, height, lines int) bool {
	x := 2*m.col*mbSize + v.x
	y = 2*y + v.y
	return x >= 0 && x <= 2*(m.s.width-mbSize) && y >= 0 && y <= 2*(lines-height)
}

// skip skips a macroblock where the picture lets one be.
func (m *macroblockWriter) skip() bool {
	switch {
	case m.p.coding == codingI || m.p.second:
		return false
	case m.p.coding == codingP:
		m.predictors = [2][2]vector{}
	case m.directions == 0 || m.p.fullPel:
		// FFmpeg takes a skipped macroblock's whole-sample vectors for
		// half-sample ones, so there is nothing to compare one with.
		return false
	default:
		for dir, flag := range [...]int{mbForward, mbBackward} {
			v := m.predictors[0][dir]
			if m.directions&flag != 0 && !m.inside(v, m.row*mbSize, mbSize, m.lines(false)) {
				return false
			}
		}
	}
	m.resetDC()
	m.used["skipped"]++
	return true
}

// flags chooses a macroblock type the picture has.
func (m *macroblockWriter) flags() int {
	codes := typeCodesB[:]
	switch m.p.coding {
	case codingI:
		codes = typeCodesI[:]
	case codingP:
		codes = typeCodesP[:]
	}
	for {
		flags := int(codes[m.rng.IntN(len(codes))].value)
		switch {
		case m.p.second && flags&(mbIntra|mbForward) == 0:
		case m.p.backwardOnly && flags&mbForward != 0:
		case m.p.coding != codingI && flags&mbIntra != 0 && !m.oneIn(3):
		default:
			return flags
		}
	}
}

func (m *macroblockWriter) macroblock() {
	flags := m.flags()
	switch m.p.coding {
	case codingI:
		m.value(typeCodesI[:], flags)
	case codingP:
		m.value(typeCodesP[:], flags)
	default:
		m.value(typeCodesB[:], flags)
	}
	directions := flags & (mbForward | mbBackward)
	motion := motionFrame
	field := m.p.structure != frameStructure
	if field {
		motion = motionField
	}
	coded := false
	var dual, differential vector
	if directions != 0 && !m.p.framePred {
		motion = 1 + m.rng.IntN(3)
		if motion == motionDualPrime {
			var ok bool
			if dual, differential, ok = m.dualPrime(); !ok {
				motion = 1 + m.rng.IntN(2)
			}
		}
		m.put(motion, 2)
		coded = true
	}
	if !m.p.framePred && !field && flags&(mbIntra|mbPattern) != 0 {
		fieldDCT := m.oneIn(2)
		m.flag(fieldDCT)
		if fieldDCT {
			m.used["field DCT"]++
		}
	}
	if flags&mbQuant != 0 {
		m.put(1+m.rng.IntN(6), 5)
	}
	if coded || directions != 0 {
		m.used[fmt.Sprintf("field picture %t motion %d", field, motion)]++
	}
	concealment := flags&mbIntra != 0 && m.p.concealment
	for dir, flag := range [...]int{mbForward, mbBackward} {
		if flags&flag == 0 && (!concealment || dir == backward) {
			continue
		}
		if motion == motionDualPrime {
			m.dualPrimeVector(dual, differential, field)
			continue
		}
		m.vectors(dir, motion, field)
	}
	if concealment {
		m.put(1, 1)
	}
	if directions == 0 && !concealment {
		m.predictors = [2][2]vector{}
	}
	m.directions = directions
	if flags&mbIntra != 0 {
		m.intra()
		return
	}
	m.resetDC()
	if flags&mbPattern != 0 {
		m.inter()
	}
}

func (m *macroblockWriter) vectors(dir, motion int, field bool) {
	two := motion == motionField && !field || motion == motion16x8 && field
	if !two {
		if field {
			m.put(m.parity(), 1)
		}
		m.vector(0, dir, m.randomVector(m.row*mbSize, mbSize, m.lines(field)), false)
		m.predictors[1][dir] = m.predictors[0][dir]
		return
	}
	const half = mbSize / 2
	for i := range 2 {
		y := m.row * half
		if field {
			y = m.row*mbSize + i*half
		}
		m.put(m.parity(), 1)
		m.vector(i, dir, m.randomVector(y, half, m.lines(true)), !field)
	}
}

// parity chooses the field a vector refers to: only the first one from
// the second field of an I frame.
func (m *macroblockWriter) parity() int {
	if m.p.second {
		return 1 - m.p.structure.parity()
	}
	return m.rng.IntN(2)
}

func (m *macroblockWriter) randomVector(y, height, lines int) vector {
	for range 20 {
		v := vector{m.rng.IntN(64) - 32, m.rng.IntN(48) - 24}
		if m.p.fullPel {
			v = vector{v.x / 2, v.y / 2}
			if m.inside(vector{2 * v.x, 2 * v.y}, y, height, lines) {
				return v
			}
			continue
		}
		if m.inside(v, y, height, lines) {
			return v
		}
	}
	return vector{}
}

// dualPrime chooses a dual prime vector and difference, all of whose
// derived vectors are inside too.
func (m *macroblockWriter) dualPrime() (v, differential vector, ok bool) {
	if m.p.coding != codingP || m.p.second {
		return v, differential, false
	}
	field := m.p.structure != frameStructure
	y, height := m.row*mbSize/2, mbSize/2
	if field {
		y, height = m.row*mbSize, mbSize
	}
	for range 100 {
		v = m.randomVector(y, height, m.lines(true))
		s := slice{differential: vector{m.rng.IntN(3) - 1, m.rng.IntN(3) - 1}}
		ok = true
		for parity := range 2 {
			for _, distance := range []int{1, 3} {
				ok = ok && m.inside(s.derived(v, distance, parity), y, height, m.lines(true))
			}
		}
		if ok {
			return v, s.differential, true
		}
	}
	return v, differential, false
}

func (m *macroblockWriter) dualPrimeVector(v, differential vector, field bool) {
	from := m.predictors[0][forward]
	m.component(v.x - from.x)
	m.differential(differential.x)
	if !field {
		from.y >>= 1
	}
	m.component(v.y - from.y)
	m.differential(differential.y)
	if !field {
		v.y *= 2
	}
	m.predictors[0][forward], m.predictors[1][forward] = v, v
}

func (m *macroblockWriter) differential(v int) {
	m.code(map[int]string{0: "0", 1: "10", -1: "11"}[v])
}

func (m *macroblockWriter) vector(i, dir int, v vector, halved bool) {
	from := m.predictors[i][dir]
	if halved {
		from.y >>= 1
	}
	m.component(v.x - from.x)
	m.component(v.y - from.y)
	if halved {
		v.y *= 2
	}
	m.predictors[i][dir] = v
}

func (m *macroblockWriter) component(delta int) {
	const size, limit = synthFCode - 1, 16 << (synthFCode - 1)
	switch {
	case delta < -limit:
		delta += 2 * limit
	case delta >= limit:
		delta -= 2 * limit
	}
	magnitude := max(delta, -delta)
	if delta == 0 {
		m.value(motionCodes[:], 0)
		return
	}
	code := (magnitude-1)>>size + 1
	if delta < 0 {
		code = -code
	}
	m.value(motionCodes[:], code)
	m.put((magnitude-1)&(1<<size-1), size)
}

func (m *macroblockWriter) blocks() int {
	if m.s.chroma422 {
		return maxBlocks
	}
	return maxBlocks - 2
}

func (m *macroblockWriter) intra() {
	m.used["intra"]++
	for i := range m.blocks() {
		sizes, component := dcSizeLumaCodes[:], 0
		if i >= lumaBlocks {
			sizes, component = dcSizeChromaCodes[:], 1+i&1
		}
		dc := (64 + m.rng.IntN(128)) << m.p.dcPrecision
		difference := dc - m.dc[component]
		m.dc[component] = dc
		size := bits.Len(uint(max(difference, -difference)))
		m.value(sizes, size)
		if difference < 0 {
			difference += 1<<size - 1
		}
		m.put(difference, size)
		m.coefficients(1, m.p.intraTable)
	}
}

func (m *macroblockWriter) inter() {
	n := m.blocks()
	pattern := 1 + m.rng.IntN(1<<n-1)
	if m.s.chroma422 {
		m.value(patternCodes[:], pattern>>2)
		m.put(pattern&3, 2)
	} else {
		m.value(patternCodes[:], pattern)
	}
	for i := range n {
		if pattern>>(n-1-i)&1 != 0 {
			m.coefficients(0, 0)
		}
	}
}

// coefficients writes a few coefficients from scan position at on, some
// of them escaped, and the end of the block.
func (m *macroblockWriter) coefficients(at, table int) {
	codes, end := coefCodes0[:], "10"
	if table == 1 {
		codes, end = coefCodes1[:], "0110"
	}
	for i := range 1 + m.rng.IntN(4) {
		run := min(m.rng.IntN(14), lastCoef-at)
		level := 1 + m.rng.IntN(1+12/(run+1))
		at += run + 1
		if at > lastCoef+1 {
			break
		}
		m.coefficient(codes, i == 0 && run+1 == at, run, level)
		if at > lastCoef {
			break
		}
	}
	m.code(end)
}

func (m *macroblockWriter) coefficient(codes []coefCode, first bool, run, level int) {
	negative := m.oneIn(2)
	if first && run == 0 && level == 1 {
		m.code("1")
		m.flag(negative)
		return
	}
	for _, c := range codes {
		if int(c.run) == run && int(c.level) == level && !m.oneIn(8) {
			m.code(c.bits)
			m.flag(negative)
			return
		}
	}
	m.used["escape"]++
	m.code(coefEscape)
	m.put(run, 6)
	if negative {
		level = -level
	}
	if m.s.mpeg1 {
		m.put(level&0xff, 8)
	} else {
		m.put(level&0xfff, 12)
	}
}
