package dv_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/media/dv"
	"github.com/stubbedev/lys/lib/media/dv/dvtest"
	"github.com/stubbedev/lys/lib/testbuild"
)

const (
	hz60 = 10
	hz50 = 12
)

// ramp are samples codes from first on, a pair apart by 7.
func ramp(samples, first int) []int16 {
	codes := make([]int16, 0, 2*samples)
	for n := range samples {
		codes = append(codes, int16(first+5*n), int16(first+5*n+7))
	}
	return codes
}

func pcm(samples []int16) []byte {
	b, _ := binary.Append(nil, binary.LittleEndian, samples)
	return b
}

func soundFrame(t testing.TB, width, lines int, ratio image.YCbCrSubsampleRatio, sequences int, sounds ...dvtest.Sound) []byte {
	t.Helper()
	frame := encode(t, picture(width, lines, ratio, 0), dvtest.Options{Hz50: sequences == hz50, Display: dvtest.Display4x3})
	for _, s := range sounds {
		dvtest.AddSound(frame, sequences, s)
	}
	return frame
}

var soundCases = []struct {
	name         string
	width, lines int
	ratio        image.YCbCrSubsampleRatio
	sequences    int
	sounds       []dvtest.Sound
}{
	{"525 48 kHz", 720, 480, image.YCbCrSubsampleRatio411, hz60, []dvtest.Sound{{Rate: 48000, Least: 1580, Codes: ramp(1602, 0)}}},
	{"525 48 kHz unlocked", 720, 480, image.YCbCrSubsampleRatio411, hz60, []dvtest.Sound{{Rate: 48000, Least: 1580, Codes: ramp(1620, 9)}}},
	{"525 44.1 kHz", 720, 480, image.YCbCrSubsampleRatio411, hz60, []dvtest.Sound{{Rate: 44100, Least: 1452, Codes: ramp(1471, 0)}}},
	{"525 32 kHz", 720, 480, image.YCbCrSubsampleRatio411, hz60, []dvtest.Sound{{Rate: 32000, Least: 1053, Codes: ramp(1067, 0)}}},
	{"625 48 kHz", 720, 576, image.YCbCrSubsampleRatio420, hz50, []dvtest.Sound{{Rate: 48000, Least: 1896, Codes: ramp(1920, 0)}}},
	{"625 44.1 kHz", 720, 576, image.YCbCrSubsampleRatio420, hz50, []dvtest.Sound{{Rate: 44100, Least: 1742, Codes: ramp(1764, 0)}}},
	{"625 32 kHz", 720, 576, image.YCbCrSubsampleRatio420, hz50, []dvtest.Sound{{Rate: 32000, Least: 1264, Codes: ramp(1280, 0)}}},
	{"DVCPRO50 625", 720, 576, image.YCbCrSubsampleRatio422, hz50, []dvtest.Sound{
		{Rate: 48000, Least: 1896, Codes: ramp(1920, 0)}, {Channel: 1, Rate: 48000, Least: 1896, Codes: ramp(1920, 500)},
	}},
	{"DVCPRO HD 1080-60i", 1280, 1080, image.YCbCrSubsampleRatio422, hz60, []dvtest.Sound{
		{Rate: 48000, Least: 1580, Codes: ramp(1600, 0)},
		{Channel: 1, Rate: 48000, Least: 1580, Codes: ramp(1600, 100)},
		{Channel: 2, Rate: 48000, Least: 1580, Codes: ramp(1600, 200)},
		{Channel: 3, Rate: 48000, Least: 1580, Codes: ramp(1600, 300)},
	}},
}

func soundsOf(t testing.TB, frame []byte) []dv.Sound {
	t.Helper()
	sounds, err := dv.AppendSounds(nil, frame)
	if err != nil {
		t.Fatal(err)
	}
	return sounds
}

func TestLinearSound(t *testing.T) {
	for _, c := range soundCases {
		t.Run(c.name, func(t *testing.T) {
			got := soundsOf(t, soundFrame(t, c.width, c.lines, c.ratio, c.sequences, c.sounds...))
			if len(got) != len(c.sounds) {
				t.Fatalf("%d pairs, want %d", len(got), len(c.sounds))
			}
			for i, s := range got {
				w := c.sounds[i]
				if s.Pair != (dv.SoundPair{Channel: w.Channel}) || s.Rate != w.Rate || s.Samples != len(w.Codes)/2 {
					t.Errorf("pair %d: %v, %d samples at %d Hz, want %d at %d", i, s.Pair, s.Samples, s.Rate, len(w.Codes)/2, w.Rate)
				}
				if !bytes.Equal(s.AppendPCM(nil), pcm(w.Codes)) {
					t.Errorf("pair %d is not the samples recorded", i)
				}
			}
		})
	}
}

// nonlinear are the pairs of a frame of 12-bit sound holding every code
// but the error's.
func nonlinear(samples, least int) []dvtest.Sound {
	sounds := []dvtest.Sound{{Nonlinear12: true, Rate: 32000, Least: least}, {Half: 1, Nonlinear12: true, Rate: 32000, Least: least}}
	code := 0
	for i := range sounds {
		for range 2 * samples {
			sounds[i].Codes = append(sounds[i].Codes, int16(code%4095-2047))
			code++
		}
	}
	return sounds
}

func TestNonlinearSound(t *testing.T) {
	expand := map[int16]int16{
		0: 0, 511: 511, 512: 512, 513: 514, 767: 1022, 768: 1024, 769: 1028, 1024: 2048, 1535: 8176, 1536: 8192, 1791: 16352, 1792: 16384, 2047: 32704,
		-1: -1, -512: -512, -513: -513, -514: -515, -2047: -32641,
	}
	samples := nonlinear(1053, 1053)
	got := soundsOf(t, soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60, samples...))
	if len(got) != 2 {
		t.Fatalf("%d pairs, want 2", len(got))
	}
	seen := map[int16]bool{}
	for i, s := range got {
		if s.Pair != (dv.SoundPair{Half: i}) || s.Rate != 32000 || s.Samples != 1053 {
			t.Fatalf("pair %d: %v, %d samples at %d Hz", i, s.Pair, s.Samples, s.Rate)
		}
		b := s.AppendPCM(nil)
		last := math.MinInt
		for n, code := range samples[i].Codes {
			v := int16(binary.LittleEndian.Uint16(b[2*n:]))
			if want, ok := expand[code]; ok {
				seen[code] = true
				if v != want {
					t.Errorf("code %d is %d, want %d", code, v, want)
				}
			}
			if n > 0 && code > samples[i].Codes[n-1] && int(v) <= last {
				t.Fatalf("code %d is %d, no more than the code before it", code, v)
			}
			last = int(v)
		}
	}
	if len(seen) != len(expand) {
		t.Errorf("%d of %d codes seen", len(seen), len(expand))
	}
}

func TestErrorSamplesAreSilent(t *testing.T) {
	linear := ramp(1600, 1000)
	linear[20], linear[31] = math.MinInt16, math.MinInt16
	twelve := make([]int16, 2*1067)
	for i := range twelve {
		twelve[i] = 300
	}
	twelve[4], twelve[5] = -2048, -2048
	for _, s := range []dvtest.Sound{{Rate: 48000, Least: 1580, Codes: linear}, {Nonlinear12: true, Rate: 32000, Least: 1053, Codes: twelve}} {
		want := bytes.Clone(pcm(s.Codes))
		for i, v := range s.Codes {
			if v == math.MinInt16 || v == -2048 {
				want[2*i], want[2*i+1] = 0, 0
			}
		}
		sound := soundsOf(t, soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60, s))
		if got := sound[0].AppendPCM(nil); !bytes.Equal(got, want) {
			t.Errorf("12-bit %v: errors are not silent, or others are", s.Nonlinear12)
		}
	}
}

// Each edit is to the source pack's bytes of every sequence.
func TestFramesWithoutSound(t *testing.T) {
	const pack, mode, coding = 3, 5, 7
	for _, c := range []struct {
		name  string
		at    int
		value byte
	}{
		{"no source pack", pack, 0xff},
		{"no channel recorded", mode, 0x0f},
		{"a rate of 96 kHz", coding, 0xc0 | 3<<3},
		{"20 bits", coding, 0xc0 | 2},
		{"more 12-bit samples than fit", coding, 0xc0 | 1},
	} {
		frame := soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60, soundCases[0].sounds...)
		for s := range hz60 {
			frame[(s*150+6+16*(3-3*(s%2)))*80+c.at] = c.value
		}
		if got := soundsOf(t, frame); len(got) != 0 {
			t.Errorf("%s: %d pairs", c.name, len(got))
		}
	}
	half := soundFrame(t, 960, 720, image.YCbCrSubsampleRatio422, hz60, soundCases[0].sounds...)
	if got := soundsOf(t, half); len(got) != 0 {
		t.Errorf("half a 720-line DIF frame has %d pairs", len(got))
	}
	frame := soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60)
	for _, n := range []int{0, 100, len(frame) - 1} {
		if _, err := dv.AppendSounds(nil, frame[:n]); !errors.Is(err, dv.ErrInvalidFrame) {
			t.Errorf("%d bytes: %v, want ErrInvalidFrame", n, err)
		}
	}
}

func TestSoundAllocatesNothing(t *testing.T) {
	frame := soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60, nonlinear(1067, 1053)...)
	var sounds []dv.Sound
	var out []byte
	if n := testbuild.AllocsPerRun(10, func() {
		sounds, _ = dv.AppendSounds(sounds[:0], frame)
		for i := range sounds {
			out = sounds[i].AppendPCM(out[:0])
		}
	}); n != 0 {
		t.Errorf("%v allocations a frame", n)
	}
}

func TestDescribe(t *testing.T) {
	hd := encode(t, picture(960, 720, image.YCbCrSubsampleRatio422, 0), dvtest.Options{})
	second := encode(t, picture(960, 720, image.YCbCrSubsampleRatio422, 0), dvtest.Options{SecondFrame: true})
	dv25 := soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60)
	for _, c := range []struct {
		name string
		data []byte
		want dv.DIFFrame
	}{
		{"DV25", bytes.Repeat(dv25, 4), dv.DIFFrame{System: dv.System525, Bytes: 120000, Width: 720, Height: 480, RateNum: 30000, RateDen: 1001, VideoFrames: 1}},
		{"DVCPRO50", bytes.Repeat(soundFrame(t, 720, 576, image.YCbCrSubsampleRatio422, hz50), 2), dv.DIFFrame{System: dv.System625, Bytes: 288000, Width: 720, Height: 576, RateNum: 25, RateDen: 1, VideoFrames: 1}},
		{"DVCPRO HD", soundFrame(t, 1440, 1080, image.YCbCrSubsampleRatio422, hz50), dv.DIFFrame{System: dv.System1080i50, Bytes: 576000, Width: 1440, Height: 1080, RateNum: 25, RateDen: 1, VideoFrames: 1}},
		{"720-line video frames in a DIF frame", append(bytes.Clone(hd), second...), dv.DIFFrame{System: dv.System720p60, Bytes: 480000, Width: 960, Height: 720, RateNum: 30000, RateDen: 1001, VideoFrames: 2}},
		{"720-line video frames each on its own", bytes.Repeat(hd, 2), dv.DIFFrame{System: dv.System720p60, Bytes: 240000, Width: 960, Height: 720, RateNum: 60000, RateDen: 1001, VideoFrames: 1}},
	} {
		if !dv.IsDIF(c.data) {
			t.Errorf("%s: not taken for DIF frames", c.name)
		}
		if got, err := dv.Describe(c.data[:min(len(c.data), dv.MaxDIFBytes)]); err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", c.name, got, err, c.want)
		}
	}
	for _, n := range []int{0, 100, dv.LeadBytes, len(dv25) - 1} {
		if _, err := dv.Describe(dv25[:n]); !errors.Is(err, dv.ErrInvalidFrame) {
			t.Errorf("%d bytes: %v, want ErrInvalidFrame", n, err)
		}
	}
	for _, b := range [][]byte{nil, dv25[:dv.LeadBytes-1], dv25[80:], make([]byte, dv.LeadBytes), bytes.Repeat([]byte{0xff}, dv.LeadBytes)} {
		if dv.IsDIF(b) {
			t.Errorf("%d bytes starting %.4x taken for a DIF frame", len(b), b)
		}
	}
}

func ffmpegSound(t *testing.T, stream string, pair int) []byte {
	t.Helper()
	raw := filepath.Join(t.TempDir(), "a.pcm")
	ffmpeg(t, "-f", "dv", "-i", stream, "-map", fmt.Sprintf("0:a:%d", pair), "-c:a", "copy", "-f", "s16le", raw)
	return readFile(t, raw)
}

func matchFFmpegSound(t *testing.T, stream string, frameBytes, pairs int) {
	t.Helper()
	data := readFile(t, stream)
	got := make([][]byte, pairs)
	for ; len(data) >= frameBytes; data = data[frameBytes:] {
		sounds := soundsOf(t, data[:frameBytes])
		if len(sounds) != pairs {
			t.Fatalf("%d pairs, want %d", len(sounds), pairs)
		}
		for i := range sounds {
			got[i] = sounds[i].AppendPCM(got[i])
		}
	}
	for i := range got {
		if want := ffmpegSound(t, stream, i); len(want) == 0 || !bytes.Equal(got[i], want) {
			t.Errorf("pair %d: %d bytes, not ffmpeg's %d", i, len(got[i]), len(want))
		}
	}
}

func TestSoundIsWhatFFmpegReads(t *testing.T) {
	needFFmpeg(t)
	for _, c := range []struct {
		name, size, rate, pixFmt string
		sound, inputs            int
		frameBytes, pairs        int
	}{
		{"DV25 525", "720x480", "30000/1001", "yuv411p", 48000, 1, 120000, 1},
		{"DV25 625", "720x576", "25", "yuv420p", 48000, 1, 144000, 1},
		{"DV25 625 44.1 kHz", "720x576", "25", "yuv420p", 44100, 1, 144000, 1},
		{"DV25 625 32 kHz", "720x576", "25", "yuv420p", 32000, 1, 144000, 1},
		{"DVCPRO50 625", "720x576", "25", "yuv422p", 48000, 2, 288000, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			stream := filepath.Join(t.TempDir(), "v.dv")
			args := []string{"-f", "lavfi", "-i", "testsrc2=size=" + c.size + ":rate=" + c.rate + ":duration=0.3"}
			for i := range c.inputs {
				args = append(args, "-f", "lavfi", "-i", fmt.Sprintf("aevalsrc=0.9*sin(%d*t)|0.4*sin(4001*t):s=%d:d=0.3", 1000+i*777, c.sound))
			}
			for i := range c.inputs + 1 {
				args = append(args, "-map", strconv.Itoa(i))
			}
			ffmpeg(t, append(args, "-pix_fmt", c.pixFmt, "-c:v", "dvvideo", "-f", "dv", stream)...)
			matchFFmpegSound(t, stream, c.frameBytes, c.pairs)
		})
	}
}

func TestFFmpegReadsTheSoundTheTestEncoderRecords(t *testing.T) {
	needFFmpeg(t)
	write := func(frame []byte) string {
		path := filepath.Join(t.TempDir(), "v.dv")
		if err := os.WriteFile(path, bytes.Repeat(frame, 3), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, c := range soundCases {
		frame := soundFrame(t, c.width, c.lines, c.ratio, c.sequences, c.sounds...)
		t.Run(c.name, func(t *testing.T) { matchFFmpegSound(t, write(frame), len(frame), len(c.sounds)) })
	}
	t.Run("525 12-bit", func(t *testing.T) {
		frame := soundFrame(t, 720, 480, image.YCbCrSubsampleRatio411, hz60, nonlinear(1067, 1053)...)
		matchFFmpegSound(t, write(frame), len(frame), 2)
	})
	t.Run("625 12-bit", func(t *testing.T) {
		frame := soundFrame(t, 720, 576, image.YCbCrSubsampleRatio420, hz50, nonlinear(1280, 1264)...)
		matchFFmpegSound(t, write(frame), len(frame), 2)
	})
}
