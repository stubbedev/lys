package media

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
)

// compressedAudioEntry is a 28-byte QuickTime sound sample entry.
func compressedAudioEntry(typ string, channels, bits, rate int) []byte {
	payload := make([]byte, 28)
	binary.BigEndian.PutUint16(payload[16:], uint16(channels))
	binary.BigEndian.PutUint16(payload[18:], uint16(bits))
	binary.BigEndian.PutUint32(payload[24:], uint32(rate)<<16)
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	b = append(b, typ...)
	return append(b, payload...)
}

// An AC-3 or E-AC-3 MOV plays through the defined silent fallback: an
// Audible track of zero PCM in the container's format, its Info saying
// why it is silent.
func TestAC3AndEAC3PlaySilentFallback(t *testing.T) {
	const rate = 48000
	for _, c := range []struct {
		entry  string
		codec  demux.Codec
		packet []byte
		want   int
	}{
		{"ac-3", demux.AC3, []byte{0x0b, 0x77, 0, 0, 0, 0}, ac3FrameSamples},
		{"ec-3", demux.EAC3, []byte{0x0b, 0x77, 0, 0, 0, 0}, 256},
	} {
		t.Run(c.entry, func(t *testing.T) {
			track := demuxtest.Track{
				Handler: "soun", Entry: compressedAudioEntry(c.entry, 2, 16, rate),
				Timescale: rate, Durations: []uint32{uint32(c.want)}, Packets: [][]byte{c.packet},
			}
			clip := demuxtest.MOVTracks(track)
			src := openSoundAt(t, writeSound(t, c.entry+".mov", clip, nil))
			a, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the fallback track is not Audible")
			}
			if info := src.Info(); info.SoundError == nil || !strings.Contains(info.SoundError.Error(), c.entry) {
				t.Errorf("Info.SoundError is %v, want it naming %s", info.SoundError, c.entry)
			}
			if f := a.AudioFormat(); f.Rate != rate || len(f.Layout) != 2 {
				t.Errorf("audio format %+v, want %d Hz stereo", f, rate)
			}
			pcm := readPCM(t, a, 0)
			if len(pcm) != 2*c.want {
				t.Fatalf("%d samples, want %d silent samples", len(pcm), 2*c.want)
			}
			for i, v := range pcm {
				if v != 0 {
					t.Fatalf("sample %d is %d, want silence", i, v)
				}
			}
		})
	}
}

// The silent fallback also applies beside a video, whose frames still
// play and whose Info names the codec.
func TestAC3FallbackWithVideoIsAudibleAndSilent(t *testing.T) {
	video := demuxtest.VideoTrack(demuxtest.Video{
		Codec: "raw ", Width: 2, Height: 2, Depth: 24,
		Frames: [][]byte{make([]byte, 12)}, Duration: 1, Timescale: 25,
	})
	audio := demuxtest.Track{
		Handler: "soun", Entry: compressedAudioEntry("ac-3", 1, 16, 48000),
		Timescale: 48000, Durations: []uint32{1536}, Packets: [][]byte{{0x0b, 0x77, 0, 0, 0, 0}},
	}
	src := openSoundAt(t, writeSound(t, "clip.mov", demuxtest.MOVTracks(video, audio), nil))
	info := src.Info()
	if info.SoundError == nil || !strings.Contains(info.SoundError.Error(), "ac-3") {
		t.Errorf("SoundError is %v, want it naming ac-3", info.SoundError)
	}
	a, ok := decoding(src).(Audible)
	if !ok {
		t.Fatal("the clip is not Audible")
	}
	for _, v := range readPCM(t, a, 0) {
		if v != 0 {
			t.Fatal("the AC-3 fallback is not silent")
		}
	}
}
