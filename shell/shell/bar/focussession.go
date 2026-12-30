package bar

import (
	"errors"
	"log"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/xdg"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/focusipc"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/app"
)

// appWindows is the application's own foreign-toplevel list as Focus
// hides windows on it.
type appWindows struct{ app *app.Application }

func (w appWindows) List() []focus.Window {
	listed := w.app.Toplevels()
	out := make([]focus.Window, len(listed))
	for i, t := range listed {
		out[i] = t
	}
	return out
}

func (w appWindows) OnChanged(fn func()) func() { return w.app.OnToplevelsChanged(fn) }

// newFocus runs the Focus sessions for the shell's lifetime: do not
// disturb through notifs, windows hidden on application's window list,
// the session kept in the state directory env names (none past the
// shell's lifetime without one). Nil without a notification service to
// hold do not disturb through.
func newFocus(application *app.Application, notifs *notifications.Service, clock timeclock.Clock, env xdg.Env) *focus.Service {
	if notifs == nil {
		return nil
	}
	d := focus.Deps{Clock: clock, DND: notifs, Blocker: focus.NewHider(appWindows{app: application}, application.Invoke)}
	if dir, ok := env.StateDir(identity.Name); ok {
		d.Store = focus.NewFileStore(filepath.Join(dir, focus.SessionFileName))
	} else {
		log.Print("focus: no state directory: a session ends with the shell")
	}
	return focus.New(d)
}

// followMeetings has sessions of cfg's profile during the events of events,
// until stop; configure takes another configuration.
func followMeetings(sessions *focus.Service, events *agenda.Agenda, cfg *config.Config) (configure func(*config.Config), stop func()) {
	if sessions == nil || events == nil {
		return func(*config.Config) {}, func() {}
	}
	follower := sessions.Follow(meetings{events}, meetingProfile(cfg))
	return func(next *config.Config) { follower.Choose(meetingProfile(next)) }, follower.Close
}

// meetings is the events of an agenda as Focus follows them.
type meetings struct{ *agenda.Agenda }

func (m meetings) Running(now time.Time) (running []focus.Meeting, changes time.Time, known bool) {
	busy, changes, known := m.Busy(now)
	for _, e := range busy {
		running = append(running, focus.Meeting{ID: e.UID + "@" + e.Start.UTC().Format(time.RFC3339), Ends: e.End})
	}
	return running, changes, known
}

// meetingProfile is the profile of a session during a meeting as cfg has it, nil
// for no session.
func meetingProfile(cfg *config.Config) *focus.Profile {
	during := cfg.Focus
	if !during.DuringMeetings {
		return nil
	}
	var name string
	if during.MeetingProfile != nil {
		name = *during.MeetingProfile
	}
	profile, ok := focusProfile(cfg, name)
	if !ok {
		log.Printf("focus: no session during meetings: no profile is called %q", name)
		return nil
	}
	return &profile
}

// focusProfile is cfg's profile called name, the first one for "".
func focusProfile(cfg *config.Config, name string) (focus.Profile, bool) {
	return focus.ProfileNamed(focus.ProfilesOf(cfg.Launcher.Search.FocusProfiles), name)
}

// focusControl is the Focus sessions for Focus1.
type focusControl struct {
	sessions *focus.Service
	config   func() *config.Config
}

func (c focusControl) Start(profile string, ends time.Time) error {
	chosen, ok := focusProfile(c.config(), profile)
	if !ok {
		return dbusx.ErrNotFound.Errorf("no Focus profile is called %q", profile)
	}
	_, err := c.sessions.Start(chosen, ends)
	if errors.Is(err, focus.ErrEndPassed) {
		return dbusx.ErrInvalidArgs.Errorf("%v", err)
	}
	return err
}

func (c focusControl) End() bool { return c.sessions.End() }

func (c focusControl) Current() focusipc.Session {
	session, running := c.sessions.Current()
	if !running {
		return focusipc.Session{}
	}
	return focusipc.Session{Running: true, Profile: session.Profile.Name, Started: session.Started, Ends: session.Ends}
}

func (c focusControl) Changes() (<-chan struct{}, func()) { return c.sessions.Changes() }

func focusProfileNames(cfg *config.Config) []string {
	profiles := cfg.Launcher.Search.FocusProfiles
	names := make([]string, len(profiles))
	for i, p := range profiles {
		names[i] = p.Name
	}
	return names
}
