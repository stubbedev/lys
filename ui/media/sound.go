package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/media/aac"
	"github.com/stubbedev/lys/lib/media/alac"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/flac"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/media/mp3"
	"github.com/stubbedev/lys/lib/media/opus"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/wma"
	"github.com/stubbedev/lys/lib/media/vorbis"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/third_party/ac3"
	"github.com/stubbedev/lys/lib/third_party/amrnb"
)

const (
	opusSeekPreRoll   = 80 * time.Millisecond
	aacSeekPreRoll    = aac.FrameSize
	vorbisSeekPreRoll = 8192
	// mp3SeekPreRoll is ten MPEG-1 frames: a frame's data begins up to
	// 511 bytes back, nine frames of the smallest, and its output
	// overlaps the frame before.
	mp3SeekPreRoll      = 10 * 1152
	opusFamilyOffset    = 18
	opusFamilyAmbisonic = 255
)

// audioCodec decodes one track's packets to interleaved 16-bit PCM:
// the aac, opus, vorbis, flac, mp3, alac and lpcm decoders all are one.
type audioCodec interface {
	Decode(dst []int16, packet []byte) ([]int16, error)
	Reset()
}

// lateCodec is an audioCodec whose output does not start at its packet's
// time: begins is the time output of length starts at. It is asked once for
// each packet decoded.
type lateCodec interface {
	begins(pts, length time.Duration) time.Duration
}

// heldCodec is an audioCodec that holds sound back, which Flush gives at the
// stream's end.
type heldCodec interface {
	Flush(dst []int16) []int16
}

// maxDamagedPackets is how many packets on end a resilient codec may fail
// on before the sound does.
const maxDamagedPackets = 64

// soundCodec is how a track's codec decodes and the PCM it decodes to.
type soundCodec struct {
	codec  audioCodec
	format AudioFormat
	// priming is decoder output at the stream's start the container did
	// not take out of the timestamps.
	priming time.Duration
	// preRoll is how far before a seek target decoding starts to
	// converge, beyond what the container says.
	preRoll time.Duration
	// resilient is set for a codec that decodes on after a packet it fails
	// on, whose sound is silence.
	resilient bool
	// fallback says why a codec with no decoder plays silence.
	fallback error
}

// soundOpener opens the decoder of a sound track.
type soundOpener func(demux.Track) (soundCodec, error)

// soundOpenerOf is how the decoder of c opens, nil for a codec no decoder
// decodes.
func soundOpenerOf(c demux.Codec) soundOpener {
	switch c {
	case demux.AAC:
		return openAAC
	case demux.Opus:
		return openOpus
	case demux.Vorbis:
		return openVorbis
	case demux.FLAC:
		return openFLAC
	case demux.MP3, demux.MP2:
		return openMP3
	case demux.ALAC:
		return openALAC
	case demux.PCM:
		return openPCM
	case demux.AMR:
		return openAMR
	case demux.AC3, demux.EAC3:
		return openAC3
	case demux.WMA1:
		return wmaOpener(wma.V1)
	case demux.WMA2:
		return wmaOpener(wma.V2)
	case demux.WMAPro:
		return wmaOpener(wma.Pro)
	case demux.WMALossless:
		return openWMALossless
	case demux.WMAVoice:
		return openWMAVoice
	case demux.Nellymoser:
		return openNellymoser
	case demux.Speex:
		return openSpeex
	}
	return nil
}

func openAAC(track demux.Track) (soundCodec, error) {
	d, err := aac.NewDecoder(track.Config)
	if err != nil {
		return soundCodec{}, err
	}
	cfg := d.Config()
	layout, err := aacLayout(cfg.Channels)
	return soundCodec{
		codec:   d,
		format:  AudioFormat{Rate: cfg.SampleRate, Layout: layout},
		preRoll: samplesAt(aacSeekPreRoll, cfg.SampleRate) - track.SeekPreRoll,
	}, err
}

func openOpus(track demux.Track) (soundCodec, error) {
	d, err := opus.NewDecoder(track.Config)
	if err != nil {
		return soundCodec{}, err
	}
	layout := vorbisLayout(d.Channels())
	if track.Config[opusFamilyOffset] == opusFamilyAmbisonic {
		layout = auxLayout(d.Channels())
	}
	return soundCodec{
		codec:   d,
		format:  AudioFormat{Rate: opus.SampleRate, Layout: layout},
		priming: samplesAt(d.PreSkip(), opus.SampleRate) - track.CodecDelay,
		preRoll: opusSeekPreRoll - track.SeekPreRoll,
	}, nil
}

func openVorbis(track demux.Track) (soundCodec, error) {
	id, comment, setup, err := demux.XiphHeaders(track.Config)
	if err != nil {
		return soundCodec{}, err
	}
	d, err := vorbis.NewDecoder(id, comment, setup)
	if err != nil {
		return soundCodec{}, err
	}
	return soundCodec{
		codec:   d,
		format:  AudioFormat{Rate: d.SampleRate(), Layout: vorbisLayout(d.Channels())},
		preRoll: samplesAt(vorbisSeekPreRoll, d.SampleRate()) - track.SeekPreRoll,
	}, nil
}

func openFLAC(track demux.Track) (soundCodec, error) {
	d, err := flac.NewDecoder(track.Config)
	if err != nil {
		return soundCodec{}, err
	}
	layout, err := speakerLayout(track.Speakers, d.Channels())
	return soundCodec{codec: d, format: AudioFormat{Rate: d.SampleRate(), Layout: layout}}, err
}

func openMP3(track demux.Track) (soundCodec, error) {
	d, err := mp3.NewDecoder(track.SampleRate, track.Channels)
	if err != nil {
		return soundCodec{}, err
	}
	layout, err := waveLayout(d.Channels())
	return soundCodec{
		codec:   d,
		format:  AudioFormat{Rate: d.SampleRate(), Layout: layout},
		preRoll: samplesAt(mp3SeekPreRoll, d.SampleRate()) - track.SeekPreRoll,
	}, err
}

func openALAC(track demux.Track) (soundCodec, error) {
	d, err := alac.NewDecoder(track.Config)
	if err != nil {
		return soundCodec{}, err
	}
	layout, err := alacLayout(d.Channels())
	return soundCodec{codec: d, format: AudioFormat{Rate: d.SampleRate(), Layout: layout}}, err
}

func openPCM(track demux.Track) (soundCodec, error) {
	d, err := lpcm.NewDecoder(track.Sample, track.Channels)
	if err != nil {
		return soundCodec{}, err
	}
	layout, err := speakerLayout(track.Speakers, d.Channels())
	return soundCodec{codec: d, format: AudioFormat{Rate: track.SampleRate, Layout: layout}}, err
}

func openAMR(_ demux.Track) (soundCodec, error) {
	d := newAMRDecoder()
	return soundCodec{codec: d, format: AudioFormat{Rate: amrnb.SampleRate, Layout: waveLayouts[1]}}, nil
}

func openAC3(track demux.Track) (soundCodec, error) {
	d, err := ac3.NewDecoder()
	if err != nil {
		return soundCodec{}, err
	}
	channels := max(track.Channels, 1)
	layout, err := waveLayout(channels)
	if err != nil {
		return soundCodec{}, err
	}
	rate := track.SampleRate
	if rate <= 0 {
		rate = 48000
	}
	return soundCodec{codec: d, format: AudioFormat{Rate: rate, Layout: layout}}, nil
}

func samplesAt(n, rate int) time.Duration {
	return time.Duration(mulDiv(int64(n), int64(time.Second), int64(rate)))
}

var (
	aacLayouts = map[int]native.ChannelMap{
		1: {native.ChannelMono},
		2: {native.ChannelFrontLeft, native.ChannelFrontRight},
		3: {native.ChannelFrontCenter, native.ChannelFrontLeft, native.ChannelFrontRight},
		4: {native.ChannelFrontCenter, native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearCenter},
		5: {native.ChannelFrontCenter, native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight},
		6: {native.ChannelFrontCenter, native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight, native.ChannelLFE},
		8: {
			native.ChannelFrontCenter, native.ChannelFrontLeftOfCenter, native.ChannelFrontRightOfCenter, native.ChannelFrontLeft,
			native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight, native.ChannelLFE,
		},
	}
	waveLayouts = [...]native.ChannelMap{
		1: {native.ChannelMono},
		2: {native.ChannelFrontLeft, native.ChannelFrontRight},
		3: {native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter},
		4: {native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight},
		5: {native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelRearLeft, native.ChannelRearRight},
		6: {native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE, native.ChannelRearLeft, native.ChannelRearRight},
		7: {
			native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE,
			native.ChannelRearCenter, native.ChannelSideLeft, native.ChannelSideRight,
		},
		8: {
			native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE,
			native.ChannelRearLeft, native.ChannelRearRight, native.ChannelSideLeft, native.ChannelSideRight,
		},
	}
	// alacSixOne is ALAC's 6.1 layout, the one of its layouts AAC has
	// none of.
	alacSixOne = native.ChannelMap{
		native.ChannelFrontCenter, native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearLeft,
		native.ChannelRearRight, native.ChannelRearCenter, native.ChannelLFE,
	}
	// waveSpeakers are the speakers of the bits of a WAVE channel mask,
	// lowest first.
	waveSpeakers = [...]native.ChannelPosition{
		native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE,
		native.ChannelRearLeft, native.ChannelRearRight, native.ChannelFrontLeftOfCenter, native.ChannelFrontRightOfCenter,
		native.ChannelRearCenter, native.ChannelSideLeft, native.ChannelSideRight, native.ChannelTopCenter,
		native.ChannelTopFrontLeft, native.ChannelTopFrontCenter, native.ChannelTopFrontRight,
		native.ChannelTopRearLeft, native.ChannelTopRearCenter, native.ChannelTopRearRight,
	}
	vorbisLayouts = [...]native.ChannelMap{
		1: {native.ChannelMono},
		2: {native.ChannelFrontLeft, native.ChannelFrontRight},
		3: {native.ChannelFrontLeft, native.ChannelFrontCenter, native.ChannelFrontRight},
		4: {native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight},
		5: {native.ChannelFrontLeft, native.ChannelFrontCenter, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight},
		6: {native.ChannelFrontLeft, native.ChannelFrontCenter, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight, native.ChannelLFE},
		7: {
			native.ChannelFrontLeft, native.ChannelFrontCenter, native.ChannelFrontRight, native.ChannelSideLeft,
			native.ChannelSideRight, native.ChannelRearCenter, native.ChannelLFE,
		},
		8: {
			native.ChannelFrontLeft, native.ChannelFrontCenter, native.ChannelFrontRight, native.ChannelSideLeft,
			native.ChannelSideRight, native.ChannelRearLeft, native.ChannelRearRight, native.ChannelLFE,
		},
	}
)

// aacLayout is the speakers of an AAC channel configuration, in the
// decoder's order: front centre first, then the front pairs, the
// surround pair and LFE.
func aacLayout(channels int) (native.ChannelMap, error) {
	l, ok := aacLayouts[channels]
	if !ok {
		return nil, fmt.Errorf("no speaker layout for %d AAC channels", channels)
	}
	return l, nil
}

// alacLayout is the speakers of an ALAC stream's channels, in the order
// of its elements: AAC's, and for 6.1 front centre, the front pair, the
// surround pair, back centre and LFE.
func alacLayout(channels int) (native.ChannelMap, error) {
	if channels == len(alacSixOne) {
		return alacSixOne, nil
	}
	return aacLayout(channels)
}

// waveLayout is the speakers of a FLAC, MP3 or PCM stream's channels,
// in the WAVE order they code them in.
func waveLayout(channels int) (native.ChannelMap, error) {
	if channels < 1 || channels >= len(waveLayouts) {
		return nil, fmt.Errorf("no speaker layout for %d channels in WAVE order", channels)
	}
	return waveLayouts[channels], nil
}

// speakerLayout is the speakers of a FLAC or PCM stream's channels:
// those its WAVE channel mask names, in the order of its bits, the
// channels past them unnamed; with no mask, WAVE order.
func speakerLayout(mask demux.Speakers, channels int) (native.ChannelMap, error) {
	if mask == 0 {
		return waveLayout(channels)
	}
	l := make(native.ChannelMap, 0, channels)
	for bit, speaker := range waveSpeakers {
		if len(l) < channels && mask&(1<<bit) != 0 {
			l = append(l, speaker)
		}
	}
	for aux := range channels - len(l) {
		l = append(l, native.ChannelAux0+native.ChannelPosition(aux))
	}
	return l, nil
}

// vorbisLayout is the speakers of n channels in Vorbis order, which
// Opus's mapping families 0 and 1 share; past eight they are unnamed.
func vorbisLayout(n int) native.ChannelMap {
	if n < len(vorbisLayouts) {
		return vorbisLayouts[n]
	}
	return auxLayout(n)
}

func auxLayout(n int) native.ChannelMap {
	l := make(native.ChannelMap, n)
	for i := range l {
		l[i] = native.ChannelAux0 + native.ChannelPosition(i)
	}
	return l
}

// sound is a file's sound track decoded in process: one demuxer of its
// own, which every PCM reader OpenAudio returns shares, the newest
// one reading and the ones before it closed.
type sound struct {
	path     string
	track    demux.Track
	codec    soundCodec
	fallback error
	mu       sync.Mutex
	file     *demux.File
	samples  []int16
	reader   *pcmReader
	closed   bool
}

// openSound decodes track of the file at path, which soundTrack chose, read
// through file, which the sound owns once it is open.
func openSound(path string, file *demux.File, track demux.Track) (*sound, error) {
	codec, err := soundOpenerOf(track.Codec)(track)
	if err != nil {
		return nil, fmt.Errorf("media: %s: %s track %d: %w", path, track.Codec, track.Index, err)
	}
	if err := file.Select(track.Index); err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}
	return &sound{path: path, track: track, codec: codec, fallback: codec.fallback, file: file}, nil
}

// AudioFormat is the layout of the PCM the sound decodes to.
func (s *sound) AudioFormat() AudioFormat { return s.codec.format }

// OpenAudio returns the sound from t as PCM, closing the reader before;
// on an error the reader is nil.
func (s *sound) OpenAudio(t time.Duration) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errClosed
	}
	if s.reader != nil {
		s.reader.closed = true
	}
	if err := s.file.Seek(t - max(s.codec.preRoll, 0)); err != nil {
		return nil, fmt.Errorf("media: sound of %s from %v: %w", s.path, t, err)
	}
	s.codec.codec.Reset()
	s.reader = &pcmReader{s: s, start: t, end: t}
	return s.reader, nil
}

func (s *sound) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.reader != nil {
		s.reader.closed = true
	}
	return s.file.Close()
}

// pcmReader is a sound track from start as PCM in its AudioFormat.
type pcmReader struct {
	s       *sound
	start   time.Duration
	pending []int16
	closed  bool
	// end is the time the sound decoded so far ends at, start before any
	// is, which played tells.
	end    time.Duration
	played bool
	// damaged counts the packets on end that failed, failed is the last
	// one's error, and broken is set until sound follows it, which silent
	// samples of silence are read before.
	damaged int
	failed  error
	broken  bool
	silent  int64
	// flushed is set once the codec has given what it held back.
	flushed bool
}

// Read fills b with whole samples, decoding packets as it needs them;
// the decoder output presenting before start is dropped, so the PCM
// starts at start whatever the codec's delay and pre-roll.
func (r *pcmReader) Read(b []byte) (int, error) {
	s := r.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.closed {
		return 0, errClosed
	}
	if len(b) < 2 {
		return 0, io.ErrShortBuffer
	}
	for len(r.pending) == 0 && r.silent == 0 {
		if err := r.decode(); err != nil {
			return 0, err
		}
	}
	if r.silent > 0 {
		n := int(min(r.silent, int64(len(b)/2)))
		clear(b[:2*n])
		r.silent -= int64(n)
		return 2 * n, nil
	}
	n := min(len(r.pending), len(b)/2)
	for i, v := range r.pending[:n] {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v)) //nolint:gosec // a sample's two's complement bits
	}
	r.pending = r.pending[n:]
	return 2 * n, nil
}

func (r *pcmReader) decode() error {
	s := r.s
	p, err := s.file.ReadPacket()
	if errors.Is(err, io.EOF) {
		return r.flush()
	}
	if err != nil {
		return fmt.Errorf("media: sound of %s: %w", s.path, err)
	}
	var failed error
	s.samples, failed = s.codec.codec.Decode(s.samples[:0], p.Data)
	if failed == nil {
		r.damaged = 0
	} else {
		failed = fmt.Errorf("media: sound of %s: %s packet at %v: %w", s.path, s.track.Codec, p.PTS, failed)
		if r.damaged++; !s.codec.resilient || r.damaged > maxDamagedPackets {
			return failed
		}
		r.failed = failed
	}
	begins := p.PTS - max(s.codec.priming, 0)
	if late, ok := s.codec.codec.(lateCodec); ok {
		begins = late.begins(p.PTS, samplesAt(r.frames(), s.codec.format.Rate))
	}
	if r.broken && r.frames() > 0 {
		r.silent = r.samplesIn(begins-r.end) * int64(len(s.codec.format.Layout))
		r.broken = false
	}
	r.play(begins)
	r.broken = r.broken || failed != nil
	return nil
}

// flush plays what the codec held back, once.
func (r *pcmReader) flush() error {
	held, ok := r.s.codec.codec.(heldCodec)
	if !ok || r.flushed {
		return io.EOF
	}
	r.flushed = true
	if r.failed != nil && !r.played {
		return r.failed
	}
	r.s.samples = held.Flush(r.s.samples[:0])
	r.play(r.end)
	return nil
}

// frames is how many samples a channel the last Decode gave.
func (r *pcmReader) frames() int { return len(r.s.samples) / len(r.s.codec.format.Layout) }

// samplesIn is the samples a channel has in d, none for one below zero.
func (r *pcmReader) samplesIn(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return mulDivCeil(int64(d), int64(r.s.codec.format.Rate), int64(time.Second))
}

// play makes the samples decoded, which start at begins, the pending ones,
// but for those before start.
func (r *pcmReader) play(begins time.Duration) {
	frames, channels := r.frames(), len(r.s.codec.format.Layout)
	drop := int(min(r.samplesIn(r.start-begins), int64(frames)))
	r.pending = r.s.samples[drop*channels : frames*channels]
	if frames > 0 {
		r.played = true
		r.end = max(r.start, begins+samplesAt(frames, r.s.codec.format.Rate))
	}
}

func (r *pcmReader) Close() error {
	s := r.s
	s.mu.Lock()
	defer s.mu.Unlock()
	r.closed = true
	if s.reader == r {
		s.reader = nil
	}
	return nil
}
