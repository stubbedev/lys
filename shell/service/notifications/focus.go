package notifications

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
)

// allows reports whether n pops up through do-not-disturb at now: the
// rules let it, or a Focus session running lets its app or its sender.
func (in focusInputs) allows(now time.Time, n *Notification) bool {
	if in.rules.AllowCritical && n.Urgency == notifymodel.UrgencyCritical {
		return true
	}
	if allowsApp(in.rules.AllowApps, n) {
		return true
	}
	sess, ok := in.sessionAt(now)
	if !ok {
		return false
	}
	return allowsApp(sess.AllowApps, n) || slices.ContainsFunc(sess.AllowPeople, func(p string) bool { return globMatch(p, n.Summary) })
}

// allowsApp reports whether one of patterns names n's app or its desktop
// entry.
func allowsApp(patterns []string, n *Notification) bool {
	return slices.ContainsFunc(patterns, func(p string) bool {
		return globMatch(p, n.AppName) || (n.DesktopEntry != "" && globMatch(p, n.DesktopEntry))
	})
}

// FocusSession is a Focus session's hold on do-not-disturb: on until
// Until, letting through the notifications of the apps AllowApps names
// (by app name or desktop entry) and of the people AllowPeople names (by
// summary, where chat apps name the sender), each a glob.
type FocusSession struct {
	Until                  time.Time
	AllowApps, AllowPeople []string
}

// FocusReason is why do-not-disturb is on or off.
type FocusReason uint8

// The reasons.
const (
	FocusOff FocusReason = iota
	FocusManual
	FocusUntil
	FocusOverride
	FocusScheduled
	FocusSharing
	FocusFullscreen
)

// Focus is the do-not-disturb state as the shell shows it: on or off, why,
// and until when (zero when it lasts until something else changes).
type Focus struct {
	On     bool
	Reason FocusReason
	Until  time.Time
}

type focusOverride struct {
	on    bool
	until time.Time
}

// focusInputs is what the do-not-disturb state follows.
type focusInputs struct {
	rules      notifypolicy.FocusRules
	manual     bool
	override   *focusOverride
	session    *FocusSession
	sharing    bool
	fullscreen bool
}

func (in focusInputs) automatic(now time.Time) bool {
	_, held := in.sessionAt(now)
	return held || (in.rules.WhileSharing && in.sharing) || (in.rules.WhileFullscreen && in.fullscreen) || in.rules.Scheduled(now)
}

// sessionAt is the Focus session holding do-not-disturb at now.
func (in focusInputs) sessionAt(now time.Time) (FocusSession, bool) {
	if in.session == nil || !now.Before(in.session.Until) {
		return FocusSession{}, false
	}
	return *in.session, true
}

func (in focusInputs) overrideAt(now time.Time) (focusOverride, bool) {
	if in.override == nil || (!in.override.until.IsZero() && !now.Before(in.override.until)) {
		return focusOverride{}, false
	}
	return *in.override, true
}

// evaluate is the do-not-disturb state at now.
func (in focusInputs) evaluate(now time.Time) Focus {
	if o, ok := in.overrideAt(now); ok {
		reason := FocusOverride
		if o.on {
			reason = FocusUntil
		}
		return Focus{On: o.on, Reason: reason, Until: o.until}
	}
	if sess, ok := in.sessionAt(now); ok {
		return Focus{On: true, Reason: FocusUntil, Until: sess.Until}
	}
	switch {
	case in.rules.WhileSharing && in.sharing:
		return Focus{On: true, Reason: FocusSharing}
	case in.rules.WhileFullscreen && in.fullscreen:
		return Focus{On: true, Reason: FocusFullscreen}
	case in.rules.Scheduled(now):
		until, _ := in.rules.NextBoundary(now)
		return Focus{On: true, Reason: FocusScheduled, Until: until}
	case in.manual:
		return Focus{On: true, Reason: FocusManual}
	}
	return Focus{}
}

// wake is when the state must be evaluated again: the next schedule
// boundary, the end of an override or of a Focus session, whichever
// comes first.
func (in focusInputs) wake(now time.Time) (time.Time, bool) {
	next, ok := in.rules.NextBoundary(now)
	sooner := func(at time.Time) {
		if !ok || at.Before(next) {
			next, ok = at, true
		}
	}
	if o, live := in.overrideAt(now); live && !o.until.IsZero() {
		sooner(o.until)
	}
	if sess, live := in.sessionAt(now); live {
		sooner(sess.Until)
	}
	return next, ok
}

var focusReasonNames = [...]string{"off", "manual", "until", "override", "scheduled", "sharing", "fullscreen"}

func (r FocusReason) String() string { return focusReasonNames[r] }

// ErrFocusReason is a name no do-not-disturb reason has.
var ErrFocusReason = errors.New("not a do-not-disturb reason")

// ParseFocusReason reads a reason by its name, as DndReason carries it.
func ParseFocusReason(name string) (FocusReason, error) {
	for r := range FocusReason(len(focusReasonNames)) {
		if r.String() == name {
			return r, nil
		}
	}
	return FocusOff, fmt.Errorf("%q: %w", name, ErrFocusReason)
}
