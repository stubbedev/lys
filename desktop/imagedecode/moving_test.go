package imagedecode

import (
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/exif"
)

func TestAPictureThatMovesDecodesEachOfItsFramesAsItIsDrawn(t *testing.T) {
	colours := []color.Color{opaqueRed, color.NRGBA{G: 0xff, A: 0xff}, color.NRGBA{B: 0xff, A: 0xff}}
	e := read(t, imagedecodetest.GIF(80, 40, 2, 50*time.Millisecond, colours...))
	if got := e.MovingBytes(); got < 80*40*4 {
		t.Errorf("it holds %d bytes as it plays, want at least a frame's", got)
	}
	m, err := e.Moving()
	if err != nil {
		t.Fatal(err)
	}
	if m.Len() != 3 || m.Loops() != 2 || m.Hold(1) != 50*time.Millisecond {
		t.Errorf("%d frames play %d times for %v each", m.Len(), m.Loops(), m.Hold(1))
	}
	var mem memory.Shared
	for _, i := range []int{0, 1, 2, 0, 2} {
		d, img, err := m.Decode(&mem, i, exif.RightTop, image.Pt(20, 40))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.NRGBAAt(10, 20); img.Rect.Size() != image.Pt(20, 40) || got != colours[i] {
			t.Errorf("frame %d is %v large and %v", i, img.Rect.Size(), got)
		}
		if err := d.Free(); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := m.Decode(&mem, 0, exif.TopLeft, image.Pt(81, 40)); err == nil {
		t.Error("a frame is scaled larger than the picture")
	}
	if err := mem.Close(); err != nil {
		t.Error(err)
	}
}

func TestAStillPictureDoesNotMove(t *testing.T) {
	for name, data := range map[string][]byte{
		"a PNG":              imagedecodetest.PNG(halves(8, 8, opaqueRed, opaqueRed)),
		"a GIF of one frame": imagedecodetest.GIF(8, 8, 0, 0, opaqueRed),
	} {
		e := read(t, data)
		if got := e.MovingBytes(); got != 0 {
			t.Errorf("%s holds %d bytes as it plays", name, got)
		}
		if _, err := e.Moving(); !errors.Is(err, errStill) {
			t.Errorf("%s moves: %v", name, err)
		}
	}
}
