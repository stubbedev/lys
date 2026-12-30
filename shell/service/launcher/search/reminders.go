package search

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/undoing"
)

// Reminders is lys-calendar's todos, a reminder being one with an alarm when
// it is due (calendarapi.Client).
type Reminders interface {
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error)
	OpenTodos(ctx context.Context, list calendarapi.CalendarID) ([]calendarapi.Task, error)
	DeleteTodos(ctx context.Context, keys []calendarapi.Key, r calendarapi.Reach) (calendarapi.Token, error)
	Undo(ctx context.Context, t calendarapi.Token) (calendarapi.Token, error)
}

const (
	remindWord = "remind "
	// maxReminders is how many reminders are listed, the soonest.
	maxReminders = 50
)

// ReminderAnswer answers `remind 17:00 call` and `remind 30m call` with
// adding the reminder.
type ReminderAnswer struct {
	reminders Reminders
	undo      undoing.Offer
	now       func() time.Time
}

// NewReminderAnswer adds to r, reading times of day by now.
func NewReminderAnswer(r Reminders, undo undoing.Offer, now func() time.Time) *ReminderAnswer {
	return &ReminderAnswer{reminders: r, undo: undo, now: now}
}

// Spec implements Provider.
func (*ReminderAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*ReminderAnswer) prefixes() []string { return []string{"remind"} }

// newReminder is an answer's data.
type newReminder struct {
	at    time.Time
	label string
}

// Answer implements Answerer: after `remind` a length or a time of day, or
// a day and a time of day on it, then the label.
func (a *ReminderAnswer) Answer(query string) []Entry {
	rest, ok := typedArg(query, remindWord)
	if !ok || rest == "" {
		return nil
	}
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
		return []Entry{a.entry(at, dayLabel, shelllocale.T("launcher-timer-remind-on", i18n.Str("time", shelllocale.Desktop().DateTime(at))))}
	}
	s, ok := reminderSpan(when)
	if !ok {
		return nil
	}
	return []Entry{a.entry(s.End(a.now()), label, s.title("launcher-timer-remind-in", "launcher-timer-remind-at"))}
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

func (*ReminderAnswer) entry(at time.Time, label, title string) Entry {
	label = strings.TrimSpace(label)
	return Entry{ID: "reminder-add", Title: title, Subtitle: label, Icon: iconTimer, Data: newReminder{at: at, label: label}}
}

// Actions implements Provider: the reminder is added when chosen.
func (a *ReminderAnswer) Actions(e Entry) []Action {
	d, ok := e.Data.(newReminder)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: symbolic.Timer, Run: func(ctx context.Context) Outcome {
		summary := d.label
		if summary == "" {
			summary = shelllocale.T("launcher-timer-kind-reminder")
		}
		due := calendarapi.At(d.at)
		added, err := a.reminders.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: summary, Due: due, Alarms: []calendarapi.Alarm{{At: due}}}, calendarapi.RemindAsGiven)
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-reminder-not-added"), Err: err}
		}
		a.undo(shelllocale.T("undo-added", i18n.Str("what", summary)), undoing.By(added.Undo, a.reminders.Undo))
		return Close{}
	}}}
}

// ComingReminders lists the reminders to come, from two typed letters, with
// Cancel.
type ComingReminders struct {
	reminders Reminders
	undo      undoing.Offer
	now       func() time.Time
	failed    func(error)
}

// NewComingReminders lists r's, those after now; what cannot be listed goes to
// failed.
func NewComingReminders(r Reminders, undo undoing.Offer, now func() time.Time, failed func(error)) *ComingReminders {
	return &ComingReminders{reminders: r, undo: undo, now: now, failed: failed}
}

// Spec implements Provider.
func (*ComingReminders) Spec() Spec { return Spec{Section: SectionTimers, MinQuery: 2} }

// Load implements Loader.
func (r *ComingReminders) Load(ctx context.Context, publish func([]Entry)) {
	open, err := r.reminders.OpenTodos(ctx, "")
	if err != nil {
		if ctx.Err() == nil {
			r.failed(err)
		}
		return
	}
	now := r.now()
	due := func(t calendarapi.Task) time.Time { return t.Todo.Due.In(now.Location()) }
	open = slices.DeleteFunc(open, func(t calendarapi.Task) bool {
		return len(t.Todo.Alarms) == 0 || t.Todo.Due.IsZero() || !due(t).After(now)
	})
	slices.SortStableFunc(open, func(a, b calendarapi.Task) int { return due(a).Compare(due(b)) })
	open = open[:min(len(open), maxReminders)]
	out := make([]Entry, len(open))
	for i, t := range open {
		out[i] = Entry{
			ID: "reminder:" + strconv.FormatInt(t.Key.Entry, 10), Title: t.Todo.Summary,
			Subtitle: shelllocale.T("launcher-timer-reminds-at", i18n.Str("time", reminderTime(due(t), now))),
			Keywords: shelllocale.T("launcher-timer-kind-reminder") + " reminder remind alarm cancel running", Icon: iconTimer, Data: t.Key,
		}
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

// Actions implements Provider: Cancel.
func (r *ComingReminders) Actions(e Entry) []Action {
	key, ok := e.Data.(calendarapi.Key)
	if !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-cancel-timer"), Icon: symbolic.Close, Key: ActionKeyDelete, Run: func(ctx context.Context) Outcome {
		deleted, err := r.reminders.DeleteTodos(ctx, []calendarapi.Key{key}, calendarapi.Own)
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-timer-gone"), Err: err}
		}
		r.undo(shelllocale.T("undo-deleted", i18n.Str("what", e.Title)), undoing.By(deleted, r.reminders.Undo))
		return Reload{}
	}}}
}
