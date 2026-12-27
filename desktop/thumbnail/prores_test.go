package thumbnail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/media/demux/demuxtest"
	"github.com/stubbedev/lys/lib/media/prores"
	"github.com/stubbedev/lys/lib/media/prores/prorestest"
	"github.com/stubbedev/lys/lib/mediatype"
)

// proresClip is a MOV of ten ProRes frames of 64x32 at 25 fps, the
// first black and the rest red, as a file of the test's.
func proresClip(t *testing.T) string {
	t.Helper()
	const w, h = 64, 32
	var frames [][]byte
	for i := range 10 {
		y, cb, cr := uint16(64), uint16(512), uint16(512)
		if i > 0 {
			y, cb, cr = 250, 409, 960
		}
		p := prorestest.Picture{
			Width: w, Height: h, Chroma: prores.Chroma422, Matrix: 1,
			Y: make([]uint16, w*h), Cb: make([]uint16, w/2*h), Cr: make([]uint16, w/2*h),
		}
		for j := range p.Y {
			p.Y[j] = y
		}
		for j := range p.Cb {
			p.Cb[j], p.Cr[j] = cb, cr
		}
		frame, _, err := prorestest.Encode(p, prorestest.Options{QScale: 1, SliceLog2: 2})
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, frame)
	}
	path := filepath.Join(t.TempDir(), "clip.mov")
	if err := os.WriteFile(path, demuxtest.MOV(demuxtest.Video{Codec: "apch", Width: w, Height: h, Frames: frames, Duration: 1, Timescale: 25}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A ProRes video, which no GPU decodes, is thumbnailed by its frame a
// tenth into it, decoded on the CPU, and never asks the GPU for one.
func TestAProResVideoIsThumbnailedOnTheCPU(t *testing.T) {
	th := New(configIn(t.TempDir()))
	gpu := failingFrames(errors.New("the GPU is not for ProRes"))
	th.core.frames = gpu
	img, err := th.Image(context.Background(), proresClip(t), mediatype.QuickTime, NormalPx)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 32 {
		t.Fatalf("the clip's thumbnail is %v, want its 64x32 frame", b)
	}
	if r, g, b, _ := img.At(32, 16).RGBA(); r>>8 < 200 || g>>8 > 60 || b>>8 > 60 {
		t.Errorf("the clip's thumbnail is %d,%d,%d at its centre, want the red of its second frame", r>>8, g>>8, b>>8)
	}
	if n := gpu.reads.Load(); n != 0 {
		t.Errorf("the GPU was asked for %d keyframes", n)
	}
	if live := th.core.budget.Held(); live != 0 {
		t.Errorf("the frame's decode holds %d bytes of the budget after it", live)
	}
}
