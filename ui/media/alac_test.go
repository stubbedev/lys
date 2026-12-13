package media

import (
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/alac"
	"github.com/stubbedev/lys/lib/media/alac/alactest"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/pulse/native"
)

// alacTone is the media fixtures' tone as 16-bit samples coded in Apple
// Lossless packets of 1024 frames, tagged.
func alacTone(t *testing.T) (demuxtest.Packets, []int16) {
	t.Helper()
	s := alactest.Stream{FrameLength: 1024, BitDepth: 16, Channels: 1, SampleRate: demuxtest.ToneRate}
	tone := demuxtest.Tone()
	samples := make([]int16, len(tone))
	for i, v := range tone {
		samples[i] = intconv.Must[int16](int64(v * 32767))
	}
	p := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: s.SampleRate, Channels: 1, FramesPerPacket: s.FrameLength, Frames: len(samples), Tags: demux.Tags{Title: "Tone", Artist: "Generator", Album: "Fixtures"}}
	for at := 0; at < len(samples); at += s.FrameLength {
		frame := make([]int32, 0, s.FrameLength)
		for _, v := range samples[at:min(at+s.FrameLength, len(samples))] {
			frame = append(frame, int32(v))
		}
		packet, err := alactest.Encode(s, alactest.Coding{Order: 4, Coefs: []int16{1200, -300, 80, -10}, DenShift: 9, PBFactor: 4}, frame)
		if err != nil {
			t.Fatal(err)
		}
		p.Packets = append(p.Packets, packet)
	}
	return p, samples
}

// An Apple Lossless file, M4A or CAF, plays as a file of sound alone:
// its samples bit for bit, on time from wherever it starts, its tags in
// its Info.
func TestALACFilesPlay(t *testing.T) {
	p, samples := alacTone(t)
	for name, data := range map[string][]byte{"tone.m4a": demuxtest.ALACM4A(p), "tone.caf": demuxtest.ALACCAF(p)} {
		t.Run(name, func(t *testing.T) {
			src := openSoundAt(t, writeSound(t, name, data, nil))
			a, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the sound file is silent")
			}
			if f := a.AudioFormat(); f.Rate != demuxtest.ToneRate || !slices.Equal(f.Layout, native.ChannelMap{native.ChannelMono}) {
				t.Errorf("audio format %+v, want 8 kHz mono", f)
			}
			if info := src.Info(); info.Duration != fixtureDuration || !info.SoundAlone || info.Tags != p.Tags {
				t.Errorf("info %+v, want a second of sound alone tagged %+v", info, p.Tags)
			}
			if pcm := readPCM(t, a, 0); !slices.Equal(pcm, samples) {
				t.Errorf("%d samples decoded, not the %d coded", len(pcm), len(samples))
			}
			checkSoundTime(t, a, 2*time.Second/demuxtest.ToneRate)
		})
	}
}

// An ALAC file whose packet is damaged opens, and fails as it plays
// with the decoder's error.
func TestADamagedALACPacketFailsAsItPlays(t *testing.T) {
	p, _ := alacTone(t)
	p.Packets[0] = slices.Clone(p.Packets[0])
	p.Packets[0][1] = 0xff
	a := decoding(openSoundAt(t, writeSound(t, "damaged.caf", demuxtest.ALACCAF(p), nil))).(Audible)
	pcm, err := a.OpenAudio(0)
	if err != nil {
		t.Fatal(err)
	}
	defer pcm.Close()
	if _, err := io.ReadAll(pcm); !errors.Is(err, alac.ErrInvalidPacket) {
		t.Errorf("reading the damaged sound: %v, want alac.ErrInvalidPacket", err)
	}
}

// ALAC's channels play to the speakers of its layouts: AAC's, and its
// own 6.1.
func TestALACChannelsPlayToTheirSpeakers(t *testing.T) {
	for _, c := range []struct {
		channels int
		want     native.ChannelMap
	}{
		{2, native.ChannelMap{native.ChannelFrontLeft, native.ChannelFrontRight}},
		{6, aacLayouts[6]},
		{7, native.ChannelMap{native.ChannelFrontCenter, native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelRearLeft, native.ChannelRearRight, native.ChannelRearCenter, native.ChannelLFE}},
		{8, aacLayouts[8]},
	} {
		cookie := alactest.Cookie(alactest.Stream{FrameLength: 4096, BitDepth: 16, Channels: c.channels, SampleRate: 48000})
		codec, err := openSoundCodec(demux.Track{Codec: demux.ALAC, Config: cookie})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(codec.format.Layout, c.want) || codec.format.Rate != 48000 {
			t.Errorf("%d channels play at %d Hz to %v, want %v", c.channels, codec.format.Rate, codec.format.Layout, c.want)
		}
	}
}
