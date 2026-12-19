package preview

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/dv/dvtest"
)

func dvMOV(t *testing.T, entry string, width, lines int, ratio image.YCbCrSubsampleRatio) []byte {
	t.Helper()
	p := image.NewYCbCr(image.Rect(0, 0, width, lines), ratio)
	for i := range p.Y {
		p.Y[i] = uint8(16 + i%width*200/width)
	}
	for i := range p.Cb {
		p.Cb[i], p.Cr[i] = 128, 128
	}
	frame, err := dvtest.Encode(p, dvtest.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return demuxtest.MOV(demuxtest.Video{Codec: entry, Width: width, Height: lines, Frames: [][]byte{frame, frame}, Duration: 1, Timescale: 25})
}

func TestQuickTimeDVPlays(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	for _, c := range []struct {
		entry        string
		width, lines int
		ratio        image.YCbCrSubsampleRatio
	}{
		{"dvc ", 720, 480, image.YCbCrSubsampleRatio411},
		{"dvcp", 720, 576, image.YCbCrSubsampleRatio420},
		{"dv5p", 720, 576, image.YCbCrSubsampleRatio422},
		{"dvh6", 1280, 1080, image.YCbCrSubsampleRatio422},
		{"dvhp", 960, 720, image.YCbCrSubsampleRatio422},
	} {
		showIn(t, h, v, "dv.mov", dvMOV(t, c.entry, c.width, c.lines, c.ratio))
		if v.Renderer() != Video || v.Stream() == nil || v.Stream().DecodesOnGPU() {
			t.Errorf("%s shows as %v with stream %v", c.entry, v.Renderer(), v.Stream())
		}
		v.Close()
	}
}
