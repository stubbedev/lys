package compositor

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

type offThreadRenderer struct {
	render.Renderer
	offThread  int
	incomplete uint64
	skipped    uint64
	skipping   bool
}

func (r *offThreadRenderer) Counts() render.Counts {
	if r.skipping {
		r.incomplete++
		r.skipped++
	}
	counts := r.Renderer.Counts()
	counts.Incomplete, counts.Skipped = r.incomplete, r.skipped
	return counts
}

func (r *offThreadRenderer) BuildOffThread() error {
	r.offThread++
	return nil
}

func TestAFrameWithAnIncompletePassIsRedrawnWhole(t *testing.T) {
	size := image.Pt(320, 240)
	ot := &offThreadRenderer{Renderer: soft.New()}
	var b *headless.Backend
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b = headless.NewWith(l, ot, testenv.Report(t))
		if _, err := b.AddOutput(backend.Mode{Size: size, RefreshMHz: 60000}); err != nil {
			t.Fatal(err)
		}
		return b
	}, func(*Config) {})
	o := b.Outputs()[0]
	r.on(func() {
		if ot.offThread != 0 {
			t.Errorf("a compositor nobody raised asked its renderer to build off the thread %d times", ot.offThread)
		}
		if err := r.comp.BuildOffThread(); err != nil {
			t.Fatal(err)
		}
		if ot.offThread != 1 {
			t.Errorf("BuildOffThread asked the renderer %d times, want once", ot.offThread)
		}
	})
	r.until("the first frames to settle", func() bool { return o.Frames() > 0 && !o.FrameOwed() })
	frameAsked := func(incomplete bool) uint64 {
		t.Helper()
		var frames uint64
		r.on(func() {
			frames = o.Frames()
			if incomplete {
				ot.incomplete++
			}
			if err := o.ScheduleFrame(); err != nil {
				t.Fatal(err)
			}
		})
		r.until("the frames to settle", func() bool { return !o.FrameOwed() })
		var n uint64
		r.on(func() { n = o.Frames() - frames })
		return n
	}
	unchanged := frameAsked(false)
	if redrawn := frameAsked(true); redrawn != unchanged+1 {
		t.Errorf("a frame with an incomplete pass was followed by %d frames, one with none by %d: want one redraw more", redrawn, unchanged)
	}
	if d := o.LastDamage(); len(d) != 1 || d[0] != (image.Rectangle{Max: size}) {
		t.Errorf("the redraw repainted %v, want the whole output", d)
	}
	if again := frameAsked(false); again != unchanged {
		t.Errorf("once no pass was incomplete a frame was followed by %d frames, want %d", again, unchanged)
	}
}

func TestAFrameWhoseCoveringDrawIsSkippedIsNeverPresented(t *testing.T) {
	size := image.Pt(320, 240)
	ot := &offThreadRenderer{Renderer: soft.New()}
	var b *headless.Backend
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b = headless.NewWith(l, ot, testenv.Report(t))
		if _, err := b.AddOutput(backend.Mode{Size: size, RefreshMHz: 60000}); err != nil {
			t.Fatal(err)
		}
		return b
	}, func(*Config) {})
	o := b.Outputs()[0]
	r.until("the first frames to settle", func() bool { return o.Frames() > 0 && !o.FrameOwed() })
	var presents, frames uint64
	r.on(func() {
		presents, frames, ot.skipping = o.Presents(), o.Frames(), true
		if err := o.ScheduleFrame(); err != nil {
			t.Fatal(err)
		}
	})
	r.until("frames whose covering draws are skipped to run", func() bool { return o.Frames() >= frames+3 })
	r.on(func() {
		if n := o.Presents() - presents; n != 0 {
			t.Errorf("%d frames whose covering draws were skipped were presented, want none", n)
		}
		ot.skipping = false
	})
	r.until("a complete frame to be presented", func() bool { return o.Presents() > presents && !o.FrameOwed() })
	if d := o.LastDamage(); len(d) != 1 || d[0] != (image.Rectangle{Max: size}) {
		t.Errorf("the first complete frame repainted %v, want the whole output", d)
	}
}

func TestInvalidatedBlurCachesAreRedrawnWhole(t *testing.T) {
	area, spec := image.Rect(0, 0, 8, 8), chainSpec{offset: 1, passes: 1}
	fresh := func() *blurCache {
		return &blurCache{area: area, spec: spec, chain: []render.TextureTarget{nil}}
	}
	bc := blurCaches{bySurface: map[*surface.Surface]*blurCache{{}: fresh()}, xray: fresh(), mica: fresh()}
	caches := []*blurCache{bc.xray, bc.mica}
	for _, b := range bc.bySurface {
		caches = append(caches, b)
	}
	for _, b := range caches {
		if (&pendingBlur{cache: b, spec: spec, area: area}).stale(nil, colorOut{}) {
			t.Fatal("an unchanged blur is stale before invalidate")
		}
	}
	bc.invalidate()
	for _, b := range caches {
		if !(&pendingBlur{cache: b, spec: spec, area: area}).stale(nil, colorOut{}) {
			t.Error("an invalidated blur is not stale")
		}
	}
}
