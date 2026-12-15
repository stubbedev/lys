package harness

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/loop"
	chc "github.com/stubbedev/lys/wm/internal/protocol/client/hyprlandctmcontrol"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wire"
)

type ctmEvents struct{ blocked bool }

func (e *ctmEvents) Blocked(*chc.HyprlandCtmControlManagerV1) error {
	e.blocked = true
	return nil
}

func ctmControl(t *testing.T, h *Harness) (*testclient.Client, *chc.HyprlandCtmControlManagerV1, *ctmEvents) {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	ev := &ctmEvents{}
	m, err := chc.NewHyprlandCtmControlManagerV1(c.Display, 2, ev)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(m)
	if err := c.Display.Roundtrip(); err != nil {
		t.Fatal(err)
	}
	return c, m, ev
}

func setCTM(t *testing.T, c *testclient.Client, m *chc.HyprlandCtmControlManagerV1, i int, mat backend.Matrix) {
	t.Helper()
	var f [9]wire.Fixed
	for j, v := range mat {
		f[j] = wire.FixedFromFloat(v)
	}
	if err := m.SetCtmForOutput(c.Outputs[i], f[0], f[1], f[2], f[3], f[4], f[5], f[6], f[7], f[8]); err != nil {
		t.Fatal(err)
	}
}

func outputCTMs(want ...backend.Matrix) func(*headless.Backend, *compositor.Compositor) bool {
	return func(b *headless.Backend, _ *compositor.Compositor) bool {
		for i, o := range b.Outputs() {
			if o.ColorTransform() != want[i] {
				return false
			}
		}
		return true
	}
}

func enableCTMs(h *Harness) {
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		for _, o := range b.Outputs() {
			o.EnableColorTransform()
		}
		return nil
	})
}

func TestCTMControlSetsOutputsOnCommitAndResetsThemWhenItGoes(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small)
	enableCTMs(h)
	warm := backend.Matrix{1, 0, 0, 0, 0.75, 0, 0, 0, 0.5}
	c, m, ev := ctmControl(t, h)
	if ev.blocked {
		t.Fatal("the first manager was blocked")
	}

	setCTM(t, c, m, 0, warm)
	setCTM(t, c, m, 1, warm)
	if err := c.Display.Roundtrip(); err != nil {
		t.Fatal(err)
	}
	h.Eventually("no matrix before the commit", outputCTMs(backend.Identity, backend.Identity))
	if err := errors.Join(m.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the matrix on both outputs", outputCTMs(warm, warm))

	setCTM(t, c, m, 1, warm)
	if err := errors.Join(m.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the identity on the output the commit left out", outputCTMs(backend.Identity, warm))

	if err := errors.Join(m.Destroy(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the identity once the manager is gone", outputCTMs(backend.Identity, backend.Identity))
}

func TestASecondCTMManagerIsBlocked(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	enableCTMs(h)
	warm := backend.Matrix{1, 0, 0, 0, 0.75, 0, 0, 0, 0.5}
	c, m, _ := ctmControl(t, h)
	setCTM(t, c, m, 0, warm)
	if err := errors.Join(m.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the first manager's matrix", outputCTMs(warm))

	other, om, ev := ctmControl(t, h)
	if !ev.blocked {
		t.Fatal("a second manager was not blocked")
	}
	setCTM(t, other, om, 0, backend.Matrix{0.5, 0, 0, 0, 0.5, 0, 0, 0, 0.5})
	if err := errors.Join(om.Commit(), other.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the first manager's matrix, the blocked one ignored", outputCTMs(warm))
}

func TestANegativeCTMEntryIsAProtocolError(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	enableCTMs(h)
	c, m, _ := ctmControl(t, h)
	setCTM(t, c, m, 0, backend.Matrix{1, 0, 0, 0, -1, 0, 0, 0, 1})
	c.ExpectProtocolError(uint32(chc.HyprlandCtmControlManagerV1ErrorInvalidMatrix))
}

var greetersTint = backend.Matrix{1, 0, 0, 0, 0.8, 0, 0, 0, 0.6}

func startOverATintedFrame(t *testing.T, grace time.Duration) *Harness {
	t.Helper()
	open := func(l *loop.Loop, report func(error)) (*headless.Backend, error) {
		b := headless.New(l, report)
		b.InheritFrames()
		return b, nil
	}
	return start(t, setup{open: open, traced: true, configure: func(cfg *compositor.Config) {
		cfg.InheritColorGrace = grace
	}, beforeRun: func(b *headless.Backend, _ *compositor.Compositor) error {
		o := b.Outputs()[0]
		o.EnableColorTransform()
		return o.SetColorTransform(greetersTint)
	}}, small)
}

func takeOverTheTintedFrame(t *testing.T, h *Harness) {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	c.Window("desk", quadrants).AwaitMapped("the window that covers the output to map")
	h.Eventually("the frame that replaces the inherited one", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
}

func TestAnInheritedColourTransformStaysForTheClientThatClaimsIt(t *testing.T) {
	t.Parallel()
	grace := time.Minute
	h := startOverATintedFrame(t, grace)
	h.Freeze()
	h.Eventually("the tint the greeter left, while its frame is held", outputCTMs(greetersTint))
	takeOverTheTintedFrame(t, h)
	h.Advance(grace / 2)
	h.Eventually("the tint the greeter left, before any client claims the output", outputCTMs(greetersTint))
	c, m, _ := ctmControl(t, h)
	night := backend.Matrix{1, 0, 0, 0, 0.75, 0, 0, 0, 0.5}
	setCTM(t, c, m, 0, night)
	if err := errors.Join(m.Commit(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the claiming client's matrix", outputCTMs(night))
	h.Advance(2 * grace)
	h.Eventually("the claiming client's matrix past the grace", outputCTMs(night))
}

func TestAnInheritedColourTransformNobodyClaimsIsCleared(t *testing.T) {
	t.Parallel()
	grace := time.Minute
	h := startOverATintedFrame(t, grace)
	h.Freeze()
	takeOverTheTintedFrame(t, h)
	h.Advance(grace / 2)
	h.Eventually("the tint the greeter left, within the grace", outputCTMs(greetersTint))
	h.Advance(grace)
	h.Eventually("no tint once nobody claimed it", outputCTMs(backend.Identity))
}

func TestAClientLettingGoWhileTheCompositorLeavesKeepsItsColourTransform(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	enableCTMs(h)
	c, m, _ := ctmControl(t, h)
	night := backend.Matrix{1, 0, 0, 0, 0.75, 0, 0, 0, 0.5}
	setCTM(t, c, m, 0, night)
	if err := errors.Join(m.Commit(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the client's matrix", outputCTMs(night))
	h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error {
		comp.Leave()
		return nil
	})
	if err := errors.Join(m.Destroy(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		if got := b.Outputs()[0].ColorTransform(); got != night {
			t.Errorf("a compositor on its way out cleared the output to %v, not the %v the next one takes over", got, night)
		}
		return nil
	})
}

func startOverATintedPicture(t *testing.T, grace time.Duration) *Harness {
	t.Helper()
	off, on, fade := false, true, time.Second
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.FadeIn: {Enabled: &on, Shape: anim.Linear, Duration: &fade}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	frame := greeterFrameOn("HEADLESS-1", small.Size)
	return start(t, setup{open: softBackend, traced: true, configure: func(cfg *compositor.Config) {
		cfg.Animations = table
		cfg.InheritSettle = time.Second
		cfg.InheritGrace = time.Hour
		cfg.InheritColorGrace = grace
		cfg.Splash = func() (splashframe.GreeterFrame, error) { return frame, nil }
	}, beforeRun: func(b *headless.Backend, _ *compositor.Compositor) error {
		o := b.Outputs()[0]
		o.EnableColorTransform()
		return o.SetColorTransform(greetersTint)
	}}, small)
}

func endTheGreetersPicture(t *testing.T, h *Harness) {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	c.Window("desk", quadrants).AwaitMapped("the window that covers the output to map")
	for range 4 {
		h.Advance(time.Second)
	}
}

func TestAGreetersPictureOutputClearsATintNobodyClaims(t *testing.T) {
	t.Parallel()
	grace := time.Minute
	h := startOverATintedPicture(t, grace)
	h.Freeze()
	endTheGreetersPicture(t, h)
	h.Advance(grace / 2)
	h.Eventually("the tint the greeter left, within the grace", outputCTMs(greetersTint))
	h.Advance(grace)
	h.Eventually("no stale tint on the output that showed the greeter's picture", outputCTMs(backend.Identity))
}

func TestAGreetersPictureOutputKeepsTheTintAClientClaims(t *testing.T) {
	t.Parallel()
	grace := time.Minute
	h := startOverATintedPicture(t, grace)
	h.Freeze()
	endTheGreetersPicture(t, h)
	c, m, _ := ctmControl(t, h)
	night := backend.Matrix{1, 0, 0, 0, 0.75, 0, 0, 0, 0.5}
	setCTM(t, c, m, 0, night)
	if err := errors.Join(m.Commit(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the claiming client's matrix", outputCTMs(night))
	h.Advance(2 * grace)
	h.Eventually("the claiming client's matrix past the grace", outputCTMs(night))
}
