package app

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/widget"
)

func incompleteHarness(root widget.Widget, wake func(time.Duration)) (h *paintHarness, incomplete *bool) {
	h, incomplete = newPaintHarness(root, 120, 60), new(bool)
	w := h.wnd
	w.renderer = &gpuRenderer{
		dmabufs: buffer.NewDmabufs(time.Now),
		name:    "test", rec: render.NewRecorder(1, 1, render.DeviceScale{Num: 1, Denom: 1}), wake: wake,
		render: func(*render.List, *gpu.Target, []gpu.Carry, bool) (gpuFrame, error) {
			return gpuFrame{incomplete: *incomplete, syncFile: -1}, nil
		},
	}
	w.newBuffer = func(buffer.Extent) (*buffer.Buffer, error) {
		b := &buffer.Buffer{Width: 120, Height: 60, Scale: 1, Stale: buffer.RegionOf(render.Rect{W: 120, H: 60}), Target: &gpu.Target{}}
		h.bufs = append(h.bufs, b)
		return b, nil
	}
	w.pool = buffer.New(w.allocator(), 3)
	return h, incomplete
}

func TestAWindowsFirstGPUFrameWaitsForItsImages(t *testing.T) {
	var wakes []time.Duration
	h, incomplete := incompleteHarness(widget.NewSpacer(40, 20), func(d time.Duration) { wakes = append(wakes, d) })
	w := h.wnd
	*incomplete = true
	for range 2 {
		h.frame()
	}
	if h.surf.commits != 0 {
		t.Fatalf("a first frame without its images made %d commits, want none", h.surf.commits)
	}
	if w.damage.Empty() || !w.dirty {
		t.Fatal("the held first frame is not owed")
	}
	if want := []time.Duration{refusedRetry, refusedRetry}; !slices.Equal(wakes, want) {
		t.Errorf("wakes %v, want %v", wakes, want)
	}
	*incomplete = false
	h.frame()
	if h.surf.commits != 1 || !w.damage.Empty() {
		t.Errorf("once the images were there: %d commits, damage owed %v; want the first frame out", h.surf.commits, !w.damage.Empty())
	}
}

func TestAFrameHeldLongEnoughCopiesItsImagesItself(t *testing.T) {
	leaf := widget.NewSpacer(40, 20)
	h, incomplete := incompleteHarness(leaf, func(time.Duration) {})
	copied := 0
	h.wnd.renderer.whole = func() { copied++; *incomplete = false }
	for shown := range 2 {
		*incomplete = true
		for range maxHeld {
			h.frame()
		}
		if h.surf.commits != shown || copied != shown {
			t.Fatalf("%d frames held: %d commits and %d frames that copied, want %d of each", maxHeld, h.surf.commits, copied, shown)
		}
		h.frame()
		if h.surf.commits != shown+1 || copied != shown+1 {
			t.Fatalf("the frame after: %d commits and %d frames that copied, want %d of each", h.surf.commits, copied, shown+1)
		}
		leaf.InvalidateRect(render.Rect{W: 4, H: 4})
	}
}

func TestAWindowKeepsTheFrameItShowsOverAnIncompleteOne(t *testing.T) {
	for _, tc := range []struct {
		name string
		owe  func(h *paintHarness, label *widget.Spacer)
	}{
		{"a part repainted", func(_ *paintHarness, label *widget.Spacer) {
			label.InvalidateRect(render.Rect{X: 4, Y: 4, W: 10, H: 10})
		}},
		{"buffers made anew", func(h *paintHarness, _ *widget.Spacer) {
			for _, b := range h.bufs {
				b.Target = nil
			}
			h.wnd.reallocate()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var wakes []time.Duration
			label := widget.NewSpacer(40, 20)
			h, incomplete := incompleteHarness(label, func(d time.Duration) { wakes = append(wakes, d) })
			w := h.wnd
			h.frame()
			if h.surf.commits != 1 || !w.damage.Empty() {
				t.Fatalf("%d commits, damage owed %v after a complete frame", h.surf.commits, !w.damage.Empty())
			}

			*incomplete = true
			tc.owe(h, label)
			for range 3 {
				h.frame()
			}
			if h.surf.commits != 1 {
				t.Errorf("incomplete frames made %d commits over the frame shown, want none", h.surf.commits-1)
			}
			if w.damage.Empty() || !w.dirty {
				t.Fatal("the held frame's damage was not kept")
			}
			if want := []time.Duration{refusedRetry, refusedRetry, refusedRetry}; !slices.Equal(wakes, want) {
				t.Errorf("wakes %v, want %v: no frame callback will come", wakes, want)
			}

			*incomplete = false
			h.frame()
			if h.surf.commits != 2 || w.paintedPixels == 0 || !w.damage.Empty() {
				t.Errorf("once the image was there: %d commits, %d px painted, damage owed %v; want the owed frame out", h.surf.commits, w.paintedPixels, !w.damage.Empty())
			}
		})
	}
}

type stillLeaf struct {
	widget.Base
	still render.StillImage
}

func (s *stillLeaf) Measure(widget.Axis, int) widget.Sizes { return widget.FixedSizes(40) }

func (s *stillLeaf) Paint(cv *render.Canvas) { cv.DrawImageDevice(s.still, 0, 0) }

func (s *stillLeaf) HitTest(p widget.Point) widget.Widget { return s.HitLeaf(s, p) }

func TestAWindowRepaintedAfterAnIdleSpellNeverLosesItsLargeImage(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	big := image.NewRGBA(image.Rect(0, 0, 1600, 1400))
	draw.Draw(big, big.Rect, image.NewUniform(red), image.Point{}, draw.Src)
	leaf := &stillLeaf{still: render.NewStillImage(big)}
	h := newDragRigOf(t, leaf, 120, 60)
	w := h.wnd
	w.renderer = deviceRenderer(h.dev)
	awaitPipelines(t, h.dev)
	draw := func() {
		t.Helper()
		shown, commits := w.pool.Front(), h.surf.commits
		if !w.draw() {
			t.Fatal(w.drawErr)
		}
		if shown != nil && h.surf.commits != commits {
			shown.Release()
		}
		if err := h.dev.Finish(); err != nil {
			t.Fatal(err)
		}
	}
	settled := func() bool { draw(); return w.damage.Empty() }
	waittest.UntilSlow(t, settled, "the image to be on screen")
	if h.surf.commits != 1 {
		t.Errorf("%d commits until the image was on screen, want the one that shows it", h.surf.commits)
	}
	first, err := w.pool.Front().Target.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	if got := first.RGBAAt(100, 50); got != red {
		t.Errorf("the first frame shows %v, want its image's %v", got, red)
	}

	for range 2 {
		if err := h.dev.Trim(); err != nil {
			t.Fatal(err)
		}
	}
	commits := h.surf.commits
	part := render.Rect{X: 20, Y: 10, W: 30, H: 20}
	leaf.InvalidateRect(part)
	waittest.UntilSlow(t, func() bool {
		done := settled()
		img, err := w.pool.Front().Target.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []image.Point{{X: part.X + part.W/2, Y: part.Y + part.H/2}, {X: 100, Y: 50}} {
			if got := img.RGBAAt(p.X, p.Y); got != red {
				t.Fatalf("after %d commits the window shows %v at %v, want its image's %v", h.surf.commits-commits, got, p, red)
			}
		}
		return done
	}, "the repaint to go out")
	if n := h.surf.commits - commits; n != 1 {
		t.Errorf("the repaint made %d commits, want 1", n)
	}
}

type countingLeaf struct {
	widget.Base
	paints int
}

func (c *countingLeaf) Measure(widget.Axis, int) widget.Sizes { return widget.FixedSizes(40) }

func (c *countingLeaf) Paint(cv *render.Canvas) {
	c.paints++
	cv.FillRect(c.Bounds(), render.RGB(200, 40, 40))
}

func (c *countingLeaf) HitTest(p widget.Point) widget.Widget { return c.HitLeaf(c, p) }

func TestARevealerLayerRecordedInAnIncompleteGPUFrameIsRecordedAgain(t *testing.T) {
	base := time.Unix(1750000000, 0)
	leaf := &countingLeaf{}
	rev := widget.NewRevealer(leaf)
	rev.SetTransition(widget.RevealZoom)
	h := newPaintHarness(rev, 120, 60)
	h.pinClock(func() time.Time { return base })
	w := h.wnd
	incomplete := false
	w.renderer = &gpuRenderer{
		dmabufs: buffer.NewDmabufs(time.Now),
		name:    "test", rec: render.NewRecorder(1, 1, render.DeviceScale{Num: 1, Denom: 1}), wake: func(time.Duration) {},
		render: func(l *render.List, _ *gpu.Target, _ []gpu.Carry, _ bool) (gpuFrame, error) {
			l.Raster(render.NewScaled(make([]byte, render.Stride(120)*60), render.Stride(120), 120, 60, render.DeviceScale{Num: scale.Denom, Denom: scale.Denom}))
			return gpuFrame{incomplete: incomplete, syncFile: -1}, nil
		},
	}
	w.newBuffer = func(buffer.Extent) (*buffer.Buffer, error) {
		b := &buffer.Buffer{Width: 120, Height: 60, Scale: 1, Stale: buffer.RegionOf(render.Rect{W: 120, H: 60}), Target: &gpu.Target{}}
		h.bufs = append(h.bufs, b)
		return b, nil
	}
	w.pool = buffer.New(w.allocator(), 3)
	h.frame()
	rev.SetRevealed(true)
	w.anim.Tick(base.Add(100 * time.Millisecond))
	h.frame()
	rev.Invalidate()
	h.frame()
	if leaf.paints != 1 {
		t.Fatalf("a zoom held still painted its child %d times over two frames, want once", leaf.paints)
	}

	incomplete = true
	leaf.Invalidate()
	h.frame()
	incomplete = false
	rev.Invalidate()
	h.frame()
	if leaf.paints != 3 {
		t.Errorf("the child painted %d times in all, want its layer recorded again after the incomplete frame", leaf.paints)
	}
}
