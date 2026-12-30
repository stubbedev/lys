// Package announce reminds the user in notifications, whose buttons join the
// call of an event, put a reminder off or are done with it, asks about
// invitations, and tells which details of todos stay on this computer.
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
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/ical"
)

const (
	joinKey    = "join"
	snoozeKey  = "snooze"
	dismissKey = "dismiss"
	doneKey    = "done"
	listKey    = "show-day"

	openMessage = "calendar-open"

	// maxLines is how many things one notification names.
	maxLines = 8
)

// buttons are what the button of each key says and shows.
var buttons = map[string]struct{ message, icon string }{
	joinKey:                {"calendar-join", symbolic.Video},
	snoozeKey:              {"calendar-snooze", symbolic.Timer},
	dismissKey:             {"calendar-dismiss", symbolic.Close},
	doneKey:                {"calendar-done", symbolic.Check},
	listKey:                {openMessage, symbolic.Calendar},
	string(ical.Accepted):  {"calendar-accept", symbolic.Check},
	string(ical.Tentative): {"calendar-maybe", symbolic.CircleDot},
	string(ical.Declined):  {"calendar-decline", symbolic.Close},
}

// Asker puts a question to the user, and withdraws it when ctx ends.
type Asker interface {
	AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error)
}

// Calendars is what the buttons do; a calendarapi.Client does it.
type Calendars interface {
	Snooze(ctx context.Context, ids []int64, until time.Time) error
	Dismiss(ctx context.Context, ids []int64) error
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
	Answer(ctx context.Context, k calendarapi.Key, s calendarapi.Scope, a ical.Answer, comment string) (calendarapi.Changed, error)
}

// Window shows what a notification is of; a calendarapi.App does.
type Window interface {
	OpenDay(ctx context.Context, day calendarapi.Moment, token string) error
	OpenEvent(ctx context.Context, k calendarapi.Key, token string) error
	OpenTodo(ctx context.Context, k calendarapi.Key, token string) error
}

// Announcer is service.Signals that also remind the user, and the
// service.Invites. A notification goes once all it tells of is settled
// elsewhere, and all with Life.
type Announcer struct {
	service.Signals
	Life   context.Context
	Ask    Asker
	Tell   Teller
	Does   Calendars
	Window Window
	Open   func(uri, token string) error
	T      func() *i18n.Loader
	Now    func() time.Time
	Zone   func() (*time.Location, error)
	Failed func(error)

	reminders, invitations board
}

// board are the notifications of a kind that are up.
type board struct {
	mu    sync.Mutex
	shown []shown
}

// shown is a notification that is up, and what it still tells of.
type shown struct {
	ids  []int64
	stop context.CancelFunc
}

func (b *board) add(s shown) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.shown = append(b.shown, s)
}

// settle has the notifications go that tell of nothing but ids.
func (b *board) settle(ids []int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.shown {
		s := &b.shown[i]
		s.ids = slices.DeleteFunc(s.ids, func(id int64) bool { return slices.Contains(ids, id) })
		if len(s.ids) == 0 {
			s.stop()
		}
	}
	b.shown = slices.DeleteFunc(b.shown, func(s shown) bool { return len(s.ids) == 0 })
}

// show has ask put up a notification of ids, off the caller's goroutine, until
// they are settled.
func (a *Announcer) show(on *board, ids []int64, ask func(context.Context) error) {
	ctx, stop := context.WithCancel(a.Life)
	on.add(shown{ids: slices.Clone(ids), stop: stop})
	go func() {
		defer stop()
		if err := ask(ctx); err != nil && a.Life.Err() == nil {
			a.Failed(err)
		}
	}()
}

// notice is what one notification says, as Calendar.
func (a *Announcer) notice(summary, body string) desktopnotify.Notice {
	return desktopnotify.Notice{AppName: a.T().Get("calendar-title"), DesktopEntry: calendarapi.AppID, Icon: calendarapi.ClientProgram, Summary: summary, Body: body}
}

// question is a notification with the buttons of keys. A click on it opens what
// it is of.
func (a *Announcer) question(summary, body string, keys ...string) desktopnotify.Question {
	q := desktopnotify.Question{
		Notice:  a.notice(summary, body),
		Actions: []desktopnotify.Action{{Key: notifymodel.DefaultActionID, Label: a.T().Get(openMessage)}},
		Looks:   map[string]fdnotify.ActionLook{},
	}
	for _, key := range keys {
		q.Actions = append(q.Actions, desktopnotify.Action{Key: key, Label: a.T().Get(buttons[key].message)})
		q.Looks[key] = fdnotify.ActionLook{Icon: buttons[key].icon}
	}
	return q
}

// lines are those of a notification of several things, and how many more there
// are.
func (a *Announcer) lines(all []string) string {
	if more := len(all) - maxLines; more > 0 {
		all = append(slices.Clone(all[:maxLines]), a.T().Get("calendar-more", i18n.Int("count", int64(more))))
	}
	return strings.Join(all, "\n")
}

func (a *Announcer) named(summary string) string {
	if summary == "" {
		return a.T().Get("calendar-untitled")
	}
	return summary
}

// when is a time in words, "" for none.
func (a *Announcer) when(start, end calendarapi.Moment) (string, error) {
	zone, err := a.Zone()
	if err != nil {
		return "", err
	}
	if start.IsZero() {
		start, end = end, calendarapi.Moment{}
	}
	if start.IsZero() {
		return "", nil
	}
	return locale.Soon(a.T(), a.Now().In(zone), start.In(zone), end.In(zone), start.Kind == calendarapi.Day), nil
}
