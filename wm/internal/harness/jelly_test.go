package harness

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func TestAMorphingWindowReusesItsTargetUntilItOutgrowsTheRoom(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		d := time.Second
		off, on := false, true
		morph := anim.Style{Kind: anim.Morph}
		table, errs := anim.Resolve(true, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.WindowsMove: {Enabled: &on, Shape: anim.Linear, Duration: &d, Style: &morph}})
		if len(errs) != 0 {
			t.Fatal(errs)
		}
		h := start(t, func(cfg *compositor.Config) {
			cfg.Animations = table
			cfg.Decor = compositor.PlainDecor()
			cfg.Decor.BorderWidth = 0
		}, tall)
		c := testclient.Connect(t, h.Socket())
		l := c.Window("left", testclient.Fill(0x60, 0x60, 0x60))
		c.DispatchUntil("left to map", l.Mapped)
		r := c.Window("right", testclient.Fill(0xff, 0xff, 0xff))
		c.DispatchUntil("right to map", r.Mapped)
		c.Sync()
		h.Eventually("the layout landed", landed)
		h.Hold()
		play := func(action string) (redraws, targets uint64) {
			h.dispatch(action)
			h.doHeld(func(b *headless.Backend, comp *compositor.Compositor, leap func(time.Duration)) error {
				o := b.Outputs()[0]
				frame := func() error {
					leap(d / 30)
					return comp.Frame(o)
				}
				if err := frame(); err != nil {
					return err
				}
				b.Renderer().TrimTargets()
				firstRedraws, firstTargets := comp.JellyRedraws(), b.Renderer().Counts().Targets
				for range 28 {
					if err := frame(); err != nil {
						return err
					}
				}
				redraws, targets = comp.JellyRedraws()-firstRedraws, b.Renderer().Counts().Targets-firstTargets
				leap(d)
				return comp.Frame(o)
			})
			if redraws < 20 {
				t.Fatalf("%s: the morph redrew its window %d times in 28 frames, want one a frame", action, redraws)
			}
			return redraws, targets
		}
		if _, got := play("maximize on"); got != 0 {
			t.Errorf("a morph shrinking within its target's room made %d targets after its first frame", got)
		}
		if _, got := play("resizeactive 50 0"); got != 1 {
			t.Errorf("a morph growing from half the output to all of it made %d targets after its first frame, want the one it outgrew its room into", got)
		}
	})
}
