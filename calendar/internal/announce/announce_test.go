package announce

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/locale"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var now = time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC)

type quiet struct{ service.Signals }

func (quiet) Reminders(calendarapi.RemindersEvent) {}
func (quiet) Settled([]int64)                      {}

// desk is the user, who presses key on what asks, or nothing for "", and all
// that a press led to.
type desk struct {
	mu        sync.Mutex
	key       string
	err       error
	asked     []desktopnotify.Question
	withdrawn int
	did       []string
}

func (d *desk) AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error) {
	d.mu.Lock()
	d.asked = append(d.asked, q)
	key, err := d.key, d.err
	d.mu.Unlock()
	if key == "" && err == nil {
		<-ctx.Done()
		d.mu.Lock()
		d.withdrawn++
		d.mu.Unlock()
		return desktopnotify.Answer{}, nil
	}
	return desktopnotify.Answer{Pressed: err == nil, Key: key, Token: "token"}, err
}

func (d *desk) note(format string, args ...any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.did = append(d.did, fmt.Sprintf(format, args...))
}

func (d *desk) Snooze(_ context.Context, ids []int64, until time.Time) error {
	d.note("snooze %v %s", ids, until.Format(time.TimeOnly))
	return nil
}

func (d *desk) Dismiss(_ context.Context, ids []int64) error {
	d.note("dismiss %v", ids)
	return nil
}

func (d *desk) SetDone(_ context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error) {
	d.note("done %d %v", keys[0].Entry, done)
	return "", nil
}

func (d *desk) announcer(ctx context.Context) *Announcer {
	return &Announcer{
		Signals: quiet{}, Life: ctx, Ask: d, Does: d, T: locale.T,
		Open:   func(uri, token string) error { d.note("open %s %s", uri, token); return nil },
		Now:    func() time.Time { return now },
		Zone:   func() (*time.Location, error) { return time.UTC, nil },
		Failed: func(err error) { d.note("failed: %v", err) },
	}
}

func event(id int64, name string) calendarapi.Reminder {
	return calendarapi.Reminder{
		ID: id, Key: calendarapi.Key{Entry: 10 + id}, Summary: name, Location: "Room 1",
		Start: calendarapi.At(now.Add(10 * time.Minute)), End: calendarapi.At(now.Add(time.Hour)),
	}
}

func call(r calendarapi.Reminder) calendarapi.Reminder {
	r.Call = calendarapi.Call{URL: "https://meet.example/a"}
	return r
}

func todo(id int64) calendarapi.Reminder {
	return calendarapi.Reminder{ID: id, Key: calendarapi.Key{Entry: 10 + id}, Todo: true, Summary: "Milk", End: calendarapi.DayOf(now)}
}

func keys(q desktopnotify.Question) string {
	var out []string
	for _, a := range q.Actions {
		out = append(out, a.Key)
	}
	return strings.Join(out, " ")
}

func TestAButtonDoesWhatItSays(t *testing.T) {
	for name, c := range map[string]struct {
		press     string
		err       error
		reminders []calendarapi.Reminder
		buttons   string
		did       []string
	}{
		"a call joined":  {press: joinKey, reminders: []calendarapi.Reminder{call(event(1, "Standup"))}, buttons: "join snooze dismiss", did: []string{"open https://meet.example/a token", "dismiss [1]"}},
		"put off":        {press: snoozeKey, reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"snooze [1] 09:10:00"}},
		"put away":       {press: dismissKey, reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"dismiss [1]"}},
		"a todo done":    {press: doneKey, reminders: []calendarapi.Reminder{todo(3)}, buttons: "snooze done", did: []string{"done 13 true", "dismiss [3]"}},
		"late ones":      {press: snoozeKey, reminders: []calendarapi.Reminder{event(1, "Lunch"), todo(3)}, buttons: "snooze dismiss", did: []string{"snooze [1 3] 09:10:00"}},
		"nobody to tell": {err: errors.New("no daemon"), reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"failed: no daemon"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{key: c.press, err: c.err}
				d.announcer(t.Context()).Reminders(calendarapi.RemindersEvent{Reminders: c.reminders, Late: true})
				synctest.Wait()
				if len(d.asked) != 1 || keys(d.asked[0]) != c.buttons || !slices.Equal(d.did, c.did) {
					t.Errorf("asked %+v and did %q, want the buttons %q and %q", d.asked, d.did, c.buttons, c.did)
				}
			})
		})
	}
}

func TestLateRemindersAreGatheredAndOthersAreNot(t *testing.T) {
	var many []calendarapi.Reminder
	for i := range int64(maxLines + 2) {
		many = append(many, event(i, fmt.Sprint("Event ", i)))
	}
	for name, c := range map[string]struct {
		late  bool
		asked int
	}{"late": {true, 1}, "on time": {false, len(many)}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				d := &desk{}
				d.announcer(ctx).Reminders(calendarapi.RemindersEvent{Reminders: many, Late: c.late})
				synctest.Wait()
				if len(d.asked) != c.asked {
					t.Errorf("%d notifications, want %d", len(d.asked), c.asked)
				}
				if body := d.asked[0].Body; c.late && (strings.Count(body, "\n") != maxLines || !strings.HasSuffix(body, "and \u20682\u2069 more")) {
					t.Errorf("the body is %q", body)
				}
				cancel()
				synctest.Wait()
			})
		})
	}
}

func TestANotificationGoesOnceAllItTellsOfIsSettled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{}
		a := d.announcer(t.Context())
		a.Reminders(calendarapi.RemindersEvent{Reminders: []calendarapi.Reminder{event(1, "a"), event(2, "b")}, Late: true})
		a.Settled([]int64{1, 7})
		synctest.Wait()
		if d.withdrawn != 0 {
			t.Error("a notification went that still tells of a reminder")
		}
		a.Settled([]int64{2})
		synctest.Wait()
		if d.withdrawn != 1 || len(d.did) != 0 {
			t.Errorf("%d withdrawn, did %q", d.withdrawn, d.did)
		}
	})
}

func TestANotificationSaysWhatAndWhen(t *testing.T) {
	untitled := event(1, "")
	untitled.Start, untitled.End = calendarapi.At(now.AddDate(0, 0, 1)), calendarapi.Moment{}
	for name, c := range map[string]struct {
		reminder      calendarapi.Reminder
		summary, body string
	}{
		"today":    {event(1, "Lunch"), "Lunch", "9:10\u202fAM – 10:00\u202fAM · Room 1"},
		"tomorrow": {untitled, "Untitled", "Saturday, Jun 6, 2026, 9:00\u202fAM · Room 1"},
		"a day":    {todo(1), "Milk", "Friday, Jun 5, 2026"},
	} {
		t.Run(name, func(t *testing.T) {
			q, err := (&desk{}).announcer(t.Context()).question([]calendarapi.Reminder{c.reminder})
			if err != nil || q.Summary != c.summary || q.Body != c.body {
				t.Errorf("%q %q, %v, want %q %q", q.Summary, q.Body, err, c.summary, c.body)
			}
		})
	}
}
