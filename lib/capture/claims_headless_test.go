package capture_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/capture"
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
	s, err := capture.OpenToplevelStream(target.Identifier, false)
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
	target := findToplevel(t, c, appID)

	// sway tiles the window to the output: the streams open once it has, so
	// that the window is still under them.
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
	first, err := capture.OpenToplevelStream(target.Identifier, false)
	if err != nil {
		t.Fatal(err)
	}
	// The window is still from here on: nothing repaints it, so a capture
	// that waited for a change would never send a frame.
	second, err := capture.OpenToplevelStream(target.Identifier, true)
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
