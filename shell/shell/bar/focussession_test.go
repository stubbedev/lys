package bar

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/focusipc"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// heldNothing holds do not disturb and hides windows nowhere.
type heldNothing struct{}

func (heldNothing) HoldFocus(notifications.FocusSession) error { return nil }
func (heldNothing) ReleaseFocus()                              {}
func (heldNothing) Hide(func(string) bool)                     {}
func (heldNothing) Show(func(string) bool)                     {}

func TestFocus1RunsTheShellsFocusSessions(t *testing.T) {
	clock := fakeclock.At(focusStart)
	sessions := focus.New(focus.Deps{Clock: clock, DND: heldNothing{}, Blocker: heldNothing{}})
	cfg := config.Defaults()
	control := focusControl{sessions: sessions, config: func() *config.Config { return cfg }}
	ends := focusStart.Add(45 * time.Minute)
	require := func(want focusipc.Session) {
		t.Helper()
		if got := control.Current(); got != want {
			t.Errorf("the session is %+v, want %+v", got, want)
		}
	}
	require(focusipc.Session{})
	cfg.Launcher.Search.FocusProfiles = nil
	if err := control.Start("", ends); err != nil {
		t.Fatal(err)
	}
	require(focusipc.Session{Running: true, Started: focusStart, Ends: ends})

	cfg.Launcher.Search.FocusProfiles = []config.LauncherFocusProfile{{Name: "Deep Work"}, {Name: "Meetings"}}
	if got, want := focusProfileNames(cfg), []string{"Deep Work", "Meetings"}; !slices.Equal(got, want) {
		t.Errorf("the profiles are %q, want %q", got, want)
	}
	for asked, started := range map[string]string{"": "Deep Work", "Meetings": "Meetings"} {
		if err := control.Start(asked, ends); err != nil {
			t.Fatal(err)
		}
		require(focusipc.Session{Running: true, Profile: started, Started: focusStart, Ends: ends})
		if !control.End() {
			t.Error("End with a session running ended none")
		}
		require(focusipc.Session{})
	}
	if control.End() {
		t.Error("End with no session running reported one ended")
	}
	if err := control.Start("Nap", ends); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an unknown profile: %v, want %v", err, dbusx.ErrNotFound)
	}
	if err := control.Start("Meetings", focusStart); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("an end that has passed: %v, want %v", err, dbusx.ErrInvalidArgs)
	}
	require(focusipc.Session{})
}
