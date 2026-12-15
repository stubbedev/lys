package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"

	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

// heldNothing holds do not disturb and hides windows nowhere.
type heldNothing struct{}

func (heldNothing) HoldFocus(notifications.FocusSession) error { return nil }
func (heldNothing) ReleaseFocus()                              {}
func (heldNothing) Hide(func(string) bool)                     {}
func (heldNothing) Show(func(string) bool)                     {}

func TestShell1AnswersForTheShellsFocusSessions(t *testing.T) {
	clock := fakeclock.At(focusStart)
	sessions := focus.New(focus.Deps{Clock: clock, DND: heldNothing{}, Blocker: heldNothing{}})
	ipc := shellFocus(sessions, clock.Now)
	if _, running := ipc.Status(); running {
		t.Error("a session runs before one started")
	}
	ends := focusStart.Add(45 * time.Minute)
	if _, err := sessions.Start(focus.Profile{Name: "Deep Work"}, ends); err != nil {
		t.Fatal(err)
	}
	clock.Advance(10 * time.Minute)
	status, running := ipc.Status()
	if want := (shellipc.FocusStatus{Profile: "Deep Work", Ends: ends, MinutesLeft: 35}); !running || status != want {
		t.Errorf("Status = %+v %v, want %+v", status, running, want)
	}
	if !ipc.End() {
		t.Error("End with a session running ended none")
	}
	if _, running := sessions.Current(); running {
		t.Error("the session still runs after End")
	}
	if ipc.End() {
		t.Error("End with no session running reported one ended")
	}
}

func TestAShellWithoutFocusSessionsOffersNoneToShell1(t *testing.T) {
	if ipc := shellFocus(nil, time.Now); ipc != nil {
		t.Errorf("no Focus service offered %#v, want nil", ipc)
	}
}
