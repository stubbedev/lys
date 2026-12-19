package media

import (
	"errors"
	"image"
	"io"
	"math"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/dv"
	"github.com/stubbedev/lys/lib/media/dv/dvtest"
)

func dvClip(t *testing.T, lines int, ratio image.YCbCrSubsampleRatio) ([][]byte, []*image.YCbCr) {
	t.Helper()
	var frames [][]byte
	var pictures []*image.YCbCr
	for i := range 3 {
		p := image.NewYCbCr(image.Rect(0, 0, 720, lines), ratio)
		for j := range p.Y {
			p.Y[j] = uint8(40 + (j%720)*150/720 + 10*i)
		}
		for j := range p.Cb {
			p.Cb[j], p.Cr[j] = uint8(100+20*i), uint8(160-20*i)
		}
		frame, err := dvtest.Encode(p, dvtest.Options{})
		if err != nil {
			t.Fatal(err)
		}
		frames, pictures = append(frames, frame), append(pictures, p)
	}
	return frames, pictures
}

func rgb601(y, cb, cr uint8) (r, g, b float64) {
	l, u, v := 1.164*(float64(y)-16), float64(cb)-128, float64(cr)-128
	clip := func(c float64) float64 { return max(0, min(255, c)) }
	return clip(l + 1.596*v), clip(l - 0.392*u - 0.813*v), clip(l + 2.017*u)
}

func TestADVFilePlaysOnTheCPU(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines int
		ratio image.YCbCrSubsampleRatio
		avi   bool
	}{
		{"dvc ", 480, image.YCbCrSubsampleRatio411, false},
		{"dvcp", 576, image.YCbCrSubsampleRatio420, false},
		{"dvpp", 576, image.YCbCrSubsampleRatio411, false},
		{"dv5n", 480, image.YCbCrSubsampleRatio422, false},
		{"dvsd", 576, image.YCbCrSubsampleRatio420, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			frames, pictures := dvClip(t, c.lines, c.ratio)
			v := demuxtest.Video{Codec: c.name, Width: 720, Height: c.lines, Frames: frames, Duration: 1, Timescale: 25}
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
			if info := src.Info(); info.Width != 720 || info.Height != c.lines || info.Duration != 120*time.Millisecond {
				t.Errorf("info %+v", info)
			}
			dst := image.NewRGBA(image.Rect(0, 0, 720, c.lines))
			for i, p := range pictures {
				pts, err := fs.ReadFrame(dst)
				if err != nil || pts != time.Duration(i)*40*time.Millisecond {
					t.Fatalf("frame %d at %v: %v", i, pts, err)
				}
				worst := 0.0
				for y := range c.lines {
					for x := range 720 {
						ci := p.COffset(x, y)
						r, g, b := rgb601(p.Y[p.YOffset(x, y)], p.Cb[ci], p.Cr[ci])
						px := dst.RGBAAt(x, y)
						worst = max(worst, math.Abs(float64(px.R)-r), math.Abs(float64(px.G)-g), math.Abs(float64(px.B)-b))
					}
				}
				if worst > 8 {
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

func TestADamagedDVFrameFails(t *testing.T) {
	frames, _ := dvClip(t, 576, image.YCbCrSubsampleRatio420)
	ntsc, _ := dvClip(t, 480, image.YCbCrSubsampleRatio411)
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
