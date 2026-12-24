package launcher

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

// pastes counts the pastes the surface sends, on the loop.
func pastes(h *harness) *int {
	n := 0
	h.s.d.Paste = func() error {
		h.s.d.Invoke(func() { n++ })
		return nil
	}
	return &n
}

// clipboardSession opens `-show clipboard` over two entries, the newest
// selected.
func clipboardSession(t *testing.T) (*harness, *launcherClipboard, <-chan launcheripc.ServerFrame, *int) {
	t.Helper()
	return clipboardSessionWith(t, launcheripc.SessionOptions{})
}

func clipboardSessionWith(t *testing.T, opts launcheripc.SessionOptions) (*harness, *launcherClipboard, <-chan launcheripc.ServerFrame, *int) {
	t.Helper()
	h := newHarness(t)
	clip := newLauncherClipboard(t, h.own, [2]string{mediatype.Text, "older"}, [2]string{mediatype.Text, "newest"})
	h.s.d.Clipboard = clip
	n := pastes(h)
	mode := "clipboard"
	opts.Mode = &mode
	_, reply := h.open(opts, false)
	h.until("the rows", func() bool { return h.s.cur != nil && h.s.cur.win != nil && h.s.model.len() == 2 })
	return h, clip, reply, n
}

// newestID is the id of the history's newest entry.
func newestID(c *launcherClipboard) uint64 {
	snap := c.Entries()
	defer snap.Release()
	return snap.Entries()[0].ID
}

// Enter puts the entry on both selections and pastes it into the window
// the launcher leaves focused, once the surface has gone.
func TestEnterPastesTheClipboardEntry(t *testing.T) {
	h, clip, reply, n := clipboardSession(t)
	win := h.windows[0]
	timers := len(h.timers)
	h.key("Return")
	if f := h.frame(reply); f.Type != launcheripc.FrameResult {
		t.Fatalf("frame %+v, want a result", f)
	}
	if !slices.Equal(clip.pasted, []uint64{newestID(clip)}) || len(clip.copied) != 0 {
		t.Fatalf("restored for a paste %v, copied %v; want the newest entry for a paste", clip.pasted, clip.copied)
	}
	h.until("the surface closing", func() bool { return win.closed })
	if *n != 0 {
		t.Fatal("pasted before the focus could return")
	}
	if len(h.timers) != timers+1 || h.timers[timers].d != typeSettle {
		t.Fatalf("timers %d, was %d: the paste does not wait for the focus", len(h.timers), timers)
	}
	h.timers[timers].fn()
	h.until("the paste", func() bool { return *n == 1 })
}

// The alternate accept only puts the entry back.
func TestShiftEnterOnlyCopiesTheClipboardEntry(t *testing.T) {
	h, clip, reply, n := clipboardSession(t)
	timers := len(h.timers)
	h.key("Shift+Return")
	h.frame(reply)
	if !slices.Equal(clip.copied, []uint64{newestID(clip)}) || len(clip.pasted) != 0 {
		t.Fatalf("copied %v, restored for a paste %v; want the newest entry copied", clip.copied, clip.pasted)
	}
	for _, tm := range h.timers[timers:] {
		tm.fn()
	}
	h.loop.pump()
	if *n != 0 {
		t.Errorf("pasted %d times on a copy", *n)
	}
}

// Dismissing the launcher pastes nothing and restores nothing.
func TestDismissingTheClipboardPastesNothing(t *testing.T) {
	h, clip, reply, n := clipboardSession(t)
	timers := len(h.timers)
	h.key("Escape")
	if f := h.frame(reply); f.Type != launcheripc.FrameCancelled {
		t.Fatalf("frame %+v, want a cancel", f)
	}
	for _, tm := range h.timers[timers:] {
		tm.fn()
	}
	h.loop.pump()
	if *n != 0 || len(clip.pasted) != 0 || len(clip.copied) != 0 {
		t.Errorf("a dismissal pasted %d times, restored %v for a paste and copied %v", *n, clip.pasted, clip.copied)
	}
}

// clipboardPanel is the search panel's clipboard history, opened from
// its picker row.
func clipboardPanel(t *testing.T) (*panelHarness, *launcherClipboard, <-chan launcheripc.ServerFrame, *int) {
	t.Helper()
	h := newPanelHarness(t)
	clip := newLauncherClipboard(t, h.own, [2]string{mediatype.Text, "older"}, [2]string{mediatype.Text, "newest"})
	h.cfg.Launcher.Search.Providers = append(h.cfg.Launcher.Search.Providers, config.SearchClipboard)
	deps := h.s.d.Search
	h.s.d.Search = func() search.Deps {
		d := deps()
		d.Clipboard = clip
		return d
	}
	n := pastes(h.harness)
	p, reply := h.openPanel()
	h.typed(p, "cliphist")
	h.until("the clipboard history's row", func() bool { return p.selectedTitle() == shelllocale.T("launcher-picker-clipboard") })
	h.key("Return")
	h.until("the history", func() bool { return p.depth == 1 && len(p.rowTitles()) == 2 })
	return h, clip, reply, n
}

func TestEnterInThePanelsClipboardHistoryPastes(t *testing.T) {
	h, clip, reply, n := clipboardPanel(t)
	win := h.harness.windows[len(h.harness.windows)-1]
	h.key("Return")
	h.frame(reply)
	if len(clip.pasted) != 1 || len(clip.copied) != 0 {
		t.Fatalf("restored for a paste %v, copied %v", clip.pasted, clip.copied)
	}
	h.until("the surface closing", func() bool { return win.closed })
	if *n != 0 {
		t.Fatal("pasted before the focus could return")
	}
	h.timers[len(h.timers)-1].fn()
	h.until("the paste", func() bool { return *n == 1 })
}

func TestCtrlEnterInThePanelsClipboardHistoryOnlyCopies(t *testing.T) {
	h, clip, reply, n := clipboardPanel(t)
	timers := len(h.timers)
	h.key("Control+Return")
	h.frame(reply)
	if len(clip.copied) != 1 || len(clip.pasted) != 0 {
		t.Fatalf("copied %v, restored for a paste %v", clip.copied, clip.pasted)
	}
	for _, tm := range h.timers[timers:] {
		tm.fn()
	}
	h.loop.pump()
	if *n != 0 {
		t.Errorf("pasted %d times on a copy", *n)
	}
}
