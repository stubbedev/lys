package harness

import (
	"errors"
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	ceic "github.com/stubbedev/lys/wm/internal/protocol/client/extimagecopycapture"
	cwsc "github.com/stubbedev/lys/wm/internal/protocol/client/wlrscreencopy"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func powerOutput(h *Harness, on bool) {
	h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		return c.SetPower(c.Outputs()[0], on)
	})
}

func darkScene(t *testing.T, h *Harness) (*testclient.Client, *testclient.Window) {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	w := c.Window("dark", fillBlue)
	c.DispatchUntil("the window to map", w.Mapped)
	quiesce(t, h, c, w)
	return c, w
}

func recommit(t *testing.T, c *testclient.Client, w *testclient.Window) {
	t.Helper()
	if err := errors.Join(w.Surface.Attach(c.Buffer(w.Logical, 1, fillBlue), 0, 0), w.Surface.Damage(0, 0, 4, 4), w.Surface.Commit(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
}

func closeDark(t *testing.T, c *testclient.Client, w *testclient.Window) {
	t.Helper()
	if err := errors.Join(w.Destroy(), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
}

func screencopyManager(t *testing.T, c *testclient.Client) *cwsc.ZwlrScreencopyManagerV1 {
	t.Helper()
	mgr, err := cwsc.NewZwlrScreencopyManagerV1(c.Display, 3)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(mgr)
	return mgr
}

func TestAScreencopyOfAPoweredOffOutputFails(t *testing.T) {
	t.Parallel()
	for _, changed := range []bool{true, false} {
		h := Start(t, small)
		c, w := darkScene(t, h)
		mgr := screencopyManager(t, c)
		powerOutput(h, false)
		if changed {
			closeDark(t, c, w)
		}
		f, _, _ := screenshot(t, c, mgr, image.Rectangle{}, false)
		c.DispatchUntil("the capture of the powered-off output", func() bool { return f.ready || f.failed })
		if !f.failed {
			t.Fatalf("a capture of a powered-off output (its window closed after it went dark: %v) was %+v, want it failed", changed, *f)
		}
	}
}

func TestAScreencopyWaitingWhenItsOutputPowersOffFails(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c, _ := darkScene(t, h)
	mgr := screencopyManager(t, c)
	f, _, _ := screenshot(t, c, mgr, image.Rectangle{}, true)
	settle(t, h)
	if err := c.Display.Roundtrip(); err != nil || f.ready || f.failed {
		t.Fatalf("a damage capture finished without damage (%v): %+v", err, *f)
	}
	powerOutput(h, false)
	c.DispatchUntil("the waiting capture to fail", func() bool { return f.ready || f.failed })
	if !f.failed {
		t.Fatalf("a capture waiting when its output powered off was %+v, want it failed", *f)
	}
}

func TestAScreencopyOfAnOutputPoweredOnAgainCaptures(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c, _ := darkScene(t, h)
	mgr := screencopyManager(t, c)
	powerOutput(h, false)
	dark, _, _ := screenshot(t, c, mgr, image.Rectangle{}, false)
	c.DispatchUntil("the capture of the powered-off output", func() bool { return dark.ready || dark.failed })
	powerOutput(h, true)
	f, _, pix := screenshot(t, c, mgr, image.Rectangle{}, false)
	c.DispatchUntil("the capture of the lit output", func() bool { return f.ready || f.failed })
	if f.failed || rgbAt(pix, int(f.stride), 80, 50) != blueColor {
		t.Fatalf("a capture of the output lit again %+v shows %v, want it ready and blue", *f, rgbAt(pix, int(f.stride), 80, 50))
	}
}

func TestAnImageCopyFrameOfAPoweredOffOutputFailsAndTheSessionCarriesOn(t *testing.T) {
	t.Parallel()
	for _, changed := range []bool{true, false} {
		h := Start(t, small)
		c, w := darkScene(t, h)
		r := newCaptureRig(t, h, c)
		session, view := r.outputSession(0)
		powerOutput(h, false)
		if changed {
			closeDark(t, c, w)
		}
		f, frame, _ := grab(t, c, session, view.size)
		c.DispatchUntil("the frame of the powered-off output", func() bool { return f.ready || f.failed })
		if !f.failed || f.reason != ceic.ExtImageCopyCaptureFrameV1FailureReasonUnknown || view.stopped {
			t.Fatalf("a frame of a powered-off output (its window closed after it went dark: %v) was %+v with the session stopped %v, want it failed for an unknown reason and the session going on", changed, *f, view.stopped)
		}
		if err := errors.Join(frame.Destroy(), c.Display.Flush()); err != nil {
			t.Fatal(err)
		}
		powerOutput(h, true)
		lit, _, pix := grab(t, c, session, view.size)
		c.DispatchUntil("the frame of the output lit again", func() bool { return lit.ready || lit.failed })
		if lit.failed || !changed && rgbAt(pix, view.size.X*4, 80, 50) != blueColor {
			t.Fatalf("a frame of the output lit again %+v shows %v, want it ready and blue", *lit, rgbAt(pix, view.size.X*4, 80, 50))
		}
	}
}

func TestAnImageCopyFrameWaitingWhenItsOutputPowersOffFails(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c, _ := darkScene(t, h)
	r := newCaptureRig(t, h, c)
	session, view := r.outputSession(0)
	r.first(session, view.size)
	f, _ := r.waiting(session, view.size)
	powerOutput(h, false)
	c.DispatchUntil("the waiting frame to fail", func() bool { return f.ready || f.failed })
	if !f.failed || f.reason != ceic.ExtImageCopyCaptureFrameV1FailureReasonUnknown || view.stopped {
		t.Fatalf("a frame waiting when its output powered off was %+v with the session stopped %v, want it failed for an unknown reason and the session going on", *f, view.stopped)
	}
}

func TestAWindowCaptureOnAPoweredOffOutputFails(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c, w := darkScene(t, h)
	r := newCaptureRig(t, h, c)
	session, view := r.windowSession()
	r.first(session, view.size)
	powerOutput(h, false)
	recommit(t, c, w)
	f, _, _ := grab(t, c, session, view.size)
	c.DispatchUntil("the window frame on the powered-off output", func() bool { return f.ready || f.failed })
	if !f.failed || view.stopped {
		t.Fatalf("a window frame on a powered-off output was %+v with the session stopped %v, want it failed and the session going on", *f, view.stopped)
	}
}
