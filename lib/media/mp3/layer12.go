package mp3

import (
	"math/bits"
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/mpa"
	"github.com/stubbedev/lys/lib/media/internal/msb"
)

const (
	// partSlots is the time slots of a frame's part that shares its
	// scale factors: Layer I has one part and Layer II three.
	partSlots = 12
	maxParts  = 3
	// tripleSlots is the consecutive samples of a subband Layer II codes
	// together.
	tripleSlots     = 3
	scaleFactorBits = 6
)

// The quantisers a subband's allocation chooses among, each its number of
// levels, zero for a subband that is silent: the rows of Tables 3-B.1 and
// 3-B.2 of ISO/IEC 11172-3 and B.1 of 13818-3. Narrower allocations index
// their beginnings.
var (
	levelsFull  = [16]uint16{0, 3, 7, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383, 32767, 65535}
	levelsFine  = [16]uint16{0, 3, 5, 7, 9, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 65535}
	levelsMid   = [8]uint16{0, 3, 5, 7, 9, 15, 31, 65535}
	levelsEnds  = [4]uint16{0, 3, 5, 65535}
	levelsLSF   = [16]uint16{0, 3, 5, 7, 9, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383}
	levelsPlain = [16]uint16{0, 3, 5, 9, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383, 32767}
)

// allocation is how a subband's quantiser is chosen: the quantisers of
// each run of subbands, the last run going on to the top.
type allocation struct {
	// below is the subband the run ends before.
	below  int
	levels []uint16
}

// allocations are the runs of the frame's subbands, and how many
// subbands it codes: Table 3-B.1 for Layer I, and for Layer II 3-B.2a to
// d by bitrate and rate, or 13818-3's own in MPEG-2.
func allocations(h mpa.Header) (runs [4]allocation, coded int) {
	const (
		low  = 56000
		high = 96000
	)
	perChannel := h.Bitrate / h.Channels()
	switch {
	case h.Layer == 1:
		return [4]allocation{{subbands, levelsFull[:len(levelsFull)-1]}}, subbands
	case h.Version != mpa.MPEG1:
		return [4]allocation{{4, levelsLSF[:]}, {11, levelsPlain[:8]}, {subbands, levelsPlain[:4]}}, 30
	case perChannel < low:
		coded = 8
		if h.SampleRate == 32000 {
			coded = 12
		}
		return [4]allocation{{2, levelsPlain[:]}, {subbands, levelsPlain[:8]}}, coded
	}
	coded = 27
	if perChannel >= high && h.SampleRate != 48000 {
		coded = 30
	}
	return [4]allocation{{3, levelsFull[:]}, {11, levelsFine[:]}, {23, levelsMid[:]}, {subbands, levelsEnds[:]}}, coded
}

// subbandCoding is how one channel's subband is coded in a frame.
type subbandCoding struct {
	// levels is its quantiser's, zero where it is silent.
	levels int
	// shared is Layer II's scfsi: which parts share a scale factor.
	shared int
	// scale is half the size of a quantiser step in each part: the
	// synthesis window's scale has the other factor of two.
	scale [maxParts]float32
}

// layer12Frame is what a Layer I or II frame says before its samples.
type layer12Frame struct {
	layer int
	parts int
	// coded is how many subbands are coded, and those from joint on once
	// for both channels, but for their scale factors.
	coded, joint int
	bands        [maxChannels][subbands]subbandCoding
}

// decodeLayer12 decodes a Layer I or II frame, whose data is all its own.
func (d *Decoder) decodeLayer12(dst []int16, h mpa.Header, body []byte) ([]int16, error) {
	var r msb.Reader
	r.Reset(body)
	f := &d.frame12
	if err := d.readLayer12(&r, f, h); err != nil {
		return dst, err
	}
	at := len(dst)
	partSamples := partSlots * subbands * d.channels
	n := f.parts * partSamples
	dst = slices.Grow(dst, n)[:at+n]
	for part := range f.parts {
		d.spec = [maxChannels * granuleSize]float32{}
		if f.layer == 1 {
			for slot := range partSlots {
				d.readSamples(&r, f, part, slot, 1)
			}
		} else {
			for slot := 0; slot < partSlots; slot += tripleSlots {
				d.readSamples(&r, f, part, slot, tripleSlots)
			}
		}
		d.synthesize(dst[at+part*partSamples:], partSlots)
	}
	if r.Overrun() {
		return dst[:at], invalid("samples past the end of %d bytes", len(body))
	}
	return dst, nil
}

// readLayer12 reads the allocation and the scale factors.
func (d *Decoder) readLayer12(r *msb.Reader, f *layer12Frame, h mpa.Header) error {
	var runs [4]allocation
	runs, f.coded = allocations(h)
	f.layer, f.parts = h.Layer, h.Samples()/(partSlots*subbands)
	f.joint = f.coded
	if h.Mode == mpa.JointStereo {
		const step = 4
		f.joint = min(f.coded, (h.ModeExt+1)*step)
	}
	f.bands = [maxChannels][subbands]subbandCoding{}
	run := 0
	for band := range f.coded {
		if band == runs[run].below {
			run++
		}
		levels := runs[run].levels
		width := uint(bits.Len(uint(len(levels) - 1)))
		for ch := range d.channels {
			if ch > 0 && band >= f.joint {
				f.bands[ch][band].levels = f.bands[0][band].levels
				continue
			}
			choice := r.Int(width)
			if choice >= len(levels) {
				return invalid("reserved allocation in subband %d", band)
			}
			f.bands[ch][band].levels = int(levels[choice])
		}
	}
	const oneFactor = 2
	for band := range f.coded {
		for ch := range d.channels {
			b := &f.bands[ch][band]
			switch {
			case b.levels == 0:
			case h.Layer == 1:
				b.shared = oneFactor
			default:
				b.shared = r.Int(2)
			}
		}
	}
	for band := range f.coded {
		for ch := range d.channels {
			if b := &f.bands[ch][band]; b.levels != 0 {
				d.readScaleFactors(r, b)
			}
		}
	}
	if r.Overrun() {
		return invalid("scale factors past the frame's end")
	}
	return nil
}

// ownFactor is, for each scfsi, which parts have a scale factor of their
// own; the others have that of the part before.
var ownFactor = [4][maxParts]bool{{true, true, true}, {true, false, true}, {true, false, false}, {true, true, false}}

func (d *Decoder) readScaleFactors(r *msb.Reader, b *subbandCoding) {
	step := float32(0)
	for part, own := range ownFactor[b.shared] {
		if own {
			step = d.t.scaleFactors[r.Int(scaleFactorBits)] / float32(b.levels)
		}
		b.scale[part] = step
	}
}

// readSamples reads count samples of every subband from a slot of a part
// on.
func (d *Decoder) readSamples(r *msb.Reader, f *layer12Frame, part, slot, count int) {
	var samples [tripleSlots]int
	for band := range f.coded {
		for ch := range d.channels {
			b := &f.bands[ch][band]
			if b.levels == 0 {
				continue
			}
			if ch == 0 || band < f.joint {
				readQuantised(r, samples[:count], b.levels)
			}
			out := d.spec[ch*granuleSize+band*maxSlots+slot:]
			for i, v := range samples[:count] {
				out[i] = float32(float32(v) * b.scale[part])
			}
		}
	}
}

// readQuantised reads samples of a quantiser of so many levels, centred
// on zero. Layer II codes a triple of three, five or nine levels as one
// number.
func readQuantised(r *msb.Reader, samples []int, levels int) {
	width := bits.Len(uint(levels))
	if grouped := len(samples) == tripleSlots && (levels == 3 || levels == 5 || levels == 9); grouped {
		code := r.Int(uint(bits.Len(uint(levels*levels*levels - 1))))
		for i := range samples {
			samples[i] = code%levels - levels/2
			code /= levels
		}
		return
	}
	for i := range samples {
		samples[i] = r.Int(uint(width)) - levels/2
	}
}
