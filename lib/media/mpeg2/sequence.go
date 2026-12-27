package mpeg2

import "github.com/stubbedev/lys/lib/media/internal/msb"

// Sequence is what a sequence header, with MPEG-2's extensions to it,
// says of the pictures.
type Sequence struct {
	Width, Height int
	// AspectX and AspectY are the display aspect ratio of the whole
	// Width x Height picture in reduced form, zero where the header's
	// code is reserved.
	AspectX, AspectY int
	// FrameRateNum over FrameRateDen is the frames per second, zero
	// where the header's code is reserved.
	FrameRateNum, FrameRateDen int
	// Progressive is set where every picture is a progressive frame.
	Progressive bool
	// MPEG1 is set for ISO/IEC 11172-2, which has no sequence extension.
	MPEG1 bool
	// ColorPrimaries, TransferCharacteristics and MatrixCoefficients are
	// the sequence display extension's codes (ISO/IEC 23091-2), zero
	// where there is none.
	ColorPrimaries, TransferCharacteristics, MatrixCoefficients uint16
}

// sequence is a sequence header as the decoder keeps it.
type sequence struct {
	Sequence
	// matrices are those in effect from the header on.
	matrices matrices
	// chroma422 is set for 4:2:2.
	chroma422 bool
	lowDelay  bool
	// aspect is aspect_ratio_information and displayWidth and
	// displayHeight the size it holds for.
	aspect                      int
	displayWidth, displayHeight int
	// failure is why the decoder does not decode the sequence.
	failure error
}

type ratio struct{ num, den int }

// frameRates are the frame rate codes, Table 6-4.
var frameRates = [...]ratio{
	1: {24000, 1001}, 2: {24, 1}, 3: {25, 1}, 4: {30000, 1001}, 5: {30, 1}, 6: {50, 1}, 7: {60000, 1001}, 8: {60, 1},
}

// displayAspects are MPEG-2's aspect ratio codes from 2 on, Table 6-3;
// code 1 is square samples.
var displayAspects = [...]ratio{2: {4, 3}, 3: {16, 9}, 4: {221, 100}}

const squareSamples = 1

// sampleHeights are MPEG-1's aspect ratio codes, the height of a sample
// over its width in ten thousandths (ISO/IEC 11172-2, 2.4.3.2).
var sampleHeights = [...]int{
	1: 10000, 2: 6735, 3: 7031, 4: 7615, 5: 8055, 6: 8437, 7: 8935,
	8: 9157, 9: 9815, 10: 10255, 11: 10695, 12: 10950, 13: 11575, 14: 12015,
}

const sampleHeightUnit = 10000

// The chroma formats decoded, Table 6-5.
const (
	chroma420 = 1
	chroma422 = 2
)

// ParseSequence reads the first sequence header in data, with the
// extensions that follow it: what a demuxer or player needs to know of a
// stream before its first picture is decoded. A sequence Decode does not
// decode is an error.
func ParseSequence(data []byte) (Sequence, error) {
	units := unitReader{b: data}
	for units.next() {
		if units.code != sequenceStart {
			continue
		}
		s, err := parseSequenceHeader(units.data)
		if err != nil {
			return Sequence{}, err
		}
		for units.next() && units.code != pictureStart && units.code != groupStart {
			if units.code != extensionStart {
				continue
			}
			if err := s.extend(units.data); err != nil {
				return Sequence{}, err
			}
		}
		s.finish()
		if err := s.validate(); err != nil {
			return Sequence{}, err
		}
		return s.Sequence, nil
	}
	return Sequence{}, invalid("no sequence header")
}

func parseSequenceHeader(data []byte) (sequence, error) {
	var r msb.Reader
	r.Reset(data)
	s := sequence{matrices: defaultMatrices()}
	s.MPEG1, s.Progressive = true, true
	s.Width, s.Height = r.Int(12), r.Int(12)
	s.aspect = r.Int(4)
	if code := r.Int(4); code > 0 && code < len(frameRates) {
		s.FrameRateNum, s.FrameRateDen = frameRates[code].num, frameRates[code].den
	}
	const bitRateMarkerBufferConstrained = 18 + 1 + 10 + 1
	r.Skip(bitRateMarkerBufferConstrained)
	s.matrices.read(&r, matrixIntra, matrixNonIntra)
	if r.Overrun() {
		return sequence{}, invalid("sequence header of %d bytes", len(data))
	}
	return s, nil
}

// extend reads an extension that follows a sequence header, if it is one
// of the sequence's.
func (s *sequence) extend(data []byte) error {
	if err := s.readExtension(data); err != nil {
		s.failure = err
		return err
	}
	return nil
}

func (s *sequence) readExtension(data []byte) error {
	var r msb.Reader
	r.Reset(data)
	switch r.Int(4) {
	case sequenceExtension:
		const profileAndLevel = 8
		r.Skip(profileAndLevel)
		s.MPEG1 = false
		s.Progressive = r.Flag()
		switch r.Int(2) {
		case chroma420:
		case chroma422:
			s.chroma422 = true
		default:
			return unsupported("chroma format other than 4:2:0 and 4:2:2")
		}
		s.Width |= r.Int(2) << 12
		s.Height |= r.Int(2) << 12
		const bitRateMarkerBuffer = 12 + 1 + 8
		r.Skip(bitRateMarkerBuffer)
		s.lowDelay = r.Flag()
		s.FrameRateNum *= r.Int(2) + 1
		s.FrameRateDen *= r.Int(5) + 1
	case sequenceDisplayExtension:
		const videoFormat = 3
		r.Skip(videoFormat)
		if r.Flag() {
			s.ColorPrimaries, s.TransferCharacteristics, s.MatrixCoefficients = uint16(r.Read(8)), uint16(r.Read(8)), uint16(r.Read(8)) //nolint:gosec // eight bits each
		}
		s.displayWidth = r.Int(14)
		r.Skip(1)
		s.displayHeight = r.Int(14)
	case sequenceScalable:
		return unsupported("scalable extension")
	}
	if r.Overrun() {
		return invalid("sequence extension of %d bytes", len(data))
	}
	return nil
}

// finish works out what depends on the header and its extensions both.
func (s *sequence) finish() {
	s.AspectX, s.AspectY = 0, 0
	switch {
	case s.aspect == squareSamples:
		s.setAspect(s.Width, s.Height)
	case s.MPEG1:
		if s.aspect > 0 && s.aspect < len(sampleHeights) {
			s.setAspect(s.Width*sampleHeightUnit, s.Height*sampleHeights[s.aspect])
		}
	case s.aspect > 0 && s.aspect < len(displayAspects):
		a := displayAspects[s.aspect]
		if s.displayWidth > 0 && s.displayHeight > 0 {
			a.num *= s.displayHeight * s.Width
			a.den *= s.displayWidth * s.Height
		}
		s.setAspect(a.num, a.den)
	}
	if d := gcd(s.FrameRateNum, s.FrameRateDen); d > 1 {
		s.FrameRateNum /= d
		s.FrameRateDen /= d
	}
}

func (s *sequence) setAspect(x, y int) {
	if d := gcd(x, y); d > 0 {
		s.AspectX, s.AspectY = x/d, y/d
	}
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// validate reports whether the decoder decodes pictures of the sequence.
func (s *sequence) validate() error {
	switch {
	case s.failure != nil:
		return s.failure
	case s.Width == 0 || s.Height == 0:
		return invalid("%dx%d pictures", s.Width, s.Height)
	case s.Width > MaxWidth || s.Height > MaxHeight || s.Width*s.Height > MaxPixels:
		return unsupported("pictures beyond the largest size decoded")
	}
	return nil
}

func (d *Decoder) sequenceHeader(data []byte) error {
	s, err := parseSequenceHeader(data)
	if err != nil {
		return err
	}
	d.coded, d.matrices, d.atSequence, d.sequences = s, s.matrices, true, sequenceRead
	return nil
}

// activate lays the decoder out for the last sequence header, if it
// changed what the frames are.
func (d *Decoder) activate() error {
	switch d.sequences {
	case noSequence:
		return invalid("a picture without a sequence header")
	case sequenceActive:
		return nil
	case sequenceRead:
	}
	d.coded.finish()
	if err := d.coded.validate(); err != nil {
		return err
	}
	if l := newLayout(&d.coded); l != d.layout {
		d.closeFrame()
		d.releaseHeld()
		d.forgetReferences()
		d.layout, d.frames = l, nil
	}
	d.active, d.sequences = d.coded, sequenceActive
	return nil
}
