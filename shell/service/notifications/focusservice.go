package notifications

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// Verdict is what do-not-disturb lets a notification do.
type Verdict uint8

// The verdicts.
const (
	// Popup shows the notification (and plays its sound).
	Popup Verdict = iota
	// HistoryOnly keeps it in the history, silent and unseen.
	HistoryOnly
)

// Verdict is what do-not-disturb lets n do now.
func (s *Service) Verdict(n *Notification) Verdict {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verdictLocked(n)
}

func (s *Service) verdictLocked(n *Notification) Verdict {
	if !s.focusLocked().On || s.focus.allows(s.clock.Now(), n) {
		return Popup
	}
	return HistoryOnly
}

func (s *Service) focusLocked() notificationsipc.Focus { return s.focus.evaluate(s.clock.Now()) }

// DND reports whether do-not-disturb is on, by hand or by a rule.
func (s *Service) DND() bool { return s.Focus().On }

// Focus is the do-not-disturb state with why it is on and until when.
func (s *Service) Focus() notificationsipc.Focus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.focusLocked()
}

// SetDND turns do-not-disturb on or off by hand. While a rule holds it on
// (a schedule, a share, a fullscreen window), the choice overrides the
// rules until their state next changes; otherwise it is the sticky manual
// state, persisted across restarts.
func (s *Service) SetDND(on bool) {
	s.mu.Lock()
	now := s.clock.Now()
	if s.focus.automatic(now) {
		until, _ := s.focus.rules.NextBoundary(now)
		s.focus.override = &focusOverride{on: on, until: until}
	} else {
		s.focus.override = nil
		s.focus.manual = on
		s.saveDNDLocked(on)
	}
	s.refocusAnnounceUnlock()
}

// ToggleDND flips do-not-disturb as SetDND does, returning the new state.
func (s *Service) ToggleDND() bool {
	s.mu.Lock()
	on := !s.focusLocked().On
	s.mu.Unlock()
	s.SetDND(on)
	return on
}

// SetDNDUntil turns do-not-disturb on until until, after which the rules
// and the manual state apply again; a time the service clock has
// reached is ErrUntilPassed and changes nothing.
func (s *Service) SetDNDUntil(until time.Time) error {
	s.mu.Lock()
	if !until.After(s.clock.Now()) {
		s.mu.Unlock()
		return ErrUntilPassed
	}
	s.focus.override = &focusOverride{on: true, until: until}
	s.refocusAnnounceUnlock()
	return nil
}

// HoldFocus turns do-not-disturb on for a Focus session, until its end,
// letting through what it allows; a time the service clock has reached
// is ErrUntilPassed and changes nothing. A session held replaces the
// one held before.
func (s *Service) HoldFocus(sess FocusSession) error {
	s.mu.Lock()
	if !sess.Until.After(s.clock.Now()) {
		s.mu.Unlock()
		return ErrUntilPassed
	}
	s.focus.session = &sess
	s.refocusAnnounceUnlock()
	return nil
}

// ReleaseFocus ends the Focus session's hold: the rules and the manual
// state apply again, and a choice made by hand during it that lasted
// until they changed ends with it.
func (s *Service) ReleaseFocus() {
	s.mu.Lock()
	if s.focus.session == nil {
		s.mu.Unlock()
		return
	}
	s.focus.session = nil
	s.endOpenOverrideLocked()
	s.refocusAnnounceUnlock()
}

// ErrUntilPassed is a do-not-disturb end time the clock has reached.
var ErrUntilPassed = errors.New("do-not-disturb until a time that has passed")

// SetFocusRules replaces the do-not-disturb rules.
func (s *Service) SetFocusRules(r notifypolicy.FocusRules) {
	s.mu.Lock()
	s.focus.rules = r
	s.refocusUnlock()
}

// SetSharing tells whether the screen is shared or recorded. A change
// ends an override that lasted until the rules changed.
func (s *Service) SetSharing(on bool) {
	s.mu.Lock()
	if s.focus.sharing == on {
		s.mu.Unlock()
		return
	}
	s.focus.sharing = on
	s.endOpenOverrideLocked()
	s.refocusUnlock()
}

// SetFullscreen tells whether a window is fullscreen. A change ends an
// override that lasted until the rules changed.
func (s *Service) SetFullscreen(on bool) {
	s.mu.Lock()
	if s.focus.fullscreen == on {
		s.mu.Unlock()
		return
	}
	s.focus.fullscreen = on
	s.endOpenOverrideLocked()
	s.refocusUnlock()
}

// ClockJumped re-evaluates the schedule after the wall clock jumped (a
// resume, a step, a time-zone change).
func (s *Service) ClockJumped() {
	s.mu.Lock()
	s.refocusUnlock()
}

func (s *Service) endOpenOverrideLocked() {
	if s.focus.override != nil && s.focus.override.until.IsZero() {
		s.focus.override = nil
	}
}

func (s *Service) focusWake() {
	s.mu.Lock()
	now := s.clock.Now()
	if o := s.focus.override; o != nil && !o.until.IsZero() && !now.Before(o.until) {
		s.focus.override = nil
	}
	if sess := s.focus.session; sess != nil && !now.Before(sess.Until) {
		s.focus.session = nil
		s.endOpenOverrideLocked()
	}
	s.focusStop = nil
	s.refocusUnlock()
}

func (s *Service) refocusUnlock() {
	changed := s.refocusLocked()
	s.mu.Unlock()
	if changed {
		s.notify(Event{Kind: EventDnd})
	}
}

func (s *Service) refocusAnnounceUnlock() {
	s.refocusLocked()
	s.mu.Unlock()
	s.notify(Event{Kind: EventDnd})
}

func (s *Service) refocusLocked() bool {
	if s.focusStop != nil {
		s.focusStop()
		s.focusStop = nil
	}
	now := s.clock.Now()
	if wake, ok := s.focus.wake(now); ok {
		s.focusStop = s.clock.AfterFunc(wake.Sub(now), s.focusWake)
	}
	f := s.focus.evaluate(now)
	changed := f != s.focusShown
	s.focusShown = f
	return changed
}

// Audible reports whether n may make a sound now: do-not-disturb lets it
// pop up and the screen is not shared or recorded, whatever the rules
// say about popups while sharing.
func (s *Service) Audible(n *Notification) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verdictLocked(n) == Popup && !s.focus.sharing
}
