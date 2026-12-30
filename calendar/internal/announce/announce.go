// Package announce reminds the user in notifications, whose buttons join the
// call of an event, put a reminder off or are done with it, and tells which
// details of todos stay on this computer.
package announce

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/locale"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
)

const (
	icon = "x-office-calendar"

	joinKey    = "join"
	snoozeKey  = "snooze"
	dismissKey = "dismiss"
	doneKey    = "done"

	// snoozeFor is how long a reminder is put off.
	snoozeFor = 10 * time.Minute
	// maxLines is how many reminders one notification names.
	maxLines = 8
)

// Asker puts a question to the user, and withdraws it when ctx ends.
type Asker interface {
	AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error)
}

// Reminders is what the buttons do; a calendarapi.Client does it.
type Reminders interface {
	Snooze(ctx context.Context, ids []int64, until time.Time) error
	Dismiss(ctx context.Context, ids []int64) error
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
}

// Announcer is service.Signals that also remind the user. A notification goes
// once its reminders are put off or away elsewhere, and all with Life.
type Announcer struct {
	service.Signals
	Life   context.Context
	Ask    Asker
	Tell   Teller
	Does   Reminders
	Open   func(uri, token string) error
	T      func() *i18n.Loader
	Now    func() time.Time
	Zone   func() (*time.Location, error)
	Failed func(error)

	mu    sync.Mutex
	shown []shown
}

// shown is a notification that is up, and the reminders it still tells of.
type shown struct {
	ids  []int64
	stop context.CancelFunc
}

// Reminders implements service.Signals.
func (a *Announcer) Reminders(e calendarapi.RemindersEvent) {
	a.Signals.Reminders(e)
	if e.Late && len(e.Reminders) > 1 {
		a.show(e.Reminders)
		return
	}
	for _, r := range e.Reminders {
		a.show([]calendarapi.Reminder{r})
	}
}

// Settled implements service.Signals.
func (a *Announcer) Settled(ids []int64) {
	a.Signals.Settled(ids)
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.shown {
		s := &a.shown[i]
		s.ids = slices.DeleteFunc(s.ids, func(id int64) bool { return slices.Contains(ids, id) })
		if len(s.ids) == 0 {
			s.stop()
		}
	}
	a.shown = slices.DeleteFunc(a.shown, func(s shown) bool { return len(s.ids) == 0 })
}

// show asks about reminders in one notification, off the caller's goroutine.
func (a *Announcer) show(reminders []calendarapi.Reminder) {
	ids := make([]int64, len(reminders))
	for i, r := range reminders {
		ids[i] = r.ID
	}
	ctx, stop := context.WithCancel(a.Life)
	a.mu.Lock()
	a.shown = append(a.shown, shown{ids: slices.Clone(ids), stop: stop})
	a.mu.Unlock()
	go func() {
		defer stop()
		if err := a.ask(ctx, reminders, ids); err != nil && a.Life.Err() == nil {
			a.Failed(err)
		}
	}()
}

func (a *Announcer) ask(ctx context.Context, reminders []calendarapi.Reminder, ids []int64) error {
	q, err := a.question(reminders)
	if err != nil {
		return err
	}
	answer, err := a.Ask.AskWhile(ctx, q)
	if err != nil || !answer.Pressed {
		return err
	}
	switch answer.Key {
	case joinKey:
		if err := a.Open(reminders[0].Call.URL, answer.Token); err != nil {
			return err
		}
		return a.Does.Dismiss(a.Life, ids)
	case snoozeKey:
		return a.Does.Snooze(a.Life, ids, a.Now().Add(snoozeFor))
	case doneKey:
		if _, err := a.Does.SetDone(a.Life, []calendarapi.Key{reminders[0].Key}, true); err != nil {
			return err
		}
		return a.Does.Dismiss(a.Life, ids)
	default:
		return a.Does.Dismiss(a.Life, ids)
	}
}

// question is the notification of reminders.
func (a *Announcer) question(reminders []calendarapi.Reminder) (desktopnotify.Question, error) {
	zone, err := a.Zone()
	if err != nil {
		return desktopnotify.Question{}, err
	}
	t, now := a.T(), a.Now().In(zone)
	name := func(r calendarapi.Reminder) string {
		if r.Summary == "" {
			return t.Get("calendar-untitled")
		}
		return r.Summary
	}
	when := func(r calendarapi.Reminder) string {
		start, end := r.Start, r.End
		if start.IsZero() {
			start, end = end, calendarapi.Moment{}
		}
		if start.IsZero() {
			return ""
		}
		return locale.Soon(t, now, start.In(zone), end.In(zone), start.Kind == calendarapi.Day)
	}
	button := func(key string) desktopnotify.Action {
		return desktopnotify.Action{Key: key, Label: t.Get("calendar-" + key)}
	}
	q := desktopnotify.Question{AppName: calendarapi.Program, Icon: icon, Category: fdnotify.ReminderCategory, Timeout: -1}
	if len(reminders) > 1 {
		q.Summary = t.Get("calendar-late", i18n.Int("count", int64(len(reminders))))
		var lines []string
		for _, r := range reminders[:min(len(reminders), maxLines)] {
			lines = append(lines, i18n.Detail(name(r), when(r)))
		}
		if more := len(reminders) - maxLines; more > 0 {
			lines = append(lines, t.Get("calendar-more", i18n.Int("count", int64(more))))
		}
		q.Body = strings.Join(lines, "\n")
		q.Actions = []desktopnotify.Action{button(snoozeKey), button(dismissKey)}
		return q, nil
	}
	r := reminders[0]
	q.Summary, q.Body = name(r), i18n.Detail(when(r), r.Location)
	if r.Call.URL != "" {
		q.Actions = append(q.Actions, button(joinKey))
	}
	last := button(dismissKey)
	if r.Todo {
		last = button(doneKey)
	}
	q.Actions = append(q.Actions, button(snoozeKey), last)
	return q, nil
}
