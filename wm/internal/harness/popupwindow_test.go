package harness

import (
	"errors"
	"image"
	"regexp"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	ckd "github.com/stubbedev/lys/wm/internal/protocol/client/kdeserverdecoration"
	cxd "github.com/stubbedev/lys/wm/internal/protocol/client/xdgdecoration"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

var popupScreen = backend.Mode{Size: image.Pt(320, 200), RefreshMHz: 60000, Preferred: true}

const (
	clientSide = cxd.ZxdgToplevelDecorationV1ModeClientSide
	serverSide = cxd.ZxdgToplevelDecorationV1ModeServerSide
)

func popupConfig(more ...func(*compositor.Config)) func(*compositor.Config) {
	return func(cfg *compositor.Config) {
		ruled()(cfg)
		for _, f := range more {
			f(cfg)
		}
	}
}

func askingDecoration(c *testclient.Client, mode cxd.ZxdgToplevelDecorationV1Mode) func(*testclient.Window) error {
	return func(w *testclient.Window) error {
		m, err := cxd.NewZxdgDecorationManagerV1(c.Display, 1)
		if err != nil {
			return err
		}
		c.Bind(m)
		d, err := m.GetToplevelDecoration(decorationEvents{}, w.Toplevel)
		if err != nil {
			return err
		}
		return d.SetMode(mode)
	}
}

func chromiumPopupGeometry(w *testclient.Window) error {
	w.Geometry = func(logical image.Point) image.Rectangle { return image.Rectangle{Max: logical} }
	return errors.Join(w.XdgSurface.SetWindowGeometry(0, 0, 1, 1), w.Toplevel.SetMinSize(40, 30))
}

func decoratedWindow(c *testclient.Client, title string, setups ...func(*testclient.Window) error) *testclient.Window {
	w := c.WindowWith(title, fillBlue, func(w *testclient.Window) error {
		var errs []error
		for _, setup := range setups {
			errs = append(errs, setup(w))
		}
		return errors.Join(errs...)
	})
	w.AwaitMapped(title + " to map")
	return w
}

func (h *Harness) tiles(c *testclient.Client, title string) {
	h.t.Helper()
	h.settled(c, title+" tiled", func(w wmipc.WindowDetails) bool { return !w.Floating }, title)
}

func (h *Harness) floatsAt(c *testclient.Client, title string, at image.Rectangle) {
	h.t.Helper()
	var last wmipc.WindowDetails
	h.t.Cleanup(func() {
		if h.t.Failed() {
			h.t.Logf("%s last seen floating %v at %v", title, last.Floating, ipc.RectangleOf(last.Rect))
		}
	})
	h.settled(c, title+" floating at "+at.String(), func(w wmipc.WindowDetails) bool {
		last = w
		return w.Floating && ipc.RectangleOf(w.Rect) == at
	}, title)
}

func TestABrowserPopupOpensFloatingCentredOverItsOpenerAtTheSizeItChooses(t *testing.T) {
	t.Parallel()
	h := StartWith(t, popupConfig(), popupScreen)
	editor := testclient.Connect(t, h.Socket())
	c := testclient.Connect(t, h.Socket())
	decoratedWindow(editor, "editor", askingDecoration(editor, serverSide))
	decoratedWindow(c, "browser", askingDecoration(c, clientSide))
	h.settled(c, "the browser tiled beside the editor", func(w wmipc.WindowDetails) bool {
		return !w.Floating && ipc.RectangleOf(w.Rect) == image.Rect(160, 0, 320, 200)
	}, "browser")
	popup := decoratedWindow(c, "popup", askingDecoration(c, serverSide), chromiumPopupGeometry)
	h.floatsAt(c, "popup", image.Rect(208, 68, 272, 132))
	if popup.Logical != image.Pt(64, 64) {
		t.Fatalf("the popup was configured to %v; a geometry set before its first buffer is no size, so it chooses its own 64x64", popup.Logical)
	}
	h.tiles(c, "browser")
}

func TestAPopupWhoseOpenerHasNotMappedYetFloatsAndLeavesTheOpenerTiled(t *testing.T) {
	t.Parallel()
	h := StartWith(t, popupConfig(), popupScreen)
	c := testclient.Connect(t, h.Socket())
	opener := c.WindowWith("opener", fillBlue, func(w *testclient.Window) error {
		w.Answer = testclient.AnswerNever
		return askingDecoration(c, clientSide)(w)
	})
	decoratedWindow(c, "popup", askingDecoration(c, serverSide), chromiumPopupGeometry)
	h.floatsAt(c, "popup", image.Rect(128, 68, 192, 132))
	if err := opener.AnswerLatest(); err != nil {
		t.Fatal(err)
	}
	opener.AwaitMapped("opener to map")
	h.tiles(c, "opener")
}

func TestAFloatingPopupWindowCarriesATitlebarOnlyWhenItAsksForServerSideDecorations(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		opener, popup cxd.ZxdgToplevelDecorationV1Mode
		at            image.Rectangle
	}{
		"a browser popup asking for server-side decorations": {clientSide, serverSide, image.Rect(128, 68+barHeight/2, 192, 132+barHeight/2)},
		"a frameless window asking for client-side ones":     {serverSide, clientSide, image.Rect(128, 68, 192, 132)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := StartWith(t, popupConfig(titlebars), popupScreen)
			cl := testclient.Connect(t, h.Socket())
			decoratedWindow(cl, "main", askingDecoration(cl, c.opener))
			decoratedWindow(cl, "popup", askingDecoration(cl, c.popup))
			h.floatsAt(cl, "popup", c.at)
		})
	}
}

func TestAPopupWindowAskingThroughTheKDEDecorationAfterItsFirstCommitStillFloats(t *testing.T) {
	t.Parallel()
	h := StartWith(t, popupConfig(), popupScreen)
	c := testclient.Connect(t, h.Socket())
	m, err := ckd.NewOrgKdeKwinServerDecorationManager(c.Display, 1, kdeManagerModes{})
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(m)
	ask := func(w *testclient.Window, mode ckd.OrgKdeKwinServerDecorationMode) {
		d, err := m.Create(kdeModes{}, w.Surface)
		if err = errors.Join(err, d.RequestMode(uint32(mode))); err != nil {
			t.Fatal(err)
		}
	}
	firefox := c.Window("firefox", fillBlue)
	ask(firefox, ckd.OrgKdeKwinServerDecorationModeClient)
	firefox.AwaitMapped("firefox to map")
	popup := c.WindowWith("popup", fillGreen, func(w *testclient.Window) error {
		w.Answer = testclient.AnswerNever
		return nil
	})
	ask(popup, ckd.OrgKdeKwinServerDecorationModeServer)
	c.DispatchUntil("the popup configured again once it asked for server-side decorations", func() bool { return popup.Configures == 2 })
	if err := popup.AnswerLatest(); err != nil {
		t.Fatal(err)
	}
	popup.AwaitMapped("the popup to map")
	h.floatsAt(c, "popup", image.Rect(128, 68, 192, 132))
	h.tiles(c, "firefox")
}

type kdeManagerModes struct{}

func (kdeManagerModes) DefaultMode(*ckd.OrgKdeKwinServerDecorationManager, uint32) error { return nil }

type kdeModes struct{}

func (kdeModes) Mode(*ckd.OrgKdeKwinServerDecoration, uint32) error { return nil }

func TestWindowsThatDoNotSetThemselvesApartFromTheirClientsFirstWindowTile(t *testing.T) {
	t.Parallel()
	tileRule := wm.Rule{Match: wm.Match{Title: regexp.MustCompile(`^second$`)}, Mode: wm.RuleTile}
	asking := func(mode cxd.ZxdgToplevelDecorationV1Mode) *cxd.ZxdgToplevelDecorationV1Mode { return &mode }
	for name, c := range map[string]struct {
		configure   func(*compositor.Config)
		otherClient bool
		second      *cxd.ZxdgToplevelDecorationV1Mode
	}{
		"the same mode as the first window":        {nil, false, asking(clientSide)},
		"no mode at all":                           {nil, false, nil},
		"another mode, from another client":        {nil, true, asking(serverSide)},
		"another mode, under a rule that tiles it": {func(cfg *compositor.Config) { cfg.Rules = []wm.Rule{tileRule} }, false, asking(serverSide)},
		"another mode, with popup windows off":     {func(cfg *compositor.Config) { cfg.WM.FloatPopupWindows = false }, false, asking(serverSide)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var configure []func(*compositor.Config)
			if c.configure != nil {
				configure = append(configure, c.configure)
			}
			h := StartWith(t, popupConfig(configure...), popupScreen)
			first := testclient.Connect(t, h.Socket())
			decoratedWindow(first, "first", askingDecoration(first, clientSide))
			h.tiles(first, "first")
			second := first
			if c.otherClient {
				second = testclient.Connect(t, h.Socket())
			}
			var setups []func(*testclient.Window) error
			if c.second != nil {
				setups = append(setups, askingDecoration(second, *c.second))
			}
			decoratedWindow(second, "second", setups...)
			h.tiles(second, "second")
			h.tiles(first, "first")
		})
	}
}
