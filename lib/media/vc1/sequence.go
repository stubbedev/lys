package vc1

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/fourcc"
	"github.com/stubbedev/lys/lib/media/internal/msb"
)

type profile uint8

const (
	profileSimple profile = iota
	profileMain
	profileAdvanced
)

// quantizer is how a sequence states which of its two quantizers a
// picture uses (table 259).
type quantizer uint8

const (
	quantizerByIndex quantizer = iota
	quantizerByPicture
	quantizerNonuniform
	quantizerUniform
)

// sequence is what the sequence header says, and for the Advanced profile
// the entry point header after it.
type sequence struct {
	profile       profile
	width, height int

	loopFilter  bool
	multires    bool
	fastUVMC    bool
	extendedMV  bool
	dquant      uint8
	vsTransform bool
	overlap     bool
	syncMarker  bool
	rangeRed    bool
	maxBFrames  int
	quantizer   quantizer
	interpFlag  bool
	// released is whether the stream is in the format as released, and
	// not that of the encoders before it (Reserved6 of table 263).
	released bool

	// exceptions is whether the Main profile's departures from the rest
	// of the standard hold: how it scales direct vectors (figure 68) and
	// picks the edges it deblocks (8.6.4.1).
	exceptions bool

	postprocFlag bool
	pulldown     bool
	interlace    bool
	frameCounter bool
	segmented    bool
	hrdBuckets   int

	panScan     bool
	refDist     bool
	extendedDMV bool
	// rangeMapY and rangeMapUV are the range mapping's factors in
	// eighths, 0 for none.
	rangeMapY, rangeMapUV int
}

const (
	mainConfigSize = 4
	// The profile codes of STRUCT_C (J.1.1), complex being the one the
	// standard left out.
	codeSimple   = 0
	codeMain     = 4
	codeComplex  = 8
	codeAdvanced = 12

	advancedProfile = 3
	format420       = 1
	maxDQuant       = 2
	sizeUnit        = 2
	rangeMapBase    = 9
	aspectExplicit  = 15
)

func unsupported(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), errors.ErrUnsupported)
}

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalidFrame)
}

func checkSize(width, height int) error {
	if width < 1 || height < 1 || width > MaxWidth || height > MaxHeight || width*height > MaxPixels {
		return invalid("a %dx%d picture", width, height)
	}
	return nil
}

// parseMainSequence reads the sequence header of the Simple and Main
// profiles, STRUCT_C of J.2.
func parseMainSequence(config []byte, width, height int) (sequence, error) {
	if len(config) < mainConfigSize {
		return sequence{}, invalid("a sequence header of %d bytes", len(config))
	}
	if err := checkSize(width, height); err != nil {
		return sequence{}, err
	}
	s := sequence{width: width, height: height}
	var r msb.Reader
	r.Reset(config[:mainConfigSize])
	switch code := r.Read(4); code {
	case codeSimple:
		s.profile = profileSimple
	case codeMain:
		s.profile = profileMain
	case codeComplex:
		return sequence{}, unsupported("the Complex profile, which the standard left out")
	case codeAdvanced:
		return sequence{}, unsupported("the Advanced profile under the FourCC %s", fourcc.WMV3)
	default:
		return sequence{}, unsupported("profile %d", code)
	}
	r.Skip(8)
	s.loopFilter = r.Flag()
	if r.Flag() {
		return sequence{}, unsupported("X8 intra pictures")
	}
	s.multires = r.Flag()
	if !r.Flag() {
		return sequence{}, unsupported("the transform of the encoders before the standard")
	}
	s.fastUVMC = r.Flag()
	s.extendedMV = r.Flag()
	s.dquant = uint8(r.Read(2)) //nolint:gosec // 2 bits
	s.vsTransform = r.Flag()
	if r.Flag() {
		return sequence{}, unsupported("a sequence header with Reserved5 set")
	}
	s.overlap = r.Flag()
	s.syncMarker = r.Flag()
	s.rangeRed = r.Flag()
	s.maxBFrames = r.Int(3)
	s.quantizer = quantizer(r.Read(2)) //nolint:gosec // 2 bits
	s.interpFlag = r.Flag()
	s.released = r.Flag()
	s.exceptions = s.profile == profileMain
	if s.dquant > maxDQuant {
		return sequence{}, invalid("DQUANT %d", s.dquant)
	}
	return s, nil
}

// parseSequence reads the sequence header of the Advanced profile (6.1).
func parseSequence(b []byte) (sequence, error) {
	s := sequence{profile: profileAdvanced, released: true}
	var r msb.Reader
	r.Reset(b)
	if p := r.Read(2); p != advancedProfile {
		return sequence{}, unsupported("profile %d in a sequence header", p)
	}
	r.Skip(3)
	if f := r.Read(2); f != format420 {
		return sequence{}, unsupported("colour-difference format %d", f)
	}
	r.Skip(8)
	s.postprocFlag = r.Flag()
	s.width = (r.Int(12) + 1) * sizeUnit
	s.height = (r.Int(12) + 1) * sizeUnit
	s.pulldown = r.Flag()
	s.interlace = r.Flag()
	s.frameCounter = r.Flag()
	s.interpFlag = r.Flag()
	r.Skip(1)
	s.segmented = r.Flag()
	if r.Flag() {
		skipDisplay(&r)
	}
	if r.Flag() {
		s.hrdBuckets = r.Int(5)
		r.Skip(8)
		r.Skip(uint(s.hrdBuckets) * 32)
	}
	if r.Overrun() {
		return sequence{}, invalid("a sequence header of %d bytes", len(b))
	}
	return s, checkSize(s.width, s.height)
}

// skipDisplay passes the display extension (6.1.14), which decoding does
// not use.
func skipDisplay(r *msb.Reader) {
	r.Skip(28)
	if r.Flag() && r.Read(4) == aspectExplicit {
		r.Skip(16)
	}
	if r.Flag() {
		if r.Flag() {
			r.Skip(16)
		} else {
			r.Skip(12)
		}
	}
	if r.Flag() {
		r.Skip(24)
	}
}

// parseEntry reads an entry point header (6.2) into the sequence, whose
// size it can make smaller.
func (s *sequence) parseEntry(b []byte) error {
	var r msb.Reader
	r.Reset(b)
	r.Skip(2)
	s.panScan = r.Flag()
	s.refDist = r.Flag()
	s.loopFilter = r.Flag()
	s.fastUVMC = r.Flag()
	s.extendedMV = r.Flag()
	s.dquant = uint8(r.Read(2)) //nolint:gosec // 2 bits
	s.vsTransform = r.Flag()
	s.overlap = r.Flag()
	s.quantizer = quantizer(r.Read(2)) //nolint:gosec // 2 bits
	r.Skip(uint(s.hrdBuckets) * 8)
	if r.Flag() {
		s.width = (r.Int(12) + 1) * sizeUnit
		s.height = (r.Int(12) + 1) * sizeUnit
	}
	s.extendedDMV = s.extendedMV && r.Flag()
	s.rangeMapY = rangeMap(&r)
	s.rangeMapUV = rangeMap(&r)
	switch {
	case r.Overrun():
		return invalid("an entry point header of %d bytes", len(b))
	case s.dquant > maxDQuant:
		return invalid("DQUANT %d", s.dquant)
	}
	return checkSize(s.width, s.height)
}

func rangeMap(r *msb.Reader) int {
	if !r.Flag() {
		return 0
	}
	return r.Int(3) + rangeMapBase
}

// macroblocks is the size in macroblocks of a picture of the resolution
// index respic (8.1.1.3).
func (s *sequence) macroblocks(respic int) (w, h int) {
	w, h = (s.width+mbSize-1)/mbSize, (s.height+mbSize-1)/mbSize
	if respic&halfWidth != 0 {
		w = (w + 1) / 2
	}
	if respic&halfHeight != 0 {
		h = (h + 1) / 2
	}
	return w, h
}

// The bits of RESPIC (table 38).
const (
	halfWidth  = 1
	halfHeight = 2
)
