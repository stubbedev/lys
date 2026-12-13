package imagedecode

import (
	"bytes"
	"image"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// A HEIF image sequence is an animation: sized before it decodes,
// covering what decoding every frame allocates, and decoded to a
// render.Animation of its frames, in order, with their delays, played
// for ever as a sequence without an edit list is.
func TestAHEIFSequenceIsAnAnimation(t *testing.T) {
	const w, h = 64, 48
	data := imagedecodetest.HEIFSequence(t, w, h, 1000,
		imagedecodetest.HEIFFrame{Luma: 40, Ticks: 100},
		imagedecodetest.HEIFFrame{Luma: 200, Ticks: 300},
		imagedecodetest.HEIFFrame{Luma: 120, Ticks: 0},
	)
	est, animated, err := AnimationBytes(bytes.NewReader(data))
	if err != nil || !animated {
		t.Fatalf("AnimationBytes = %d, %v, %v; want an animation", est, animated, err)
	}
	var img image.Image
	got := allocated(t, func() error {
		var err error
		img, err = DecodeAnimation(data)
		return err
	})
	a, ok := img.(*render.Animation)
	if !ok || len(a.Frames) != 3 || a.Loops != 0 {
		t.Fatalf("the sequence decodes as %T %+v, want an animation of 3 frames played for ever", img, img)
	}
	var lumas []uint8
	for i, want := range []time.Duration{100 * time.Millisecond, 300 * time.Millisecond, animationMinDelay} {
		f := a.Frames[i]
		if f.Delay != want || f.Image.Bounds() != image.Rect(0, 0, w, h) {
			t.Errorf("frame %d shows %v for %v, want %v for %v", i, f.Image.Bounds(), f.Delay, image.Rect(0, 0, w, h), want)
		}
		lumas = append(lumas, rgba(f.Image, w/2, h/2).G)
	}
	if lumas[0] >= lumas[2] || lumas[2] >= lumas[1] {
		t.Errorf("the frames' centres are %v, want them dark, light and between, in order", lumas)
	}
	if est < got || est > 3*got {
		t.Errorf("estimated %d bytes, decoding every frame allocated %d", est, got)
	}
}

// A HEIF still, a sequence of one frame and a HEIF file whose movie
// holds no HEVC picture track are no animation; a still decodes as the
// picture it is.
func TestAHEIFStillOrOneFrameIsNoAnimation(t *testing.T) {
	still, err := os.ReadFile(fixture(t, "halves.heic"))
	if err != nil {
		t.Fatal(err)
	}
	one := imagedecodetest.HEIFSequence(t, 16, 16, 1000, imagedecodetest.HEIFFrame{Luma: 90, Ticks: 50})
	noTrack := append([]byte("\x00\x00\x00\x14ftypmsf1\x00\x00\x00\x00msf1"), "\x00\x00\x00\x08moov"...)
	for name, data := range map[string][]byte{"halves.heic": still, "one frame": one, "no track": noTrack} {
		n, ok, err := AnimationBytes(bytes.NewReader(data))
		if err != nil || ok || n != 0 {
			t.Errorf("%s: AnimationBytes = %d, %v, %v; want no animation", name, n, ok, err)
		}
	}
	img, err := DecodeAnimation(still)
	if _, isAnimation := img.(*render.Animation); err != nil || isAnimation || img.Bounds() != image.Rect(0, 0, 64, 48) {
		t.Errorf("halves.heic decodes as %T %v, %v; want its 64x48 still", img, img.Bounds(), err)
	}
}
