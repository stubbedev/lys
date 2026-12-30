package notifications

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// allows reports whether n pops up through do-not-disturb at now: the
// rules let it, or a Focus session running lets its app or its sender.
func (in focusInputs) allows(now time.Time, n *Notification) bool {
	if in.rules.AllowCritical && n.Urgency == fdnotify.UrgencyCritical {
		return true
	}
	if n.From(in.rules.AllowApps) {
		return true
	}
	sess, ok := in.sessionAt(now)
	if !ok {
		return false
	}
	return n.From(sess.AllowApps) || slices.ContainsFunc(sess.AllowPeople, func(p string) bool { return globMatch(p, n.Summary) })
}

// From reports whether one of patterns names n's app or its desktop entry.
func (n *Notification) From(patterns []string) bool {
	return names(patterns, n.AppName, n.DesktopEntry)
}

func names(patterns []string, appName, desktopEntry string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool {
		return globMatch(p, appName) || (desktopEntry != "" && globMatch(p, desktopEntry))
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
func (in focusInputs) evaluate(now time.Time) notificationsipc.Focus {
	if o, ok := in.overrideAt(now); ok {
		reason := notificationsipc.FocusOverride
		if o.on {
			reason = notificationsipc.FocusUntil
		}
		return notificationsipc.Focus{On: o.on, Reason: reason, Until: o.until}
	}
	if sess, ok := in.sessionAt(now); ok {
		return notificationsipc.Focus{On: true, Reason: notificationsipc.FocusUntil, Until: sess.Until}
	}
	switch {
	case in.rules.WhileSharing && in.sharing:
		return notificationsipc.Focus{On: true, Reason: notificationsipc.FocusSharing}
	case in.rules.WhileFullscreen && in.fullscreen:
		return notificationsipc.Focus{On: true, Reason: notificationsipc.FocusFullscreen}
	case in.rules.Scheduled(now):
		until, _ := in.rules.NextBoundary(now)
		return notificationsipc.Focus{On: true, Reason: notificationsipc.FocusScheduled, Until: until}
	case in.manual:
		return notificationsipc.Focus{On: true, Reason: notificationsipc.FocusManual}
	}
	return notificationsipc.Focus{}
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
