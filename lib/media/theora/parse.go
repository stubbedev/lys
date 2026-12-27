package theora

import (
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

const (
	maxQualities = 3
	qualityBits  = 6
	reservedBits = 3
)

// frameHeader is a frame's type and the quality indices its blocks use,
// the first of them for every DC coefficient.
type frameHeader struct {
	inter     bool
	qualities [maxQualities]uint8
	n         int
}

// superblockCoding is whether a super block has no block coded, some or
// all.
type superblockCoding uint8

const (
	superNone superblockCoding = iota
	superPartly
	superFully
)

// vector is a motion vector in half pixels of the luma plane, up and
// right positive.
type vector struct{ x, y int8 }

// coefficients are a block's quantized coefficients in zig-zag order.
type coefficients [blockCoeffs]int16

// blockState is what the packet says of a block. The rest is not kept
// for a block that is not coded.
type blockState struct {
	coded     bool
	reference reference
	// quality indexes the frame's quality indices, for the AC
	// coefficients.
	quality uint8
	// coeffs counts the coefficients as the DC-only transform's rule
	// does: not the zeros of a run that ends the block (section 7.7.3).
	coeffs uint8
	// next is the coefficient the block's next token starts at.
	next   uint8
	motion vector
}

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalidFrame)
}

// parse reads a frame's packet into the block states and coefficients,
// the DC ones undone of their prediction.
func (d *Decoder) parse(packet []byte) error {
	d.coded = d.coded[:0]
	d.r.Reset(packet)
	if err := d.parseHeader(); err != nil {
		return err
	}
	if err := d.parseCodedBlocks(); err != nil {
		return err
	}
	if len(d.coded) > 0 {
		if err := d.parseCodedFrame(); err != nil {
			return err
		}
	}
	if d.r.Overrun() {
		return invalid("it ends %d bits before the frame does", -d.r.Left())
	}
	return nil
}

func (d *Decoder) parseCodedFrame() error {
	d.parseModes()
	if d.header.inter {
		d.parseMotion()
	}
	if err := d.parseQualities(); err != nil {
		return err
	}
	if err := d.parseCoefficients(); err != nil {
		return err
	}
	d.undoPrediction()
	return nil
}

// parseHeader reads the frame header (section 7.1).
func (d *Decoder) parseHeader() error {
	r := &d.r
	if r.Flag() {
		return invalid("a header, not a frame")
	}
	h := frameHeader{inter: r.Flag()}
	for more := true; more; {
		h.qualities[h.n] = uint8(r.Read(qualityBits)) //nolint:gosec // six bits
		h.n++
		more = h.n < maxQualities && r.Flag()
	}
	if !h.inter {
		if reserved := r.Read(reservedBits); reserved != 0 {
			return invalid("an intra frame with reserved bits %03b", reserved)
		}
	}
	d.header = h
	return nil
}

// bitRuns reads a bit string coded as runs of equal bits (section 7.2).
type bitRuns struct {
	r    *msb.Reader
	code *runCode
	bit  bool
	left int
	// last is the length of the run before, zero at the start.
	last int
}

func (b *bitRuns) next() bool {
	if b.left == 0 {
		if b.last == 0 || b.last == b.code.reread {
			b.bit = b.r.Flag()
		} else {
			b.bit = !b.bit
		}
		l := b.code.lengths[ones(b.r, len(b.code.lengths)-1)]
		b.left = l.start + b.r.Int(l.extra)
		b.last = b.left
	}
	b.left--
	return b.bit
}

// end checks that no run goes on past the string.
func (b *bitRuns) end(what string) error {
	if b.left > 0 {
		return invalid("a run of %d past the %s", b.left, what)
	}
	return nil
}

// ones counts one bits up to a zero, which it reads too, or to most.
func ones(r *msb.Reader, most int) int {
	n := 0
	for n < most && r.Flag() {
		n++
	}
	return n
}

// parseCodedBlocks reads which blocks are coded (section 7.3), and lists
// them in coded order.
func (d *Decoder) parseCodedBlocks() error {
	if !d.header.inter {
		for _, b := range d.layout.order {
			d.blocks[b] = blockState{coded: true}
		}
		d.coded = append(d.coded, d.layout.order...)
		return nil
	}
	partly := bitRuns{r: &d.r, code: &longRuns}
	for i := range d.sbCoded {
		d.sbCoded[i] = superNone
		if partly.next() {
			d.sbCoded[i] = superPartly
		}
	}
	if err := partly.end("partially coded super blocks"); err != nil {
		return err
	}
	fully := bitRuns{r: &d.r, code: &longRuns}
	for i, c := range d.sbCoded {
		if c != superPartly && fully.next() {
			d.sbCoded[i] = superFully
		}
	}
	if err := fully.end("fully coded super blocks"); err != nil {
		return err
	}
	blocks := bitRuns{r: &d.r, code: &shortRuns}
	start := int32(0)
	for i, end := range d.layout.superblocks {
		for _, b := range d.layout.order[start:end] {
			coded := d.sbCoded[i] == superFully || d.sbCoded[i] == superPartly && blocks.next()
			d.blocks[b] = blockState{coded: coded}
			if coded {
				d.coded = append(d.coded, b)
			}
		}
		start = end
	}
	return blocks.end("coded blocks")
}

// parseModes reads the macro blocks' coding modes (section 7.4).
func (d *Decoder) parseModes() {
	r := &d.r
	if !d.header.inter {
		return
	}
	scheme := r.Int(modeBits)
	alphabet := modeSchemes[scheme%schemeDirect]
	if scheme == schemeInStream {
		for m := range modeCount {
			alphabet[r.Read(modeBits)] = m
		}
	}
	for i := range d.layout.macroblocks {
		switch {
		case !d.lumaCoded(&d.layout.macroblocks[i]):
			d.modes[i] = interNoMV
		case scheme == schemeDirect:
			d.modes[i] = mode(r.Read(modeBits)) //nolint:gosec // three bits
		default:
			d.modes[i] = alphabet[ones(r, longestModeUnary)]
		}
	}
}

func (d *Decoder) lumaCoded(m *macroblock) bool {
	for _, b := range m[:lumaBlocks] {
		if d.blocks[b].coded {
			return true
		}
	}
	return false
}

// parseMotion reads the macro blocks' motion vectors and gives each
// block its own and its reference (section 7.5).
func (d *Decoder) parseMotion() {
	component := huffmanComponent
	if d.r.Flag() {
		component = directComponent
	}
	read := func() vector {
		x := component(&d.r)
		return vector{x, component(&d.r)}
	}
	blocks := lumaBlocks + 2*d.layout.chroma
	var last, last2 vector
	for i := range d.layout.macroblocks {
		m := &d.layout.macroblocks[i]
		var v vector
		mode := d.modes[i]
		switch mode {
		case interMV:
			v = read()
			last, last2 = v, last
		case interMVLast:
			v = last
		case interMVLast2:
			v = last2
			last, last2 = v, last
		case interGoldenMV:
			v = read()
		case interMVFour:
			last2 = last
			for _, b := range m[:lumaBlocks] {
				if d.blocks[b].coded {
					last = read()
					d.blocks[b].motion = last
				}
			}
			d.averageMotion(m)
		}
		for _, b := range m[:blocks] {
			d.blocks[b].reference = modeReference[mode]
			if mode != interMVFour {
				d.blocks[b].motion = v
			}
		}
	}
}

// averageMotion gives the chroma blocks of a macro block with four
// vectors the mean of those of the luma blocks they cover.
func (d *Decoder) averageMotion(m *macroblock) {
	n := d.layout.chroma
	covered := lumaBlocks / n
	for c := range n {
		x, y := 0, 0
		for _, b := range m[c*covered : (c+1)*covered] {
			v := d.blocks[b].motion
			x, y = x+int(v.x), y+int(v.y)
		}
		v := vector{roundedMean(x, covered), roundedMean(y, covered)}
		d.blocks[m[lumaBlocks+c]].motion, d.blocks[m[lumaBlocks+n+c]].motion = v, v
	}
}

// roundedMean is sum over n, ties rounded away from zero.
func roundedMean(sum, n int) int8 {
	if sum < 0 {
		return int8((sum - n/2) / n) //nolint:gosec // a mean of int8s
	}
	return int8((sum + n/2) / n) //nolint:gosec // a mean of int8s
}

// huffmanComponent reads a vector component in the code of section
// 7.5.1, directComponent one coded as a magnitude and sign.
func huffmanComponent(r *msb.Reader) int8 {
	var magnitude int
	switch prefix := r.Int(3); prefix {
	case 0:
		return 0
	case 1:
		return 1
	case 2:
		return -1
	case 3, 4:
		magnitude = prefix - 1
	case 5:
		magnitude = 4 + r.Int(2)
	case 6:
		magnitude = 8 + r.Int(3)
	default:
		magnitude = 16 + r.Int(4)
	}
	return signed(r, magnitude)
}

func directComponent(r *msb.Reader) int8 { return signed(r, r.Int(5)) }

func signed(r *msb.Reader, magnitude int) int8 {
	if r.Flag() {
		magnitude = -magnitude
	}
	return int8(magnitude) //nolint:gosec // at most 31
}

// parseQualities reads which of the frame's quality indices each block
// uses (section 7.6).
func (d *Decoder) parseQualities() error {
	for q := range d.header.n - 1 {
		later := bitRuns{r: &d.r, code: &longRuns}
		for _, b := range d.coded {
			if s := &d.blocks[b]; int(s.quality) == q && later.next() {
				s.quality++
			}
		}
		if err := later.end("coded blocks' qualities"); err != nil {
			return err
		}
	}
	return nil
}

// parseCoefficients reads the blocks' DCT tokens (section 7.7): in 64
// passes, one for each coefficient, over the blocks whose next token
// starts there.
func (d *Decoder) parseCoefficients() error {
	r := &d.r
	chroma := int32(d.layout.planes[1].first) //nolint:gosec // MaxPixels bounds the blocks
	var tables [2]int
	ended, group := 0, 0
	unfinished := append(d.active[:0], d.coded...)
	for at := 0; at < blockCoeffs && (len(unfinished) > 0 || at <= firstAC); at++ {
		if at <= firstAC {
			tables = [2]int{r.Int(tableIndexBits), r.Int(tableIndexBits)}
		}
		if at == groupEnds[group] {
			group++
		}
		luma := &d.setup.huffman[group*tablesPerGroup+tables[0]]
		other := &d.setup.huffman[group*tablesPerGroup+tables[1]]
		blocks := unfinished
		unfinished = blocks[:0]
		for i, b := range blocks {
			s := &d.blocks[b]
			if int(s.next) != at {
				unfinished = append(unfinished, b)
				continue
			}
			s.coeffs = s.next
			if ended > 0 {
				ended--
				continue
			}
			table := luma
			if b >= chroma {
				table = other
			}
			token := table.token(r)
			if token < endTokens {
				run := endRuns[token]
				ended = run.start + r.Int(run.extra)
				if ended == 0 {
					ended = len(unfinished) + len(blocks) - i
				}
				ended--
				continue
			}
			if err := s.fill(&d.coeffs[b], token, r); err != nil {
				return err
			}
			if s.next < blockCoeffs {
				unfinished = append(unfinished, b)
			}
		}
	}
	if ended > 0 {
		return invalid("%d blocks ended past the last", ended)
	}
	return nil
}

// firstAC is the first AC coefficient, where the AC tables' indices are
// read.
const firstAC = 1

// fill puts the coefficients of token, which does not end the block, in
// c, whose coefficients are zero from s.next on (section 7.7.2).
func (s *blockState) fill(c *coefficients, token uint8, r *msb.Reader) error {
	at := int(s.next)
	if token < firstValue {
		at += r.Int(zeroRunBits[token-endTokens]) + 1
		if at > blockCoeffs {
			return invalid("a run of zeros to coefficient %d", at)
		}
		s.next = uint8(at) //nolint:gosec // at most blockCoeffs
		return nil
	}
	v := &valueTokens[token-firstValue]
	negative := v.signed && r.Flag()
	value := v.magnitude + int16(r.Read(v.magnitudeBits)) //nolint:gosec // at most nine bits
	if negative {
		value = -value
	}
	at += int(v.run) + r.Int(v.runBits)
	if at >= blockCoeffs {
		return invalid("a value at coefficient %d", at)
	}
	c[at] = value
	s.next = uint8(at + 1) //nolint:gosec // at most blockCoeffs
	s.coeffs = s.next
	return nil
}

// undoPrediction adds each DC coefficient's predictor, made of its
// neighbours' with the same reference (section 7.8).
func (d *Decoder) undoPrediction() {
	for _, p := range d.layout.planes {
		var last [refCount]int16
		near := [neighbours]int{-1, -p.width - 1, -p.width, -p.width + 1}
		b := p.first
		for y := range p.height {
			for x := range p.width {
				s := &d.blocks[b]
				if s.coded {
					inside := left | downLeft | down | downRight
					if x == 0 {
						inside &^= left | downLeft
					}
					if x == p.width-1 {
						inside &^= downRight
					}
					if y == 0 {
						inside &^= downLeft | down | downRight
					}
					var dc [neighbours]int32
					found := 0
					for i, by := range near {
						if inside>>i&1 == 0 {
							continue
						}
						if n := &d.blocks[b+by]; n.coded && n.reference == s.reference {
							found |= 1 << i
							dc[i] = int32(d.coeffs[b+by][0])
						}
					}
					predictor := int32(last[s.reference])
					if found != 0 {
						predictor = predictDC(found, &dc)
					}
					d.coeffs[b][0] += int16(predictor) //nolint:gosec // wraps as section 7.8.2 has it
					last[s.reference] = d.coeffs[b][0]
				}
				b++
			}
		}
	}
}

// predictDC is the predictor from the neighbours found, whose DC
// coefficients are dc.
func predictDC(found int, dc *[neighbours]int32) int32 {
	w := &dcWeights[found]
	sum := int32(0)
	for i, weight := range w.weights {
		sum += weight * dc[i]
	}
	p := sum / w.divisor
	const corner, most = left | downLeft | down, 128
	if found&corner != corner {
		return p
	}
	for _, i := range [...]int{2, 0, 1} {
		if gap := p - dc[i]; gap > most || gap < -most {
			return dc[i]
		}
	}
	return p
}
