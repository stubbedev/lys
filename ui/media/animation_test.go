package media

import (
	"image"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// animationOf is the animation of frames, played for ever.
func animationOf(t *testing.T, frames ...render.AnimFrame) *render.Animation {
	t.Helper()
	a, err := render.NewAnimation(frames, 0)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func tenFrameAnimation(t *testing.T) *render.Animation {
	t.Helper()
	var frames []render.AnimFrame
	for i := range 10 {
		rgba := image.NewRGBA(image.Rect(0, 0, 2, 2))
		rgba.Pix[0] = byte(i)
		frames = append(frames, render.AnimFrame{Image: render.NewStillImage(rgba), Delay: fakeStep})
	}
	return animationOf(t, frames...)
}

func TestALoopingAnimationShowsItsOwnFramesAndCopiesNone(t *testing.T) {
	a := tenFrameAnimation(t)
	play(t, NewAnimation(a), noAudio, func(h *harness) {
		h.s.SetLoop(true)
		h.s.Play()
		h.step(0)
		seen := map[render.ImageID]int{}
		last := h.s.FrameSeq()
		for range 25 {
			h.step(fakeStep)
			frame := h.s.Frame()
			if frame.RGBA == nil {
				t.Fatal("no frame")
			}
			i := int(frame.Pix[0])
			if frame.RGBA != a.Frames()[i].RGBA || frame.ID != a.Frames()[i].ID || h.s.Picture() != frame.ID || frame.Version != 0 {
				t.Fatalf("frame %d shows raster %p id %v version %d, want the animation's own %p id %v at version 0", i, frame.RGBA, frame.ID, frame.Version, a.Frames()[i].RGBA, a.Frames()[i].ID)
			}
			if seq := h.s.FrameSeq(); seq != last {
				seen[frame.ID]++
				last = seq
			}
		}
		if len(seen) != a.Len() {
			t.Errorf("played %d distinct frames over two loops, want all %d", len(seen), a.Len())
		}
		for id, n := range seen {
			if n < 2 {
				t.Errorf("frame %v showed %d times over two loops, want it shown again on the second", id, n)
			}
		}
	})
}

func TestABufferedSourceStillVersionsItsPooledFrames(t *testing.T) {
	play(t, Frames(seekableFake{&fakeSource{frames: 5, failAt: -1}}), noAudio, func(h *harness) {
		h.s.Play()
		h.step(0)
		first := h.s.Frame()
		h.step(fakeStep + time.Millisecond)
		if next := h.s.Frame(); next.Version == first.Version || next.Version != h.s.FrameSeq() {
			t.Errorf("a pooled frame moved from version %d to %d (seq %d), want the version to follow the frame", first.Version, next.Version, h.s.FrameSeq())
		}
	})
}
