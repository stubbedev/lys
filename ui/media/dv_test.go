package media

import (
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/dv"
	"github.com/stubbedev/lys/lib/media/dv/dvtest"
)

func dvPicture(width, lines int, ratio image.YCbCrSubsampleRatio, i int) *image.YCbCr {
	p := image.NewYCbCr(image.Rect(0, 0, width, lines), ratio)
	for j := range p.Y {
		p.Y[j] = uint8(40 + (j%width)*150/width + 10*i)
	}
	for j := range p.Cb {
		p.Cb[j], p.Cr[j] = uint8(100+20*i), uint8(160-20*i)
	}
	return p
}

func dvEncode(t *testing.T, p *image.YCbCr, o dvtest.Options) []byte {
	t.Helper()
	frame, err := dvtest.Encode(p, o)
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

func dvClip(t *testing.T, width, lines int, ratio image.YCbCrSubsampleRatio, o dvtest.Options) ([][]byte, []*image.YCbCr) {
	t.Helper()
	var frames [][]byte
	var pictures []*image.YCbCr
	for i := range 3 {
		p := dvPicture(width, lines, ratio, i)
		frames, pictures = append(frames, dvEncode(t, p, o)), append(pictures, p)
	}
	return frames, pictures
}

// dvClip720 is three DIF frames of 720/60p, each two video frames, and
// the six pictures they show.
func dvClip720(t *testing.T) ([][]byte, []*image.YCbCr) {
	t.Helper()
	var frames [][]byte
	var pictures []*image.YCbCr
	for i := range 3 {
		first, second := dvPicture(960, 720, image.YCbCrSubsampleRatio422, 2*i), dvPicture(960, 720, image.YCbCrSubsampleRatio422, 2*i+1)
		frame := append(dvEncode(t, first, dvtest.Options{}), dvEncode(t, second, dvtest.Options{SecondFrame: true})...)
		frames, pictures = append(frames, frame), append(pictures, first, second)
	}
	return frames, pictures
}

// offSource is how far dst, p stretched to its width, is off p.
func offSource(p *image.YCbCr, dst *image.RGBA) float64 {
	worst := 0.0
	for y := range p.Rect.Dy() {
		for x := range dst.Rect.Dx() {
			sx := x * p.Rect.Dx() / dst.Rect.Dx()
			ci := p.COffset(sx, y)
			r, g, b := rgb601(p.Y[p.YOffset(sx, y)], p.Cb[ci], p.Cr[ci])
			px := dst.RGBAAt(x, y)
			worst = max(worst, math.Abs(float64(px.R)-r), math.Abs(float64(px.G)-g), math.Abs(float64(px.B)-b))
		}
	}
	return worst
}

func rgb601(y, cb, cr uint8) (r, g, b float64) {
	l, u, v := 1.164*(float64(y)-16), float64(cb)-128, float64(cr)-128
	clip := func(c float64) float64 { return max(0, min(255, c)) }
	return clip(l + 1.596*v), clip(l - 0.392*u - 0.813*v), clip(l + 2.017*u)
}

// A DV file plays at the display aspect its container states, else at
// the one its frames state: DVCPRO HD's 16:9, or a DV25 or DVCPRO50
// frame's DISP; a frame that states none plays at its coded size.
func TestADVFilePlaysOnTheCPU(t *testing.T) {
	pasp := func(x, y uint32) []byte { return movBox("pasp", movU32(x, y)) }
	for _, c := range []struct {
		name             string
		width, lines     int
		ratio            image.YCbCrSubsampleRatio
		display          dvtest.Display
		avi              bool
		extensions       []byte
		shown            int
		aspectX, aspectY int
	}{
		{"dvc ", 720, 480, image.YCbCrSubsampleRatio411, dvtest.DisplayUnstated, false, nil, 720, 0, 0},
		{"dvc ", 720, 480, image.YCbCrSubsampleRatio411, dvtest.Display4x3, false, nil, 640, 4, 3},
		{"dvc ", 720, 480, image.YCbCrSubsampleRatio411, dvtest.Display16x9, false, nil, 853, 16, 9},
		{"dvc ", 720, 480, image.YCbCrSubsampleRatio411, dvtest.Display16x9, false, pasp(10, 11), 654, 15, 11},
		{"dvcp", 720, 576, image.YCbCrSubsampleRatio420, dvtest.Display16x9, false, nil, 1024, 16, 9},
		{"dvpp", 720, 576, image.YCbCrSubsampleRatio411, dvtest.Display4x3, false, nil, 768, 4, 3},
		{"dv5n", 720, 480, image.YCbCrSubsampleRatio422, dvtest.Display16x9, false, nil, 853, 16, 9},
		{"dvsd", 720, 576, image.YCbCrSubsampleRatio420, dvtest.Display4x3, true, nil, 768, 4, 3},
		{"dvsd", 720, 576, image.YCbCrSubsampleRatio420, dvtest.Display16x9, true, nil, 1024, 16, 9},
		{"dvsd", 720, 480, image.YCbCrSubsampleRatio411, dvtest.DisplayUnstated, true, nil, 720, 0, 0},
		{"dvh6", 1280, 1080, image.YCbCrSubsampleRatio422, dvtest.DisplayUnstated, false, nil, 1920, 16, 9},
		{"dvh6", 1280, 1080, image.YCbCrSubsampleRatio422, dvtest.DisplayUnstated, false, pasp(1, 1), 1280, 32, 27},
		{"dvh5", 1440, 1080, image.YCbCrSubsampleRatio422, dvtest.DisplayUnstated, false, nil, 1920, 16, 9},
		{"dvhp", 960, 720, image.YCbCrSubsampleRatio422, dvtest.DisplayUnstated, false, nil, 1280, 16, 9},
		{"dvh1", 1280, 1080, image.YCbCrSubsampleRatio422, dvtest.DisplayUnstated, true, nil, 1920, 16, 9},
	} {
		t.Run(fmt.Sprintf("%s %dx%d display %d avi %v pasp %x", c.name, c.width, c.lines, c.display, c.avi, c.extensions), func(t *testing.T) {
			frames, pictures := dvClip(t, c.width, c.lines, c.ratio, dvtest.Options{Display: c.display})
			v := demuxtest.Video{Codec: c.name, Width: c.width, Height: c.lines, Frames: frames, Duration: 1, Timescale: 25, Extensions: c.extensions}
			data := demuxtest.MOV(v)
			if c.avi {
				data = demuxtest.AVI(v, demuxtest.AVIOptions{})
			}
			src := openSoundAt(t, writeSound(t, "clip", data, nil))
			if _, ok := decoding(src).(TextureSource); ok {
				t.Fatal("DV decodes on the GPU")
			}
			fs, ok := decoding(src).(FrameSource)
			if !ok {
				t.Fatal("DV is not a FrameSource")
			}
			if info := src.Info(); info.Width != c.shown || info.Height != c.lines || info.AspectX != c.aspectX || info.AspectY != c.aspectY || info.Duration != 120*time.Millisecond {
				t.Fatalf("info %+v, want %dx%d at %d:%d", info, c.shown, c.lines, c.aspectX, c.aspectY)
			}
			dst := image.NewRGBA(image.Rect(0, 0, c.shown, c.lines))
			for i, p := range pictures {
				pts, err := fs.ReadFrame(dst)
				if err != nil || pts != time.Duration(i)*40*time.Millisecond {
					t.Fatalf("frame %d at %v: %v", i, pts, err)
				}
				if worst := offSource(p, dst); worst > 8 {
					t.Errorf("frame %d off its source by up to %.1f", i, worst)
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
		})
	}
}

// A 720-line DIF frame carries two video frames, which play in turn,
// sharing the packet's time; a seek lands on the packet's first.
func TestA720LineDIFFramePlaysBothItsVideoFrames(t *testing.T) {
	frames, pictures := dvClip720(t)
	path := writeSound(t, "clip.mov", demuxtest.MOV(demuxtest.Video{Codec: "dvhp", Width: 960, Height: 720, Frames: frames, Duration: 1, Timescale: 25}), nil)
	src := decoding(openSoundAt(t, path))
	fs := src.(FrameSource)
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for i, p := range pictures {
		pts, err := fs.ReadFrame(dst)
		if err != nil || pts != time.Duration(i)*20*time.Millisecond {
			t.Fatalf("frame %d at %v: %v, want %v", i, pts, err, time.Duration(i)*20*time.Millisecond)
		}
		if worst := offSource(p, dst); worst > 8 {
			t.Errorf("frame %d off its source by up to %.1f", i, worst)
		}
	}
	if _, err := fs.ReadFrame(dst); !errors.Is(err, io.EOF) {
		t.Errorf("past the last frame: %v, want io.EOF", err)
	}
	if _, err := fs.ReadFrame(dst); !errors.Is(err, io.EOF) {
		t.Errorf("twice past the last frame: %v, want io.EOF", err)
	}
	if err := src.(Seeker).Seek(45 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for _, want := range []time.Duration{40 * time.Millisecond, 60 * time.Millisecond} {
		if pts, err := fs.ReadFrame(dst); err != nil || pts != want {
			t.Errorf("after a seek to 45ms the frame at %v: %v, want %v", pts, err, want)
		}
	}
}

// A camera's stream has no container: its frames are the file, their sound
// within them.
func TestARawDVStreamPlaysWithItsSound(t *testing.T) {
	const samples = 1920
	frames, pictures := dvClip(t, 720, 576, image.YCbCrSubsampleRatio420, dvtest.Options{Display: dvtest.Display16x9})
	codes := make([]int16, 2*samples)
	for i := range codes {
		codes[i] = int16(1000 + i%2*500)
	}
	for _, f := range frames {
		dvtest.AddSound(f, 12, dvtest.Sound{Rate: 48000, Least: 1896, Codes: codes})
	}
	src := openSoundAt(t, writeSound(t, "clip.dv", slices.Concat(frames...), nil))
	if info := src.Info(); info.Width != 1024 || info.Height != 576 || info.Duration != 120*time.Millisecond {
		t.Fatalf("info %+v", info)
	}
	a, ok := decoding(src).(Audible)
	if !ok {
		t.Fatalf("the stream is silent: %v", src.Info().SoundError)
	}
	if pcm, want := readPCM(t, a, 0), slices.Repeat(codes, len(frames)); a.AudioFormat().Rate != 48000 || !slices.Equal(pcm, want) {
		t.Errorf("%d samples at %d Hz, want the %d recorded", len(pcm), a.AudioFormat().Rate, len(want))
	}
	fs, dst := framesOf(t, src), image.NewRGBA(image.Rect(0, 0, 1024, 576))
	for i, p := range pictures {
		pts, err := fs.ReadFrame(dst)
		if err != nil || pts != time.Duration(i)*40*time.Millisecond {
			t.Fatalf("frame %d at %v: %v", i, pts, err)
		}
		if worst := offSource(p, dst); worst > 8 {
			t.Errorf("frame %d off its source by up to %.1f", i, worst)
		}
	}
	if err := decoding(src).(Seeker).Seek(85 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if pts, err := fs.ReadFrame(dst); err != nil || pts != 80*time.Millisecond {
		t.Errorf("after a seek to 85ms the frame at %v: %v", pts, err)
	}
}

func TestADamagedDVFrameFails(t *testing.T) {
	frames, _ := dvClip(t, 720, 576, image.YCbCrSubsampleRatio420, dvtest.Options{})
	ntsc, _ := dvClip(t, 720, 480, image.YCbCrSubsampleRatio411, dvtest.Options{})
	for name, f := range map[string][][]byte{
		"truncated.mov": {frames[0], frames[1][:len(frames[1])-80], frames[2]},
		"resized.mov":   {frames[0], ntsc[1], frames[2]},
	} {
		path := writeSound(t, name, demuxtest.MOV(demuxtest.Video{Codec: "dvcp", Width: 720, Height: 576, Frames: f, Duration: 1, Timescale: 25}), nil)
		fs := decoding(openSoundAt(t, path)).(FrameSource)
		dst := image.NewRGBA(image.Rect(0, 0, 720, 576))
		var err error
		for range 3 {
			if _, err = fs.ReadFrame(dst); err != nil {
				break
			}
		}
		if !errors.Is(err, dv.ErrInvalidFrame) {
			t.Errorf("%s: %v, want ErrInvalidFrame", name, err)
		}
	}
}

// A 720-line DIF frame whose second video frame is damaged shows its
// first, then fails with ErrInvalidFrame.
func TestADamagedSecondVideoFrameFails(t *testing.T) {
	frames, _ := dvClip720(t)
	damaged := append([]byte(nil), frames[0]...)
	damaged[len(damaged)/2] = 0x9f
	path := writeSound(t, "damaged.mov", demuxtest.MOV(demuxtest.Video{Codec: "dvhp", Width: 960, Height: 720, Frames: [][]byte{damaged}, Duration: 1, Timescale: 25}), nil)
	fs := decoding(openSoundAt(t, path)).(FrameSource)
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatalf("the first video frame: %v", err)
	}
	if _, err := fs.ReadFrame(dst); !errors.Is(err, dv.ErrInvalidFrame) {
		t.Errorf("the second video frame: %v, want ErrInvalidFrame", err)
	}
}

// A DV file whose container states no aspect and whose first frame is
// too short to state one fails to open with ErrInvalidFrame.
func TestADVFileOfAMalformedFirstFrameFailsToOpen(t *testing.T) {
	frames, _ := dvClip(t, 720, 576, image.YCbCrSubsampleRatio420, dvtest.Options{Display: dvtest.Display16x9})
	path := writeSound(t, "short.mov", demuxtest.MOV(demuxtest.Video{Codec: "dvcp", Width: 720, Height: 576, Frames: [][]byte{frames[0][:80], frames[1]}, Duration: 1, Timescale: 25}), nil)
	src, err := OpenFile(path)
	if err == nil {
		_ = src.Close()
	}
	if !errors.Is(err, dv.ErrInvalidFrame) {
		t.Errorf("%v, want ErrInvalidFrame", err)
	}
}
