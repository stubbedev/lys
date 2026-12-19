package capture_test

import (
	"errors"
	"fmt"
	"image"
	"image/color"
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
	s := openWindowStream(t, target, capture.CursorHidden)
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
		frame := latestFrame(t, s, "a frame of a still window")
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
	s := openWindowStream(t, target, capture.CursorHidden)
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
	s := openWindowStream(t, target, capture.CursorHidden)
	other := openWindowStream(t, target, capture.CursorPainted)
	latestFrame(t, other, "the other stream's frame of the still window")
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

// openWindowStream opens a stream of the window, closed at cleanup.
func openWindowStream(t *testing.T, target capture.Toplevel, cursor capture.CursorMode) *capture.Stream {
	t.Helper()
	s, err := capture.OpenToplevelStream(target.Identifier, cursor)
	if err != nil {
		t.Fatalf("open a stream of window %q: %v", target.Identifier, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// latestFrame waits for s's latest frame.
func latestFrame(t *testing.T, s *capture.Stream, what string) capture.StreamFrame {
	t.Helper()
	var frame capture.StreamFrame
	wltest.Eventually(t, what, func() error {
		if !s.Latest(&frame) {
			return errors.New("no frame yet")
		}
		return nil
	})
	return frame
}

// gpuShare is a window share into GPU buffers as the portal streams it: a
// zero-copy session of its own on a client of its own while it holds the
// window, and a stream of the window's shared capture, which fills its buffer
// by upload once its session is refused or revoked.
type gpuShare struct {
	client  *capture.Client
	session *capture.DmabufSession
	stream  *capture.Stream
	buf     gpuTarget
}

// openZeroCopyShare opens a share of the still window of appID that takes the
// window zero-copy, and waits for its session's first frame: a session alone
// on a still window gets it without the window changing. Its stream opens
// first, as the portal's does, and holds nothing on the window until read.
func openZeroCopyShare(t *testing.T, appID string) gpuShare {
	t.Helper()
	c := captureClient(t)
	target := findToplevel(t, c, appID)
	stream := openWindowStream(t, target, capture.CursorHidden)
	s, formats := openDmabufSession(t, c, target)
	share := gpuShare{client: c, session: s, stream: stream, buf: allocate(t, c, formats)}
	if err := awaitCapture(t, s, share.buf.imported, nil); err != nil {
		t.Fatalf("the zero-copy frame of the still window: %v", err)
	}
	wantColor(t, share.buf, fillGreen)
	return share
}

// openRefusedShare opens a share into GPU buffers of the window of appID,
// whose zero-copy session the window's shared capture refuses: its buffer is
// allocated in the layouts of that capture's session, and filled from it.
func openRefusedShare(t *testing.T, appID string, cursor capture.CursorMode) (gpuShare, *capture.SharedFill) {
	t.Helper()
	c := captureClient(t)
	target := findToplevel(t, c, appID)
	if _, err := c.OpenDmabufSession(target, cursor); !errors.Is(err, capture.ErrSourceClaimed) {
		t.Fatalf("a zero-copy session of a window another stream captures opened with %v, want ErrSourceClaimed", err)
	}
	stream := openWindowStream(t, target, cursor)
	formats, err := stream.DmabufFormats()
	if err != nil {
		t.Fatalf("the layouts of the shared capture's session: %v", err)
	}
	share := gpuShare{client: c, stream: stream, buf: allocate(t, c, formats)}
	return share, startFill(t, stream)
}

// startFill starts a fill of buffers from s's frames, stopped at cleanup.
func startFill(t *testing.T, s *capture.Stream) *capture.SharedFill {
	t.Helper()
	fill := capture.NewSharedFill(s)
	fill.Start()
	t.Cleanup(fill.Stop)
	return fill
}

// wantRevoked fails unless the share's zero-copy session was revoked: its
// next capture ends at once with ErrRevoked.
func wantRevoked(t *testing.T, share gpuShare) {
	t.Helper()
	if err := awaitCapture(t, share.session, share.buf.imported, nil); !errors.Is(err, capture.ErrRevoked) {
		t.Fatalf("the zero-copy share's capture after another stream took the window = %v, want ErrRevoked", err)
	}
}

// wantUploaded clears the share's buffer, then fills it from fill and uploads
// that into it, as the portal's GPU stream on the shared capture does, until
// it shows the window: a frame the fill gave, not one the buffer held.
func wantUploaded(t *testing.T, fill *capture.SharedFill, buf gpuTarget, what string) {
	t.Helper()
	info := fill.Info()
	staging := make([]byte, info.Stride*info.Height)
	whole := []image.Rectangle{image.Rect(0, 0, info.Width, info.Height)}
	if err := buf.buf.Upload(whole, info.Stride, staging); err != nil {
		t.Fatalf("clear the buffer: %v", err)
	}
	wltest.Eventually(t, what, func() error {
		filled, ok := fill.Fill(staging)
		if !ok {
			return errors.New("no frame to fill the buffer from yet")
		}
		rects := make([]image.Rectangle, len(filled))
		for i, r := range filled {
			rects[i] = r.Rectangle()
		}
		if err := buf.buf.Upload(rects, info.Stride, staging); err != nil {
			return fmt.Errorf("upload the filled rects %v: %w", rects, err)
		}
		return centerColor(buf, fillGreen)
	})
}

// wantColor fails unless the center of buf reads want.
func wantColor(t *testing.T, buf gpuTarget, want color.RGBA) {
	t.Helper()
	if err := centerColor(buf, want); err != nil {
		t.Fatal(err)
	}
}

// centerColor checks the center pixel of buf.
func centerColor(buf gpuTarget, want color.RGBA) error {
	img, err := buf.buf.ReadPixels()
	if err != nil {
		return fmt.Errorf("read the buffer back: %w", err)
	}
	b := img.Bounds()
	return wltest.WantColor(img, b.Dx()/2, b.Dy()/2, want)
}

// A second share into GPU buffers of a still window gets the window's frame
// without the window changing, whichever pointer it asks for, and the first
// share, which held the window zero-copy, goes on with the window's frames
// from the shared capture: the second's session is refused, and its fill
// revokes the first's, so that the shared capture is the window's one session
// and gets the still window's frame.
func TestHeadlessASecondGPUShareOfAStillWindowGetsItsFrameAtOnce(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second capture.CursorMode
	}{
		{"the same cursor mode", capture.CursorHidden},
		{"the other cursor mode", capture.CursorPainted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wltest.Require(t)
			const appID = "dev.stubbe.lys.ui.gpushare"
			p := wltest.NewPainter(t)
			p.Window(appID, "shared window", 200, 120, fillGreen)
			p.Run()
			stillWindow(t, captureClient(t), appID)
			first := openZeroCopyShare(t, appID)
			second, fill := openRefusedShare(t, appID, tc.second)
			wantUploaded(t, fill, second.buf, "the second share's frame of the still window")
			wantRevoked(t, first)
			wantUploaded(t, startFill(t, first.stream), first.buf, "the first share's frame of the still window after the second took it")
			for _, s := range []*capture.Stream{first.stream, second.stream} {
				if s.Err() != nil {
					t.Errorf("a share's stream ended: %v", s.Err())
				}
			}
		})
	}
}

// A still window's share refreshes from the shared capture while another
// share of the window reads it: the share's own session had no frame to give
// and was closed, the other share gets the window's frame without it
// changing, the refresh fills the share's buffer again, and the window stays
// the shared capture's, so the share's session back is refused.
func TestHeadlessAStillWindowRefreshesDuringAnotherShare(t *testing.T) {
	wltest.Require(t)
	const appID = "dev.stubbe.lys.ui.refreshshare"
	p := wltest.NewPainter(t)
	p.Window(appID, "shared window", 200, 120, fillGreen)
	p.Run()
	stillWindow(t, captureClient(t), appID)
	share := openZeroCopyShare(t, appID)
	if err := share.session.Close(); err != nil {
		t.Fatal(err)
	}
	fill := startFill(t, share.stream)
	wantUploaded(t, fill, share.buf, "the refresh's frame of the still window")
	other := openWindowStream(t, findToplevel(t, share.client, appID), capture.CursorPainted)
	latestFrame(t, other, "the other share's frame of the still window")
	wantUploaded(t, fill, share.buf, "the refresh's frame while the other share reads the window")
	fill.Stop()
	if _, err := share.client.OpenDmabufSession(findToplevel(t, share.client, appID), capture.CursorHidden); !errors.Is(err, capture.ErrSourceClaimed) {
		t.Fatalf("the share's zero-copy session back while another share reads the window opened with %v, want ErrSourceClaimed", err)
	}
	fill.Start()
	wantUploaded(t, fill, share.buf, "the refresh's frame once the share's session back was refused")
	latestFrame(t, other, "the other share's frame after the refresh")
	if other.Err() != nil || share.stream.Err() != nil {
		t.Fatalf("a share's stream ended: %v, %v", other.Err(), share.stream.Err())
	}
}

// The window's shared capture ends with the last stream of it: until then a
// zero-copy session of the window is refused, and once it closed, the
// capture's session and claim are gone, so a zero-copy session opens and
// gets the still window's frame at once, which it would wait for beside
// another session.
func TestHeadlessTheSharedCaptureStopsWithItsLastStream(t *testing.T) {
	wltest.Require(t)
	const appID = "dev.stubbe.lys.ui.lastshare"
	p := wltest.NewPainter(t)
	p.Window(appID, "shared window", 200, 120, fillGreen)
	p.Run()
	stillWindow(t, captureClient(t), appID)
	share := openZeroCopyShare(t, appID)
	other := openWindowStream(t, findToplevel(t, share.client, appID), capture.CursorPainted)
	latestFrame(t, other, "the other share's frame of the still window")
	wantRevoked(t, share)
	wantUploaded(t, startFill(t, share.stream), share.buf, "the revoked share's frame of the still window")
	c := captureClient(t)
	target := findToplevel(t, c, appID)
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.OpenDmabufSession(target, capture.CursorHidden); !errors.Is(err, capture.ErrSourceClaimed) {
		t.Fatalf("a zero-copy session while a stream still reads the window opened with %v, want ErrSourceClaimed", err)
	}
	if err := share.stream.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := c.OpenDmabufSession(target, capture.CursorHidden)
	if err != nil {
		t.Fatalf("a zero-copy session once the window's last stream closed: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	formats, err := s.Formats()
	if err != nil {
		t.Fatal(err)
	}
	buf := allocate(t, c, formats)
	if err := awaitCapture(t, s, buf.imported, nil); err != nil {
		t.Fatalf("the still window's frame once its shared capture stopped: %v", err)
	}
	wantColor(t, buf, fillGreen)
}
