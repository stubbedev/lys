package harness

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/udmabuf"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func idleFrames(h *Harness, n uint64) {
	h.t.Helper()
	var o *headless.Output
	var before uint64
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		o = b.Outputs()[0]
		before = o.Frames()
		return o.ScheduleFrame()
	})
	h.Eventually("frames on the inherited output", func(*headless.Backend, *compositor.Compositor) bool {
		if o.Frames() < before+n {
			_ = o.ScheduleFrame()
			return false
		}
		return true
	})
}

func takeover(h *Harness) (presents uint64, inherited bool) {
	h.t.Helper()
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		o := b.Outputs()[0]
		presents, inherited = o.Presents(), o.Inherited()
		return nil
	})
	return presents, inherited
}

func TestAnInheritedFrameStaysUntilAClientDraws(t *testing.T) {
	t.Parallel()
	h := StartInherited(t, func(*compositor.Config) {}, small)
	idleFrames(h, 5)
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one before a client drew (still inherited: %v)", presents, inherited)
	}
	c := testclient.Connect(t, h.Socket())
	w := c.Window("greeter", quadrants)
	w.AwaitMapped("the window to map")
	h.Eventually("the frame that replaces the inherited one", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	var first [3]byte
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		first = pixel(b.Outputs()[0].Takeover(), 1, 1)
		return nil
	})
	if first != [3]byte{0xff, 0, 0} {
		t.Fatalf("the frame that replaced the inherited one shows %v at (1, 1), not the client's red", first)
	}
}

func TestAnInheritedFrameGivesWayWhenNoClientDraws(t *testing.T) {
	t.Parallel()
	r := &reports{}
	timeout := time.Hour
	h := StartInherited(t, func(cfg *compositor.Config) {
		cfg.InheritTimeout = timeout
		cfg.Report = r.report
	}, small)
	h.Freeze()
	h.Advance(timeout / 2)
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one halfway to the %v timeout (still inherited: %v)", presents, timeout, inherited)
	}
	h.Advance(timeout)
	h.Eventually("the frame that replaces the inherited one", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	var first [3]byte
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		first = pixel(b.Outputs()[0].Takeover(), 1, 1)
		return nil
	})
	if bg := compositor.Background; first != [3]byte{bg.R(), bg.G(), bg.B()} {
		t.Fatalf("the frame drawn after the timeout shows %v, not the background", first)
	}
	if got := r.take(); len(got) != 2 || !strings.Contains(got[0].Error(), "no client drew on HEADLESS-1 within "+timeout.String()) || !errors.Is(got[1], compositor.ErrFadeOff) {
		t.Fatalf("the timeout reported %q, want that no client drew and that the desktop shows at once with fade_in off", got)
	}
}

func TestTheFirstFrameOverAnInheritedOneFadesFromIt(t *testing.T) {
	t.Run("imported on the GPU", func(t *testing.T) { testTheFirstFrameOverAnInheritedOneFadesFromIt(t, StartInheritedVulkan) })
	t.Run("copied by the CPU", func(t *testing.T) { testTheFirstFrameOverAnInheritedOneFadesFromIt(t, StartInherited) })
}

func testTheFirstFrameOverAnInheritedOneFadesFromIt(t *testing.T, start func(*testing.T, func(*compositor.Config), ...backend.Mode) *Harness) {
	probe, err := udmabuf.New(4096)
	if err != nil {
		t.Skipf("the headless backend makes the inherited frame a udmabuf: %v", err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	d := 10 * time.Second
	off, on := false, true
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.FadeIn: {Enabled: &on, Shape: anim.Linear, Duration: &d}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	r := &reports{}
	h := start(t, func(cfg *compositor.Config) {
		cfg.Animations = table
		cfg.Report = r.report
	}, small)
	h.Hold()
	c := testclient.Connect(t, h.Socket())
	w := c.Window("greeter", quadrants)
	w.AwaitMapped("the window to map")
	h.Advance(2 * compositor.DefaultInheritSettle)
	h.stepHeldTo(func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	inherited := [3]byte{headless.InheritedColor.R, headless.InheritedColor.G, headless.InheritedColor.B}
	red := [3]byte{0xff, 0, 0}
	var first [3]byte
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		first = pixel(b.Outputs()[0].Takeover(), 1, 1)
		return nil
	})
	if !near(first, inherited) {
		t.Fatalf("the first frame over the inherited one shows %v at (1, 1), not the inherited %v it fades from (reported %q)", first, inherited, r.take())
	}
	at := h.Hold()
	last := 0.0
	for step := range 3 {
		h.AdvanceTo(at + time.Duration(step+1)*d/4)
		var got [3]byte
		var progress float64
		h.Eventually("a frame further into the fade", func(b *headless.Backend, _ *compositor.Compositor) bool {
			got = pixel(snapshot(b.Outputs()[0]), 1, 1)
			progress = float64(int(got[0])-int(inherited[0])) / float64(int(red[0])-int(inherited[0]))
			return progress > last
		})
		if progress >= 1 || !near(got, blend(red, inherited, progress)) {
			t.Fatalf("a frame of the fade shows %v at (1, 1), not a blend of the inherited %v and the client's %v", got, inherited, red)
		}
		last = progress
	}
	h.AdvanceTo(at + d + small.Interval())
	h.Eventually("the client's frame alone", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return near(pixel(snapshot(b.Outputs()[0]), 1, 1), red)
	})
	if got := r.take(); len(got) != 1 || !handedOver(got[0]) {
		t.Fatalf("the fade reported %q, want only that it %s", got, compositor.HandoverFades)
	}
}

func TestThePointerStaysHiddenOverAnInheritedFrameUntilItMoves(t *testing.T) {
	t.Parallel()
	h := StartInherited(t, func(*compositor.Config) {}, small)
	r := inputOn(t, h)
	h.Eventually("the frame that replaces the inherited one", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	hidden := func() (hidden bool) {
		h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
			hidden = c.CursorHidden()
			return nil
		})
		return hidden
	}
	if !hidden() {
		t.Fatal("the pointer, which the inherited frame does not show, appeared with the first frame over it")
	}
	r.moveTo(40, 50)
	h.Eventually("the pointer shown once it moved", func(_ *headless.Backend, c *compositor.Compositor) bool {
		return !c.CursorHidden()
	})
}

func TestThePointerShowsFromTheStartWithoutAnInheritedFrame(t *testing.T) {
	t.Parallel()
	h := StartUntraced(t, small)
	inputOn(t, h)
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		if c.CursorHidden() {
			return errors.New("the pointer starts hidden on an output that inherited nothing")
		}
		return nil
	})
}

func barOver(t *testing.T, c *testclient.Client) {
	t.Helper()
	bar := c.Layer(testclient.LayerSpec{
		Layer:  cwlr.ZwlrLayerShellV1LayerTop,
		Anchor: cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorLeft | cwlr.ZwlrLayerSurfaceV1AnchorRight,
		Size:   image.Pt(0, 10),
	}, testclient.Fill(0x20, 0x20, 0x20))
	bar.Stop()
	bar.AwaitMapped("the bar to map")
}

// A session's first client is often its bar, drawn before its
// wallpaper: fading the inherited frame out then shows the bar on the
// black background for a moment, the black frame between the greeter
// and the session (#348). The inherited frame stays until clients cover
// the output, and gives way once an opaque wallpaper does and the
// desktop has stopped drawing.
func TestAnInheritedFrameStaysUntilClientsCoverTheOutput(t *testing.T) {
	t.Parallel()
	h := StartInherited(t, func(*compositor.Config) {}, small)
	h.Freeze()
	c := testclient.Connect(t, h.Socket())
	barOver(t, c)
	idleFrames(h, 5)
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one with only a bar drawn (still inherited: %v)", presents, inherited)
	}
	wallpaper := c.Layer(testclient.LayerSpec{
		Layer:  cwlr.ZwlrLayerShellV1LayerBackground,
		Anchor: cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorBottom | cwlr.ZwlrLayerSurfaceV1AnchorLeft | cwlr.ZwlrLayerSurfaceV1AnchorRight,
	}, testclient.Fill(0, 0x80, 0))
	wallpaper.AwaitMapped("the wallpaper to map")
	region, err := c.Compositor.CreateRegion()
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(region.Add(0, 0, 1<<16, 1<<16), wallpaper.Surface.SetOpaqueRegion(region), wallpaper.Redraw()); err != nil {
		t.Fatal(err)
	}
	h.Advance(2 * compositor.DefaultInheritSettle)
	h.Eventually("the frame that replaces the inherited one once the wallpaper covers the output", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
}

// Clients that never cover the output (no wallpaper, a translucent
// window) hold the inherited frame no longer than the grace after the
// first of them drew, and that is no failure to report.
func TestAnInheritedFrameGivesWayAGraceAfterClientsDrew(t *testing.T) {
	t.Parallel()
	r := &reports{}
	grace := time.Minute
	h := StartInherited(t, func(cfg *compositor.Config) {
		cfg.InheritGrace = grace
		cfg.Report = r.report
	}, small)
	h.Freeze()
	c := testclient.Connect(t, h.Socket())
	barOver(t, c)
	idleFrames(h, 3)
	h.Advance(grace / 2)
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one halfway through the %v grace (still inherited: %v)", presents, grace, inherited)
	}
	h.Advance(grace)
	h.Eventually("the frame that replaces the inherited one after the grace", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	if got := r.take(); len(got) != 1 || !errors.Is(got[0], compositor.ErrFadeOff) {
		t.Fatalf("the grace ending reported %q, want only that the desktop shows at once with fade_in off", got)
	}
}

func TestAnInheritedFrameStaysUntilTheDesktopHasSettled(t *testing.T) {
	t.Parallel()
	settle, d := time.Minute, time.Second
	off, on := false, true
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.FadeIn: {Enabled: &on, Shape: anim.Linear, Duration: &d}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	h := StartInherited(t, func(cfg *compositor.Config) {
		cfg.Animations = table
		cfg.InheritSettle = settle
		cfg.InheritGrace = time.Hour
	}, small)
	h.Freeze()
	c := testclient.Connect(t, h.Socket())
	c.Window("desk", quadrants).AwaitMapped("the window that covers the output to map")
	idleFrames(h, 3)
	h.Advance(settle / 2)
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one halfway through the %v the desktop has to settle (still inherited: %v)", presents, settle, inherited)
	}
	idleFrames(h, 3)
	h.Advance(settle / 2)
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one %v after the desktop last drew (still inherited: %v)", presents, settle/2, inherited)
	}
	h.Advance(settle)
	h.Eventually("the frame that replaces the inherited one once the desktop is still", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
}

var greeterBlue = [3]byte{0x20, 0x60, 0xd0}

func greeterFrameOn(name string, size image.Point) splashframe.GreeterFrame {
	img := image.NewRGBA(image.Rectangle{Max: size})
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = greeterBlue[0], greeterBlue[1], greeterBlue[2], 0xff
	}
	return splashframe.GreeterFrame{Written: time.Now(), Outputs: []splashframe.GreeterOutput{{Name: name, Size: size, Scale: 1, Picture: img}}}
}

func startOverGreetersPicture(t *testing.T, d, settle time.Duration, frame splashframe.GreeterFrame, r *reports) (*Harness, *int) {
	t.Helper()
	off, on := false, true
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.FadeIn: {Enabled: &on, Shape: anim.Linear, Duration: &d}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	reads := new(int)
	return StartWith(t, func(cfg *compositor.Config) {
		cfg.Animations = table
		cfg.InheritSettle = settle
		cfg.InheritGrace = time.Hour
		cfg.Report = r.report
		cfg.Splash = func() (splashframe.GreeterFrame, error) {
			*reads++
			return frame, nil
		}
	}, small), reads
}

func TestAnOutputWithoutTheGreetersFramebufferHoldsItsPictureAndDissolvesFromIt(t *testing.T) {
	t.Parallel()
	d, settle := 10*time.Second, time.Minute
	r := &reports{}
	h, _ := startOverGreetersPicture(t, d, settle, greeterFrameOn("HEADLESS-1", small.Size), r)
	started := h.Hold()
	if got := h.sampleAt(started + small.Interval()); got != greeterBlue {
		t.Fatalf("the first frame of a session the greeter left a picture for shows %v, not the greeter's %v", got, greeterBlue)
	}
	c := testclient.Connect(t, h.Socket())
	c.Window("desk", testclient.Fill(0, 0xff, 0)).AwaitMapped("the window that covers the output to map")
	covered := h.Now()
	if got := h.sampleAt(covered + settle/2); got != greeterBlue {
		t.Fatalf("with the desktop drawn but not yet still the screen shows %v, not the greeter's %v", got, greeterBlue)
	}
	h.AdvanceTo(covered + settle/2 + settle)
	if got := h.sampleOnNextFrame(); !near(got, greeterBlue) {
		t.Fatalf("the first frame of the dissolve shows %v, not the greeter's %v it starts from", got, greeterBlue)
	}
	began := h.Now()
	green := [3]byte{0, 0xff, 0}
	for _, p := range []float64{0.25, 0.5, 0.75} {
		if got := h.sampleAt(began + time.Duration(p*float64(d))); !nearProgress(got, green, greeterBlue, p, frameSlack(small, d)) {
			t.Fatalf("%v into the dissolve the screen shows %v, not the desktop's %v at that opacity over the greeter's %v", p, got, green, greeterBlue)
		}
	}
	if got := h.sampleAt(began + d + small.Interval()); got != green {
		t.Fatalf("after the dissolve the screen shows %v, not the desktop's %v", got, green)
	}
	if got := r.take(); len(got) != 1 || !handedOver(got[0]) {
		t.Fatalf("the hand-over reported %q, not one line saying it %s", got, compositor.HandoverFades)
	}
}

func TestAGreetersPictureOfAnotherSizeLeavesTheDesktopOnTheFirstFrame(t *testing.T) {
	t.Parallel()
	r := &reports{}
	h, _ := startOverGreetersPicture(t, 10*time.Second, time.Minute, greeterFrameOn("HEADLESS-1", image.Pt(32, 24)), r)
	started := h.Hold()
	bg := [3]byte{compositor.Background.R(), compositor.Background.G(), compositor.Background.B()}
	if got := h.sampleAt(started + small.Interval()); got != bg {
		t.Fatalf("the first frame shows %v, not the desktop's %v", got, bg)
	}
	if got := r.take(); len(got) != 1 || !cutOver(got[0]) || !strings.Contains(got[0].Error(), "32x24") {
		t.Fatalf("the session said %q, not one line saying it %s as the greeter's frame is 32x24", got, compositor.HandoverCuts)
	}
}

func TestAnOutputThatInheritedTheGreetersFramebufferNeverReadsItsPicture(t *testing.T) {
	t.Parallel()
	reads := new(int)
	h := StartInherited(t, func(cfg *compositor.Config) {
		cfg.Splash = func() (splashframe.GreeterFrame, error) {
			*reads++
			return greeterFrameOn("HEADLESS-1", small.Size), nil
		}
	}, small)
	c := testclient.Connect(t, h.Socket())
	c.Window("desk", quadrants).AwaitMapped("the window that covers the output to map")
	h.Eventually("the frame that replaces the inherited one", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		if *reads != 0 {
			t.Errorf("the greeter's picture was read %d times on an output that showed the greeter's own framebuffer", *reads)
		}
		return nil
	})
}

func TestWithAnimationsOffAnInheritedFrameGivesWayTheMomentClientsCoverTheOutput(t *testing.T) {
	t.Parallel()
	h := StartInherited(t, func(cfg *compositor.Config) {
		cfg.InheritSettle = time.Hour
		cfg.InheritGrace = time.Hour
	}, small)
	h.Freeze()
	c := testclient.Connect(t, h.Socket())
	c.Window("desk", quadrants).AwaitMapped("the window that covers the output to map")
	h.Eventually("the frame that replaces the inherited one with nothing to dissolve", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
}

func handedOver(err error) bool {
	h, ok := errors.AsType[compositor.Handover](err)
	return ok && h.Cut == nil
}

func cutOver(err error) bool {
	h, ok := errors.AsType[compositor.Handover](err)
	return ok && h.Cut != nil
}
