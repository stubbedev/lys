package harness

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
)

const firefoxEnv = "LYS_WM_FIREFOX"

func popupOpener(t *testing.T) string {
	t.Helper()
	page, err := filepath.Abs(filepath.Join("testdata", "popup-opener.html"))
	if err != nil {
		t.Fatal(err)
	}
	return urischeme.File + page
}

func browserWindow(c *compositor.Compositor, title string) (wmipc.WindowDetails, bool) {
	for _, w := range windowsOf(c) {
		if strings.HasPrefix(w.Title, title) {
			return w, true
		}
	}
	return wmipc.WindowDetails{}, false
}

func centreOf(r image.Rectangle) image.Point {
	return r.Min.Add(r.Size().Div(2))
}

func (h *Harness) browserPopupFloatsOverItsOpener(browser string, c *Client) {
	h.t.Helper()
	var opener, popup wmipc.WindowDetails
	h.t.Cleanup(func() {
		if h.t.Failed() {
			h.t.Logf("%s: opener %q floating %v at %v, popup %q floating %v at %v\n%s", browser, opener.Title, opener.Floating, ipc.RectangleOf(opener.Rect), popup.Title, popup.Floating, ipc.RectangleOf(popup.Rect), c.Output())
		}
	})
	h.EventuallySlow(browser+"'s popup floating, centred over its tiled opener", func(_ *headless.Backend, comp *compositor.Compositor) bool {
		var found bool
		if opener, found = browserWindow(comp, "opener"); !found {
			return false
		}
		if popup, found = browserWindow(comp, "child popup"); !found {
			return false
		}
		within, over := ipc.RectangleOf(popup.Rect), ipc.RectangleOf(opener.Rect)
		offset := centreOf(within).Sub(centreOf(over))
		return popup.Floating && !opener.Floating && !comp.Holding() &&
			within.In(over) && within.Size() != over.Size() && offset.X*offset.X <= 1 && offset.Y*offset.Y <= 1
	})
	h.t.Logf("%s: the popup floats at %v over its opener at %v", browser, ipc.RectangleOf(popup.Rect), ipc.RectangleOf(opener.Rect))
}

func TestChromiumOpensAWindowOpenPopupFloating(t *testing.T) {
	if os.Getenv(chromiumEnv) != "1" {
		t.Skipf("set %s=1, with chromium on PATH, to open a window.open popup", chromiumEnv)
	}
	h := StartVulkan(t, func(*compositor.Config) {}, chromiumSlow)
	c := h.Run("chromium", "--ozone-platform=wayland", "--no-sandbox", "--no-first-run", "--no-default-browser-check", "--disable-popup-blocking",
		"--enable-logging=stderr", "--user-data-dir="+t.TempDir(), popupOpener(t))
	h.browserPopupFloatsOverItsOpener("Chromium", c)
}

func TestFirefoxOpensAWindowOpenPopupFloating(t *testing.T) {
	if os.Getenv(firefoxEnv) != "1" {
		t.Skipf("set %s=1, with firefox on PATH, to open a window.open popup", firefoxEnv)
	}
	t.Setenv("MOZ_ENABLE_WAYLAND", "1")
	profile := t.TempDir()
	prefs := strings.Join([]string{
		`user_pref("dom.disable_open_during_load", false);`,
		`user_pref("browser.shell.checkDefaultBrowser", false);`,
		`user_pref("browser.aboutwelcome.enabled", false);`,
		`user_pref("datareporting.policy.dataSubmissionEnabled", false);`,
		`user_pref("browser.startup.homepage_override.mstone", "ignore");`,
	}, "\n")
	if err := os.WriteFile(filepath.Join(profile, "user.js"), []byte(prefs), 0o600); err != nil {
		t.Fatal(err)
	}
	h := StartVulkan(t, func(*compositor.Config) {}, chromiumSlow)
	c := h.Run("firefox", "--no-remote", "--profile", profile, popupOpener(t))
	h.browserPopupFloatsOverItsOpener("Firefox", c)
}
