package imagedecode

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"

	"github.com/kettek/apng"

	"github.com/stubbedev/lys/lib/render"
)

// gifOf is a w x h GIF of frames frames, each a different color.
func gifOf(t *testing.T, w, h, frames int) []byte {
	t.Helper()
	pal := color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}, color.RGBA{0, 0, 255, 255}}
	g := &gif.GIF{}
	for i := range frames {
		p := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		for k := range p.Pix {
			p.Pix[k] = uint8((i + k) % len(pal))
		}
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, 10)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// apngOf is a w x h APNG of frames frames.
func apngOf(t *testing.T, w, h, frames int) []byte {
	t.Helper()
	a := apng.APNG{}
	for i := range frames {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for k := range img.Pix {
			img.Pix[k] = uint8(i*40 + k)
		}
		a.Frames = append(a.Frames, apng.Frame{Image: img, DelayNumerator: 1, DelayDenominator: 10})
	}
	var buf bytes.Buffer
	if err := apng.Encode(&buf, a); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// An animated GIF or APNG is sized before it decodes, covering what it
// holds beside its file while it plays, whether it holds every frame or
// composites them as they show, without overstating it by more than
// what decoding a frame and restoring one take.
func TestAnimationBytesCoversPlayingIt(t *testing.T) {
	const slack = 128 << 10
	for _, c := range []struct {
		name         string
		data         []byte
		w, h, frames int
		keeps        bool
	}{
		{"long gif", gifOf(t, 501, 403, 12), 501, 403, 12, false},
		{"long apng", apngOf(t, 501, 403, 12), 501, 403, 12, false},
		{"short gif", gifOf(t, 501, 403, 3), 501, 403, 3, true},
		{"short apng", apngOf(t, 501, 403, 3), 501, 403, 3, true},
	} {
		est, animated, err := AnimationBytes(bytes.NewReader(c.data))
		if err != nil || !animated {
			t.Fatalf("%s: AnimationBytes = %d, %v, %v; want an animation", c.name, est, animated, err)
		}
		held := playingBytes(t, c.data, c.frames, c.keeps)
		canvas := int64(4 * c.w * c.h)
		if est < held-slack || est > held+3*canvas {
			t.Errorf("%s: estimated %d bytes, playing it holds %d, of %d a canvas", c.name, est, held, canvas)
		}
	}
}

// playingBytes is the heap data's animation holds beside data once it
// has played through.
//
//go:noinline
func playingBytes(t *testing.T, data []byte, frames int, keeps bool) int64 {
	t.Helper()
	live := func() int64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := live()
	img, err := render.DecodeImage(data)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := img.(*render.Animation)
	if !ok || a.Len() != frames || (a.Frames() != nil) != keeps {
		t.Fatalf("decodes as %T, want an animation of %d frames held %v", img, frames, keeps)
	}
	p := a.Player()
	for i := range frames {
		if _, err := p.Frame(i); err != nil {
			t.Fatal(err)
		}
	}
	held := live() - before
	runtime.KeepAlive(p)
	runtime.KeepAlive(data)
	return held
}

// A still picture, a GIF or APNG of one frame, a file of another format
// and a GIF cut short are no animation, and decode as still pictures.
func TestAnimationBytesFindsNoAnimationInAStill(t *testing.T) {
	var still, jpg bytes.Buffer
	if err := png.Encode(&still, sample()); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpg, sample(), nil); err != nil {
		t.Fatal(err)
	}
	animated := gifOf(t, 8, 8, 3)
	for name, data := range map[string][]byte{
		"still.png":  still.Bytes(),
		"still.jpg":  jpg.Bytes(),
		"still.gif":  gifOf(t, 8, 8, 1),
		"single.png": apngOf(t, 8, 8, 1),
		"cut.gif":    animated[:len(animated)-1],
		"empty":      nil,
		"garbage":    []byte("GIF89a and then nothing a GIF holds"),
	} {
		n, ok, err := AnimationBytes(bytes.NewReader(data))
		if err != nil || ok || n != 0 {
			t.Errorf("%s: AnimationBytes = %d, %v, %v; want no animation", name, n, ok, err)
		}
	}
}
