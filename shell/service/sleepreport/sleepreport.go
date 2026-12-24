// Package sleepreport follows, for the shell, lys-power's report on each
// sleep, and tells the user once of every sleep that stayed shallow while
// it drained the battery, with its drain rate and what kept it shallow or
// woke it, or that nothing counted woke it.
package sleepreport

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/desktopnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/sleep"
	"github.com/stubbedev/lys/shell/service/powerprop"
	"github.com/stubbedev/lys/ui/identity"
)

const (
	icon = symbolic.BatteryWarning
)

// Monitor is the reports lys-power publishes.
type Monitor struct {
	*powerprop.Follower[[]sleep.Report]
}

// Follow starts following the reports on the system bus conn; failed is
// told of each list that could not be read.
func Follow(conn *dbus.Conn, failed func(error)) *Monitor {
	return &Monitor{powerprop.Follow(sleep.NewClient(conn).Follow, failed)}
}

// Last is the newest sleep's report, false while lys-power runs no
// reports or has none yet.
func (m *Monitor) Last() (sleep.Report, bool) {
	reports, running := m.Value()
	if !running || len(reports) == 0 {
		return sleep.Report{}, false
	}
	return reports[len(reports)-1], true
}

// Seen is the newest sleep the shell has looked at.
type Seen struct {
	woke  time.Time
	known bool
}

// Step is what was seen after reports, oldest first, and every sleep
// published since the last one seen that drained the battery, oldest
// first, each judged on its own. The first list only marks what was
// seen: a sleep from before the shell started, or before lys-power
// restarted, is not news.
func (s Seen) Step(reports []sleep.Report) (Seen, []sleep.Report) {
	if len(reports) == 0 {
		return Seen{woke: s.woke, known: true}, nil
	}
	newest := reports[len(reports)-1]
	if s.known && !newest.Woke.After(s.woke) {
		return s, nil
	}
	next := Seen{woke: newest.Woke, known: true}
	if !s.known {
		return next, nil
	}
	var drained []sleep.Report
	for _, r := range reports {
		if !r.Woke.After(s.woke) {
			continue
		}
		if _, ok := r.Drained(); ok {
			drained = append(drained, r)
		}
	}
	return next, drained
}

const shownBlockers = 3

// Message is the notification on r, a sleep that drained the battery.
func Message(r sleep.Report) (summary, body string) {
	return shelllocale.T("battery-sleep-drained"), Describe(r)
}

// Title is the heading of r's report: that it drained the battery, or
// that it is the report of a sleep.
func Title(r sleep.Report) string {
	if _, ok := r.Drained(); ok {
		return shelllocale.T("battery-sleep-drained")
	}
	return shelllocale.T("battery-sleep-report")
}

// Describe is what is known of r, any sleep, a line each: what it drew
// and how deeply it slept, what kept it from deep sleep, how long it
// then hibernated and what woke it.
func Describe(r sleep.Report) string {
	lines := []string{depthLine(r)}
	if blocked := keptFromDeepSleep(r); len(blocked) > 0 {
		shown := blocked[:min(len(blocked), shownBlockers)]
		if more := len(blocked) - len(shown); more > 0 {
			lines = append(lines, shelllocale.T("battery-sleep-blocked-more",
				i18n.Str("sources", strings.Join(shown, ", ")), i18n.Int("count", int64(more))))
		} else {
			lines = append(lines, shelllocale.T("battery-sleep-blocked", i18n.Str("sources", strings.Join(shown, ", "))))
		}
	}
	if r.Hibernated > 0 {
		lines = append(lines, shelllocale.T("battery-sleep-hibernated",
			i18n.Str("hours", strconv.FormatFloat(r.Hibernated.Hours(), 'f', 1, 64))))
	}
	switch r.Wake.Kind() {
	case sleep.WakeNamed:
		lines = append(lines, shelllocale.T("battery-sleep-woken", i18n.Str("sources", strings.Join(r.Wake.Sources(), ", "))))
	case sleep.WakeUnaccounted:
		lines = append(lines, shelllocale.T("battery-sleep-woken-unaccounted"))
	}
	return strings.Join(lines, "\n")
}

// depthLine is the line on how deeply r slept: what it drew of the
// battery where that is worth telling, else the share of it spent in the
// deepest state where that was measured, else how long it slept.
func depthLine(r sleep.Report) string {
	if mw, ok := r.Drained(); ok {
		return drained(r, mw)
	}
	hours := i18n.Str("hours", strconv.FormatFloat(r.Asleep().Hours(), 'f', 1, 64))
	if share, ok := r.Depth.Share(); ok {
		return shelllocale.T("battery-sleep-slept-deep", hours, i18n.Str("percent", strconv.FormatFloat(share*100, 'f', 0, 64)))
	}
	return shelllocale.T("battery-sleep-slept", hours)
}

// keptFromDeepSleep are the elements that kept r out of its deepest state,
// none for a sleep the platform could not have taken deep: naming them
// beside its verdict says something kept it from a state it never could
// reach.
func keptFromDeepSleep(r sleep.Report) []string {
	if !r.Depth.TriedDeep() {
		return nil
	}
	return r.Blockers
}

// drained is the line on what r drew, which says the platform never entered
// its deepest state where it never did.
func drained(r sleep.Report, milliwatts uint64) string {
	args := []i18n.Arg{
		i18n.Str("watts", strconv.FormatFloat(float64(milliwatts)/1000, 'f', 1, 64)),
		i18n.Str("hours", strconv.FormatFloat(r.Asleep().Hours(), 'f', 1, 64)),
	}
	share, _ := r.Depth.Share()
	switch r.Depth.Kind() {
	case sleep.DepthNeverDeep:
		return shelllocale.T("battery-sleep-never-deep-body", args...)
	case sleep.DepthNoIdleDriver:
		return shelllocale.T("battery-sleep-no-idle-body", args...)
	}
	return shelllocale.T("battery-sleep-drained-body", append(args, i18n.Str("percent", strconv.FormatFloat(share*100, 'f', 0, 64)))...)
}

// Notifier posts a notification; desktopnotify's Sender is one.
type Notifier interface {
	Send(ctx context.Context, n desktopnotify.Notice) (uint32, error)
}

// callTimeout bounds posting one notification.
const callTimeout = 5 * time.Second

// Announce tells of each new sleep that drained the battery until ctx
// ends.
func Announce(ctx context.Context, m *Monitor, n Notifier) {
	announcing(m).run(ctx, n)
}

// announcer is Announce once it subscribed and marked the reports it
// started on as seen.
type announcer struct {
	m     *Monitor
	ticks <-chan struct{}
	stop  func()
	seen  Seen
}

func announcing(m *Monitor) *announcer {
	a := &announcer{m: m}
	a.ticks, a.stop = m.Subscribe()
	if reports, running := m.Value(); running {
		a.seen, _ = a.seen.Step(reports)
	}
	return a
}

func (a *announcer) run(ctx context.Context, n Notifier) {
	defer a.stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.ticks:
		}
		reports, running := a.m.Value()
		if !running {
			continue
		}
		next, drained := a.seen.Step(reports)
		a.seen = next
		for _, r := range drained {
			a.tell(ctx, n, r)
		}
	}
}

func (a *announcer) tell(ctx context.Context, n Notifier, r sleep.Report) {
	summary, body := Message(r)
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if _, err := n.Send(call, desktopnotify.Notice{AppName: identity.Name, Summary: summary, Body: body, Icon: icon}); err != nil {
		log.Printf("sleep report: tell of the sleep from %s: %v", r.Slept, err)
	}
}
