package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/testbuild"
)

// writeSound writes data to a file named name in a directory of the
// test's.
func writeSound(t *testing.T, name string, data []byte, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func openSoundAt(t *testing.T, path string) Source {
	t.Helper()
	src, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := src.Close(); err != nil {
			t.Error(err)
		}
	})
	return src
}

// A WAV, AIFF or CAF file of the tone, in any coding, plays as a file of
// sound alone: the placeholder for its picture, its 8 kHz mono sound on
// time from wherever it starts, and its tags in its Info.
func TestUncompressedSoundFilesPlay(t *testing.T) {
	tags := demux.Tags{Title: "Tone", Artist: "Generator", Album: "Fixtures"}
	tone := demuxtest.Sound{Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone(), Tags: tags, ID3: true}
	for _, c := range []struct {
		name   string
		coding lpcm.Format
		build  func(demuxtest.Sound) ([]byte, error)
	}{
		{"tone.wav", lpcm.S16LE, demuxtest.WAV},
		{"tone.wav", lpcm.F32LE, demuxtest.WAV},
		{"tone.wav", lpcm.ULaw, demuxtest.WAV},
		{"tone.aiff", lpcm.S24BE, demuxtest.AIFF},
		{"tone.aifc", lpcm.ALaw, demuxtest.AIFF},
		{"tone.caf", lpcm.F64LE, demuxtest.CAF},
		{"tone.caf", lpcm.S32BE, demuxtest.CAF},
	} {
		t.Run(fmt.Sprintf("%s/%v", c.name, c.coding), func(t *testing.T) {
			s := tone
			s.Coding = c.coding
			data, err := c.build(s)
			src := openSoundAt(t, writeSound(t, c.name, data, err))
			a, ok := decoding(src).(Audible)
			if !ok {
				t.Fatal("the sound file is silent")
			}
			if f := a.AudioFormat(); f.Rate != demuxtest.ToneRate || len(f.Layout) != 1 || f.Layout[0] != native.ChannelMono {
				t.Errorf("audio format %+v, want 8 kHz mono", f)
			}
			info := src.Info()
			if info.Duration != fixtureDuration || info.Width != placeholderSide || info.Tags != tags {
				t.Errorf("info %+v, want the second under the placeholder, tagged %+v", info, tags)
			}
			if _, ok := decoding(src).(StillSource); !ok {
				t.Error("the picture is not a still")
			}
			checkSoundTime(t, a, 2*time.Second/demuxtest.ToneRate)
		})
	}
}

// A stereo file plays its frames to the front pair, left first.
func TestUncompressedStereoPlaysLeftThenRight(t *testing.T) {
	samples := make([]float64, 2*800)
	for i := range samples {
		samples[i] = 0.25 * float64(1-2*(i%2))
	}
	data, err := demuxtest.WAV(demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 2, Samples: samples})
	a := decoding(openSoundAt(t, writeSound(t, "stereo.wav", data, err))).(Audible)
	if f := a.AudioFormat(); len(f.Layout) != 2 || f.Layout[0] != native.ChannelFrontLeft || f.Layout[1] != native.ChannelFrontRight {
		t.Errorf("layout %v, want the front pair", f.Layout)
	}
	pcm := readPCM(t, a, 0)
	if len(pcm) != len(samples) || pcm[0] != 8192 || pcm[1] != -8192 {
		t.Errorf("%d samples starting %v, want %d alternating 8192 and -8192", len(pcm), pcm[:2], len(samples))
	}
}

// A WAV file whose WAVE_FORMAT_EXTENSIBLE header places its channels
// plays them to those speakers in the order of the mask's bits: the
// channels past the mask's to unnamed ones, the mask's past the
// channels to none, and a file of no mask in WAVE order.
func TestAWAVFilePlaysToTheSpeakersItsChannelMaskNames(t *testing.T) {
	const (
		fl, fr, fc, lfe, bl, br, sl, sr demux.Speakers = 1 << 0, 1 << 1, 1 << 2, 1 << 3, 1 << 4, 1 << 5, 1 << 9, 1 << 10
		topBackRight                    demux.Speakers = 1 << 17
	)
	for _, c := range []struct {
		channels int
		mask     demux.Speakers
		want     native.ChannelMap
	}{
		{6, fl | fr | fc | lfe | sl | sr, native.ChannelMap{native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE, native.ChannelSideLeft, native.ChannelSideRight}},
		{6, fl | fr | fc | lfe | bl | br, native.ChannelMap{native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE, native.ChannelRearLeft, native.ChannelRearRight}},
		{2, fc | topBackRight, native.ChannelMap{native.ChannelFrontCenter, native.ChannelTopRearRight}},
		{3, fl | fr, native.ChannelMap{native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelAux0}},
		{1, fc | lfe, native.ChannelMap{native.ChannelFrontCenter}},
		{6, 0, native.ChannelMap{native.ChannelFrontLeft, native.ChannelFrontRight, native.ChannelFrontCenter, native.ChannelLFE, native.ChannelRearLeft, native.ChannelRearRight}},
	} {
		samples := make([]float64, c.channels*800)
		data, err := demuxtest.WAV(demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: c.channels, Samples: samples, Speakers: c.mask})
		a := decoding(openSoundAt(t, writeSound(t, "surround.wav", data, err))).(Audible)
		if got := a.AudioFormat().Layout; !slices.Equal(got, c.want) {
			t.Errorf("%d channels placed by %#x play to %v, want %v", c.channels, c.mask, got, c.want)
		}
	}
}

// A file whose coding no decoder reads fails to open naming the codec
// and the file, and one cut short fails as malformed, naming the file.
func TestUncompressedSoundThatCannotPlayFails(t *testing.T) {
	caf, err := demuxtest.CAF(demuxtest.Sound{Coding: lpcm.S16BE, Rate: 8000, Channels: 1, Samples: demuxtest.Tone()[:64]})
	if err != nil {
		t.Fatal(err)
	}
	copy(caf[8+12+8:], "ima4")
	path := writeSound(t, "ima4.caf", caf, nil)
	_, err = OpenFile(path)
	var unsupported *demux.UnsupportedCodecError
	if !errors.As(err, &unsupported) || unsupported.Codec != "ima4" || unsupported.File != path {
		t.Errorf("IMA ADPCM in CAF: %v, want the codec unsupported", err)
	}
	wav, err := demuxtest.WAV(demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 1, Samples: demuxtest.Tone()})
	path = writeSound(t, "cut.wav", wav[:len(wav)/2], err)
	if _, err := OpenFile(path); !errors.Is(err, demux.ErrMalformed) || !strings.Contains(err.Error(), path) {
		t.Errorf("a WAV file cut in half: %v, want ErrMalformed naming it", err)
	}
}

// Steady playback of uncompressed sound allocates nothing.
func TestSteadyUncompressedSoundAllocatesNothing(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("allocation budgets do not hold in this build")
	}
	data, err := demuxtest.AIFF(demuxtest.Sound{Coding: lpcm.S24BE, Rate: demuxtest.ToneRate, Channels: 1, Samples: demuxtest.Tone()})
	a := decoding(openSoundAt(t, writeSound(t, "tone.aiff", data, err))).(Audible)
	pcm, err := a.OpenAudio(0)
	if err != nil {
		t.Fatal(err)
	}
	defer pcm.Close()
	buf := make([]byte, a.AudioFormat().Rate/audioChunksPerSec*a.AudioFormat().frameBytes())
	if _, err := io.ReadFull(pcm, buf); err != nil {
		t.Fatal(err)
	}
	if allocs := testbuild.AllocsPerRun(20, func() {
		if _, err := io.ReadFull(pcm, buf); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Errorf("%v allocations per 10 ms of sound, want none", allocs)
	}
}

// A FLAC file whose WAVEFORMATEXTENSIBLE_CHANNEL_MASK comment places its
// channel plays it to that speaker, and one without plays it as mono.
func TestAFLACFilePlaysToTheSpeakersItsChannelMaskNames(t *testing.T) {
	tone, err := os.ReadFile(filepath.Join("testdata", "tone.flac"))
	if err != nil {
		t.Fatal(err)
	}
	comment := "WAVEFORMATEXTENSIBLE_CHANNEL_MASK=0x0004"
	body := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 0), 1), uint32(len(comment)))
	body = append(body, comment...)
	at := len("fLaC") + 4 + 34
	masked := slices.Concat(tone[:at], []byte{4, 0, byte(len(body) >> 8), byte(len(body))}, body, tone[at:])
	for name, c := range map[string]struct {
		data []byte
		want native.ChannelMap
	}{
		"masked.flac": {masked, native.ChannelMap{native.ChannelFrontCenter}},
		"tone.flac":   {tone, native.ChannelMap{native.ChannelMono}},
	} {
		a := decoding(openSoundAt(t, writeSound(t, name, c.data, nil))).(Audible)
		if got := a.AudioFormat().Layout; !slices.Equal(got, c.want) {
			t.Errorf("%s plays to %v, want %v", name, got, c.want)
		}
	}
}

// Opening the sound of a closed file fails with no reader at all, not
// a reader that is nil inside.
func TestOpeningTheSoundOfAClosedFileGivesNoReader(t *testing.T) {
	data, err := demuxtest.WAV(demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 1, Samples: demuxtest.Tone()})
	src, err := OpenFile(writeSound(t, "tone.wav", data, err))
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	pcm, err := decoding(src).(Audible).OpenAudio(0)
	if !errors.Is(err, errClosed) || pcm != nil {
		t.Errorf("the sound of a closed file: reader %#v, %v; want none and errClosed", pcm, err)
	}
}
