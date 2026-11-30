package harness

import (
	"errors"
	"image"
	"testing"

	cwsc "github.com/stubbedev/lys/wm/internal/protocol/client/wlrscreencopy"
)

const carrySlideFrames = 12

var carryChange = image.Rect(300, 300, 500, 460)

func changedQuadrants(pix []byte, stride int, size image.Point, frame int) {
	quadrants(pix, stride, size, frame)
	for y := carryChange.Min.Y; y < carryChange.Max.Y; y++ {
		for x := carryChange.Min.X; x < carryChange.Max.X; x++ {
			i := y*stride + x*4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = 0x10, 0xd0, 0x40, 0xff
		}
	}
}

func (s *costScene) wholeRepaint(t *testing.T, mgr *cwsc.ZwlrScreencopyManagerV1) ([]byte, int) {
	t.Helper()
	f := &copyFrame{}
	frame, err := mgr.CaptureOutput(f, 1, s.c.Outputs[0])
	if err != nil {
		t.Fatal(err)
	}
	s.c.DispatchUntil("the buffer description", func() bool { return f.bufferDone })
	wl, pix := s.c.Target(f.size)
	if err := errors.Join(frame.Copy(wl), s.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	s.c.DispatchUntil("the capture", func() bool { return f.ready || f.failed })
	if err := errors.Join(frame.Destroy(), wl.Destroy()); err != nil {
		t.Fatal(err)
	}
	if f.failed {
		t.Fatal("the capture failed")
	}
	return pix, int(f.stride)
}

func (s *costScene) shownIsWholeRepaint(t *testing.T, mgr *cwsc.ZwlrScreencopyManagerV1, what string) {
	t.Helper()
	want, stride := s.wholeRepaint(t, mgr)
	got := s.h.Snapshot(0)
	bad, first := 0, image.Point{-1, -1}
	for y := range got.H {
		for x := range got.W {
			i, j := y*got.Stride+x*4, y*stride+x*4
			if got.Pix[i] != want[j] || got.Pix[i+1] != want[j+1] || got.Pix[i+2] != want[j+2] {
				if bad == 0 {
					first = image.Pt(x, y)
				}
				bad++
			}
		}
	}
	if bad > 0 {
		t.Errorf("%s: %d pixels differ from the frame repainted whole, the first at %v", what, bad, first)
	}
}

func carriedFrames(r costRun) int {
	n := 0
	for _, f := range r.frames {
		if f.Cost.CarriedPx > 0 {
			n++
		}
	}
	return n
}

// A workspace switch's frames copy what slid from the frame before and
// repaint the rest, and each shows what the frame repainted whole shows,
// on the soft renderer and on Vulkan: when the sliding window commits new
// content mid-slide too, its change is repainted, not carried.
func TestACarriedSlideShowsWhatAWholeRepaintShows(t *testing.T) {
	onEachCostRenderer(t, false, func(t *testing.T, start gpuStarter) {
		s := newCostScene(t, start)
		mgr, err := cwsc.NewZwlrScreencopyManagerV1(s.c.Display, 3)
		if err != nil {
			t.Fatal(err)
		}
		s.c.Bind(mgr)
		slide := func(name, to string, change func()) costRun {
			return s.measure(t, name, func() {
				s.h.dispatch("workspace " + to)
				for i := range carrySlideFrames {
					if i == carrySlideFrames/2 && change != nil {
						change()
					}
					s.frames(1)
					s.shownIsWholeRepaint(t, mgr, name)
				}
			})
		}
		there := slide("workspace there", "2", nil)
		back := slide("workspace back with a commit", "1", func() {
			w := s.wall
			if err := errors.Join(w.Surface.Attach(s.c.Buffer(w.Logical, 1, changedQuadrants), 0, 0), w.Surface.Damage(int32(carryChange.Min.X), int32(carryChange.Min.Y), int32(carryChange.Dx()), int32(carryChange.Dy())), w.Surface.Commit(), s.c.Display.Flush()); err != nil {
				t.Fatal(err)
			}
		})
		for _, r := range []costRun{there, back} {
			if carriedFrames(r) == 0 {
				t.Errorf("%s carried nothing over %d frames", r.name, len(r.frames))
			}
		}
		shown := s.h.Snapshot(0)
		at := carryChange.Min.Add(image.Pt(10, 10)).Add(s.h.titledRect(costWallTitle).Min)
		if i := at.Y*shown.Stride + at.X*4; shown.Pix[i] != 0x10 || shown.Pix[i+1] != 0xd0 || shown.Pix[i+2] != 0x40 {
			t.Errorf("the commit made mid-slide shows %v at %v", shown.Pix[i:i+4], at)
		}
	})
}
