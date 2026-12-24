package search

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/timers"
)

// Timers is the shell's timers, stopwatches and reminders
// (*timers.Service).
type Timers interface {
	StartTimer(d time.Duration, label string) timers.Run
	StartReminder(at time.Time, label string) timers.Run
	StartStopwatch(label string) timers.Run
	Running() []timers.Run
	Cancel(id timers.ID) bool
	Stop(id timers.ID) bool
}

// The words starting a timer, a stopwatch and a reminder.
const (
	timerWord     = "timer "
	stopwatchWord = "stopwatch "
	remindWord    = "remind "
)

// iconTimer leads every timer row.
var iconTimer launcher.Icon = launcher.IconName(symbolic.Timer)

// TimerAnswer answers `timer 10m tea`, `stopwatch` and `remind 17:00
// call` (or `remind 30m call`) with starting it. Any other query costs a
// few comparisons.
type TimerAnswer struct {
	timers Timers
	now    func() time.Time
}

// NewTimerAnswer starts runs on t, placing reminders by now.
func NewTimerAnswer(t Timers, now func() time.Time) *TimerAnswer {
	return &TimerAnswer{timers: t, now: now}
}

// Spec implements Provider.
func (*TimerAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*TimerAnswer) prefixes() []string { return []string{"timer", "stopwatch", "remind"} }

// startRun is an answer's data: the run to start, ending after length
// or at the time of day, or at at for a reminder on a day named,
// labelled label.
type startRun struct {
	kind  timers.Kind
	span  span
	at    time.Time
	label string
}

// end is when a reminder started at now fires.
func (r startRun) end(now time.Time) time.Time {
	if !r.at.IsZero() {
		return r.at
	}
	return r.span.End(now)
}

// Answer implements Answerer.
func (a *TimerAnswer) Answer(query string) []Entry {
	if label, ok := typedArg(query, stopwatchWord); ok {
		return []Entry{a.entry(startRun{kind: timers.KindStopwatch, label: label}, shelllocale.T("launcher-timer-start-stopwatch"))}
	}
	if rest, ok := typedArg(query, timerWord); ok && rest != "" {
		length, label, _ := strings.Cut(rest, " ")
		d, ok := parseLength(length, timerUnits)
		if !ok {
			return nil
		}
		run := startRun{kind: timers.KindTimer, span: span{length: d, text: length}, label: strings.TrimSpace(label)}
		return []Entry{a.entry(run, shelllocale.T("launcher-timer-start-timer", i18n.Str("span", length)))}
	}
	if rest, ok := typedArg(query, remindWord); ok && rest != "" {
		return a.reminder(rest)
	}
	return nil
}

// reminder answers what follows `remind `: a length or a time of day, or
// a day and a time of day on it, then the label.
func (a *TimerAnswer) reminder(rest string) []Entry {
	when, label, _ := strings.Cut(rest, " ")
	if day, ok := parseReminderDay(when); ok {
		clockText, dayLabel, _ := strings.Cut(strings.TrimSpace(label), " ")
		clock, ok := parseTimeOfDay(clockText)
		if !ok {
			return nil
		}
		at, ok := day.at(clock, a.now())
		if !ok {
			return nil
		}
		run := startRun{kind: timers.KindReminder, at: at, label: strings.TrimSpace(dayLabel)}
		return []Entry{a.entry(run, shelllocale.T("launcher-timer-remind-on", i18n.Str("time", shelllocale.Desktop().DateTime(at))))}
	}
	s, ok := reminderSpan(when)
	if !ok {
		return nil
	}
	run := startRun{kind: timers.KindReminder, span: s, label: strings.TrimSpace(label)}
	return []Entry{a.entry(run, s.title("launcher-timer-remind-in", "launcher-timer-remind-at"))}
}

// reminderDay is the day a reminder's time of day falls on, as typed:
// today, tomorrow, or the next of a weekday.
type reminderDay struct {
	// after is how many days after today it falls; for a weekday, the
	// weekday instead.
	after   int
	weekday time.Weekday
	named   bool
}

// The words naming a reminder's day.
const (
	dayToday    = "today"
	dayTomorrow = "tomorrow"
)

// weekdayWords name each weekday, in full or by its first three letters.
var weekdayWords = map[string]time.Weekday{
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday, "wednesday": time.Wednesday,
	"thursday": time.Thursday, "friday": time.Friday, "saturday": time.Saturday,
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// parseReminderDay reads word as a reminder's day.
func parseReminderDay(word string) (reminderDay, bool) {
	word = strings.ToLower(word)
	switch word {
	case dayToday:
		return reminderDay{}, true
	case dayTomorrow:
		return reminderDay{after: 1}, true
	}
	wd, ok := weekdayWords[word]
	return reminderDay{weekday: wd, named: true}, ok
}

// at is when clock falls on the day, read at now in now's location: a
// weekday's next one still ahead, false for a time today already
// passed.
func (d reminderDay) at(clock daytime.Time, now time.Time) (time.Time, bool) {
	after := d.after
	if d.named {
		after = (int(d.weekday) - int(now.Weekday()) + 7) % 7
	}
	at := clock.On(now.AddDate(0, 0, after))
	if d.named && !at.After(now) {
		at = at.AddDate(0, 0, 7)
	}
	return at, at.After(now)
}

// reminderSpan reads a reminder's 24-hour time of day, or a length.
func reminderSpan(when string) (span, bool) {
	if clock, ok := parseTimeOfDay(when); ok {
		return span{clock: clock, until: true, text: when}, true
	}
	d, ok := parseLength(when, timerUnits)
	return span{length: d, text: when}, ok
}

func (*TimerAnswer) entry(run startRun, title string) Entry {
	return Entry{ID: "timer-start", Title: title, Subtitle: run.label, Icon: iconTimer, Data: run}
}

// Actions implements Provider: the run starts when chosen.
func (a *TimerAnswer) Actions(e Entry) []Action {
	d, ok := e.Data.(startRun)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: symbolic.Timer, Run: func(context.Context) Outcome {
		switch d.kind {
		case timers.KindStopwatch:
			a.timers.StartStopwatch(d.label)
		case timers.KindReminder:
			a.timers.StartReminder(d.end(a.now()), d.label)
		case timers.KindTimer:
			a.timers.StartTimer(d.span.length, d.label)
		}
		return Close{}
	}}}
}

// RunningTimers lists the timers, stopwatches and reminders running,
// from two typed letters, with Cancel, and Stop on a stopwatch.
type RunningTimers struct {
	timers Timers
	now    func() time.Time
}

// NewRunningTimers lists t's runs, timing them by now.
func NewRunningTimers(t Timers, now func() time.Time) *RunningTimers {
	return &RunningTimers{timers: t, now: now}
}

// Spec implements Provider.
func (*RunningTimers) Spec() Spec { return Spec{Section: SectionTimers, MinQuery: 2} }

// Immediate implements Immediate: the runs are in memory.
func (*RunningTimers) Immediate() {}

// timerKinds are each kind's name key and the words that find it.
var timerKinds = map[timers.Kind]struct{ name, keywords string }{
	timers.KindTimer:     {"launcher-timer-kind-timer", "timer countdown cancel running"},
	timers.KindReminder:  {"launcher-timer-kind-reminder", "reminder remind alarm cancel running"},
	timers.KindStopwatch: {"launcher-timer-kind-stopwatch", "stopwatch stop cancel running"},
}

// Load implements Loader.
func (r *RunningTimers) Load(_ context.Context, publish func([]Entry)) {
	running := r.timers.Running()
	now := r.now()
	out := make([]Entry, 0, len(running))
	for _, run := range running {
		kind := timerKinds[run.Kind]
		title := run.Label
		if title == "" {
			title = shelllocale.T(kind.name)
		}
		var subtitle string
		switch run.Kind {
		case timers.KindStopwatch:
			subtitle = shelllocale.T("launcher-timer-running-for", i18n.Str("time", clock.FormatDuration(timers.Elapsed(run, now))))
		case timers.KindReminder:
			subtitle = shelllocale.T("launcher-timer-reminds-at", i18n.Str("time", reminderTime(run.Ends.In(now.Location()), now)))
		case timers.KindTimer:
			subtitle = shelllocale.T("launcher-timer-left", i18n.Str("time", clock.FormatDuration(timers.Left(run, now))))
		}
		out = append(out, Entry{
			ID: "timer:" + strconv.FormatUint(uint64(run.ID), 10), Title: title, Subtitle: subtitle,
			Keywords: shelllocale.T(kind.name) + " " + kind.keywords, Icon: iconTimer, Data: run,
		})
	}
	publish(out)
}

// reminderTime is when a reminder fires, as its row says it: the time
// of day today, else the day and time.
func reminderTime(at, now time.Time) string {
	if y, m, d := at.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return shelllocale.Desktop().Time(at)
	}
	return shelllocale.Desktop().DateTime(at)
}

// errRunGone is a run that ended or was cancelled since it was listed.
var errRunGone = errors.New("the timer is no longer running")

// Actions implements Provider: Stop on a stopwatch, and Cancel.
func (r *RunningTimers) Actions(e Entry) []Action {
	run, ok := e.Data.(timers.Run)
	if !ok {
		return nil
	}
	gone := Failed{Summary: shelllocale.T("launcher-timer-gone"), Err: errRunGone}
	var out []Action
	if run.Kind == timers.KindStopwatch {
		out = append(out, Action{Title: shelllocale.T("launcher-action-stop-stopwatch"), Icon: symbolic.Square, Run: func(context.Context) Outcome {
			if !r.timers.Stop(run.ID) {
				return gone
			}
			return Close{}
		}})
	}
	return append(out, Action{Title: shelllocale.T("launcher-action-cancel-timer"), Icon: symbolic.Close, Key: ActionKeyDelete, Run: func(context.Context) Outcome {
		if !r.timers.Cancel(run.ID) {
			return gone
		}
		return Reload{}
	}})
}
