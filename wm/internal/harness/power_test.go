package harness

import (
	"image"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cwop "github.com/stubbedev/lys/wm/internal/protocol/client/wlroutputpower"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

type powerEvents struct {
	modes  []cwop.ZwlrOutputPowerV1Mode
	failed bool
}

func (p *powerEvents) Mode(_ *cwop.ZwlrOutputPowerV1, m cwop.ZwlrOutputPowerV1Mode) error {
	p.modes = append(p.modes, m)
	return nil
}

func (p *powerEvents) Failed(*cwop.ZwlrOutputPowerV1) error {
	p.failed = true
	return nil
}

func powerFor(t *testing.T, c *testclient.Client) (*cwop.ZwlrOutputPowerV1, *powerEvents) {
	t.Helper()
	m, err := cwop.NewZwlrOutputPowerManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(m)
	ev := &powerEvents{}
	p, err := m.GetOutputPower(ev, c.Outputs[0])
	if err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("the initial power mode", func() bool { return len(ev.modes) == 1 })
	return p, ev
}

func TestOutputPowerProtocol(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	w := c.Window("power", testclient.Fill(0, 0, 0xff))
	w.Stop()
	w.AwaitMapped("the window to map")
	p, ev := powerFor(t, c)
	other := testclient.Connect(t, h.Socket())
	_, watcher := powerFor(t, other)
	if ev.modes[0] != cwop.ZwlrOutputPowerV1ModeOn {
		t.Fatalf("initial mode %v", ev.modes)
	}
	if err := p.SetMode(cwop.ZwlrOutputPowerV1ModeOff); err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("off", func() bool { return len(ev.modes) == 2 })
	other.DispatchUntil("the other client sees off", func() bool { return len(watcher.modes) == 2 })
	var presents uint64
	h.Do(func(b *headless.Backend, comp *compositor.Compositor) error {
		o := b.Outputs()[0]
		if o.State().Power != backend.PoweredOff || ev.modes[1] != cwop.ZwlrOutputPowerV1ModeOff {
			t.Errorf("state %+v, modes %v", o.State(), ev.modes)
		}
		presents = o.Presents()
		return o.ScheduleFrame()
	})
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		if b.Outputs()[0].Presents() != presents {
			t.Error("an output that is off presented")
		}
		return nil
	})
	if err := p.SetMode(cwop.ZwlrOutputPowerV1ModeOn); err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("on", func() bool { return len(ev.modes) == 3 })
	h.Eventually("a full repaint after power on", func(b *headless.Backend, _ *compositor.Compositor) bool {
		o := b.Outputs()[0]
		d := o.LastDamage()
		return o.Presents() > presents && len(d) == 1 && d[0] == image.Rectangle{Max: small.Size}
	})
	if watcher.failed || ev.failed {
		t.Fatal("a power object failed")
	}
}

func TestAPowerModeOutsideTheEnumIsAnError(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	p, _ := powerFor(t, c)
	if err := p.SetMode(2); err != nil {
		t.Fatal(err)
	}
	c.ExpectProtocolError(uint32(cwop.ZwlrOutputPowerV1ErrorInvalidMode))
}

func TestPowerControlFailsWhenItsOutputGoes(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small)
	c := testclient.Connect(t, h.Socket())
	_, ev := powerFor(t, c)
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error { return b.RemoveOutput(b.Outputs()[0]) })
	c.DispatchUntil("the power object failed", func() bool { return ev.failed })
}

func fadingPower(t *testing.T, out time.Duration) func(*compositor.Config) {
	return func(cfg *compositor.Config) {
		on := true
		table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{
			anim.FadeOut: {Enabled: &on, Shape: anim.Linear, Duration: &out},
		})
		if len(errs) != 0 {
			t.Fatal(errs)
		}
		cfg.Animations = table
	}
}

func TestAPowerClientSeesOffAtOnceAndTheOutputDarkensAfterItsFade(t *testing.T) {
	t.Parallel()
	h := StartWith(t, fadingPower(t, 200*time.Millisecond), small)
	c := testclient.Connect(t, h.Socket())
	p, ev := powerFor(t, c)
	if err := p.SetMode(cwop.ZwlrOutputPowerV1ModeOff); err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("off", func() bool { return len(ev.modes) == 2 })
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		if b.Outputs()[0].State().Power != backend.PoweredOn {
			t.Error("the output went dark before it faded to black")
		}
		return nil
	})
	h.Eventually("the output to go dark after its fade", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].State().Power == backend.PoweredOff
	})
	c.Sync()
	if len(ev.modes) != 2 || ev.modes[1] != cwop.ZwlrOutputPowerV1ModeOff {
		t.Errorf("modes %v, want on then one off", ev.modes)
	}
}

func TestPowerOnDuringTheFadeToOffKeepsTheOutputLit(t *testing.T) {
	t.Parallel()
	h := StartWith(t, fadingPower(t, time.Minute), small)
	c := testclient.Connect(t, h.Socket())
	p, ev := powerFor(t, c)
	if err := p.SetMode(cwop.ZwlrOutputPowerV1ModeOff); err != nil {
		t.Fatal(err)
	}
	if err := p.SetMode(cwop.ZwlrOutputPowerV1ModeOn); err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("off, then on", func() bool { return len(ev.modes) == 3 })
	if ev.modes[1] != cwop.ZwlrOutputPowerV1ModeOff || ev.modes[2] != cwop.ZwlrOutputPowerV1ModeOn {
		t.Errorf("modes %v, want on, off, on", ev.modes)
	}
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		if b.Outputs()[0].State().Power != backend.PoweredOn {
			t.Error("an output turned back on during its fade to black went dark")
		}
		return nil
	})
}
