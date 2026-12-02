package harness

import (
	"errors"
	"image"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

var (
	launcherColor     = [3]byte{0, 0xff, 0}
	quickLookColor    = [3]byte{0, 0, 0xff}
	notificationColor = [3]byte{0xff, 0, 0xff}
)

func fill(c [3]byte) testclient.Painter { return testclient.Fill(c[2], c[1], c[0]) }

func launcherOverlay(c *testclient.Client) *testclient.Window {
	return c.Layer(testclient.LayerSpec{
		Layer:         cwlr.ZwlrLayerShellV1LayerOverlay,
		Anchor:        cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorBottom | cwlr.ZwlrLayerSurfaceV1AnchorLeft | cwlr.ZwlrLayerSurfaceV1AnchorRight,
		Interactivity: cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityExclusive,
		Namespace:     "lys-shell-launcher",
	}, fill(launcherColor))
}

func quickLook(c *testclient.Client, title string) *testclient.Window {
	return c.WindowWith(title, fill(quickLookColor), func(w *testclient.Window) error {
		return w.Toplevel.SetAppID(wmipc.QuickLookAppID)
	})
}

func shut(t *testing.T, c *testclient.Client, w *testclient.Window) {
	t.Helper()
	if err := errors.Join(w.Destroy(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
}

func floatRect(c *compositor.Compositor, title string) (image.Rectangle, bool) {
	for _, w := range c.Snapshot().Windows {
		if w.Title == title && w.Floating {
			return image.Rect(w.Rect.X, w.Rect.Y, w.Rect.X+w.Rect.Width, w.Rect.Y+w.Rect.Height), true
		}
	}
	return image.Rectangle{}, false
}

func floatingAt(title string, want image.Rectangle) func(*headless.Backend, *compositor.Compositor) bool {
	return func(_ *headless.Backend, c *compositor.Compositor) bool {
		r, ok := floatRect(c, title)
		return ok && r == want
	}
}

func quickLookHarness(t *testing.T, modes ...backend.Mode) *Harness {
	t.Helper()
	return StartWith(t, withBinds(t,
		bindSpec{chord: "SUPER + mouse:272", action: "movewindow"},
		bindSpec{chord: "SUPER + mouse:273", action: "resizewindow"},
	), modes...)
}

func TestQuickLookFloatsCentredAboveTheLauncherAndMovesAndResizesThere(t *testing.T) {
	t.Parallel()
	h := quickLookHarness(t, small)
	c := testclient.Connect(t, h.Socket())
	app := c.Window("files", testclient.Fill(0, 0, 0xff))
	c.DispatchUntil("the file manager to map", app.Mapped)
	launcher := launcherOverlay(c)
	c.DispatchUntil("the launcher to map", launcher.Mapped)
	h.Eventually("the launcher over the file manager", showing(60, 30, launcherColor))

	look := quickLook(c, "look")
	c.DispatchUntil("Quick Look to map", look.Mapped)
	if look.Logical != image.Pt(64, 64) {
		t.Fatalf("Quick Look was sized %v; it picks its own size", look.Logical)
	}
	h.Eventually("Quick Look floating, centred on the output", floatingAt("look", image.Rect(48, 18, 112, 82)))
	h.Eventually("Quick Look drawn over the launcher", showing(60, 30, quickLookColor))
	h.Eventually("the launcher around it", showing(5, 5, launcherColor))

	drag := mouseDrag(t, h)
	drag(btnLeft, image.Pt(80, 50), image.Pt(100, 60))
	h.Eventually("Quick Look moved by the drag", floatingAt("look", image.Rect(68, 28, 132, 92)))
	drag(btnRight, image.Pt(120, 80), image.Pt(130, 85))
	c.DispatchUntil("Quick Look resized by the drag", func() bool { return look.Logical == image.Pt(74, 69) })
	h.Eventually("Quick Look resized in place", floatingAt("look", image.Rect(68, 28, 142, 97)))
	h.Eventually("the launcher where Quick Look was", showing(55, 25, launcherColor))

	shut(t, c, look)
	h.Eventually("Quick Look closed", showing(100, 60, launcherColor))
	again := quickLook(c, "again")
	c.DispatchUntil("the next Quick Look to map", again.Mapped)
	if again.Logical != image.Pt(64, 64) {
		t.Fatalf("the next Quick Look was sized %v, want the 64x64 its client asks for: the size a window was resized to never carries to the next item", again.Logical)
	}
	h.Eventually("the next Quick Look centred where the last one was left", floatingAt("again", image.Rect(73, 30, 137, 94)))
	h.Eventually("the next Quick Look over the launcher", showing(100, 60, quickLookColor))
}

func TestQuickLookStaysUnderNotificationsAndTheLockAndLeavesTheKeysToTheLauncher(t *testing.T) {
	t.Parallel()
	h := quickLookHarness(t, small)
	c := testclient.Connect(t, h.Socket())
	_, in := c.Seat()
	launcher := launcherOverlay(c)
	in.Name(launcher.Surface, "launcher")
	c.DispatchUntil("the launcher to map", launcher.Mapped)
	c.DispatchUntil("the keyboard on the launcher", func() bool { return slices.Contains(in.Log, "kb_enter launcher") })
	look := quickLook(c, "look")
	in.Name(look.Surface, "look")
	c.DispatchUntil("Quick Look to map", look.Mapped)
	h.Eventually("Quick Look over the launcher", showing(60, 30, quickLookColor))
	note := c.Layer(testclient.LayerSpec{
		Layer:         cwlr.ZwlrLayerShellV1LayerOverlay,
		Anchor:        cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorRight,
		Size:          image.Pt(60, 30),
		Interactivity: cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityOnDemand,
		Namespace:     "lys-shell-notification-popup",
	}, fill(notificationColor))
	c.DispatchUntil("the notification to map", note.Mapped)
	h.Eventually("the notification over Quick Look", showing(105, 20, notificationColor))
	h.Eventually("Quick Look beside it", showing(60, 30, quickLookColor))

	h.click(0, 60, 40, btnLeft)
	c.DispatchUntil("the click on Quick Look", func() bool {
		return slices.ContainsFunc(in.Log, func(e string) bool { return strings.HasPrefix(e, "enter look") })
	})
	c.Sync()
	if slices.ContainsFunc(in.Log, func(e string) bool { return strings.HasPrefix(e, "kb_enter look") }) || slices.Contains(in.Log, "kb_leave launcher") {
		t.Fatalf("a click on Quick Look took the keyboard from the launcher's exclusive grab: %v", in.Log)
	}

	l := lockSession(t, h)
	l.seen("locked")
	l.cover(small.Size, 0, 0xff, 0xff)
	h.Eventually("the lock over Quick Look", showing(60, 30, [3]byte{0xff, 0xff, 0}))
	h.Eventually("the lock over the notification", showing(105, 20, [3]byte{0xff, 0xff, 0}))
	if err := errors.Join(l.lock.UnlockAndDestroy(), l.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("Quick Look back over the launcher once unlocked", showing(60, 30, quickLookColor))
}

func TestAnotherFloatingWindowStaysUnderTheLauncherAndOpensCentredAgain(t *testing.T) {
	t.Parallel()
	h := quickLookHarness(t, small)
	c := testclient.Connect(t, h.Socket())
	app := c.Window("files", testclient.Fill(0, 0, 0xff))
	c.DispatchUntil("the file manager to map", app.Mapped)
	dialog := c.Dialog(app, "dialog", fill(quickLookColor))
	c.DispatchUntil("the dialog to map", dialog.Mapped)
	h.Eventually("the dialog floating, centred", floatingAt("dialog", image.Rect(48, 18, 112, 82)))
	mouseDrag(t, h)(btnLeft, image.Pt(80, 50), image.Pt(100, 60))
	h.Eventually("the dialog moved by the drag", floatingAt("dialog", image.Rect(68, 28, 132, 92)))
	shut(t, c, dialog)
	again := c.Dialog(app, "again", fill(quickLookColor))
	c.DispatchUntil("the next dialog to map", again.Mapped)
	h.Eventually("the next dialog centred, not where the last one was left", floatingAt("again", image.Rect(48, 18, 112, 82)))

	launcher := launcherOverlay(c)
	c.DispatchUntil("the launcher to map", launcher.Mapped)
	h.Eventually("the launcher over the dialog", showing(60, 30, launcherColor))
}

func TestARuleKeepsQuickLookUnderTheLayersAndForgetsWhereItWas(t *testing.T) {
	t.Parallel()
	off := false
	h := StartWith(t, func(cfg *compositor.Config) {
		withBinds(t, bindSpec{chord: "SUPER + mouse:272", action: "movewindow"})(cfg)
		quick := regexp.MustCompile("^" + regexp.QuoteMeta(wmipc.QuickLookAppID) + "$")
		cfg.Rules = []wm.Rule{{Match: wm.Match{AppID: quick}, Remember: &off, AboveLayers: &off}}
	}, small)
	c := testclient.Connect(t, h.Socket())
	look := quickLook(c, "look")
	c.DispatchUntil("Quick Look to map", look.Mapped)
	h.Eventually("Quick Look still floating, centred", floatingAt("look", image.Rect(48, 18, 112, 82)))
	mouseDrag(t, h)(btnLeft, image.Pt(80, 50), image.Pt(100, 60))
	h.Eventually("Quick Look moved by the drag", floatingAt("look", image.Rect(68, 28, 132, 92)))
	shut(t, c, look)
	again := quickLook(c, "again")
	c.DispatchUntil("the next Quick Look to map", again.Mapped)
	h.Eventually("the next Quick Look centred again", floatingAt("again", image.Rect(48, 18, 112, 82)))
	launcher := launcherOverlay(c)
	c.DispatchUntil("the launcher to map", launcher.Mapped)
	h.Eventually("the launcher over Quick Look", showing(60, 30, launcherColor))
}

func TestQuickLookOpensOnThePointersOutputThenOnTheOutputItWasLeftOn(t *testing.T) {
	t.Parallel()
	h := quickLookHarness(t, small, small)
	c := testclient.Connect(t, h.Socket())
	h.pointerOnOutput(1)
	look := quickLook(c, "look")
	c.DispatchUntil("Quick Look to map", look.Mapped)
	second := image.Rect(160, 0, 320, 100)
	h.Eventually("Quick Look centred on the second output", floatingAt("look", wm.Centered(second, image.Pt(64, 64))))
	h.settled(c, "Quick Look on the second output's workspace", func(w ipc.Window) bool { return w.Output == "HEADLESS-2" }, "look")
	h.Eventually("Quick Look drawn on the second output", showingOn(1, 80, 30, quickLookColor))
	shut(t, c, look)
	h.pointerOnOutput(0)
	again := quickLook(c, "again")
	c.DispatchUntil("the next Quick Look to map", again.Mapped)
	h.Eventually("the next Quick Look on the second output, where the last one was", floatingAt("again", wm.Centered(second, image.Pt(64, 64))))
	h.settled(c, "the next Quick Look on the second output's workspace", func(w ipc.Window) bool { return w.Output == "HEADLESS-2" }, "again")
	h.Eventually("the next Quick Look drawn on the second output", showingOn(1, 80, 30, quickLookColor))
}
