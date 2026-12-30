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

func TestAMeetingBeginsASessionOfTheChosenProfile(t *testing.T) {
	name := func(s string) *string { return &s }
	for title, c := range map[string]struct {
		during  bool
		profile *string
		want    *focus.Profile
	}{
		"off":              {false, name("Meetings"), nil},
		"the first":        {true, nil, &focus.Profile{Name: "Deep Work"}},
		"the chosen":       {true, name("Meetings"), &focus.Profile{Name: "Meetings"}},
		"one that is gone": {true, name("Writing"), nil},
	} {
		cfg := config.Defaults()
		cfg.Launcher.Search.FocusProfiles = []config.LauncherFocusProfile{{Name: "Deep Work"}, {Name: "Meetings"}}
		cfg.Focus.DuringMeetings, cfg.Focus.MeetingProfile = c.during, c.profile
		got := meetingProfile(cfg)
		if (got == nil) != (c.want == nil) || got != nil && got.Name != c.want.Name {
			t.Errorf("%s: a meeting runs a session of %+v, want %+v", title, got, c.want)
		}
	}
	if meetingProfile(config.Defaults()) != nil {
		t.Error("meetings begin sessions by default")
	}
}

func TestTheMeetingsAreTheEventsTheUserIsBusyWith(t *testing.T) {
	_, events := calendarFixture(t)
	nine := time.Date(2027, time.March, 10, 9, 0, 0, 0, time.Local)
	running, changes, known := meetings{events}.Running(nine)
	if !known || len(running) != 1 || !running[0].Ends.Equal(nine.Add(15*time.Minute)) || !changes.Equal(running[0].Ends) {
		t.Errorf("at nine %+v run until %s, known %v", running, changes, known)
	}
	if running, _, _ := (meetings{events}).Running(time.Date(2027, time.March, 22, 9, 0, 0, 0, time.Local)); len(running) != 0 {
		t.Errorf("a whole day is a meeting: %+v", running)
	}
}
