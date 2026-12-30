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
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/internal/locale"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var now = time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC)

// desk is the user, who presses key on what asks, or nothing for "", and all
// that a press led to.
type desk struct {
	mu  sync.Mutex
	key string
	err error
	// refuses is why an answer does not go through.
	refuses   error
	asked     []desktopnotify.Question
	withdrawn int
	did       []string
	told      []desktopnotify.Notice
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

func (d *desk) Send(_ context.Context, n desktopnotify.Notice) error {
	if d.err != nil {
		return d.err
	}
	d.note("tell %s: %s", n.Summary, n.Body)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.told = append(d.told, n)
	return nil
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

func (d *desk) Answer(_ context.Context, k calendarapi.Key, s calendarapi.Scope, a ical.Answer, _ string) (calendarapi.Changed, error) {
	d.note("answer %d %s %s", k.Entry, s, a)
	return calendarapi.Changed{}, d.refuses
}

func (d *desk) OpenDay(_ context.Context, day calendarapi.Moment, token string) error {
	d.note("day %d %s", day.Seconds, token)
	return nil
}

func (d *desk) OpenEvent(_ context.Context, k calendarapi.Key, token string) error {
	d.note("event %d %s", k.Entry, token)
	return nil
}

func (d *desk) OpenTodo(_ context.Context, k calendarapi.Key, token string) error {
	d.note("todo %d %s", k.Entry, token)
	return nil
}

func (d *desk) announcer(ctx context.Context) *Announcer {
	return &Announcer{
		Signals: calendartest.Silent{}, Life: ctx, Ask: d, Tell: d, Does: d, Window: d, T: locale.T,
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
		if a.Key == notifymodel.DefaultActionID {
			continue
		}
		out = append(out, a.Key)
	}
	return strings.Join(out, " ")
}

func TestWhatAServerLacksIsTold(t *testing.T) {
	for name, c := range map[string]struct {
		err error
		did []string
	}{
		"told":           {did: []string{"tell “\u2068Errands\u2069” does not keep all of a todo: Its server has no place for: \u2068time of day, priority\u2069. They stay on this computer."}},
		"nobody to tell": {err: errors.New("no daemon"), did: []string{"failed: no daemon"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{err: c.err}
				d.announcer(t.Context()).Lacks("Errands", []source.Detail{source.TimeOfDay, source.Priority})
				synctest.Wait()
				if !slices.Equal(d.did, c.did) {
					t.Errorf("it did %q, want %q", d.did, c.did)
				}
			})
		})
	}
}

func TestAButtonDoesWhatItSays(t *testing.T) {
	for name, c := range map[string]struct {
		press     string
		err       error
		reminders []calendarapi.Reminder
		buttons   string
		did       []string
	}{
		"a call joined":  {press: joinKey, reminders: []calendarapi.Reminder{call(event(1, "Standup"))}, buttons: "join snooze", did: []string{"open https://meet.example/a token", "dismiss [1]"}},
		"put off":        {press: snoozeKey, reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"snooze [1] 09:10:00"}},
		"put away":       {press: dismissKey, reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"dismiss [1]"}},
		"a todo done":    {press: doneKey, reminders: []calendarapi.Reminder{todo(3)}, buttons: "done snooze", did: []string{"done 13 true", "dismiss [3]"}},
		"late ones":      {press: snoozeKey, reminders: []calendarapi.Reminder{event(1, "Lunch"), todo(3)}, buttons: "snooze dismiss", did: []string{"snooze [1 3] 09:10:00"}},
		"a click":        {press: notifymodel.DefaultActionID, reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"event 11 token", "dismiss [1]"}},
		"on a todo":      {press: notifymodel.DefaultActionID, reminders: []calendarapi.Reminder{todo(3)}, buttons: "done snooze", did: []string{"todo 13 token", "dismiss [3]"}},
		"on late ones":   {press: notifymodel.DefaultActionID, reminders: []calendarapi.Reminder{event(1, "Lunch"), todo(3)}, buttons: "snooze dismiss", did: []string{"day 0 token", "dismiss [1 3]"}},
		"for a while":    {press: "snooze-5", reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"snooze [1] 09:05:00"}},
		"to its start":   {press: "snooze-start", reminders: []calendarapi.Reminder{event(1, "Lunch")}, buttons: "snooze dismiss", did: []string{"snooze [1] 09:10:00"}},
		"to tomorrow":    {press: "snooze-tomorrow", reminders: []calendarapi.Reminder{todo(3)}, buttons: "done snooze", did: []string{"snooze [3] 09:00:00"}},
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

func TestAReminderIsPutOffByWhatMakesSense(t *testing.T) {
	started, long := event(1, "Lunch"), event(1, "Lunch")
	started.Start = calendarapi.At(now.Add(-time.Minute))
	long.Start = calendarapi.At(now.Add(45 * time.Minute))
	for name, c := range map[string]struct {
		reminders []calendarapi.Reminder
		want      string
	}{
		"soon":    {[]calendarapi.Reminder{event(1, "Lunch")}, "When it starts|In 5 minutes"},
		"later":   {[]calendarapi.Reminder{long}, "When it starts|In 5 minutes|In 10 minutes|In 30 minutes"},
		"started": {[]calendarapi.Reminder{started}, "In 5 minutes|In 10 minutes|In 30 minutes|In 1 hour"},
		"a todo":  {[]calendarapi.Reminder{todo(1)}, "In 5 minutes|In 10 minutes|In 30 minutes|In 1 hour|Tomorrow at 9:00\u202fAM"},
		"several": {[]calendarapi.Reminder{event(1, "Lunch"), todo(1)}, "In 5 minutes|In 10 minutes|In 30 minutes|In 1 hour|Tomorrow at 9:00\u202fAM"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{key: dismissKey}
				d.announcer(t.Context()).Reminders(calendarapi.RemindersEvent{Reminders: c.reminders, Late: true})
				synctest.Wait()
				var got []string
				for _, a := range d.asked[0].Looks[snoozeKey].Choices {
					got = append(got, i18n.Unisolated(a.Label))
				}
				if strings.Join(got, "|") != c.want {
					t.Errorf("the choices are %q, want %q", got, c.want)
				}
			})
		})
	}
}

func invite(entry int64, name string) service.Invite {
	return service.Invite{
		Key: calendarapi.Key{Entry: entry}, Summary: name, Location: "Room 1", Start: calendarapi.At(now.Add(time.Hour)), End: calendarapi.At(now.Add(2 * time.Hour)),
		From: calendarapi.Person{Name: "Ana"}, Scope: calendarapi.All,
	}
}

func TestAnInvitationIsAnsweredWhereItIsTold(t *testing.T) {
	for name, c := range map[string]struct {
		press   string
		refuses error
		did     []string
	}{
		"accepted": {press: string(ical.Accepted), did: []string{"answer 7 all ACCEPTED"}},
		"maybe":    {press: string(ical.Tentative), did: []string{"answer 7 all TENTATIVE"}},
		"declined": {press: string(ical.Declined), did: []string{"answer 7 all DECLINED"}},
		"opened":   {press: notifymodel.DefaultActionID, did: []string{"event 7 token"}},
		"refused":  {press: string(ical.Accepted), refuses: errors.New("no server"), did: []string{"answer 7 all ACCEPTED", "tell The answer to “Lunch” did not go through: ", "failed: no server"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := &desk{key: c.press, refuses: c.refuses}
				d.announcer(t.Context()).Invited([]service.Invite{invite(7, "Lunch")})
				synctest.Wait()
				if len(d.asked) != 1 || keys(d.asked[0]) != "ACCEPTED TENTATIVE DECLINED" || !slices.Equal(d.did, c.did) {
					t.Fatalf("asked %+v and did %q, want %q", d.asked, d.did, c.did)
				}
				if q := d.asked[0]; q.Summary != "Lunch" || q.Body != "Ana invites you\n10:00\u202fAM – 11:00\u202fAM · Room 1" {
					t.Errorf("it says %q %q", q.Summary, q.Body)
				}
			})
		})
	}
}

func TestManyInvitationsAreToldOfAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := &desk{}
		a := d.announcer(t.Context())
		a.Invited([]service.Invite{invite(1, "a"), invite(2, "b")})
		synctest.Wait()
		if len(d.asked) != 2 {
			t.Fatalf("two are asked in %d notifications", len(d.asked))
		}
		a.Answered([]int64{1})
		synctest.Wait()
		if d.withdrawn != 1 {
			t.Errorf("one was answered and %d withdrawn", d.withdrawn)
		}
		d.key = notifymodel.DefaultActionID
		a.Invited([]service.Invite{invite(3, "c"), invite(4, "d"), invite(5, "e"), invite(6, "f")})
		synctest.Wait()
		last := d.asked[len(d.asked)-1]
		if len(d.asked) != 3 || keys(last) != listKey || strings.Count(last.Body, "\n") != 3 || len(d.did) != 1 || !strings.HasPrefix(d.did[0], "day ") {
			t.Errorf("four are asked as %+v, and it did %q", last, d.did)
		}
		a.Answered([]int64{2})
		synctest.Wait()
	})
}

func TestEveryNotificationIsFromCalendar(t *testing.T) {
	for language, name := range map[string]string{"en-US": "Calendar", "nl": "Agenda"} {
		t.Run(language, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				spoken, err := i18n.Select(locale.Assets(), []i18n.LangID{i18n.MustLangID(language)})
				if err != nil {
					t.Fatal(err)
				}
				d := &desk{key: string(ical.Accepted), refuses: errors.New("no server")}
				a := d.announcer(t.Context())
				a.T = func() *i18n.Loader { return spoken }
				a.Lacks("Errands", []source.Detail{source.Priority})
				a.Invited([]service.Invite{invite(7, "Lunch")})
				a.Reminders(calendarapi.RemindersEvent{Reminders: []calendarapi.Reminder{event(1, "Standup")}})
				synctest.Wait()
				said := slices.Clone(d.told)
				for _, q := range d.asked {
					said = append(said, q.Notice)
				}
				if len(said) != 4 {
					t.Fatalf("%d notifications, want 4", len(said))
				}
				for _, n := range said {
					if n.AppName != name || n.DesktopEntry != calendarapi.AppID || n.Icon != calendarapi.ClientProgram {
						t.Errorf("%q is from %q, %q with %q", n.Summary, n.AppName, n.DesktopEntry, n.Icon)
					}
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
				if slices.ContainsFunc(d.asked, func(q desktopnotify.Question) bool { return q.Category != fdnotify.ReminderCategory }) {
					t.Error("a reminder is not told as one, so it has not the sound of one")
				}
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
			q, err := (&desk{}).announcer(t.Context()).reminding([]calendarapi.Reminder{c.reminder}, nil)
			if err != nil || q.Summary != c.summary || q.Body != c.body {
				t.Errorf("%q %q, %v, want %q %q", q.Summary, q.Body, err, c.summary, c.body)
			}
		})
	}
}
