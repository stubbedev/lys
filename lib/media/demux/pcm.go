package demux

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	// pcmPacketFrames is the most frames one packet of uncompressed
	// sound holds.
	pcmPacketFrames = 4096
	maxPCMRate      = 1 << 20
	maxPCMChannels  = 255
)

// pcmStream is the sound a file of uncompressed sound holds: its
// coding, its rate and channels, and where its frames lie.
type pcmStream struct {
	// codecName is the container's own name for the coding.
	codecName string
	// sample is the coding of a sample, zero for one no decoder reads.
	sample   lpcm.Format
	rate     int
	channels int
	speakers Speakers
	// data is where the first frame starts, frames how many there
	// are; zero for a coding no decoder reads.
	data   int64
	frames int64
}

// pcmFile is a WAV, AIFF or CAF file: one track of frames back to back,
// read pcmPacketFrames a packet, every frame a keyframe.
type pcmFile struct {
	src    *source
	info   []Track
	stream pcmStream
	frame  int64
	pos    int64
	meta   metadata
}

// checkPCMLayout checks a rate and channel count the file states.
func checkPCMLayout(rate, channels int) error {
	if rate < 1 || rate > maxPCMRate {
		return fmt.Errorf("sample rate %d Hz: %w", rate, ErrMalformed)
	}
	if channels < 1 || channels > maxPCMChannels {
		return fmt.Errorf("%d channels: %w", channels, ErrMalformed)
	}
	return nil
}

// newPCMFile makes the file of s, whose frames are size bytes from
// s.data unless s.frames counts them already, and meta.
func newPCMFile(src *source, s pcmStream, size int64, meta metadata) (*pcmFile, error) {
	if err := checkPCMLayout(s.rate, s.channels); err != nil {
		return nil, err
	}
	p := &pcmFile{src: src, stream: s, meta: meta}
	track := Track{Kind: Audio, Codec: Unknown, CodecName: s.codecName, SampleRate: s.rate, Channels: s.channels, Speakers: s.speakers}
	if s.sample.Valid() {
		p.frame = int64(s.sample.Size()) * int64(s.channels)
		if p.stream.frames == 0 {
			p.stream.frames = size / p.frame
		}
		if p.stream.frames > (src.size-s.data)/p.frame {
			return nil, fmt.Errorf("%d frames of %d bytes at offset %d: %w", p.stream.frames, p.frame, s.data, truncated(s.data, int(min(p.stream.frames*p.frame, maxPacketBytes)), src.size))
		}
		track.Codec, track.Sample, track.Duration = PCM, s.sample, p.time(p.stream.frames)
	} else {
		p.stream.frames = 0
	}
	p.info = []Track{track}
	return p, nil
}

func (p *pcmFile) time(frames int64) time.Duration {
	return ticksToTime(frames, uint64(p.stream.rate)) //nolint:gosec // checkPCMLayout bounds the rate
}

func (p *pcmFile) tracks() []Track { return p.info }

func (p *pcmFile) duration() time.Duration { return p.info[0].Duration }

func (p *pcmFile) next(selected []bool, buf []byte) (Packet, error) {
	if p.frame == 0 {
		return Packet{}, p.unknownCoding()
	}
	if !selected[0] || p.pos >= p.stream.frames {
		return Packet{}, io.EOF
	}
	n := min(p.stream.frames-p.pos, pcmPacketFrames)
	data, err := p.src.appendAt(buf, p.stream.data+p.pos*p.frame, n*p.frame)
	if err != nil {
		return Packet{}, err
	}
	start := p.time(p.pos)
	p.pos += n
	return Packet{PTS: start, Duration: p.time(p.pos) - start, Key: true, Data: data}, nil
}

// seek starts at the frame presented at t, the last frame for a t past
// the end.
func (p *pcmFile) seek(_ int, t time.Duration, _ []bool) (time.Duration, error) {
	if p.frame == 0 {
		return 0, p.unknownCoding()
	}
	if p.stream.frames == 0 {
		return 0, fmt.Errorf("no frames: %w", io.EOF)
	}
	at := int64(min(timeToTicks(t, uint64(p.stream.rate)), uint64(p.stream.frames-1))) //nolint:gosec // bounded by the frame count
	p.pos = at
	return p.time(at), nil
}

// unknownCoding is the error of reading a sound coded so no decoder
// reads it, its frames' size unknown.
func (p *pcmFile) unknownCoding() error {
	return fmt.Errorf("packets in coding %q: %w", p.stream.codecName, errors.ErrUnsupported)
}

func (p *pcmFile) metadata() *metadata { return &p.meta }
