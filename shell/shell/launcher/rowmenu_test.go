package launcher

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/shell/service/launcheripc"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

// rightClick right-clicks at p through r and waits for the mode's
// answer: the entries of the menu that opened, nil when none did.
func (h *harness) rightClick(r *widget.Router, p widget.Point) []widget.MenuItem {
	h.t.Helper()
	return menutest.Opened(h.t, h.s.cur.views.box, func() {
		r.Press(evdev.BTNRight, p, 0, widget.NoInputTime)
		r.Release(evdev.BTNRight, p, widget.NoInputTime)
		h.until("the row's actions", func() bool { return h.s.cur.menuAsked == nil })
	})
}

// menuKey presses spec and waits for the mode's answer: the entries of
// the menu that opened, nil when none did, and whether the surface took
// the key.
func (h *harness) menuKey(spec string) ([]widget.MenuItem, bool) {
	h.t.Helper()
	took := false
	items := menutest.Opened(h.t, h.s.cur.views.box, func() {
		took = h.key(spec)
		h.until("the row's actions", func() bool { return h.s.cur.menuAsked == nil })
	})
	return items, took
}

func TestTheClipboardRowsMenuOffersItsActionsAndRunsThem(t *testing.T) {
	h, clip, reply, n := clipboardSession(t)
	h.pointAt(0)
	h.key("Down")
	items, _ := h.menuKey("Menu")
	want := []string{shelllocale.T("launcher-action-paste"), shelllocale.T("launcher-action-copy"), shelllocale.T("launcher-action-pin"), shelllocale.T("launcher-action-forget"), shelllocale.T("launcher-action-clear-unpinned")}
	if got := menutest.Labels(items); !slices.Equal(got, want) {
		t.Fatalf("the row's menu is %q, want %q", got, want)
	}
	menutest.Choose(t, items, shelllocale.T("launcher-action-copy"))
	h.frame(reply)
	snap := clip.history.Entries()
	defer snap.Release()
	if !slices.Equal(clip.copied, []uint64{snap.Entries()[1].ID}) || len(clip.pasted) != 0 || *n != 0 {
		t.Errorf("Copy copied %v and pasted %v, want the older entry copied alone", clip.copied, clip.pasted)
	}
}

func TestARightClickedRowOpensItsMenuWhereItWasClicked(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "alpha", "beta", "gamma")
	h.until("the rows", func() bool { return h.s.model.len() == 3 })
	r, p := h.pointAt(1)
	items := h.rightClick(r, p)
	if got := menutest.Labels(items); !slices.Equal(got, []string{shelllocale.T("launcher-action-choose")}) {
		t.Fatalf("the row's menu is %q, want Choose", got)
	}
	if h.s.sel != 1 {
		t.Errorf("the right click left row %d selected, want the row it opened on", h.s.sel)
	}
	menutest.Choose(t, items, shelllocale.T("launcher-action-choose"))
	if f := h.frame(reply); len(f.Selected) != 1 || f.Selected[0].Text != "beta" {
		t.Errorf("Choose answered %+v, want beta", f)
	}
}

func TestTheMenuKeysOpenTheSelectedRowsMenu(t *testing.T) {
	for _, key := range contextMenuKeyNames {
		t.Run(key, func(t *testing.T) {
			h := newHarness(t)
			_, reply := h.open(dmenu(), false, "alpha", "beta")
			h.until("the rows", func() bool { return h.s.model.len() == 2 })
			h.pointAt(0)
			h.key("Down")
			items, took := h.menuKey(key)
			if !took || !slices.Equal(menutest.Labels(items), []string{shelllocale.T("launcher-action-choose")}) {
				t.Fatalf("%s took the key %v and opened %q, want the selected row's Choose", key, took, menutest.Labels(items))
			}
			menutest.Choose(t, items, shelllocale.T("launcher-action-choose"))
			if f := h.frame(reply); len(f.Selected) != 1 || f.Selected[0].Text != "beta" {
				t.Errorf("Choose answered %+v, want beta", f)
			}
		})
	}
}

func TestTheMenuKeysWithoutARowReachTheEntry(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false)
	h.until("the session", func() bool { return h.s.cur != nil && h.s.cur.views != nil })
	if items, took := h.menuKey("Menu"); took || items != nil {
		t.Errorf("with no rows the Menu key was taken (%v) and opened %q; the entry's own menu is the one to open", took, menutest.Labels(items))
	}
}

func TestARightClickOnEmptySpaceOrAnActionlessRowOpensNothing(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "alpha")
	h.until("the rows", func() bool { return h.s.model.len() == 1 })
	v := h.s.cur.views
	r, _ := h.pointAt(0)
	list := v.List.Bounds()
	below := widget.Point{X: list.X + list.W/2, Y: list.Y + list.H - 1}
	if row := listRow(t, v, 0).Bounds(); below.Y < row.Y+row.H {
		t.Fatalf("the list %+v has no room below its row %+v", list, row)
	}
	r.Move(below)
	if items := h.rightClick(r, below); items != nil {
		t.Errorf("a right click below the rows opened %q", menutest.Labels(items))
	}

	keys := newHarness(t)
	mode := "keys"
	keys.open(launcheripc.SessionOptions{Mode: &mode}, false)
	keys.until("the rows", func() bool { return keys.s.cur != nil && keys.s.model.len() > 0 })
	r, p := keys.pointAt(0)
	if items := keys.rightClick(r, p); items != nil {
		t.Errorf("a right click on a keys row opened %q; the mode does nothing to its rows", menutest.Labels(items))
	}
}

func TestABoundSecondaryButtonRunsItsBindingInsteadOfTheMenu(t *testing.T) {
	h := newHarness(t)
	_, reply := h.open(dmenu(), false, "alpha", "beta")
	h.until("the rows", func() bool { return h.s.model.len() == 2 })
	h.s.cur.mouse = compileMouse([]config.LauncherBinding{{Action: "me-accept-entry", Keys: "MouseSecondary"}})
	r, p := h.pointAt(1)
	if items := menutest.Opened(t, h.s.cur.views.box, func() { r.Press(evdev.BTNRight, p, 0, widget.NoInputTime) }); items != nil {
		t.Errorf("a bound right click opened %q", menutest.Labels(items))
	}
	if f := h.frame(reply); len(f.Selected) != 1 || f.Selected[0].Text != "beta" {
		t.Errorf("the bound right click answered %+v, want beta accepted", f)
	}
}

func TestARowMenuAnsweredAfterAReloadOpensNothing(t *testing.T) {
	h := newHarness(t)
	h.open(dmenu(), false, "alpha", "beta")
	h.until("the rows", func() bool { return h.s.model.len() == 2 })
	r, p := h.pointAt(1)
	a := h.s.cur
	items := menutest.Opened(t, a.views.box, func() {
		r.Press(evdev.BTNRight, p, 0, widget.NoInputTime)
		a.stateGen++
		h.until("the row's actions", func() bool { return a.menuAsked == nil })
	})
	if items != nil {
		t.Errorf("a menu asked of an earlier list opened %q", menutest.Labels(items))
	}
}

func TestARowChosenFromItsMenuFiresTheAcceptHookExactlyAsItsKeyDoes(t *testing.T) {
	accepted := "acc"
	for _, tc := range []struct {
		entry, key string
		accepts    bool
	}{
		{"launcher-action-paste", "Return", true},
		{"launcher-action-copy", "Shift+Return", true},
		{"launcher-action-forget", "Alt+1", false},
		{"launcher-action-pin", "Alt+3", false},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			session := func() (*harness, string) {
				h, _, _, _ := clipboardSessionWith(t, launcheripc.SessionOptions{OnEntryAccepted: &accepted})
				h.pointAt(0)
				h.key("Down")
				return h, h.s.model.textAt(h.s.sel)
			}
			keyed, row := session()
			keyed.key(tc.key)
			chosen, _ := session()
			items, _ := chosen.menuKey("Menu")
			menutest.Choose(t, items, shelllocale.T(tc.entry))
			var want []string
			if tc.accepts {
				want = []string{accepted + ":" + row}
			}
			if !slices.Equal(keyed.hooks, want) {
				t.Errorf("%s fired %q, want %q", tc.key, keyed.hooks, want)
			}
			if !slices.Equal(chosen.hooks, keyed.hooks) {
				t.Errorf("choosing %s fired %q, want %q as %s does", shelllocale.T(tc.entry), chosen.hooks, keyed.hooks, tc.key)
			}
		})
	}
}

func TestADeleteFromTheKeysFiresNoAcceptHook(t *testing.T) {
	h := newHarness(t)
	accepted := "acc"
	opts := dmenu()
	opts.OnEntryAccepted = &accepted
	h.open(opts, false, "alpha", "beta")
	h.until("the rows", func() bool { return h.s.model.len() == 2 })
	h.key("Shift+Delete")
	if len(h.hooks) != 0 {
		t.Errorf("deleting a row fired %q", h.hooks)
	}
}
