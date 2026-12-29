package panes

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

// window is three panes, each with something for the keyboard.
type window struct {
	*Panes
	t          *testing.T
	remembered Remembered
	narrow     bool
	focused    string
	in         map[string]widget.Widget
}

func newWindow(t *testing.T, r Remembered) *window {
	t.Helper()
	w := &window{t: t, remembered: r, in: map[string]widget.Widget{}}
	pane := func(name string) *widget.Box {
		b := button()
		w.in[name] = b
		return widget.NewBox(widget.Column, 0, 0).Append(b, false)
	}
	focus := func(name string) func() { return func() { w.focused = name } }
	w.Panes = New(Config{
		Font: treetest.Font(t), Scale: 1, Text: shelllocale.Desktop(),
		Side: pane("side"), List: pane("list"), Page: pane("page"),
		SideButton: button(), AloneButton: button(), BackButton: button(),
		Remembered: func() Remembered { return w.remembered }, Change: func(change func(*Remembered)) { change(&w.remembered) },
		FocusSide: focus("side"), FocusList: focus("list"), FocusPage: focus("page"),
		Narrowed: func(on bool) { w.narrow = on },
	})
	return w
}

func button() *widget.Button { return widget.NewButton(widget.NewSpacer(10, 10), 0, 0) }

func (w *window) lay(width int) {
	widget.ArrangeOwn(w.Root(), render.Rect{W: width, H: 400})
}

func (w *window) shows(what string, side, list, page bool) {
	w.t.Helper()
	if w.SidebarShows() != side || w.ListShows() != list || w.PageShows() != page {
		w.t.Errorf("%s: shown are the sidebar %t, the list %t and the page %t", what, w.SidebarShows(), w.ListShows(), w.PageShows())
	}
}

func TestThePanesFollowTheWidth(t *testing.T) {
	w := newWindow(t, Remembered{})
	w.lay(1000)
	w.shows("wide", true, true, true)
	w.lay(600)
	w.shows("middle", false, true, true)
	w.ToggleSidebar(nil)
	w.shows("with the sidebar over it", true, true, true)
	w.CloseSidebar()
	w.shows("without it", false, true, true)
	w.lay(400)
	w.shows("narrow", false, true, false)
	w.TurnTo(Page)
	w.shows("turned to the page", false, false, true)
	w.Back()
	w.shows("gone back", false, true, false)
	if !w.narrow || w.focused != "list" {
		t.Errorf("narrow is %t and the keyboard on %q", w.narrow, w.focused)
	}
	w.lay(570)
	w.shows("little wider", false, true, false)
	w.lay(700)
	w.shows("middle again", false, true, true)
}

func TestThePanesAreRememberedAndLeftByTheKeyboard(t *testing.T) {
	w := newWindow(t, Remembered{Sidebar: PaneHidden})
	w.lay(1000)
	w.shows("remembered", false, true, true)
	w.ToggleSidebar(w.in["page"])
	if w.focused != "" || w.remembered != (Remembered{}) {
		t.Errorf("the keyboard moves to %q, remembered is %+v", w.focused, w.remembered)
	}
	w.ToggleList(w.in["list"])
	w.shows("alone", false, false, true)
	if w.focused != "page" || w.remembered.List != PaneHidden {
		t.Errorf("the keyboard is on %q, remembered is %+v", w.focused, w.remembered)
	}
	w.ToggleSidebar(nil)
	w.shows("all", true, true, true)
	if (Remembered{ListWidth: -1}).Valid() == nil || (Remembered{ListWidth: 1}).Valid() != nil {
		t.Error("a width of -1 is one, or of 1 none")
	}
}

func TestAWindowWithoutAListHasTheSidebarBesideThePageOrOverIt(t *testing.T) {
	w := newWindow(t, Remembered{})
	cfg := w.cfg
	cfg.List, cfg.AloneButton, cfg.BackButton, cfg.FocusList, cfg.Narrowed = nil, nil, nil, nil, nil
	cfg.Side, cfg.Page = widget.NewBox(widget.Column, 0, 0).Append(button(), false), widget.NewBox(widget.Column, 0, 0)
	cfg.SidebarWidth = 280
	w.Panes = New(cfg)
	w.lay(640)
	w.shows("wide", true, false, true)
	w.lay(630)
	w.shows("narrow", false, false, true)
	w.lay(645)
	w.shows("hardly wider", false, false, true)
	w.ShowSidebar()
	w.shows("with the sidebar over it", true, false, true)
	if w.focused != "side" {
		t.Errorf("the keyboard is on %q", w.focused)
	}
	w.ToggleList(nil)
	w.ShowList()
	w.Back()
	w.shows("asked for a list", true, false, true)
	w.CloseSidebar()
	w.shows("without it", false, false, true)
	if w.focused != "page" {
		t.Errorf("the keyboard is on %q", w.focused)
	}
	if w.Cycle(w.cfg.Page, false); w.focused != "page" {
		t.Errorf("from the page alone it goes to the %s", w.focused)
	}
	w.lay(900)
	w.ToggleSidebar(nil)
	w.shows("hidden", false, false, true)
}

func TestTheKeyboardGoesRound(t *testing.T) {
	w := newWindow(t, Remembered{})
	w.lay(1000)
	for from, want := range map[string]string{"side": "list", "list": "page", "page": "side"} {
		if w.Cycle(w.in[from], false); w.focused != want {
			t.Errorf("from the %s it goes to the %s, want the %s", from, w.focused, want)
		}
	}
	if w.Cycle(w.in["list"], true); w.focused != "list" {
		t.Errorf("a vacant page takes it: %s", w.focused)
	}
}
