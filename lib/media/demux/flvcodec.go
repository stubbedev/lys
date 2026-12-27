package demux

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"iter"

	"github.com/stubbedev/lys/lib/internal/av1"
	"github.com/stubbedev/lys/lib/internal/nal"
	"github.com/stubbedev/lys/lib/internal/vp9"
	"github.com/stubbedev/lys/lib/media/internal/flacstream"
	"github.com/stubbedev/lys/lib/media/internal/mp4audio"
	"github.com/stubbedev/lys/lib/media/internal/mpa"
	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
	"github.com/stubbedev/lys/lib/media/third_party/speex/speexhead"
	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
	"github.com/stubbedev/lys/lib/third_party/mpeg4"
)

// flvCodec is a codec as a tag names it: a FourCC of Enhanced RTMP, the
// sound format of an audio tag, or the codec ID of a video tag past
// flvVideoCodec.
type flvCodec uint32

const flvVideoCodec flvCodec = 0x100

// opusHeadMagic starts the Opus identification header (RFC 7845 5.1).
const opusHeadMagic = "OpusHead"

// The sound formats (FLV File Format Specification E.4.2.1) and the video
// codec IDs (E.4.3.1); HEVC's is the one writers took before Enhanced RTMP
// named it.
const (
	flvPCM          flvCodec = 0
	flvADPCM        flvCodec = 1
	flvMP3          flvCodec = 2
	flvPCMLE        flvCodec = 3
	flvNellymoser16 flvCodec = 4
	flvNellymoser8  flvCodec = 5
	flvNellymoser   flvCodec = 6
	flvALaw         flvCodec = 7
	flvULaw         flvCodec = 8
	flvAAC          flvCodec = 10
	flvSpeex        flvCodec = 11
	flvMP3At8k      flvCodec = 14
	flvDevice       flvCodec = 15

	flvSpark   = flvVideoCodec + 2
	flvScreen  = flvVideoCodec + 3
	flvVP6     = flvVideoCodec + 4
	flvVP6A    = flvVideoCodec + 5
	flvScreen2 = flvVideoCodec + 6
	flvAVC     = flvVideoCodec + 7
	flvHEVC    = flvVideoCodec + 12
)

// The FourCCs of Enhanced RTMP.
const (
	flvFourVP8  flvCodec = 'v'<<24 | 'p'<<16 | '0'<<8 | '8'
	flvFourVP9  flvCodec = 'v'<<24 | 'p'<<16 | '0'<<8 | '9'
	flvFourAV1  flvCodec = 'a'<<24 | 'v'<<16 | '0'<<8 | '1'
	flvFourAVC  flvCodec = 'a'<<24 | 'v'<<16 | 'c'<<8 | '1'
	flvFourHEVC flvCodec = 'h'<<24 | 'v'<<16 | 'c'<<8 | '1'
	flvFourVVC  flvCodec = 'v'<<24 | 'v'<<16 | 'c'<<8 | '1'
	flvFourAC3  flvCodec = 'a'<<24 | 'c'<<16 | '-'<<8 | '3'
	flvFourEAC3 flvCodec = 'e'<<24 | 'c'<<16 | '-'<<8 | '3'
	flvFourOpus flvCodec = 'O'<<24 | 'p'<<16 | 'u'<<8 | 's'
	flvFourMP3  flvCodec = '.'<<24 | 'm'<<16 | 'p'<<8 | '3'
	flvFourFLAC flvCodec = 'f'<<24 | 'L'<<16 | 'a'<<8 | 'C'
	flvFourAAC  flvCodec = 'm'<<24 | 'p'<<16 | '4'<<8 | 'a'
)

// composed reports that a coded packet of Enhanced RTMP starts with its
// composition time offset.
func (c flvCodec) composed() bool { return c == flvFourAVC || c == flvFourHEVC || c == flvFourVVC }

// name is the codec's FourCC, the one Enhanced RTMP gives it where a tag
// names it by number, or its name where it has none.
func (c flvCodec) name() string {
	switch c {
	case flvPCM, flvPCMLE:
		return "PCM"
	case flvADPCM:
		return "Flash ADPCM"
	case flvMP3, flvMP3At8k:
		return flvFourMP3.name()
	case flvNellymoser16, flvNellymoser8, flvNellymoser:
		return Nellymoser.String()
	case flvALaw:
		return "G.711 A-law"
	case flvULaw:
		return "G.711 mu-law"
	case flvAAC:
		return flvFourAAC.name()
	case flvSpeex:
		return Speex.String()
	case flvDevice:
		return "Flash device-specific sound"
	case flvSpark:
		return mpeg4.SparkFourCC
	case flvScreen:
		return ScreenVideo.String()
	case flvVP6:
		return vp6head.Flash.FourCC()
	case flvVP6A:
		return vp6head.FlashAlpha.FourCC()
	case flvScreen2:
		return ScreenVideo2.String()
	case flvAVC:
		return flvFourAVC.name()
	case flvHEVC:
		return flvFourHEVC.name()
	}
	b := binary.BigEndian.AppendUint32(nil, uint32(c))
	for _, char := range b {
		if char < ' ' || char > '~' {
			return fmt.Sprintf("FLV codec %#x", uint32(c))
		}
	}
	return string(b)
}

// known is the codec a decoder reads c as, Unknown for none.
func (c flvCodec) known() Codec {
	switch c {
	case flvPCM, flvPCMLE, flvALaw, flvULaw:
		return PCM
	case flvMP3, flvMP3At8k, flvFourMP3:
		return MP3
	case flvAAC, flvFourAAC:
		return AAC
	case flvFourAC3:
		return AC3
	case flvFourEAC3:
		return EAC3
	case flvFourOpus:
		return Opus
	case flvFourFLAC:
		return FLAC
	case flvNellymoser16, flvNellymoser8, flvNellymoser:
		return Nellymoser
	case flvSpeex:
		return Speex
	case flvSpark:
		return H263
	case flvScreen:
		return ScreenVideo
	case flvScreen2:
		return ScreenVideo2
	case flvVP6, flvVP6A:
		return VP6
	case flvAVC, flvFourAVC:
		return H264
	case flvHEVC, flvFourHEVC:
		return H265
	case flvFourVP8:
		return VP8
	case flvFourVP9:
		return VP9
	case flvFourAV1:
		return AV1
	}
	return Unknown
}

// configured reports a codec whose tracks open with a sequence header a
// decoder needs.
func (c flvCodec) configured() bool {
	switch c.known() {
	case AAC, Opus, FLAC, H264, H265, AV1:
		return true
	}
	return false
}

func newFLVStream(p *flvPart) *flvStream {
	s := &flvStream{id: p.id, codec: p.codec}
	s.track = Track{Kind: p.kind, Codec: p.codec.known(), CodecName: p.codec.name()}
	if p.kind == Audio && p.codec < flvVideoCodec && !p.codec.configured() {
		s.learnSound(p.sound)
	}
	if s.track.Codec == Opus {
		s.track.SampleRate, s.track.SeekPreRoll = opusRate, opusPreRoll
	}
	return s
}

// learnSound takes the rate, sample size and channels the first byte of an
// audio tag gives; the formats of a rate that byte cannot name have one of
// their own.
func (s *flvStream) learnSound(b uint8) {
	s.track.SampleRate = [4]int{5512, 11025, 22050, 44100}[b>>2&3]
	s.track.Channels = int(b&1) + 1
	switch s.codec {
	case flvNellymoser:
		s.track.Channels = 1
	case flvNellymoser16:
		s.track.SampleRate, s.track.Channels = 16000, 1
	case flvSpeex:
		s.track.SampleRate, s.track.Channels = speexhead.FlashSampleRate, speexhead.FlashChannels
	case flvNellymoser8:
		s.track.SampleRate, s.track.Channels = 8000, 1
	case flvMP3At8k:
		s.track.SampleRate = 8000
	case flvALaw:
		s.track.SampleRate, s.track.Sample = 8000, lpcm.ALaw
	case flvULaw:
		s.track.SampleRate, s.track.Sample = 8000, lpcm.ULaw
	case flvPCM, flvPCMLE:
		// FLV leaves the byte order of format 0 to the platform that
		// wrote it: each that did was little-endian.
		s.track.Sample = lpcm.U8
		if b&2 != 0 {
			s.track.Sample = lpcm.S16LE
		}
	}
}

// learn takes what the sequence header or the first packet p of s says of
// its track.
func (f *flvFile) learn(s *flvStream, p *flvPart) error {
	if p.config && s.config == nil && p.codec == s.codec {
		config, err := f.src.load(p.off, p.size, s.track.CodecName+" configuration")
		if err != nil {
			return err
		}
		s.config, s.known = config, s.codec.configured()
		return s.track.configure(config)
	}
	if p.config || s.known || s.codec.configured() {
		return nil
	}
	s.known = true
	head, err := f.src.upTo(p.off, int(min(p.size, windowSize)))
	if err != nil {
		return err
	}
	s.track.sniff(head)
	if s.track.Codec == VP6 {
		s.track.Width = max(s.track.Width-int(p.crop>>4), 0)
		s.track.Height = max(s.track.Height-int(p.crop&0xf), 0)
	}
	return nil
}

// configure takes a sequence header as the track's configuration, and the
// frame size or the rate and channels it gives.
func (t *Track) configure(b []byte) error {
	t.Config = b
	//exhaustive:ignore
	switch t.Codec {
	case H264:
		for unit := range avcSets(b) {
			var sps nal.H264SPS
			if nal.H264Type(unit) == nal.H264NALSPS && sps.Parse(nal.Unescape(nil, unit[1:])) == nil {
				t.crop(sps.CropRect())
				break
			}
		}
	case H265:
		if units := hevcSets(b, nal.HEVCNALSPS); len(units) > 2 {
			var sps nal.HEVCSPS
			if sps.Parse(nal.Unescape(nil, units[2:])) == nil {
				t.crop(sps.CropRect())
			}
		}
	case AV1:
		units, err := av1.ConfigOBUs(b)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		obus := av1.NewOBUs(units)
		for u, ok := obus.Next(); ok; u, ok = obus.Next() {
			var seq av1.SequenceHeader
			if u.Type == av1.OBUSequenceHeader && seq.Parse(u.Payload) == nil {
				t.Width, t.Height = seq.MaxFrameWidth, seq.MaxFrameHeight
				break
			}
		}
	case AAC:
		return t.configureAAC(b)
	case Opus:
		if len(b) < opusHeadSize || string(b[:len(opusHeadMagic)]) != opusHeadMagic {
			return fmt.Errorf("an Opus header of %d bytes: %w", len(b), ErrMalformed)
		}
		t.Channels = int(b[9])
	case FLAC:
		// The marker and the metadata blocks after it, or as FFmpeg
		// writes it STREAMINFO alone.
		info := b
		blocks, marked := bytes.CutPrefix(b, []byte(flacMagic))
		if marked {
			var err error
			if info, err = flacStreamInfo(blocks); err != nil {
				return err
			}
		}
		stream, err := flacstream.ParseStreamInfo(info)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		t.Config, t.SampleRate, t.Channels = info, stream.SampleRate, stream.Channels
		if marked {
			t.Speakers, err = flacBlockSpeakers(blocks)
		}
		return err
	}
	return nil
}

func (t *Track) crop(x0, y0, x1, y1 int) {
	if x1 > x0 && y1 > y0 {
		t.Width, t.Height = x1-x0, y1-y0
	}
}

// configureAAC takes the rate and channels of an AudioSpecificConfig
// (ISO/IEC 14496-3 1.6.2.1).
func (t *Track) configureAAC(asc []byte) error {
	const extendedType = 31
	var r msb.Reader
	r.Reset(asc)
	if r.Int(5) == extendedType {
		r.Skip(6)
	}
	index := r.Int(4)
	rate, _ := mp4audio.SampleRate(index)
	if index == mp4audio.ExplicitRate {
		rate = r.Int(24)
	}
	channels := r.Int(4)
	if r.Overrun() {
		return fmt.Errorf("an AudioSpecificConfig of %d bytes: %w", len(asc), ErrMalformed)
	}
	const sevenPointOne = 7
	if channels == sevenPointOne {
		channels = 8
	}
	t.SampleRate, t.Channels = rate, channels
	return nil
}

// sniff takes the frame size or the rate and channels a track's first
// packet, or its first bytes, gives, where it is one that does.
func (t *Track) sniff(b []byte) {
	//exhaustive:ignore
	switch t.Codec {
	case H263:
		if w, h, err := mpeg4.SparkSize(b); err == nil {
			t.Width, t.Height = w, h
		}
	case ScreenVideo, ScreenVideo2:
		if h, err := screenhead.Parse(b); err == nil {
			t.Width, t.Height = h.Width, h.Height
		}
	case VP6:
		if flavour, ok := vp6head.FlavourOf(t.CodecName); ok {
			if key, err := flavour.KeyframeStart(b); err == nil {
				t.Width, t.Height = key.Width, key.Height
			}
		}
	case VP8:
		// The key frame header (RFC 6386 9.1).
		if len(b) >= 10 && b[0]&1 == 0 && b[3] == 0x9d && b[4] == 0x01 && b[5] == 0x2a {
			t.Width = int(binary.LittleEndian.Uint16(b[6:]) & 0x3fff)
			t.Height = int(binary.LittleEndian.Uint16(b[8:]) & 0x3fff)
		}
	case VP9:
		var s vp9.Stream
		var h vp9.FrameHeader
		if s.ParseFrame(&h, b) == nil {
			t.Width, t.Height = h.FrameWidth, h.FrameHeight
		}
	case MP3:
		if h, err := mpa.Parse(b); err == nil {
			t.SampleRate, t.Channels = h.SampleRate, h.Channels()
		}
	case AC3, EAC3:
		if len(b) >= ac3HeaderSize {
			if f, ok := (ac3Syntax{}).parse(b); ok {
				t.SampleRate, t.Channels = f.rate, f.channels
			}
		}
	}
}

// describe takes from the metadata what a track's own data does not say:
// the frame size of the first video track, the rate and channels of the
// first sound track.
func (f *flvFile) describe() {
	var video, sound bool
	for _, s := range f.streams {
		t := &s.track
		if t.Kind == Video && !video {
			video = true
			if t.Width == 0 || t.Height == 0 {
				t.Width, t.Height = f.scriptInt("width"), f.scriptInt("height")
			}
		}
		if t.Kind == Audio && !sound {
			sound = true
			if t.SampleRate == 0 {
				t.SampleRate = f.scriptInt("audiosamplerate")
			}
			if t.Channels == 0 {
				t.Channels = f.scriptInt("audiochannels")
			}
		}
	}
}

// avcLengthAt is where an avcC record gives the size of the lengths before
// its units, less one.
const avcLengthAt = 4

// avcSets are the parameter sets of an avcC record (ISO/IEC 14496-15
// 5.3.3.1), the SPSs before the PPSs.
func avcSets(b []byte) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		f := fields{b: b}
		f.skip(avcLengthAt + 1)
		for _, mask := range [...]uint8{0x1f, 0xff} {
			for range f.u8() & mask {
				if unit := f.take(int(f.u16())); len(unit) > 1 && !yield(unit) {
					return
				}
			}
		}
	}
}

// hevcSets is the first parameter set of type typ of an hvcC record
// (ISO/IEC 14496-15 8.3.3.1), nil for none.
func hevcSets(b []byte, typ uint8) []byte {
	f := fields{b: b}
	f.skip(22)
	for range f.u8() {
		of := f.u8() & 0x3f
		for range f.u16() {
			if f.short {
				return nil
			}
			if unit := f.take(int(f.u16())); of == typ && len(unit) > 0 {
				return unit
			}
		}
	}
	return nil
}
