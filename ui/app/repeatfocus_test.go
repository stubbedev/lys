package app

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

// A key held while keyboard focus moves stops repeating: its release
// goes wherever focus went, so a repeat would keep pressing it into
// the next surface that takes the keyboard (an Enter that confirmed a
// layer surface confirming the next one). A key held on a surface that
// keeps the keyboard repeats on.
func TestHeldKeyStopsRepeatingWhenFocusMoves(t *testing.T) {
	due := func(t *testing.T, a *Application) bool {
		makeDue(a.rep)
		_, _, ok := tickRepeat(t, a.rep)
		return ok
	}
	for name, move := range map[string]func(s *wlsession.Session, focused *wl.Surface){
		"leave": func(s *wlsession.Session, focused *wl.Surface) {
			s.HandleKeyboardLeave(wl.KeyboardLeaveEvent{Surface: focused})
		},
		"enter": func(s *wlsession.Session, _ *wl.Surface) {
			s.HandleKeyboardEnter(wl.KeyboardEnterEvent{Surface: &wl.Surface{}})
		},
		"destroy": func(s *wlsession.Session, focused *wl.Surface) { s.SetSurfaceInput(focused, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			sess := wlsession.Unconnected()
			a := NewTestApplication(t, sess)
			a.rep.sync = answeredAtOnce
			a.wireSession()
			focused := &wl.Surface{}
			sess.HandleKeyboardEnter(wl.KeyboardEnterEvent{Surface: focused})
			a.rep.press(evdev.KeyEnter, 0)
			if !due(t, a) {
				t.Fatal("a held key on the focused surface does not repeat")
			}
			move(sess, focused)
			if due(t, a) {
				t.Fatal("the held key repeats after keyboard focus moved")
			}
		})
	}
}

func TestKeyRepeaterStop(t *testing.T) {
	r := newTestRepeater(advertisedRepeat(20, 400), answeredAtOnce)
	r.press(evdev.KeyA, 0)
	r.stop()
	makeDue(r)
	if _, _, ok := tickRepeat(t, r); ok {
		t.Error("tick fired after stop")
	}
	if _, ok := r.nextDeadline(); ok {
		t.Error("a stopped repeater still schedules a wake")
	}
}
