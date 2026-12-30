// Package focus runs Focus sessions: for a length or until a time, do
// not disturb is on, letting a profile's apps and people through, and
// the profile's blocked apps have their windows hidden and their
// launches refused. A session is kept on disk, so a shell restarted
// during it takes it up again, and one that ended meanwhile has
// everything it held restored. Time is read and waited on through an
// injected clock at wall time.
package focus

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/glob"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/wallclock"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// Profile is what a session blocks and lets through: apps by app id or
// desktop id, people by the summary chat apps name the sender in, each
// a case-insensitive glob.
type Profile struct {
	Name        string   `json:"name"`
	BlockApps   []string `json:"block-apps"`
	AllowApps   []string `json:"allow-apps"`
	AllowPeople []string `json:"allow-people"`
}

// ProfilesOf are the configured profiles.
func ProfilesOf(cfg []config.LauncherFocusProfile) []Profile {
	out := make([]Profile, len(cfg))
	for i, p := range cfg {
		out[i] = Profile{Name: p.Name, BlockApps: slices.Clone(p.BlockApps), AllowApps: slices.Clone(p.AllowApps), AllowPeople: slices.Clone(p.AllowPeople)}
	}
	return out
}

// Startable is the profiles a session is started with: the configured ones,
// or one blocking nothing for none.
func Startable(configured []Profile) []Profile {
	if len(configured) == 0 {
		return []Profile{{}}
	}
	return configured
}

// ProfileNamed is the profile called name among those a session is started
// with, the first one for "".
func ProfileNamed(configured []Profile, name string) (Profile, bool) {
	profiles := Startable(configured)
	if name == "" {
		return profiles[0], true
	}
	i := slices.IndexFunc(profiles, func(p Profile) bool { return p.Name == name })
	if i < 0 {
		return Profile{}, false
	}
	return profiles[i], true
}

// Blocks reports whether p blocks the app appID names.
func (p Profile) Blocks(appID string) bool {
	return appID != "" && slices.ContainsFunc(p.BlockApps, func(pattern string) bool { return glob.Match(pattern, appID) })
}

// BlocksAny reports whether p blocks the app any of ids names: its
// window's app id, its desktop id.
func (p Profile) BlocksAny(ids ...string) bool { return slices.ContainsFunc(ids, p.Blocks) }

// Title is p's name as a session shows it, Quiet for no name.
func (p Profile) Title() string {
	if p.Name == "" {
		return shelllocale.T("focus-no-profile")
	}
	return p.Name
}

// Session is a Focus session: its profile, and when it started and
// ends.
type Session struct {
	Profile Profile   `json:"profile"`
	Started time.Time `json:"started"`
	Ends    time.Time `json:"ends"`
	// Meeting is the ID of the meeting the session is for, "" for one the
	// user started.
	Meeting string `json:"meeting,omitempty"`
}

// Left is how long s has to run at now, rounded up to the minute.
func (s Session) Left(now time.Time) time.Duration {
	return wallclock.Left(s.Ends, now, time.Minute)
}

// MinutesLeft is Left in minutes.
func (s Session) MinutesLeft(now time.Time) int64 { return int64(s.Left(now) / time.Minute) }

// LeftChanges is when Left next changes after now: the minute it shows
// runs out.
func (s Session) LeftChanges(now time.Time) time.Time {
	return s.Ends.Add(time.Minute - s.Left(now))
}

// Summary says s's profile and the minutes it has left at now.
func (s Session) Summary(now time.Time) string {
	return shelllocale.T("focus-left", i18n.Str("profile", s.Profile.Title()), i18n.Int("minutes", s.MinutesLeft(now)))
}

// DND is do not disturb as a session holds it (notifications.Service).
type DND interface {
	HoldFocus(sess notifications.FocusSession) error
	ReleaseFocus()
}

// Blocker hides the windows of blocked apps.
type Blocker interface {
	// Hide hides every window whose app id blocked takes, now and as
	// they open, until Show.
	Hide(blocked func(appID string) bool)
	// Show stops hiding, and brings back the hidden windows whose app id
	// blocked takes.
	Show(blocked func(appID string) bool)
}

// Store keeps the session running across restarts: Save replaces what
// Load reads, false for none, and Clear removes it.
type Store interface {
	Load() (Session, bool, error)
	Save(s Session) error
	Clear() error
}

// ErrEndPassed is a session asked to end at a time the clock reached.
var ErrEndPassed = errors.New("a Focus session ending at a time that has passed")

// Deps is what a Service holds a session through.
type Deps struct {
	Clock   timeclock.Clock
	DND     DND
	Blocker Blocker
	// Store keeps the session past the shell's lifetime; nil keeps none.
	Store Store
}

// Service runs at most one session at a time.
type Service struct {
	d Deps

	mu      sync.Mutex
	session *Session
	stop    func() bool
	changes *feed.Tick
}

// New runs sessions through d, taking up the one its store holds: one
// still running holds again, one that ended while the shell was not
// running is restored.
func New(d Deps) *Service {
	s := &Service{d: d, changes: feed.NewTick()}
	if d.Store == nil {
		return s
	}
	saved, ok, err := d.Store.Load()
	if err != nil {
		log.Printf("focus: the saved session is not taken up, and none is saved: %v", err)
		s.d.Store = nil
		return s
	}
	if !ok {
		return s
	}
	if !saved.Ends.After(d.Clock.Now()) {
		d.Blocker.Show(saved.Profile.Blocks)
		s.clear()
		return s
	}
	if err := s.hold(saved); err != nil {
		log.Printf("focus: the saved session is not taken up: %v", err)
		d.Blocker.Show(saved.Profile.Blocks)
		s.clear()
	}
	return s
}

// Start runs a session of p ending at ends, ending the one running
// first; a time the clock has reached is ErrEndPassed and changes
// nothing.
func (s *Service) Start(p Profile, ends time.Time) (Session, error) {
	return s.start(Session{Profile: p, Ends: ends})
}

// start runs sess from now on.
func (s *Service) start(sess Session) (Session, error) {
	now := s.d.Clock.Now()
	if !sess.Ends.After(now) {
		return Session{}, ErrEndPassed
	}
	s.End()
	sess.Started = now
	if err := s.hold(sess); err != nil {
		return Session{}, err
	}
	s.save(sess)
	feed.Notify(s.changes)
	return sess, nil
}

// hold turns do not disturb on for sess, hides its apps and arms its
// end.
func (s *Service) hold(sess Session) error {
	if err := s.d.DND.HoldFocus(notifications.FocusSession{Until: sess.Ends, AllowApps: sess.Profile.AllowApps, AllowPeople: sess.Profile.AllowPeople}); err != nil {
		return fmt.Errorf("hold do not disturb until %s: %w", sess.Ends.Format(time.RFC3339), err)
	}
	s.d.Blocker.Hide(sess.Profile.Blocks)
	held := &sess
	s.mu.Lock()
	s.session = held
	s.mu.Unlock()
	stop := s.d.Clock.At(sess.Ends, func() { s.expire(held) })
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == held {
		s.stop = stop
	}
	return nil
}

// expire ends held once its time came, unless it already ended.
func (s *Service) expire(held *Session) { s.end(held) }

// End ends the session running and restores what it held: false when
// none runs.
func (s *Service) End() bool { return s.end(nil) }

// end ends the session running, when it is want or want is nil.
func (s *Service) end(want *Session) bool {
	s.mu.Lock()
	sess, stop := s.session, s.stop
	if sess == nil || (want != nil && sess != want) {
		s.mu.Unlock()
		return false
	}
	s.session, s.stop = nil, nil
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
	s.d.DND.ReleaseFocus()
	s.d.Blocker.Show(sess.Profile.Blocks)
	s.clear()
	feed.Notify(s.changes)
	return true
}

// Current is the session running.
func (s *Service) Current() (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session == nil {
		return Session{}, false
	}
	return *s.session, true
}

// Blocked is the session running when it blocks the app any of ids
// names.
func (s *Service) Blocked(ids ...string) (Session, bool) {
	sess, ok := s.Current()
	if !ok || !sess.Profile.BlocksAny(ids...) {
		return Session{}, false
	}
	return sess, true
}

// Changes ticks after a session started or ended, until stop.
func (s *Service) Changes() (ticks <-chan struct{}, stop func()) { return s.changes.Subscribe() }

// save keeps sess, logging a failure: it still runs while the shell
// does.
func (s *Service) save(sess Session) {
	if s.d.Store == nil {
		return
	}
	if err := s.d.Store.Save(sess); err != nil {
		log.Printf("focus: %v", err)
	}
}

// clear forgets the session kept, logging a failure.
func (s *Service) clear() {
	if s.d.Store == nil {
		return
	}
	if err := s.d.Store.Clear(); err != nil {
		log.Printf("focus: %v", err)
	}
}
