package app

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	atRoleFrame   = 23
	atStateActive = 1
)

// activeFrames are the names of the frames that say they are active.
func activeFrames(items []atItem) (out []string) {
	for _, it := range items {
		if it.Role == atRoleFrame && it.has(atStateActive) {
			out = append(out, it.Name)
		}
	}
	return out
}

// keyboardStage is an application with two windows and a layer surface, each
// with a focused button, on a session whose keyboard a test moves.
func keyboardStage(t *testing.T) (*popoverStage, map[string]*hostWindow) {
	t.Helper()
	a := NewTestApplication(t, wlsession.Unconnected())
	a.wireSession()
	s := &popoverStage{a: a}
	windows := map[string]*hostWindow{}
	for _, name := range []string{"Mail", "Letter", "Bar"} {
		b := widget.NewButton(widget.NewLabel(widget.TextFace{Font: testFace(t), Px: 14}, "in "+name, 0), 4, 4)
		w := budgetWindow(a, &fakeHost{w: 400, h: 300})
		w.cfg.title = name
		if name == "Bar" {
			w.layer = &LayerWindow{app: a}
		} else {
			w.win = &Window{app: a}
		}
		w.router.Root = widget.NewBox(widget.Column, 0, 0).Append(b, false)
		widget.SizeWithin(w.router.Root, widget.Size{W: 400, H: 300})
		w.router.Root.Arrange(render.Rect{W: 400, H: 300})
		if err := w.router.SetFocus(b); err != nil {
			t.Fatal(err)
		}
		if s.win == nil {
			s.win, s.button = w, b
		}
		a.windows = append(a.windows, w)
		windows[name] = w
	}
	return s, windows
}

func (s *popoverStage) enter(w *hostWindow) {
	s.a.sess.HandleKeyboardEnter(wl.KeyboardEnterEvent{Surface: w.host.HostSurface()})
}

func (s *popoverStage) leave() { s.a.sess.HandleKeyboardLeave(wl.KeyboardLeaveEvent{}) }

// A screen reader that starts after the window got the keyboard, as on the login
// screen, reads at once which window it is in.
func TestABridgeThatStartsLateSaysWhichWindowIsActive(t *testing.T) {
	s, windows := keyboardStage(t)
	s.enter(windows["Mail"])
	at := s.read(t)
	var items []atItem
	pumpUntil(t, s.a, func() bool {
		items = at.items()
		_, there := named(items, "in Mail")
		return there
	})
	if got := activeFrames(items); !slices.Equal(got, []string{"Mail"}) || focusedName(items) != "in Mail" {
		t.Errorf("active are %q with the focus on %q, want Mail and its button", got, focusedName(items))
	}
}

func TestOneFrameIsActiveWhileTheKeyboardIsInTheApplication(t *testing.T) {
	s, windows := keyboardStage(t)
	at := s.read(t)
	pumpUntil(t, s.a, func() bool { return len(at.items()) > 1 })
	if got := activeFrames(at.items()); got != nil {
		t.Errorf("without the keyboard %q are active", got)
	}
	for _, step := range []struct {
		name  string
		move  func()
		want  []string
		focus string
	}{
		{"the first window", func() { s.enter(windows["Mail"]) }, []string{"Mail"}, "in Mail"},
		{"straight to the second", func() { s.enter(windows["Letter"]) }, []string{"Letter"}, "in Letter"},
		{"a layer surface", func() { s.leave(); s.enter(windows["Bar"]) }, []string{"Bar"}, "in Bar"},
		{"back to the first", func() { s.leave(); s.enter(windows["Mail"]) }, []string{"Mail"}, "in Mail"},
		{"another application", s.leave, nil, "in Bar"},
	} {
		step.move()
		pumpUntil(t, s.a, func() bool {
			items := at.items()
			return slices.Equal(activeFrames(items), step.want) && focusedName(items) == step.focus
		})
	}
}

func TestAnOpenPopoverLeavesItsWindowActive(t *testing.T) {
	s, windows := keyboardStage(t)
	s.enter(windows["Mail"])
	at := s.read(t)
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "in Mail" })
	m := s.openMenu(t, widget.MenuItem{Label: "Open", OnClick: func() {}})
	s.pass(t)
	s.key(widget.KeyDown)
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "Open" })
	if got := activeFrames(at.items()); !slices.Equal(got, []string{"Mail"}) {
		t.Errorf("with a menu open %q are active, want its window", got)
	}
	m.Dismiss()
}

// What tells of the window comes before what tells of the focus in it: a screen
// reader leaves out a focus in a window that it does not know to be active.
func TestTheWindowIsSaidToBeActiveBeforeTheFocusInIt(t *testing.T) {
	s, windows := keyboardStage(t)
	s.enter(windows["Mail"])
	at := s.read(t)
	pumpUntil(t, s.a, func() bool { return focusedName(at.items()) == "in Mail" })
	for _, iface := range []string{"org.a11y.atspi.Event.Window", "org.a11y.atspi.Event.Object"} {
		if err := at.conn.AddMatchSignal(dbus.WithMatchInterface(iface)); err != nil {
			t.Fatal(err)
		}
	}
	signals := make(chan *dbus.Signal, 256)
	at.conn.Signal(signals)
	s.enter(windows["Letter"])
	// What was said of the first window may still be on its way.
	want := []string{"deactivate", "activate", "active", "focused"}
	var heard []string
	pumpUntil(t, s.a, func() bool {
		for len(signals) > 0 {
			switch sig := <-signals; {
			case sig.Name == "org.a11y.atspi.Event.Window.Deactivate":
				heard = append(heard, "deactivate")
			case sig.Name == "org.a11y.atspi.Event.Window.Activate":
				heard = append(heard, "activate")
			case sig.Name == "org.a11y.atspi.Event.Object.StateChanged" && sig.Body[1] == int32(1):
				heard = append(heard, sig.Body[0].(string))
			}
		}
		return len(heard) >= len(want) && slices.Equal(heard[len(heard)-len(want):], want)
	})
}
