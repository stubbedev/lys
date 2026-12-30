package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAWindowHearsTheKeyboardLeaveIt(t *testing.T) {
	sess := wlsession.Unconnected()
	a := NewTestApplication(t, sess)
	a.wireSession()
	first, second := &fakeHost{w: 640, h: 470}, &fakeHost{w: 640, h: 470}
	left := 0
	for _, h := range []*fakeHost{first, second} {
		a.windows = append(a.windows, budgetWindow(a, h))
	}
	a.windows[0].cfg.onKeyboardLeft = func() { left++ }
	enter := func(s *wl.Surface) func() {
		return func() { sess.HandleKeyboardEnter(wl.KeyboardEnterEvent{Surface: s}) }
	}
	leave := func() { sess.HandleKeyboardLeave(wl.KeyboardLeaveEvent{}) }
	for i, step := range []struct {
		move func()
		want int
	}{{enter(second.HostSurface()), 0}, {leave, 0}, {enter(first.HostSurface()), 0}, {enter(first.HostSurface()), 0}, {leave, 1}, {leave, 1}, {enter(first.HostSurface()), 1}, {enter(second.HostSurface()), 2}} {
		step.move()
		if left != step.want {
			t.Errorf("step %d: the keyboard left it %d times, want %d", i, left, step.want)
		}
	}
}

func TestAWindowHearsThatItIsActive(t *testing.T) {
	s, windows := keyboardStage(t)
	var told []string
	for _, name := range []string{"Mail", "Letter"} {
		windows[name].cfg.onActive = func(active bool) { told = append(told, fmt.Sprint(name, " ", active)) }
	}
	s.enter(windows["Mail"])
	s.openMenu(t, widget.MenuItem{Label: "Open", OnClick: func() {}})
	s.leave()
	s.enter(windows["Mail"])
	if want := []string{"Mail true"}; !slices.Equal(told, want) {
		t.Errorf("with a menu open it heard %q, want %q", told, want)
	}
}

func TestOneWindowIsActiveAtATime(t *testing.T) {
	s, windows := keyboardStage(t)
	var told []string
	for _, name := range []string{"Mail", "Letter"} {
		windows[name].cfg.onActive = func(active bool) { told = append(told, fmt.Sprint(name, " ", active)) }
	}
	s.enter(windows["Mail"])
	s.enter(windows["Mail"])
	s.enter(windows["Letter"])
	s.leave()
	if want := []string{"Mail true", "Mail false", "Letter true", "Letter false"}; !slices.Equal(told, want) {
		t.Errorf("they heard %q, want %q", told, want)
	}
}
