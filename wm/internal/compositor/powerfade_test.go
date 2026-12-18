package compositor

import (
	"errors"
	"image"
	"math"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

func powerAnimations(t *testing.T, out, in anim.Shape) anim.Table {
	t.Helper()
	off := false
	settings := map[anim.Event]anim.Setting{}
	for e, s := range map[anim.Event]anim.Shape{anim.FadeOut: out, anim.FadeIn: in} {
		if s == nil {
			settings[e] = anim.Setting{Enabled: &off}
			continue
		}
		settings[e] = anim.Setting{Shape: s}
	}
	table, errs := anim.Resolve(anim.FullMotion, settings)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return table
}

type heldCurve struct {
	d     time.Duration
	spent float64
}

func (c heldCurve) At(time.Duration) float64 { return c.spent }

func (c heldCurve) Duration() time.Duration { return c.d }

type heldShape struct{ c heldCurve }

func (s heldShape) Timed(time.Duration) (anim.Curve, error) { return s.c, nil }

func (s heldShape) Inherit(time.Duration) (anim.Curve, error) { return s.c, nil }

func powerRig(t *testing.T, out, in anim.Shape, configure ...func(*Config)) (*rig, *headless.Output) {
	t.Helper()
	var b *headless.Backend
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b = headless.NewWith(l, soft.New(), testenv.Report(t))
		if _, err := b.AddOutput(backend.Mode{Size: image.Pt(64, 48), RefreshMHz: 60000}); err != nil {
			t.Fatal(err)
		}
		return b
	}, func(cfg *Config) {
		cfg.Animations = powerAnimations(t, out, in)
		for _, f := range configure {
			f(cfg)
		}
	})
	o := b.Outputs()[0]
	r.until("the first frame to be presented", func() bool { return o.Presents() > 0 })
	return r, o
}

func shownPixel(t *testing.T, r *rig, o *headless.Output) [3]byte {
	t.Helper()
	var pix [3]byte
	r.on(func() {
		b, err := o.Primary()
		if err != nil {
			t.Fatal(err)
		}
		pix = takeoverPixel(b, 1, 1)
	})
	return pix
}

func rgbOf(c render.Color) [3]byte {
	return [3]byte{byte(c >> 16), byte(c >> 8), byte(c)}
}

func blend(from, to [3]byte, p float64) [3]byte {
	var out [3]byte
	for i := range out {
		out[i] = uint8(min(max(math.Round(float64(from[i])*(1-p)+float64(to[i])*p), 0), 255))
	}
	return out
}

func setPower(t *testing.T, r *rig, on bool) {
	t.Helper()
	var err error
	r.on(func() { err = r.comp.SetPower(r.comp.Outputs()[0], on) })
	if err != nil {
		t.Fatal(err)
	}
}

func halfway() anim.Shape { return heldShape{heldCurve{d: time.Minute, spent: 0.5}} }

func quick() anim.Shape { return heldShape{heldCurve{d: 30 * time.Millisecond, spent: 1}} }

var black = [3]byte{}

func presented(r *rig, o *headless.Output) uint64 {
	var n uint64
	r.on(func() { n = o.Presents() })
	return n
}

func shownSince(t *testing.T, r *rig, o *headless.Output, presents uint64) [3]byte {
	t.Helper()
	r.until("a frame to be presented", func() bool { return o.Presents() > presents })
	return shownPixel(t, r, o)
}

func TestPowerOffFadesTheOutputToBlackWhileItStaysLit(t *testing.T) {
	r, o := powerRig(t, halfway(), nil)
	presents := presented(r, o)
	setPower(t, r, false)
	if got, want := shownSince(t, r, o, presents), blend(rgbOf(Background), black, 0.5); got != want {
		t.Errorf("halfway through the fade to off the frame shows %v, want %v", got, want)
	}
	r.on(func() {
		out := r.comp.Outputs()[0]
		if o.State().Power != backend.PoweredOn {
			t.Errorf("the output powered off before its fade to black ended: %+v", o.State())
		}
		if r.comp.Powered(out) {
			t.Error("an output fading to off reports itself powered, want the mode its client asked for")
		}
	})
}

func TestTheOutputPowersOffOnceItsFadeToBlackEnds(t *testing.T) {
	r, o := powerRig(t, quick(), nil)
	setPower(t, r, false)
	r.until("the output to power off after its fade", func() bool { return o.State().Power == backend.PoweredOff })
	r.on(func() {
		if len(r.comp.powerFades) != 0 {
			t.Errorf("the fade outlived the power off: %+v", r.comp.powerFades)
		}
	})
}

func TestPowerOnDuringTheFadeToOffFadesBackWithoutGoingDark(t *testing.T) {
	r, o := powerRig(t, halfway(), quick())
	presents := presented(r, o)
	setPower(t, r, false)
	shownSince(t, r, o, presents)
	presents = presented(r, o)
	setPower(t, r, true)
	r.until("the fade back in to end", func() bool { return len(r.comp.powerFades) == 0 })
	r.on(func() {
		if o.State().Power != backend.PoweredOn || !r.comp.Powered(r.comp.Outputs()[0]) {
			t.Errorf("an output turned back on mid-fade went dark: %+v", o.State())
		}
	})
	if got, want := shownSince(t, r, o, presents), rgbOf(Background); got != want {
		t.Errorf("after fading back in the frame shows %v, want the desktop's %v", got, want)
	}
}

func TestPowerOnFadesTheOutputInFromBlack(t *testing.T) {
	r, o := powerRig(t, nil, halfway())
	setPower(t, r, false)
	r.on(func() {
		if o.State().Power != backend.PoweredOff {
			t.Errorf("with fade_out off the output did not power off at once: %+v", o.State())
		}
	})
	presents := presented(r, o)
	setPower(t, r, true)
	if got, want := shownSince(t, r, o, presents), blend(rgbOf(Background), black, 0.5); got != want {
		t.Errorf("halfway through the fade in the frame shows %v, want %v", got, want)
	}
}

func TestWithoutAnimationsPowerSwitchesAtOnce(t *testing.T) {
	r, o := powerRig(t, nil, nil)
	setPower(t, r, false)
	r.on(func() {
		if o.State().Power != backend.PoweredOff || len(r.comp.powerFades) != 0 {
			t.Errorf("with fades off the output faded instead of powering off at once: %+v", o.State())
		}
	})
	presents := presented(r, o)
	setPower(t, r, true)
	r.on(func() {
		if len(r.comp.powerFades) != 0 {
			t.Error("with fade_in off the output fades in")
		}
	})
	if got, want := shownSince(t, r, o, presents), rgbOf(Background); got != want {
		t.Errorf("the first frame after power on shows %v, want the desktop's %v", got, want)
	}
}

func TestAPowerOffTheKernelRefusesLeavesTheOutputOnAndTheCompositorRunning(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  anim.Shape
	}{{"after its fade", quick()}, {"at once", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			var reported []error
			r, o := powerRig(t, tc.out, nil, func(cfg *Config) { cfg.Report = func(err error) { reported = append(reported, err) } })
			r.on(func() { o.FailCommits(unix.EINVAL) })
			presents := presented(r, o)
			var err error
			r.on(func() { err = r.comp.SetPower(r.comp.Outputs()[0], false) })
			if err != nil {
				t.Fatalf("a refused power off ended the compositor: %v", err)
			}
			r.until("the refused power off to be reported", func() bool { return len(reported) > 0 })
			r.on(func() {
				if !errors.Is(reported[0], unix.EINVAL) || o.State().Power != backend.PoweredOn || !r.comp.Powered(r.comp.Outputs()[0]) {
					t.Errorf("after a refused power off: reported %v, state %+v, powered %v", reported, o.State(), r.comp.Powered(r.comp.Outputs()[0]))
				}
			})
			r.until("a frame after the refusal", func() bool { return o.Presents() > presents })
			r.until("the desktop to show again", func() bool {
				b, err := o.Primary()
				return err == nil && takeoverPixel(b, 1, 1) == rgbOf(Background)
			})
			r.on(func() { o.FailCommits(nil) })
			setPower(t, r, false)
			r.until("the next power off to take", func() bool { return o.State().Power == backend.PoweredOff })
		})
	}
}
