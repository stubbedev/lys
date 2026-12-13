package capture_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wltest"
)

// A shared capture names the dmabuf layouts its session takes: a stream whose
// own session the capture refuses allocates its buffers in them and fills them
// from the capture's frames. A compositor that captures no dmabuf names none.
func TestHeadlessASharedCaptureNamesTheDmabufFormatsOfItsSession(t *testing.T) {
	wltest.Require(t)
	const appID = "dev.stubbe.lys.ui.sharetest"
	p := wltest.NewPainter(t)
	p.Window(appID, "shared window", 200, 120, fillGreen)
	p.Run()
	c := captureClient(t)
	target := findToplevel(t, c, appID)
	s, err := capture.OpenToplevelStream(target.Identifier, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	formats, err := s.DmabufFormats()
	if !c.HasDmabuf() {
		if !errors.Is(err, capture.ErrUnsupported) {
			t.Fatalf("a compositor that captures no dmabuf named %+v, %v; want ErrUnsupported", formats, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("the shared window named no dmabuf layout: %v", err)
	}
	info := s.Info()
	if info.Width <= 0 || info.Height <= 0 {
		t.Fatalf("the window's capture is %+v", info)
	}
	for _, f := range formats {
		if f.Width != info.Width || f.Height != info.Height {
			t.Errorf("a %dx%d dmabuf layout for the window's %dx%d frames", f.Width, f.Height, info.Width, info.Height)
		}
		if len(f.Modifiers) == 0 || f.Device == 0 {
			t.Errorf("dmabuf layout %+v names no modifier or device to allocate on", f)
		}
	}
}

// A window has one capture in the process, whatever its streams ask for: a
// wlroots compositor renders a window's source only when the window changes,
// and the damage a source's first session enables is the one a still window
// ever has, so a stream that opened a session of its own beside another would
// wait for the window to change before its first frame.
func TestHeadlessOneWindowOneCapture(t *testing.T) {
	wltest.Require(t)
	const appID = "dev.stubbe.lys.ui.sharetest"
	p := wltest.NewPainter(t)
	p.Window(appID, "shared window", 200, 120, fillGreen)
	p.Run()
	c := captureClient(t)
	if !c.HasToplevelCapture() {
		t.Fatal("sway offers ext toplevel capture")
	}
	target := stillWindow(t, c, appID)
	first, err := capture.OpenToplevelStream(target.Identifier, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	// The window is still from here on: nothing repaints it, so a capture
	// that waited for a change would never send a frame.
	second, err := capture.OpenToplevelStream(target.Identifier, capture.CursorPainted)
	if err != nil {
		t.Fatal(err)
	}
	info := first.Info()
	if info.Width <= 0 || info.Height <= 0 {
		t.Fatalf("the window's capture is %+v", info)
	}
	for i, s := range []*capture.Stream{first, second} {
		var frame capture.StreamFrame
		wltest.Eventually(t, "a frame of a still window", func() error {
			if !s.Latest(&frame) {
				return errors.New("no frame yet")
			}
			return nil
		})
		if frame.Width != info.Width || frame.Height != info.Height {
			t.Fatalf("stream %d got a %dx%d frame of the window's %dx%d capture", i, frame.Width, frame.Height, info.Width, info.Height)
		}
	}
	// The capture ends with the last of them.
	if err := second.Close(); err != nil {
		t.Errorf("closing the second stream: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Errorf("closing the first stream: %v", err)
	}
	if first.Err() != nil || second.Err() != nil {
		t.Errorf("Err after Close = %v, %v; want nil", first.Err(), second.Err())
	}
}

// stillWindow is the window of appID once sway tiled it to the output: the
// streams of it open then, so that the window is still under them.
func stillWindow(t *testing.T, c *capture.Client, appID string) capture.Toplevel {
	t.Helper()
	target := findToplevel(t, c, appID)
	out := c.Outputs()[0]
	wltest.Eventually(t, "the window tiled to the output", func() error {
		f, err := c.CaptureToplevel(target, capture.Options{})
		if err != nil {
			return err
		}
		if f.Width != int(out.Width) || f.Height != int(out.Height) {
			return fmt.Errorf("the window is %dx%d, the output %dx%d", f.Width, f.Height, out.Width, out.Height)
		}
		return nil
	})
	return target
}

// A fill that stops reading a still window's shared capture frees the window
// for the next session opened on it: sway sends a still window's frame to a
// session alone on it, so a session opened once the capture let go gets the
// frame at once. A GPU stream going back to its own session after the still
// refresh relies on it.
func TestHeadlessAStoppedFillFreesAStillWindowForTheNextSession(t *testing.T) {
	wltest.Require(t)
	const appID = "dev.stubbe.lys.ui.sharetest"
	p := wltest.NewPainter(t)
	p.Window(appID, "shared window", 200, 120, fillGreen)
	p.Run()
	c := captureClient(t)
	if !c.HasToplevelCapture() {
		t.Fatal("sway offers ext toplevel capture")
	}
	target := stillWindow(t, c, appID)
	s, err := capture.OpenToplevelStream(target.Identifier, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	fill := capture.NewSharedFill(s)
	fill.Start()
	info := s.Info()
	dst := make([]byte, info.Stride*info.Height)
	wltest.Eventually(t, "the shared capture's frame of the still window", func() error {
		if _, ok := fill.Fill(dst); !ok {
			return errors.New("no frame yet")
		}
		return nil
	})
	fill.Stop()
	// The session opens on a client of its own, which it closes once its
	// frame came: a session that waits for a change holds its client.
	captured := make(chan error, 1)
	go func() { captured <- captureOnItsOwnClient(appID) }()
	if err := waittest.For(t, captured, "a session opened once the capture let go to get the still window's frame"); err != nil {
		t.Fatal(err)
	}
}

// A fill that another stream's reader shared the window's capture with is
// alone on it once that stream closes, and a Stop then frees the still window
// for the next session opened on it, as when it read alone from the start: a
// GPU stream that fell back to the shared capture goes back to its own session
// at the window's next change.
func TestHeadlessAFillLeftAloneFreesTheWindowWhenItStops(t *testing.T) {
	wltest.Require(t)
	const appID = "dev.stubbe.lys.ui.sharetest"
	p := wltest.NewPainter(t)
	p.Window(appID, "shared window", 200, 120, fillGreen)
	p.Run()
	c := captureClient(t)
	if !c.HasToplevelCapture() {
		t.Fatal("sway offers ext toplevel capture")
	}
	target := stillWindow(t, c, appID)
	s, err := capture.OpenToplevelStream(target.Identifier, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	other, err := capture.OpenToplevelStream(target.Identifier, capture.CursorPainted)
	if err != nil {
		t.Fatal(err)
	}
	var frame capture.StreamFrame
	wltest.Eventually(t, "the other stream's frame of the still window", func() error {
		if !other.Latest(&frame) {
			return errors.New("no frame yet")
		}
		return nil
	})
	fill := capture.NewSharedFill(s)
	fill.Start()
	info := s.Info()
	dst := make([]byte, info.Stride*info.Height)
	if _, ok := fill.Fill(dst); !ok {
		t.Fatal("a fill joining a running capture found no frame")
	}
	if fill.Alone() {
		t.Fatal("a fill is alone on a capture another stream reads")
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	if !fill.Alone() {
		t.Fatal("a fill whose fellow stream closed is not alone")
	}
	fill.Stop()
	captured := make(chan error, 1)
	go func() { captured <- captureOnItsOwnClient(appID) }()
	if err := waittest.For(t, captured, "a session opened once the capture let go to get the still window's frame"); err != nil {
		t.Fatal(err)
	}
}

// captureOnItsOwnClient captures the window of appID once, through a session
// on a client of its own, closed when the frame came.
func captureOnItsOwnClient(appID string) error {
	c, err := capture.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	tls, err := c.Toplevels()
	if err != nil {
		return err
	}
	for _, tl := range tls {
		if tl.AppID == appID {
			_, err := c.CaptureToplevel(tl, capture.Options{})
			return err
		}
	}
	return fmt.Errorf("no window of %s among %d", appID, len(tls))
}
