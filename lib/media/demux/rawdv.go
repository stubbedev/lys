package demux

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/dv"
	"github.com/stubbedev/lys/lib/media/lpcm"
)

const (
	rawDVCodecName = "dv"
	// rawDVSoundFrames is how many frames are looked through for the
	// file's sound: a tape's first may carry none.
	rawDVSoundFrames = 10
)

// rawDVFile is a file of DIF frames back to back: a video track, each
// frame a keyframe, and a PCM track of each stereo pair of the frames'
// sound. A frame whose sound is missing, or of another rate than the
// track's, is silent.
type rawDVFile struct {
	src    *source
	frame  dv.DIFFrame
	frames int64
	info   []Track
	pairs  []dv.SoundPair
	meta   metadata

	// at is the frame read next and track the first of its tracks not yet
	// returned; loaded is the frame data and sounds are of.
	at, loaded int64
	track      int
	data       []byte
	sounds     []dv.Sound
}

// isRawDV reports whether the file starts with a DIF frame.
func isRawDV(src *source) bool {
	head, err := src.view(0, dv.LeadBytes)
	return err == nil && dv.IsDIF(head)
}

// openRawDV reads a raw DV file. A frame cut off at its end is left out.
func openRawDV(src *source) (*rawDVFile, error) {
	head, err := src.load(0, min(src.size, dv.MaxDIFBytes), "first DIF frame")
	if err != nil {
		return nil, err
	}
	frame, err := dv.Describe(head)
	if err != nil {
		return nil, fmt.Errorf("the first DIF frame: %w: %w", ErrMalformed, err)
	}
	f := &rawDVFile{src: src, frame: frame, frames: src.size / int64(frame.Bytes), loaded: -1}
	video := Track{Kind: Video, Codec: DV, CodecName: rawDVCodecName, Width: frame.Width, Height: frame.Height, Duration: f.time(f.frames)}
	if video.AspectX, video.AspectY, err = dv.Aspect(head); err != nil {
		return nil, fmt.Errorf("the first DIF frame: %w: %w", ErrMalformed, err)
	}
	f.info = []Track{video}
	for n := int64(0); n < min(f.frames, rawDVSoundFrames) && len(f.pairs) == 0; n++ {
		if err := f.load(n); err != nil {
			return nil, err
		}
		for _, s := range f.sounds {
			f.pairs = append(f.pairs, s.Pair)
			f.info = append(f.info, Track{
				Index: len(f.info), Kind: Audio, Codec: PCM, CodecName: rawDVCodecName, Sample: lpcm.S16LE,
				SampleRate: s.Rate, Channels: dv.SoundChannels, Duration: video.Duration,
			})
		}
	}
	return f, nil
}

// time is when frame n presents.
func (f *rawDVFile) time(n int64) time.Duration {
	return ticksToTime(n*int64(f.frame.RateDen), uint64(f.frame.RateNum)) //nolint:gosec // a DV system's rate
}

// load reads frame n and finds its sounds. A frame damaged past finding
// them has none.
func (f *rawDVFile) load(n int64) error {
	if f.loaded == n {
		return nil
	}
	f.loaded = -1
	data, err := f.src.appendAt(f.data[:0], n*int64(f.frame.Bytes), int64(f.frame.Bytes))
	if err != nil {
		return fmt.Errorf("DIF frame %d: %w", n, err)
	}
	f.data = data
	f.sounds, err = dv.AppendSounds(f.sounds[:0], data)
	if err != nil && !errors.Is(err, dv.ErrInvalidFrame) {
		return fmt.Errorf("DIF frame %d: %w", n, err)
	}
	f.loaded = n
	return nil
}

func (f *rawDVFile) tracks() []Track { return f.info }

func (f *rawDVFile) duration() time.Duration { return f.info[0].Duration }

func (f *rawDVFile) metadata() *metadata { return &f.meta }

func (f *rawDVFile) next(selected []bool, buf []byte) (Packet, error) {
	for ; f.at < f.frames; f.at, f.track = f.at+1, 0 {
		for f.track < len(f.info) {
			track := f.track
			f.track++
			if !selected[track] {
				continue
			}
			if err := f.load(f.at); err != nil {
				return Packet{}, err
			}
			p := Packet{Track: track, PTS: f.time(f.at), Key: true}
			if track == 0 {
				p.Data, p.Duration = append(buf, f.data...), f.time(f.at+1)-p.PTS
				return p, nil
			}
			samples := 0
			p.Data, samples = f.appendSound(buf, track)
			p.Duration = ticksToTime(int64(samples), uint64(f.info[track].SampleRate)) //nolint:gosec // a DV sampling rate
			return p, nil
		}
	}
	return Packet{}, io.EOF
}

// appendSound appends the loaded frame's sound of the track given, and
// returns how many samples of each channel it has.
func (f *rawDVFile) appendSound(buf []byte, track int) ([]byte, int) {
	rate := f.info[track].SampleRate
	for i := range f.sounds {
		if s := &f.sounds[i]; s.Pair == f.pairs[track-1] && s.Rate == rate {
			return s.AppendPCM(buf), s.Samples
		}
	}
	position := func(n int64) int64 {
		return n * int64(f.frame.RateDen) * int64(rate) / int64(f.frame.RateNum)
	}
	samples := intconv.Must[int](position(f.loaded+1) - position(f.loaded))
	silence := samples * dv.SoundChannels * lpcm.S16LE.Size()
	return append(buf, make([]byte, silence)...), samples
}

// seek starts at the last frame presented at or before t, every track of
// it.
func (f *rawDVFile) seek(_ int, t time.Duration, _ []bool) error {
	n := intconv.Clamp[int64](timeToTicks(t, uint64(f.frame.RateNum)) / uint64(f.frame.RateDen)) //nolint:gosec // a DV system's rate
	n = min(n, f.frames-1)
	if n+1 < f.frames && f.time(n+1) <= t {
		n++
	}
	f.at, f.track = n, 0
	return nil
}
