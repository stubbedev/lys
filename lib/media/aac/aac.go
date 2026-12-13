// Package aac decodes MPEG-4 AAC-LC (ISO/IEC 14496-3 audio object type
// 2) to interleaved signed 16-bit PCM in pure Go: one raw_data_block
// per call, as MP4 and Matroska carry them, in channel configurations
// 1 to 7 (mono to 7.1).
package aac

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/mp4audio"
	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/internal/pcm"
)

// Decoding fails with these, wrapped with what was being decoded.
var (
	// ErrInvalid is a malformed AudioSpecificConfig or frame.
	ErrInvalid = errors.New("invalid AAC data")
	// ErrUnsupported is a stream outside AAC-LC: another audio object
	// type (HE-AAC's SBR and PS among them), 960-sample frames, a
	// program config element instead of a channel configuration, or a
	// coupling channel element.
	ErrUnsupported = errors.New("unsupported AAC stream")
)

// FrameSize is the samples per channel each frame decodes to.
const FrameSize = 1024

// objectTypeName names an audio object type a stream may declare, for
// the error refusing it.
func objectTypeName(aot int) string {
	switch aot {
	case 1:
		return "AAC Main"
	case 3:
		return "AAC SSR"
	case 4:
		return "AAC LTP"
	case 5:
		return "SBR (HE-AAC)"
	case 6:
		return "AAC Scalable"
	case 17:
		return "ER AAC LC"
	case 19:
		return "ER AAC LTP"
	case 20:
		return "ER AAC Scalable"
	case 22:
		return "ER BSAC"
	case 23:
		return "ER AAC LD"
	case 29:
		return "PS (HE-AAC v2)"
	case 39:
		return "ER AAC ELD"
	case 42:
		return "USAC (xHE-AAC)"
	}
	return "unknown"
}

// rateIndices is the number of sampling frequency indices, each with
// its own scale factor band layout.
const rateIndices = mp4audio.SampleRateIndices

// elementKind is a syntactic element of a raw_data_block (4.4.2.1).
type elementKind uint8

const (
	elemSCE elementKind = iota
	elemCPE
	elemCCE
	elemLFE
	elemDSE
	elemPCE
	elemFIL
	elemEND
)

// channelElements are the elements of channel configurations 1 to 7
// (table 1.19), in bitstream order.
var channelElements = [8][]elementKind{
	1: {elemSCE},
	2: {elemCPE},
	3: {elemSCE, elemCPE},
	4: {elemSCE, elemCPE, elemSCE},
	5: {elemSCE, elemCPE, elemCPE},
	6: {elemSCE, elemCPE, elemCPE, elemLFE},
	7: {elemSCE, elemCPE, elemCPE, elemCPE, elemLFE},
}

// Config is a stream's AudioSpecificConfig (1.6.2.1), the part an
// AAC-LC decoder needs.
type Config struct {
	// SampleRate is the sampling rate in Hz.
	SampleRate int
	// Channels is the number of output channels.
	Channels  int
	rateIndex int
	elements  []elementKind
}

// ParseConfig reads an AudioSpecificConfig, as MP4's esds and
// Matroska's CodecPrivate carry it.
func ParseConfig(asc []byte) (Config, error) {
	var r msb.Reader
	r.Reset(asc)
	aot := r.Int(5)
	if aot == 31 {
		aot = 32 + r.Int(6)
	}
	rateIndex := r.Int(4)
	if rateIndex == mp4audio.ExplicitRate {
		r.Skip(24)
	}
	channelConfig := r.Int(4)
	if r.Overrun() {
		return Config{}, fmt.Errorf("aac: AudioSpecificConfig of %d bytes: %w", len(asc), ErrInvalid)
	}
	if aot != 2 {
		return Config{}, fmt.Errorf("aac: audio object type %d (%s): %w", aot, objectTypeName(aot), ErrUnsupported)
	}
	rate, ok := mp4audio.SampleRate(rateIndex)
	if !ok {
		return Config{}, fmt.Errorf("aac: sampling frequency index %d: %w", rateIndex, ErrUnsupported)
	}
	if r.Flag() {
		return Config{}, fmt.Errorf("aac: 960-sample frames: %w", ErrUnsupported)
	}
	if r.Flag() {
		r.Skip(14)
	}
	if r.Flag() {
		return Config{}, fmt.Errorf("aac: GASpecificConfig extension flag set for AAC-LC: %w", ErrInvalid)
	}
	if channelConfig == 0 {
		return Config{}, fmt.Errorf("aac: channel layout in a program config element: %w", ErrUnsupported)
	}
	if channelConfig >= len(channelElements) {
		return Config{}, fmt.Errorf("aac: channel configuration %d: %w", channelConfig, ErrUnsupported)
	}
	if r.Overrun() {
		return Config{}, fmt.Errorf("aac: AudioSpecificConfig of %d bytes: %w", len(asc), ErrInvalid)
	}
	if r.Left() >= 16 && r.Peek(11) == 0x2b7 {
		r.Skip(11)
		if ext := r.Int(5); ext == 5 && r.Flag() {
			return Config{}, fmt.Errorf("aac: audio object type 5 (SBR (HE-AAC)) signalled as an extension: %w", ErrUnsupported)
		}
	}
	elements := channelElements[channelConfig]
	channels := 0
	for _, e := range elements {
		channels++
		if e == elemCPE {
			channels++
		}
	}
	return Config{SampleRate: rate, Channels: channels, rateIndex: rateIndex, elements: elements}, nil
}

// Decoder decodes an AAC-LC stream's raw data blocks, one 1024-sample
// frame per packet, to interleaved signed 16-bit PCM in the channel
// order of its configuration (front centre first: C, L, R, then the
// surround pairs, then LFE). Perceptual noise substitution uses the
// standard's correlated noise in mid/side bands; dynamic range
// control data is ignored. A Decoder decodes one stream in order and
// belongs to one goroutine.
type Decoder struct {
	cfg      Config
	tables   *tables
	long     *bandLayout
	short    *bandLayout
	channels []channel
	streams  [2]channelStream
	out      [][FrameSize]float32
	seed     uint32
	imdct    imdct
}

// NewDecoder reads the stream's AudioSpecificConfig. The first one
// builds the transform, window and codebook tables every Decoder
// shares.
func NewDecoder(asc []byte) (*Decoder, error) {
	cfg, err := ParseConfig(asc)
	if err != nil {
		return nil, err
	}
	d := &Decoder{
		cfg:      cfg,
		tables:   sharedTables(),
		long:     &longLayouts[cfg.rateIndex],
		short:    &shortLayouts[cfg.rateIndex],
		channels: make([]channel, cfg.Channels),
		out:      make([][FrameSize]float32, cfg.Channels),
		seed:     pnsSeed,
	}
	return d, nil
}

// Config is the stream's configuration.
func (d *Decoder) Config() Config { return d.cfg }

// Reset forgets the overlap of the last frame, for decoding from a
// packet that does not follow the last one decoded.
func (d *Decoder) Reset() {
	clear(d.channels)
	d.seed = pnsSeed
}

// Decode decodes one raw_data_block and appends its FrameSize samples
// per channel, interleaved, to dst. After an error the decoder's
// history is unchanged.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	var r msb.Reader
	r.Reset(packet)
	seed := d.seed
	next, ch := 0, 0
	for {
		kind := elementKind(r.Read(3) & 7)
		if r.Overrun() {
			return dst, d.invalid(packet, "no END element")
		}
		if kind == elemEND {
			break
		}
		switch kind {
		case elemSCE, elemCPE, elemLFE:
			if next >= len(d.cfg.elements) || d.cfg.elements[next] != kind {
				return dst, d.invalid(packet, "element %d is a %s, the configuration has %d elements", next, kindNames[kind], len(d.cfg.elements))
			}
			r.Skip(4)
			var err error
			if kind == elemCPE {
				err = d.decodePair(&r, &seed, ch)
			} else {
				err = d.decodeSingle(&r, &seed, ch)
			}
			if err != nil {
				return dst, fmt.Errorf("aac: frame of %d bytes, element %d: %w", len(packet), next, err)
			}
			next++
			ch += 1 + b2i(kind == elemCPE)
		case elemCCE:
			return dst, fmt.Errorf("aac: frame of %d bytes: coupling channel element: %w", len(packet), ErrUnsupported)
		case elemDSE:
			r.Skip(4)
			align := r.Flag()
			n := r.Int(8)
			if n == 255 {
				n += r.Int(8)
			}
			if align {
				r.Align()
			}
			r.Skip(uint(8 * n))
		case elemPCE:
			skipPCE(&r)
		case elemFIL:
			n := r.Int(4)
			if n == 15 {
				n += r.Int(8) - 1
			}
			r.Skip(uint(8 * n))
		}
		if r.Overrun() {
			return dst, d.invalid(packet, "%s element past the end", kindNames[kind])
		}
	}
	if next != len(d.cfg.elements) {
		return dst, d.invalid(packet, "%d of %d channel elements", next, len(d.cfg.elements))
	}
	for c := range d.channels {
		d.channels[c].synthesize(d.tables, &d.imdct, &d.out[c])
	}
	d.seed = seed
	n := len(d.channels)
	at := len(dst)
	dst = slices.Grow(dst, FrameSize*n)[:at+FrameSize*n]
	out := dst[at:]
	for c := range n {
		src := &d.out[c]
		for i, v := range src {
			out[i*n+c] = pcm.Int16(v)
		}
	}
	return dst, nil
}

var kindNames = [8]string{"SCE", "CPE", "CCE", "LFE", "DSE", "PCE", "FIL", "END"}

func (d *Decoder) invalid(packet []byte, why string, args ...any) error {
	return fmt.Errorf("aac: frame of %d bytes: %s: %w", len(packet), fmt.Sprintf(why, args...), ErrInvalid)
}

// decodeSingle decodes a single channel or LFE element into channel ch.
func (d *Decoder) decodeSingle(r *msb.Reader, seed *uint32, ch int) error {
	cs := &d.streams[0]
	cs.coef = &d.channels[ch].coef
	if err := d.readStream(r, cs, false); err != nil {
		return err
	}
	cs.dequantise(d.tables, seed, nil, nil)
	d.stage(cs, ch)
	return nil
}

// decodePair decodes a channel pair element into channels ch and
// ch+1, undoing mid/side and intensity stereo.
func (d *Decoder) decodePair(r *msb.Reader, seed *uint32, ch int) error {
	l, rt := &d.streams[0], &d.streams[1]
	l.coef, rt.coef = &d.channels[ch].coef, &d.channels[ch+1].coef
	common := r.Flag()
	var ms msMask
	if common {
		if err := d.readInfo(r, &l.info); err != nil {
			return err
		}
		rt.info = l.info
		ms.present = r.Int(2)
		switch ms.present {
		case 1:
			for g := range l.info.groups {
				for sfb := range l.info.maxSFB {
					ms.used[g*l.info.maxSFB+sfb] = r.Flag()
				}
			}
		case 3:
			return fmt.Errorf("reserved mid/side mode: %w", ErrInvalid)
		}
	}
	if err := d.readStream(r, l, common); err != nil {
		return fmt.Errorf("left channel: %w", err)
	}
	if err := d.readStream(r, rt, common); err != nil {
		return fmt.Errorf("right channel: %w", err)
	}
	l.dequantise(d.tables, seed, nil, nil)
	if common {
		rt.dequantise(d.tables, seed, l, &ms)
		midSide(l, rt, &ms)
	} else {
		rt.dequantise(d.tables, seed, nil, nil)
	}
	intensity(l, rt, &ms)
	d.stage(l, ch)
	d.stage(rt, ch+1)
	return nil
}

// stage applies TNS to a decoded stream and hands its spectrum and
// window to channel ch for synthesis.
func (d *Decoder) stage(cs *channelStream, ch int) {
	cs.applyTNS(d.long, d.short)
	c := &d.channels[ch]
	c.seq = cs.info.seq
	c.shape = cs.info.shape
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// skipPCE reads past a program_config_element (4.4.1.1).
func skipPCE(r *msb.Reader) {
	r.Skip(4 + 2 + 4)
	front, side, back := r.Int(4), r.Int(4), r.Int(4)
	lfe, assoc, cc := r.Int(2), r.Int(3), r.Int(4)
	if r.Flag() {
		r.Skip(4)
	}
	if r.Flag() {
		r.Skip(4)
	}
	if r.Flag() {
		r.Skip(3)
	}
	r.Skip(uint(5*(front+side+back) + 4*lfe + 4*assoc + 5*cc))
	r.Align()
	r.Skip(uint(8 * r.Int(8)))
}
