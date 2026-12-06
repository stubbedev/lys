package harness

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type overviewWork struct {
	counts      render.Counts
	thumbs      uint64
	blurRedraws uint64
}

func overviewWorkOf(b *headless.Backend, comp *compositor.Compositor) overviewWork {
	return overviewWork{counts: b.Renderer().Counts(), thumbs: comp.OverviewThumbRedraws(), blurRedraws: comp.BlurRedraws()}
}

func TestTheOverviewPreparesItsOffscreenWorkBeforeItsFirstAnimatedFrame(t *testing.T) {
	t.Parallel()
	action, err := wm.ParseAction("overview show")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("bind", func(t *testing.T) {
		preparesTheOverview(t, func(_ *headless.Backend, comp *compositor.Compositor) error { return comp.Dispatch(action) }, nil)
	})
	t.Run("swipe", func(t *testing.T) {
		preparesTheOverview(t, func(b *headless.Backend, _ *compositor.Compositor) error {
			p := b.Pointer()
			return errors.Join(p.GestureBegin(backend.Swipe, 3), p.Swipe(0, -40))
		}, func(b *headless.Backend) error {
			p := b.Pointer()
			return errors.Join(p.Swipe(0, -300), p.GestureEnd(backend.Swipe, false))
		})
	})
}

func preparesTheOverview(t *testing.T, open func(*headless.Backend, *compositor.Compositor) error, release func(*headless.Backend) error) {
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		h := start(t, func(cfg *compositor.Config) { cfg.Animations = springTable(t) }, overviewMode)
		c := testclient.Connect(t, h.Socket())
		all := cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorBottom | cwlr.ZwlrLayerSurfaceV1AnchorLeft | cwlr.ZwlrLayerSurfaceV1AnchorRight
		wallpaper := c.Layer(testclient.LayerSpec{Layer: cwlr.ZwlrLayerShellV1LayerBackground, Anchor: all, ExclusiveZone: -1}, testclient.Fill(0, 0, 0xff))
		c.DispatchUntil("the wallpaper to map", wallpaper.Mapped)
		wallpaper.Stop()
		w := c.Window("window", testclient.Fill(0, 0xff, 0))
		c.DispatchUntil("the window to map", w.Mapped)
		w.Stop()
		h.Rendered(0)
		h.Hold()
		h.doHeld(func(b *headless.Backend, comp *compositor.Compositor, leap func(time.Duration)) error {
			before := overviewWorkOf(b, comp)
			if err := open(b, comp); err != nil {
				return err
			}
			prepared := overviewWorkOf(b, comp)
			if got := prepared.thumbs - before.thumbs; got != 1 {
				t.Errorf("the bind drew %d thumbnails, want the active workspace's", got)
			}
			if prepared.blurRedraws == before.blurRedraws {
				t.Error("the bind left the backdrop's blur to the first frame")
			}
			o := b.Outputs()[0]
			frames := uint64(0)
			for comp.OverviewProgress(comp.Now()) < 1 {
				leap(4 * time.Millisecond)
				if err := comp.Frame(o); err != nil {
					return err
				}
				frames++
				if frames == 1 && release != nil {
					if err := release(b); err != nil {
						return err
					}
				}
				if frames > 500 {
					t.Fatal("the overview never settled")
				}
			}
			if frames < 2 {
				t.Fatalf("the overview opened in %d frames, want an animation", frames)
			}
			animated := overviewWorkOf(b, comp)
			if got := animated.thumbs - prepared.thumbs; got != 0 {
				t.Errorf("the animated frames drew %d thumbnails", got)
			}
			if got := animated.blurRedraws - prepared.blurRedraws; got != 0 {
				t.Errorf("the animated frames redrew the backdrop's blur %d times", got)
			}
			if got := animated.counts.Targets - prepared.counts.Targets; got != 0 {
				t.Errorf("the animated frames made %d targets", got)
			}
			if got := animated.counts.Filters - prepared.counts.Filters; got != 0 {
				t.Errorf("the animated frames ran %d filter passes", got)
			}
			if got := animated.counts.Passes - prepared.counts.Passes; got > frames {
				t.Errorf("%d animated frames ran %d render passes, want one each", frames, got)
			}
			return nil
		})
	})
}
