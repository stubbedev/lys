package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/lpcm"
	"github.com/stubbedev/lys/lib/media/mjpeg"
	"github.com/stubbedev/lys/lib/media/mp3"
)

// jpegFrame is a w x h JPEG of a colour of seed's over a gradient, and
// the RGBA image/jpeg decodes it to.
func jpegFrame(t *testing.T, w, h, seed int) ([]byte, *image.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{uint8(seed * 60), uint8(x * 255 / w), uint8(y * 255 / h), 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	want := image.NewRGBA(img.Rect)
	draw.Draw(want, want.Rect, dec, dec.Bounds().Min, draw.Src)
	return b.Bytes(), want
}

// A Motion JPEG video in MOV or Matroska decodes in Go, a FrameSource
// that seeks: each frame as image/jpeg decodes its picture, at its time.
func TestAMotionJPEGFilePlaysOnTheCPU(t *testing.T) {
	var frames [][]byte
	var want []*image.RGBA
	for i := range 3 {
		f, w := jpegFrame(t, 40, 24, i)
		frames, want = append(frames, f), append(want, w)
	}
	v := demuxtest.Video{Codec: "jpeg", Width: 40, Height: 24, Frames: frames, Duration: 1, Timescale: 25}
	for name, data := range map[string][]byte{"clip.mov": demuxtest.MOV(v), "clip.mkv": demuxtest.MotionJPEGMKV(v)} {
		src := openSoundAt(t, writeSound(t, name, data, nil))
		if _, ok := decoding(src).(TextureSource); ok {
			t.Fatalf("%s decodes on the GPU", name)
		}
		fs := decoding(src).(FrameSource)
		dst := image.NewRGBA(image.Rect(0, 0, 40, 24))
		for i := range frames {
			pts, err := fs.ReadFrame(dst)
			if err != nil || pts != time.Duration(i)*40*time.Millisecond || !slices.Equal(dst.Pix, want[i].Pix) {
				t.Errorf("%s: frame %d at %v: %v, as image/jpeg decodes it %v", name, i, pts, err, slices.Equal(dst.Pix, want[i].Pix))
			}
		}
		if err := decoding(src).(Seeker).Seek(85 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if pts, err := fs.ReadFrame(dst); err != nil || pts != 80*time.Millisecond {
			t.Errorf("%s: after a seek to 85ms the frame at %v: %v", name, pts, err)
		}
	}
}

// A Motion JPEG-A frame of two fields decodes them woven, the first on
// top.
func TestAMotionJPEGAFrameOfFieldsIsWoven(t *testing.T) {
	top, wantTop := jpegFrame(t, 40, 12, 1)
	bottom, wantBottom := jpegFrame(t, 40, 12, 3)
	v := demuxtest.Video{Codec: "mjpa", Width: 40, Height: 24, Frames: [][]byte{slices.Concat(top, bottom)}, Duration: 1, Timescale: 25}
	fs := decoding(openSoundAt(t, writeSound(t, "fields.mov", demuxtest.MOV(v), nil))).(FrameSource)
	dst := image.NewRGBA(image.Rect(0, 0, 40, 24))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	for y := range 24 {
		half := wantTop
		if y%2 == 1 {
			half = wantBottom
		}
		if !slices.Equal(dst.Pix[y*dst.Stride:(y+1)*dst.Stride], half.Pix[y/2*half.Stride:(y/2+1)*half.Stride]) {
			t.Fatalf("row %d is not row %d of field %d", y, y/2, y%2)
		}
	}
}

// A damaged Motion JPEG frame fails as it decodes with the decoder's
// error; a track past the decoder's bound fails to open as unsupported.
func TestBrokenMotionJPEGFails(t *testing.T) {
	good, _ := jpegFrame(t, 40, 24, 0)
	v := demuxtest.Video{Codec: "jpeg", Width: 40, Height: 24, Frames: [][]byte{good, good[:len(good)/2]}, Duration: 1, Timescale: 25}
	fs := decoding(openSoundAt(t, writeSound(t, "cut.mov", demuxtest.MOV(v), nil))).(FrameSource)
	dst := image.NewRGBA(image.Rect(0, 0, 40, 24))
	if _, err := fs.ReadFrame(dst); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.ReadFrame(dst); !errors.Is(err, mjpeg.ErrInvalidFrame) {
		t.Errorf("a cut frame: %v, want mjpeg.ErrInvalidFrame", err)
	}
	v.Width, v.Height = 9000, 9000
	if src, err := OpenFile(writeSound(t, "huge.mov", demuxtest.MOV(v), nil)); !errors.Is(err, errors.ErrUnsupported) {
		if err == nil {
			_ = src.Close()
		}
		t.Errorf("a 9000x9000 track: %v, want ErrUnsupported", err)
	}
}

// An AVI file of Motion JPEG and uncompressed sound plays both: its
// frames decoded in Go, its sound as coded.
func TestAMotionJPEGAVIPlaysWithItsSound(t *testing.T) {
	var frames [][]byte
	var want []*image.RGBA
	for i := range 4 {
		f, w := jpegFrame(t, 40, 24, i)
		frames, want = append(frames, f), append(want, w)
	}
	tone := demuxtest.Tone()[:3200]
	sound := &demuxtest.Sound{Coding: lpcm.S16LE, Rate: demuxtest.ToneRate, Channels: 1, Samples: tone}
	data := demuxtest.AVI(demuxtest.Video{Codec: "MJPG", Width: 40, Height: 24, Frames: frames, Duration: 1, Timescale: 10}, demuxtest.AVIOptions{Sound: sound, Records: true})
	src := openSoundAt(t, writeSound(t, "clip.avi", data, nil))
	fs, ok := decoding(src).(FrameSource)
	if !ok {
		t.Fatal("the AVI's frames do not decode in Go")
	}
	a, ok := decoding(src).(Audible)
	if !ok {
		t.Fatal("the AVI is silent")
	}
	if info := src.Info(); info.Width != 40 || info.Height != 24 || info.Duration != 400*time.Millisecond {
		t.Errorf("info %+v", info)
	}
	dst := image.NewRGBA(image.Rect(0, 0, 40, 24))
	for i := range frames {
		pts, err := fs.ReadFrame(dst)
		if err != nil || pts != time.Duration(i)*100*time.Millisecond || !slices.Equal(dst.Pix, want[i].Pix) {
			t.Errorf("frame %d at %v: %v", i, pts, err)
		}
	}
	if pcm := readPCM(t, a, 0); len(pcm) != len(tone) {
		t.Errorf("%d samples of sound, want %d", len(pcm), len(tone))
	}
}

// An AVI file of Motion JPEG and MP3 sound plays both, the sound as its
// frames decode one after the other.
func TestAMotionJPEGAVIPlaysItsMP3Sound(t *testing.T) {
	f, err := demux.OpenFile(fixture(t, "tone.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	track := f.Tracks()[0]
	d, err := mp3.NewDecoder(track.SampleRate, track.Channels)
	if err != nil {
		t.Fatal(err)
	}
	var stream []byte
	var want []int16
	for {
		p, err := f.ReadPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		stream = append(stream, p.Data...)
		if want, err = d.Decode(want, p.Data); err != nil {
			t.Fatal(err)
		}
	}
	frame, _ := jpegFrame(t, 40, 24, 2)
	v := demuxtest.Video{Codec: "MJPG", Width: 40, Height: 24, Frames: [][]byte{frame, frame, frame, frame, frame}, Duration: 1, Timescale: 5}
	src := openSoundAt(t, writeSound(t, "clip.avi", demuxtest.AVI(v, demuxtest.AVIOptions{MP3: &demuxtest.MP3Sound{Data: stream, Rate: track.SampleRate, Channels: track.Channels}}), nil))
	a, ok := decoding(src).(Audible)
	if !ok {
		t.Fatalf("the AVI is silent: %v", src.Info().SoundError)
	}
	if got := readPCM(t, a, 0); !slices.Equal(got, want) {
		t.Errorf("%d samples of sound, not the %d its frames decode to", len(got), len(want))
	}
}
