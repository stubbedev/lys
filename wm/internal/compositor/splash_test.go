package compositor

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

// splashGreeter is the colour the greeter's frame is drawn in, told apart
// from the compositor's own Background.
var splashGreeter = [3]byte{0x20, 0x60, 0xd0}

// splashCurve is the greeter's dissolve as the test says it runs: it holds
// the same share of the dissolve for its whole duration, so that every
// frame during it shows the same blend and the test can read one.
type splashCurve struct {
	d     time.Duration
	spent float64
}

func (c splashCurve) At(time.Duration) float64 { return c.spent }

func (c splashCurve) Duration() time.Duration { return c.d }

// splashShape resolves to the curve the test names.
type splashShape struct{ c splashCurve }

func (s splashShape) Timed(time.Duration, bool) (anim.Curve, error) { return s.c, nil }

// dissolvingAnimations is the compositor's animation table with the
// greeter's dissolve running on c, and nothing else animating.
func dissolvingAnimations(t *testing.T, c splashCurve) anim.Table {
	t.Helper()
	table, errs := anim.Resolve(true, map[anim.Event]anim.Setting{anim.FadeIn: {Shape: splashShape{c}}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return table
}

func greeterFrame(written time.Time, name string, size image.Point) *splashframe.GreeterFrame {
	img := image.NewRGBA(image.Rectangle{Max: size})
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = splashGreeter[0], splashGreeter[1], splashGreeter[2], 0xff
	}
	return &splashframe.GreeterFrame{Written: written, Outputs: []splashframe.GreeterOutput{
		{Name: name, Size: size, Scale: 1, Picture: img},
	}}
}

// splashRig is a compositor on a headless output of size, with the
// greeter's frame handed to it and the reports it makes collected.
func splashRig(t *testing.T, size image.Point, frame func(name string) *splashframe.GreeterFrame, animations func(*testing.T) anim.Table) (*rig, *headless.Output, *[]string) {
	t.Helper()
	var b *headless.Backend
	said := &[]string{}
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b = headless.NewWith(l, soft.New(), testenv.Report(t))
		if _, err := b.AddOutput(backend.Mode{Size: size, RefreshMHz: 60000}); err != nil {
			t.Fatal(err)
		}
		return b
	}, func(cfg *Config) {
		cfg.Report = func(err error) { *said = append(*said, err.Error()) }
		cfg.Animations = animations(t)
		if frame != nil {
			cfg.Splash = frame("HEADLESS-1")
		}
	})
	return r, b.Outputs()[0], said
}

// shownPixel is the pixel the output last presented at (1, 1), away from
// the cursor in the middle.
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

func TestTheFirstFrameIsTheGreetersAndTheDesktopComesInOverIt(t *testing.T) {
	size := image.Pt(64, 48)
	dissolve := splashCurve{d: 250 * time.Millisecond}
	r, o, said := splashRig(t, size, func(name string) *splashframe.GreeterFrame {
		return greeterFrame(time.Now(), name, size)
	}, func(t *testing.T) anim.Table { return dissolvingAnimations(t, dissolve) })
	r.until("the first frame to be presented", func() bool { return o.Presents() > 0 })
	if got := shownPixel(t, r, o); got != splashGreeter {
		t.Fatalf("the first frame shows %v at (1, 1), want the greeter's frame's %v", got, splashGreeter)
	}
	r.on(func() {
		f := r.comp.splashFades[r.comp.Outputs()[0]]
		if f == nil || !f.begun || f.curve.Duration() != dissolve.d {
			t.Errorf("the dissolve is %+v, want one running on the configured fade_in curve of %v", f, dissolve.d)
		}
	})
	r.until("the desktop to come in over the greeter's frame", func() bool { return len(r.comp.splashFades) == 0 })
	if got, want := shownPixel(t, r, o), rgbOf(Background); got != want {
		t.Errorf("once the dissolve is over the frame shows %v, want the desktop's %v", got, want)
	}
	if len(*said) != 0 {
		t.Errorf("a hand-over that covers the output was complained about %v", *said)
	}
}

func TestTheDesktopDissolvesInOverTheGreetersFrame(t *testing.T) {
	size := image.Pt(64, 48)
	r, o, _ := splashRig(t, size, func(name string) *splashframe.GreeterFrame {
		return greeterFrame(time.Now(), name, size)
	}, func(t *testing.T) anim.Table {
		return dissolvingAnimations(t, splashCurve{d: time.Minute, spent: 0.5})
	})
	r.until("the first frame to be presented", func() bool { return o.Presents() > 0 })
	got, want := shownPixel(t, r, o), blend(splashGreeter, rgbOf(Background), 0.5)
	for i := range got {
		if int(got[i]) < int(want[i])-1 || int(got[i]) > int(want[i])+1 {
			t.Fatalf("halfway through the dissolve the frame shows %v at (1, 1), want %v: the greeter's frame half given way to the desktop", got, want)
		}
	}
}

func TestWithoutAnimationsTheDesktopShowsAtOnceOverTheGreetersFrame(t *testing.T) {
	size := image.Pt(64, 48)
	r, o, said := splashRig(t, size, func(name string) *splashframe.GreeterFrame {
		return greeterFrame(time.Now(), name, size)
	}, func(t *testing.T) anim.Table {
		table, errs := anim.Resolve(false, anim.DefaultMotion())
		if len(errs) != 0 {
			t.Fatal(errs)
		}
		return table
	})
	r.until("the first frame to be presented", func() bool { return o.Presents() > 0 })
	if got, want := shownPixel(t, r, o), rgbOf(Background); got != want {
		t.Errorf("the first frame shows %v at (1, 1), want the desktop's %v", got, want)
	}
	r.on(func() {
		if len(r.comp.splashFades) != 0 {
			t.Errorf("the greeter's frame is still dissolved in with animations off")
		}
	})
	if len(*said) != 1 || !strings.Contains((*said)[0], "animations are off") {
		t.Errorf("the session said %v, want one line saying animations are off", *said)
	}
}

func TestAFrameOfAnotherSizeLeavesTheDesktopOnTheFirstFrame(t *testing.T) {
	size := image.Pt(64, 48)
	r, o, said := splashRig(t, size, func(name string) *splashframe.GreeterFrame {
		return greeterFrame(time.Now(), name, image.Pt(32, 24))
	}, func(t *testing.T) anim.Table { return dissolvingAnimations(t, splashCurve{d: time.Minute}) })
	r.until("the first frame to be presented", func() bool { return o.Presents() > 0 })
	if got, want := shownPixel(t, r, o), rgbOf(Background); got != want {
		t.Errorf("the first frame shows %v at (1, 1), want the desktop's %v", got, want)
	}
	r.on(func() {
		if len(r.comp.splashFades) != 0 {
			t.Error("a frame of another size was dissolved in")
		}
	})
	if len(*said) != 1 || !strings.Contains((*said)[0], "does not cover") || !strings.Contains((*said)[0], "32x24") {
		t.Errorf("the session said %v, want one line saying the frame does not cover the output", *said)
	}
}

func TestWithoutAFrameTheDesktopIsTheFirstFrame(t *testing.T) {
	size := image.Pt(64, 48)
	r, o, said := splashRig(t, size, nil, func(t *testing.T) anim.Table {
		return dissolvingAnimations(t, splashCurve{d: time.Minute})
	})
	r.until("the first frame to be presented", func() bool { return o.Presents() > 0 })
	if got, want := shownPixel(t, r, o), rgbOf(Background); got != want {
		t.Errorf("the first frame shows %v at (1, 1), want the desktop's %v", got, want)
	}
	if len(*said) != 0 {
		t.Errorf("a session the greeter handed no frame to was complained about %v", *said)
	}
}

func rgbOf(c render.Color) [3]byte {
	return [3]byte{byte(c >> 16), byte(c >> 8), byte(c)}
}

// blend is from with share p of to in it: the greeter's frame with the
// desktop p of the way in over it.
func blend(from, to [3]byte, p float64) [3]byte {
	var out [3]byte
	for i := range out {
		out[i] = uint8(min(max(math.Round(float64(from[i])*(1-p)+float64(to[i])*p), 0), 255))
	}
	return out
}
