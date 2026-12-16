package media

import (
	"encoding/binary"
	"fmt"

	"github.com/stubbedev/lys/lib/media/demux"
)

// AC-3 and E-AC-3 have no decoder in this tree. Their defined fallback
// is a silent audio track of the container's rate and channels: the
// file still plays in Quick Look, every decoded sample is zero, and
// Info.SoundError names the codec so the reason is not hidden. A video
// keeps playing beside it, and a file of sound alone shows its cover or
// placeholder for its duration.
//
// Every AC-3 access unit is 1536 samples; an E-AC-3 syncframe carries
// 256, 512, 768 or 1536 samples from its numblkscod field, defaulting
// to 1536 when the packet does not carry that header.
const (
	ac3FrameSamples   = 1536
	eac3MaxSamples    = 1536
	silentMaxChannels = 8
)

type silentCodec struct {
	eac3     bool
	channels int
	zeros    []int16
}

func newSilentCodec(track demux.Track) (*silentCodec, error) {
	if track.Channels < 1 || track.Channels > silentMaxChannels {
		return nil, fmt.Errorf("no speaker layout for %d %s channels", track.Channels, track.Codec)
	}
	return &silentCodec{
		eac3:     track.Codec == demux.EAC3,
		channels: track.Channels,
		zeros:    make([]int16, eac3MaxSamples*silentMaxChannels),
	}, nil
}

// frameSamples is the number of PCM frames one packet stands for.
func (s *silentCodec) frameSamples(packet []byte) int {
	if !s.eac3 {
		return ac3FrameSamples
	}
	if len(packet) < 5 || binary.BigEndian.Uint16(packet) != 0x0b77 {
		return ac3FrameSamples
	}
	// E-AC-3 header after syncword: strmtyp(2), substreamid(3),
	// frmsiz(11), fscod(2), numblkscod(2).
	v := uint32(packet[2])<<24 | uint32(packet[3])<<16 | uint32(packet[4])<<8
	if len(packet) >= 6 {
		v |= uint32(packet[5])
	}
	blocks := (v >> 12) & 3
	return [4]int{256, 512, 768, 1536}[blocks]
}

func (s *silentCodec) Decode(dst []int16, packet []byte) ([]int16, error) {
	n := s.frameSamples(packet) * s.channels
	return append(dst, s.zeros[:n]...), nil
}

func (s *silentCodec) Reset() {}

// silentSoundCodec is the defined fallback of an AC-3 or E-AC-3 track.
func silentSoundCodec(track demux.Track) (soundCodec, error) {
	channels := max(track.Channels, 1)
	if channels > silentMaxChannels {
		return soundCodec{}, fmt.Errorf("no speaker layout for %d %s channels", channels, track.Codec)
	}
	d, err := newSilentCodec(demux.Track{Codec: track.Codec, Channels: channels})
	if err != nil {
		return soundCodec{}, err
	}
	rate := track.SampleRate
	if rate <= 0 {
		rate = 48000
	}
	return soundCodec{
		codec:    d,
		format:   AudioFormat{Rate: rate, Layout: waveLayouts[channels]},
		fallback: fmt.Errorf("%s (%s) has no decoder; playing its defined silent fallback", track.Codec, track.CodecName),
	}, nil
}
