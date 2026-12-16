package media

import (
	"bytes"
	"errors"
	"image"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/alac/alactest"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/media/prores"
	"github.com/stubbedev/lys/lib/media/prores/prorestest"
)

// proresClip is three frames of 48x32 ProRes, 4:4:4 with 8-bit alpha
// when alpha is set, else 4:2:2, each a colour of its own with a ramp of
// luma, at 25 frames a second, and the frames' sources.
func proresClip(t *testing.T, alpha bool) ([][]byte, []prorestest.Picture) {
	t.Helper()
	const w, h = 48, 32
	chroma, cw := prores.Chroma422, w/2
	depth := prores.NoAlpha
	if alpha {
		chroma, cw, depth = prores.Chroma444, w, prores.Alpha8
	}
	var frames [][]byte
	var pictures []prorestest.Picture
	for i := range 3 {
		p := prorestest.Picture{
			Width: w, Height: h, Chroma: chroma, Alpha: depth, Matrix: 1,
			Y: make([]uint16, w*h), Cb: make([]uint16, cw*h), Cr: make([]uint16, cw*h),
		}
		for j := range p.Y {
			p.Y[j] = uint16(200 + 8*(j%w) + 100*i)
		}
		for j := range p.Cb {
			p.Cb[j], p.Cr[j] = uint16(400+100*i), uint16(600-80*i)
		}
		if alpha {
			p.A = make([]uint16, w*h)
			for j := range p.A {
				p.A[j] = uint16(255 * (j % w) / (w - 1))
			}
		}
		frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 1, SliceLog2: 1})
		if err != nil {
			t.Fatal(err)
		}
		frames, pictures = append(frames, frame), append(pictures, p)
	}
	return frames, pictures
}

// rgbOf is the BT.709 colour of 10-bit limited-range YCbCr, each channel
// from 0 to 255.
func rgbOf(y, cb, cr int) (r, g, b float64) {
	l := (float64(y) - 64) / 876
	pb, pr := (float64(cb)-512)/896, (float64(cr)-512)/896
	r = l + 1.5748*pr
	b = l + 1.8556*pb
	g = (l - 0.2126*r - 0.0722*b) / 0.7152
	clip := func(v float64) float64 { return 255 * max(0, min(1, v)) }
	return clip(r), clip(g), clip(b)
}

// A ProRes MOV file decodes in Go, a FrameSource that seeks and never a
// TextureSource: each frame in BT.709, alpha premultiplied, near its
// source's colour, at its time, then io.EOF; a seek lands on its frame.
func TestAProResFilePlaysOnTheCPU(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		frames, pictures := proresClip(t, alpha)
		codec := "apch"
		if alpha {
			codec = "ap4h"
		}
		src := openSoundAt(t, writeSound(t, "clip.mov", demuxtest.MOV(demuxtest.Video{Codec: codec, Width: 48, Height: 32, Frames: frames, Duration: 1, Timescale: 25}), nil))
		if _, ok := decoding(src).(TextureSource); ok {
			t.Fatal("ProRes decodes on the GPU")
		}
		fs, ok := decoding(src).(FrameSource)
		if !ok {
			t.Fatal("ProRes is not a FrameSource")
		}
		if _, ok := decoding(src).(Seeker); !ok {
			t.Fatal("ProRes does not seek")
		}
		if _, ok := decoding(src).(Audible); ok {
			t.Error("a silent clip is audible")
		}
		if info := src.Info(); info.Width != 48 || info.Height != 32 || info.Duration != 120*time.Millisecond || info.SoundAlone {
			t.Errorf("info %+v", info)
		}
		dst := image.NewRGBA(image.Rect(0, 0, 48, 32))
		for i, p := range pictures {
			pts, err := fs.ReadFrame(dst)
			if err != nil || pts != time.Duration(i)*40*time.Millisecond {
				t.Fatalf("frame %d at %v: %v", i, pts, err)
			}
			worst := 0.0
			for y := range 32 {
				for x := range 48 {
					c := x
					if !alpha {
						c = x / 2
					}
					cw := len(p.Cb) / 32
					r, g, b := rgbOf(int(p.Y[y*48+x]), int(p.Cb[y*cw+c]), int(p.Cr[y*cw+c]))
					a := 1.0
					if alpha {
						a = float64(p.A[y*48+x]) / 255
					}
					px := dst.RGBAAt(x, y)
					worst = max(worst, math.Abs(float64(px.R)-r*a), math.Abs(float64(px.G)-g*a), math.Abs(float64(px.B)-b*a), math.Abs(float64(px.A)-255*a))
				}
			}
			if worst > 3 {
				t.Errorf("alpha %v: frame %d off its source by up to %.1f", alpha, i, worst)
			}
		}
		if _, err := fs.ReadFrame(dst); !errors.Is(err, io.EOF) {
			t.Errorf("past the last frame: %v, want io.EOF", err)
		}
		if err := decoding(src).(Seeker).Seek(45 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if pts, err := fs.ReadFrame(dst); err != nil || pts != 40*time.Millisecond {
			t.Errorf("after a seek to 45ms the frame at %v: %v", pts, err)
		}
	}
}

// A ProRes MOV file with sound plays both: the frames on the CPU and
// the sound in Go.
func TestAProResFileWithSoundIsAudible(t *testing.T) {
	frames, _ := proresClip(t, false)
	s := alactest.Stream{FrameLength: 1024, BitDepth: 16, Channels: 1, SampleRate: 8000}
	packet, err := alactest.Encode(s, alactest.Coding{Verbatim: true}, make([]int32, 960))
	if err != nil {
		t.Fatal(err)
	}
	sound := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: 8000, Channels: 1, FramesPerPacket: 1024, Frames: 960, Packets: [][]byte{packet}}
	src := openSoundAt(t, writeSound(t, "clip.mov", demuxtest.MOV(demuxtest.Video{Codec: "apcn", Width: 48, Height: 32, Frames: frames, Duration: 1, Timescale: 25}, sound), nil))
	a, ok := decoding(src).(Audible)
	if !ok {
		t.Fatal("the clip is silent")
	}
	if _, ok := decoding(src).(FrameSource); !ok {
		t.Fatal("the clip's frames do not decode on the CPU")
	}
	if pcm := readPCM(t, a, 0); len(pcm) != 960 || !slices.Equal(a.AudioFormat().Layout[:1], aacLayouts[1]) {
		t.Errorf("%d samples to %v, want 960 mono", len(pcm), a.AudioFormat().Layout)
	}
}

// A damaged ProRes frame, or one of another size than its track, fails
// as it decodes with ErrInvalidFrame, naming the file.
func TestADamagedProResFrameFails(t *testing.T) {
	frames, _ := proresClip(t, false)
	damaged := slices.Clone(frames)
	damaged[1] = slices.Clone(frames[1])
	damaged[1][4] = 'x'
	for name, data := range map[string][]byte{
		"damaged.mov": demuxtest.MOV(demuxtest.Video{Codec: "apch", Width: 48, Height: 32, Frames: damaged, Duration: 1, Timescale: 25}),
		"resized.mov": demuxtest.MOV(demuxtest.Video{Codec: "apch", Width: 64, Height: 32, Frames: frames, Duration: 1, Timescale: 25}),
	} {
		path := writeSound(t, name, data, nil)
		fs := decoding(openSoundAt(t, path)).(FrameSource)
		dst := image.NewRGBA(image.Rect(0, 0, fs.Info().Width, 32))
		var err error
		for range 3 {
			if _, err = fs.ReadFrame(dst); err != nil {
				break
			}
		}
		if !errors.Is(err, prores.ErrInvalidFrame) {
			t.Errorf("%s: %v, want ErrInvalidFrame", name, err)
		}
	}
}

// ProRes in Matroska plays as in MOV: the same frames, decoded on the
// CPU.
func TestAProResMatroskaFilePlays(t *testing.T) {
	frames, _ := proresClip(t, false)
	v := demuxtest.Video{Codec: "apch", Width: 48, Height: 32, Frames: frames, Duration: 1, Timescale: 25}
	mov := decoding(openSoundAt(t, writeSound(t, "clip.mov", demuxtest.MOV(v), nil))).(FrameSource)
	mkv := decoding(openSoundAt(t, writeSound(t, "clip.mkv", demuxtest.ProResMKV(v, false), nil))).(FrameSource)
	a, b := image.NewRGBA(image.Rect(0, 0, 48, 32)), image.NewRGBA(image.Rect(0, 0, 48, 32))
	for i := range frames {
		pa, errA := mov.ReadFrame(a)
		pb, errB := mkv.ReadFrame(b)
		if errA != nil || errB != nil || pa != pb || !slices.Equal(a.Pix, b.Pix) {
			t.Fatalf("frame %d: MOV at %v (%v), Matroska at %v (%v), same pixels %v", i, pa, errA, pb, errB, slices.Equal(a.Pix, b.Pix))
		}
	}
}

// A ProRes track claiming a frame past what the decoder decodes fails to
// open as unsupported, before a Stream could allocate buffers for it.
func TestAProResTrackPastTheBoundFailsToOpen(t *testing.T) {
	frames, _ := proresClip(t, false)
	for _, size := range []image.Point{{60000, 32}, {48, 60000}, {8192, 8192}, {0, 32}} {
		path := writeSound(t, "huge.mov", demuxtest.MOV(demuxtest.Video{Codec: "apch", Width: size.X, Height: size.Y, Frames: frames, Duration: 1, Timescale: 25}), nil)
		src, err := OpenFile(path)
		if err == nil {
			_ = src.Close()
		}
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("a %v ProRes track: %v, want ErrUnsupported", size, err)
		}
	}
}

// A video whose sound is in a codec with no decoder, or whose sound's
// decoder does not open, plays its frames without sound, its Info saying
// why; before, the whole file failed to open.
func TestAVideoWhoseSoundDoesNotDecodePlaysSilently(t *testing.T) {
	frames, _ := proresClip(t, false)
	s := alactest.Stream{FrameLength: 1024, BitDepth: 16, Channels: 1, SampleRate: 8000}
	packet, err := alactest.Encode(s, alactest.Coding{Verbatim: true}, make([]int32, 960))
	if err != nil {
		t.Fatal(err)
	}
	sound := demuxtest.Packets{Cookie: alactest.Cookie(s), Rate: 8000, Channels: 1, FramesPerPacket: 1024, Frames: 960, Packets: [][]byte{packet}}
	v := demuxtest.Video{Codec: "apcn", Width: 48, Height: 32, Frames: frames, Duration: 1, Timescale: 25}
	unknown := demuxtest.MOV(v, sound)
	copy(unknown[bytes.Index(unknown, []byte("alac")):], "zzzz")
	jpegs := [][]byte{proresClipJPEG(t), proresClipJPEG(t)}
	nine := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: 8000, Channels: 9, Samples: make([]float64, 9*800)}
	avi := demuxtest.AVI(demuxtest.Video{Codec: "MJPG", Width: 48, Height: 32, Frames: jpegs, Duration: 1, Timescale: 10}, demuxtest.AVIOptions{Sound: nine})
	var unsupported *demux.UnsupportedCodecError
	for name, c := range map[string]struct {
		data []byte
		why  func(error) bool
	}{
		"a codec with no decoder": {unknown, func(err error) bool { return errors.As(err, &unsupported) && unsupported.Codec == "zzzz" }},
		"a decoder that does not open": {avi, func(err error) bool {
			return err != nil && strings.Contains(err.Error(), "no speaker layout for 9 channels")
		}},
	} {
		src := openSoundAt(t, writeSound(t, "clip", c.data, nil))
		if _, ok := decoding(src).(Audible); ok {
			t.Errorf("%s: the clip is audible", name)
		}
		if info := src.Info(); !c.why(info.SoundError) {
			t.Errorf("%s: the sound's error is %v", name, info.SoundError)
		}
		dst := image.NewRGBA(image.Rect(0, 0, 48, 32))
		if _, err := decoding(src).(FrameSource).ReadFrame(dst); err != nil {
			t.Errorf("%s: the first frame: %v", name, err)
		}
	}
	if info := openSoundAt(t, writeSound(t, "clip.mov", demuxtest.MOV(v, sound), nil)).Info(); info.SoundError != nil {
		t.Errorf("a clip whose sound plays says %v of it", info.SoundError)
	}
}

// proresClipJPEG is a 48x32 JPEG, a frame of the size proresClip's.
func proresClipJPEG(t *testing.T) []byte {
	t.Helper()
	f, _ := jpegFrame(t, 48, 32, 1)
	return f
}
