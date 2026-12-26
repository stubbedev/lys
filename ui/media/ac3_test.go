package media

import (
	"errors"
	"io"
	"math"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/ac3"
)

// movSound is a QuickTime sound track of the 440 Hz stereo tone fixture
// in entry ac-3 or ec-3.
func movSound(entry string) demuxtest.Audio {
	return demuxtest.Audio{Entry: entry, Rate: 48000, Channels: 2, Packets: demuxtest.TonePackets(entry)}
}

// checkTonePCM checks pcm is the 48 kHz stereo 440 Hz fixture, real
// sound rather than the old silent fallback.
func checkTonePCM(t *testing.T, pcm []int16) {
	t.Helper()
	if len(pcm) != 8*1536*2 {
		t.Fatalf("%d samples, want 8 stereo frames of 1536", len(pcm))
	}
	// The tone follows the encoder's 256-sample delay and ends before the
	// last frame's padding; measure the left channel over its steady part.
	start, end := 1024*2, 10000*2
	var sum float64
	maxv := int16(0)
	for i := start; i < end; i += 2 {
		v := pcm[i]
		x := float64(v)
		sum += x * x
		if v < 0 {
			v = -v
		}
		maxv = max(maxv, v)
	}
	rms := math.Sqrt(sum / float64((end-start)/2))
	if rms < 1000 || maxv < 2000 {
		t.Errorf("PCM RMS %.0f, peak %d, want the 440 Hz tone", rms, maxv)
	}
	crossings := 0
	for i := start + 2; i < end; i += 2 {
		if (pcm[i-2] < 0) != (pcm[i] < 0) {
			crossings++
		}
	}
	frames := (end - start) / 2
	freq := float64(crossings) / 2 * 48000 / float64(frames)
	if freq < 425 || freq > 455 {
		t.Errorf("tone at %.1f Hz, want 440 Hz", freq)
	}
}

// A MOV file of AC-3 or E-AC-3 sound alone plays that sound as real
// 48 kHz stereo PCM under its placeholder picture.
func TestAC3AndEAC3SoundAloneMOVPlays(t *testing.T) {
	for _, entry := range []string{"ac-3", "ec-3"} {
		t.Run(entry, func(t *testing.T) {
			clip := demuxtest.MOVAudio(movSound(entry))
			src := openSoundAt(t, writeSound(t, entry+".mov", clip, nil))
			info := src.Info()
			if !info.SoundAlone || info.SoundError != nil {
				t.Errorf("Info SoundAlone=%v SoundError=%v, want sound alone with none", info.SoundAlone, info.SoundError)
			}
			if !within(info.Duration, 256*time.Millisecond, 5*time.Millisecond) {
				t.Errorf("duration %v, want about 256 ms", info.Duration)
			}
			a, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the sound-only MOV is not Audible")
			}
			f := a.AudioFormat()
			if f.Rate != 48000 || len(f.Layout) != 2 || f.Layout[0] != native.ChannelFrontLeft || f.Layout[1] != native.ChannelFrontRight {
				t.Errorf("audio format %+v, want 48 kHz stereo", f)
			}
			if _, ok := decoding(src).(StillSource); !ok {
				t.Error("the sound-only MOV has no placeholder still")
			}
			checkTonePCM(t, readPCM(t, a, 0))
		})
	}
}

// A MOV file with video and AC-3 or E-AC-3 sound plays both: the video
// frames decode and the sound is real PCM, with no SoundError.
func TestAC3AndEAC3WithVideoMOVPlays(t *testing.T) {
	video := demuxtest.Video{
		Codec: "raw ", Width: 2, Height: 2, Depth: 24,
		Frames: [][]byte{make([]byte, 12), make([]byte, 12)}, Duration: 1, Timescale: 25,
	}
	for _, entry := range []string{"ac-3", "ec-3"} {
		t.Run(entry, func(t *testing.T) {
			clip := demuxtest.MOV(video, movSound(entry))
			src := openSoundAt(t, writeSound(t, entry+"-video.mov", clip, nil))
			if info := src.Info(); info.SoundError != nil || info.Width != 2 || info.Height != 2 {
				t.Errorf("Info %+v, want 2x2 video with working sound", info)
			}
			if _, ok := decoding(src).(FrameSource); !ok {
				t.Error("the raw video is not decoded in Go")
			}
			a, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the video+sound MOV is not Audible")
			}
			checkTonePCM(t, readPCM(t, a, 0))
		})
	}
}

// Steady AC-3 and E-AC-3 decoding reuses the decoder and dst without
// allocating.
func TestAC3AndEAC3DecodingAllocatesNothing(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("allocation budgets do not hold in this build")
	}
	for _, entry := range []string{"ac-3", "ec-3"} {
		t.Run(entry, func(t *testing.T) {
			d, err := ac3.NewDecoder()
			if err != nil {
				t.Fatal(err)
			}
			packets := demuxtest.TonePackets(entry)
			dst := make([]int16, 0, len(packets)*1536*2)
			decode := func() {
				d.Reset()
				dst = dst[:0]
				for _, p := range packets {
					var err error
					if dst, err = d.Decode(dst, p); err != nil {
						t.Fatal(err)
					}
				}
			}
			decode()
			if allocs := testbuild.AllocsPerRun(5, decode); allocs != 0 {
				t.Errorf("%v allocations per stream, want none", allocs)
			}
		})
	}
}

// A MOV whose AC-3 or E-AC-3 packet is malformed opens but its sound
// reader fails with the decoder's invalid-packet error, not silence.
func TestMalformedAC3MOVSoundFails(t *testing.T) {
	for _, entry := range []string{"ac-3", "ec-3"} {
		t.Run(entry, func(t *testing.T) {
			packet := demuxtest.TonePackets(entry)[0]
			a := demuxtest.Audio{Entry: entry, Rate: 48000, Channels: 2, Packets: [][]byte{packet[:len(packet)/2]}}
			src := openSoundAt(t, writeSound(t, "cut-"+entry+".mov", demuxtest.MOVAudio(a), nil))
			audible, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the malformed sound file is not Audible")
			}
			pcm, err := audible.OpenAudio(0)
			if err != nil {
				t.Fatal(err)
			}
			defer pcm.Close()
			_, err = io.ReadAll(pcm)
			if !errors.Is(err, ac3.ErrInvalidPacket) {
				t.Errorf("reading malformed %s sound: %v, want ErrInvalidPacket", entry, err)
			}
		})
	}
}
