package announce

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
)

// Reminders implements service.Signals.
func (a *Announcer) Reminders(e calendarapi.RemindersEvent) {
	a.Signals.Reminders(e)
	if e.Late && len(e.Reminders) > 1 {
		a.remind(e.Reminders)
		return
	}
	for _, r := range e.Reminders {
		a.remind([]calendarapi.Reminder{r})
	}
}

// Settled implements service.Signals.
func (a *Announcer) Settled(ids []int64) {
	a.Signals.Settled(ids)
	a.reminders.settle(ids)
}

func (a *Announcer) remind(reminders []calendarapi.Reminder) {
	ids := make([]int64, len(reminders))
	for i, r := range reminders {
		ids[i] = r.ID
	}
	a.show(&a.reminders, ids, func(ctx context.Context) error { return a.askReminders(ctx, reminders, ids) })
}

func (a *Announcer) askReminders(ctx context.Context, reminders []calendarapi.Reminder, ids []int64) error {
	delays, err := a.delays(reminders)
	if err != nil {
		return err
	}
	q, err := a.reminding(reminders, delays)
	if err != nil {
		return err
	}
	answer, err := a.Ask.AskWhile(ctx, q)
	if err != nil || !answer.Pressed {
		return err
	}
	if answer.Key == snoozeKey {
		return a.Does.Snooze(a.Life, ids, a.Now().Add(usualDelay))
	}
	if i := slices.IndexFunc(delays, func(d delay) bool { return d.key == answer.Key }); i >= 0 {
		return a.Does.Snooze(a.Life, ids, delays[i].until(a.Now()))
	}
	first := reminders[0]
	switch answer.Key {
	case joinKey:
		err = a.Open(first.Call.URL, answer.Token)
	case doneKey:
		_, err = a.Does.SetDone(a.Life, []calendarapi.Key{first.Key}, true)
	case notifymodel.DefaultActionID:
		switch {
		case len(reminders) > 1:
			err = a.Window.OpenDay(a.Life, calendarapi.Moment{}, answer.Token)
		case first.Todo:
			err = a.Window.OpenTodo(a.Life, first.Key, answer.Token)
		default:
			err = a.Window.OpenEvent(a.Life, first.Key, answer.Token)
		}
	}
	if err != nil {
		return err
	}
	return a.Does.Dismiss(a.Life, ids)
}

// reminding is the notification of reminders, which can be put off by delays.
func (a *Announcer) reminding(reminders []calendarapi.Reminder, delays []delay) (desktopnotify.Question, error) {
	lines, keys := make([]string, len(reminders)), []string{snoozeKey, dismissKey}
	for i, r := range reminders {
		when, err := a.when(r.Start, r.End)
		if err != nil {
			return desktopnotify.Question{}, err
		}
		if len(reminders) > 1 {
			lines[i] = i18n.Detail(a.named(r.Summary), when)
		} else {
			lines[i] = i18n.Detail(when, r.Location)
		}
	}
	first := reminders[0]
	summary := a.named(first.Summary)
	switch {
	case len(reminders) > 1:
		summary = a.T().Get("calendar-late", i18n.Int("count", int64(len(reminders))))
	case first.Todo:
		keys = []string{doneKey, snoozeKey}
	case first.Call.URL != "":
		keys = []string{joinKey, snoozeKey}
	}
	q := a.question(summary, a.lines(lines), keys...)
	q.Category, q.Timeout = fdnotify.ReminderCategory, -1
	choices := make([]desktopnotify.Action, len(delays))
	for i, d := range delays {
		choices[i] = desktopnotify.Action{Key: d.key, Label: d.label}
	}
	q.Looks[snoozeKey] = fdnotify.ActionLook{Icon: buttons[snoozeKey].icon, Choices: choices}
	return q, nil
}

const (
	// usualDelay is how long a reminder is put off where there is no choice.
	usualDelay = 10 * time.Minute
	// morning is the hour that a reminder comes again at tomorrow.
	morning = 9
)

// delay is a way to put a reminder off.
type delay struct {
	key, label string
	until      func(now time.Time) time.Time
}

// delays are the ways to put reminders off: for an event to come those that end
// before it starts, and that it does.
func (a *Announcer) delays(reminders []calendarapi.Reminder) ([]delay, error) {
	zone, err := a.Zone()
	if err != nil {
		return nil, err
	}
	t, now := a.T(), a.Now().In(zone)
	var out []delay
	left, comes := time.Duration(0), false
	if r := reminders[0]; len(reminders) == 1 && !r.Todo && r.Start.Kind != calendarapi.Day && !r.Start.IsZero() {
		start := r.Start.In(zone)
		left = start.Sub(now)
		if comes = left > time.Minute; comes {
			out = append(out, delay{snoozeKey + "-start", t.Get("calendar-snooze-start"), func(time.Time) time.Time { return start }})
		}
	}
	for _, d := range []time.Duration{5 * time.Minute, usualDelay, 30 * time.Minute, time.Hour} {
		if comes && d >= left {
			continue
		}
		label := t.Get("calendar-snooze-minutes", i18n.Int("count", int64(d/time.Minute)))
		if d == time.Hour {
			label = t.Get("calendar-snooze-hour")
		}
		out = append(out, delay{snoozeKey + "-" + strconv.Itoa(int(d/time.Minute)), label, func(now time.Time) time.Time { return now.Add(d) }})
	}
	if len(reminders) > 1 || reminders[0].Todo {
		y, m, d := now.Date()
		tomorrow := time.Date(y, m, d+1, morning, 0, 0, 0, zone)
		label := i18n.Unisolated(t.Get("calendar-snooze-tomorrow", i18n.Str("time", t.Time(tomorrow))))
		out = append(out, delay{snoozeKey + "-tomorrow", label, func(time.Time) time.Time { return tomorrow }})
	}
	return out, nil
}
