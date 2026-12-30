package service_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/internal/reminding"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/itemsync/remote"
	"github.com/stubbedev/lys/lib/mediatype"
)

// rules take one side whole, or none.
type rules struct{}

func (rules) Same(a, b itemsync.Content) bool { return a == b }

func (rules) Merge(base, local, remote itemsync.Content) (itemsync.Content, bool) {
	switch base {
	case local:
		return remote, true
	case remote:
		return local, true
	}
	return itemsync.Content{}, false
}

func (rules) Copy(c itemsync.Content, id itemsync.ID) itemsync.Content {
	return itemsync.Content{Type: c.Type, Data: strings.ReplaceAll(c.Data, "UID:", "UID:"+string(id))}
}

// world is a service and all it talks to, in a bubble of synctest whose time
// begins on a Saturday, 2000-01-01.
type world struct {
	t *testing.T
	*service.Service
	store    *store.Store
	cfg      service.Config
	settings config.CalendarConfig

	mu     sync.Mutex
	invoke func(func())
	alarm  func()
	timer  *time.Timer
	// slept is how much further the clock is than time awake.
	slept     time.Duration
	zone      *time.Location
	arms      int
	closed    bool
	entries   int
	reminders []string
	settled   []int64
	invites   []string
	sent      []service.Letter
	mailFails error
	birthdays []contactsapi.Day
	logged    []string
	// stands are how the account was last told to stand for each use.
	stands map[service.Use]string
	// lacks are what the user was told that servers have no place for.
	lacks []string
}

func (w *world) Now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return time.Now().Add(w.slept).UTC()
}

func (w *world) Arm(at time.Time, fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.needsClock("Arm")
	w.arms++
	if w.timer != nil {
		w.timer.Stop()
	}
	w.alarm = fn
	w.timer = time.AfterFunc(at.Sub(time.Now().Add(w.slept)), w.ring)
}

func (w *world) ring() {
	w.mu.Lock()
	fn := w.alarm
	w.alarm = nil
	w.mu.Unlock()
	if fn != nil {
		w.invoke(fn)
	}
}

func (w *world) Disarm() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.needsClock("Disarm")
	w.alarm = nil
	if w.timer != nil {
		w.timer.Stop()
	}
}

// Close closes the clock, which nothing may ask for anything after.
func (w *world) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return nil
}

// needsClock fails the test where the clock is closed. mu is held.
func (w *world) needsClock(what string) {
	if w.closed {
		w.t.Errorf("%s was asked of a closed clock", what)
	}
}

// suspend has the machine sleep for d.
func (w *world) suspend(d time.Duration) {
	w.mu.Lock()
	w.slept += d
	w.mu.Unlock()
	w.ring()
	synctest.Wait()
}

// pass has time pass.
func (w *world) pass(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func (w *world) Entries([]calendarapi.CalendarID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.entries++
}

func (*world) Calendars([]calendarapi.Calendar) {}

func (w *world) Reminders(e calendarapi.RemindersEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var names []string
	for _, r := range e.Reminders {
		names = append(names, r.Summary+"@"+r.When().In(w.zone).Format("2T15:04"))
	}
	if e.Late {
		names = append(names, "late")
	}
	w.reminders = append(w.reminders, strings.Join(names, " "))
}

func (w *world) Settled(ids []int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.settled = append(w.settled, ids...)
}

func (w *world) Invited(all []service.Invite) {
	w.mu.Lock()
	defer w.mu.Unlock()
	names := make([]string, len(all))
	for i, one := range all {
		names[i] = one.Summary + " of " + one.From.Name
	}
	w.invites = append(w.invites, strings.Join(names, ", "))
}

func (w *world) Answered(entries []int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.invites = append(w.invites, fmt.Sprintf("%d answered", len(entries)))
}

func (w *world) invited() string {
	synctest.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	out := strings.Join(w.invites, "; ")
	w.invites = nil
	return out
}

func (w *world) Send(_ context.Context, l service.Letter) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.mailFails == nil {
		w.sent = append(w.sent, l)
	}
	return w.mailFails
}

// told are the letters sent since the last time, each its method, answer and
// whom it is to.
func (w *world) told() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, l := range w.sent {
		one := []string{string(l.Method) + string(l.Answer), l.Summary}
		for _, p := range l.To {
			one = append(one, p.Address)
		}
		out = append(out, strings.Join(one, " "))
	}
	w.sent = nil
	return strings.Join(out, "; ")
}

func (w *world) reminded() string {
	synctest.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	out := strings.Join(w.reminders, "; ")
	w.reminders = nil
	return out
}

// bubble runs do with a service in a world of its own.
func bubble(t *testing.T, do func(*testing.T, *world)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "calendar.db")
	synctest.Test(t, func(t *testing.T) {
		zone, err := time.LoadLocation("Europe/Copenhagen")
		if err != nil {
			t.Fatal(err)
		}
		w := &world{t: t, zone: zone}
		w.open(path)
		defer func() {
			w.shut()
			if len(w.logged) > 0 {
				t.Errorf("logged: %q", w.logged)
			}
		}()
		do(t, w)
	})
}

func (w *world) open(path string) {
	w.t.Helper()
	db, err := store.Open(w.t.Context(), path, digest.Reader{Zone: w.zone, Me: func(ical.Person) bool { return false }}, w.Now)
	if err != nil {
		w.t.Fatal(err)
	}
	w.store = db
	w.stands, w.settings = map[service.Use]string{}, config.DefaultsCalendar()
	w.cfg = service.Config{
		Store: db, Rules: rules{}, Signals: w, Invites: w, Mailer: w, HTTP: http.DefaultClient, LocalName: "Mine", NewID: itemsynctest.Counter(fmt.Sprintf("id%d-", w.Now().Unix())),
		FirstUndo:   uint64(w.Now().Unix()),
		Clock:       func(invoke func(func())) (service.Clock, error) { w.invoke, w.closed = invoke, false; return w, nil },
		Zone:        func() (*time.Location, error) { w.mu.Lock(); defer w.mu.Unlock(); return w.zone, nil },
		After:       time.After,
		Settings:    func() (config.CalendarConfig, error) { return w.settings, nil },
		NeedsSignIn: func(err error) bool { return errors.Is(err, errSignIn) },
		Lacks: func(calendar string, details []source.Detail) {
			w.lacks = append(w.lacks, fmt.Sprint(calendar, details))
		},
		Stands: func(account string, of service.Use, at keeper.Standing) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.stands[of] = account + " " + string(at.State) + " " + at.Failure
		},
		Log: func(err error) { w.mu.Lock(); defer w.mu.Unlock(); w.logged = append(w.logged, fmt.Sprint(err)) },
	}
	w.cfg.Contacts, w.cfg.ContactsName, w.cfg.DayName = w, "Birthdays", func(d contactsapi.Day) string { return d.Name }
	if w.Service, err = service.New(w.t.Context(), w.cfg); err != nil {
		w.t.Fatal(err)
	}
	if err := w.SetAccounts(w.t.Context(), []service.Account{{ID: "mail", People: []ical.Person{{Name: "Me", Address: "me@example.com"}}}}); err != nil {
		w.t.Fatal(err)
	}
	synctest.Wait()
}

// Days implements source.Contacts.
func (w *world) Days(context.Context) ([]contactsapi.Day, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.birthdays), nil
}

// knows has the contacts be those with birthdays on days.
func (w *world) knows(days ...contactsapi.Day) {
	w.t.Helper()
	w.mu.Lock()
	w.birthdays = days
	w.mu.Unlock()
	if err := w.ContactsChanged(w.t.Context()); err != nil {
		w.t.Fatal(err)
	}
	synctest.Wait()
}

func TestBirthdaysAreACalendarOfTheirOwnOnceThereIsOne(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		of := func() []calendarapi.Calendar {
			return slices.DeleteFunc(check[[]calendarapi.Calendar](t)(w.Service.Calendars(ctx)), func(c calendarapi.Calendar) bool { return c.Kind != calendarapi.Contacts })
		}
		shown := func() string {
			var names []string
			for _, o := range check[[]calendarapi.Occurrence](t)(w.Occurrences(ctx, w.Now(), w.Now().AddDate(1, 0, 0))) {
				names = append(names, o.Summary)
			}
			return strings.Join(names, " ")
		}
		w.knows()
		if got := of(); len(got) != 0 {
			t.Fatalf("without birthdays: %+v", got)
		}
		bea, ada := contactsapi.Day{Person: "1", Name: "Bea", Occasion: contactsapi.Birthday, Month: 5, Day: 4}, contactsapi.Day{Person: "2", Name: "Ada", Occasion: contactsapi.Birthday, Year: 1990, Month: 5, Day: 6}
		w.knows(bea)
		w.knows(bea, ada)
		got := of()
		if len(got) != 1 || !got[0].ReadOnly || got[0].ForEvents || got[0].Look.Name != "Birthdays" || shown() != "Bea Ada" {
			t.Fatalf("%+v with %q", got, shown())
		}
		if _, err := w.RemoveCalendar(ctx, got[0].ID, calendarapi.Own); !errors.Is(err, calendarapi.ErrReadOnly) {
			t.Errorf("removing it: %v", err)
		}
		w.knows()
		if len(of()) != 1 || shown() != "" {
			t.Errorf("once nobody has one: %q", shown())
		}
	})
}

func (w *world) shut() {
	w.t.Helper()
	if err := errors.Join(w.Service.Close(), w.store.Close()); err != nil {
		w.t.Error(err)
	}
	synctest.Wait()
}

var errSignIn = errors.New("sign in")

// refusedAs is the name a refusal has on the bus.
func refusedAs(err error) string {
	if refused := dbusx.Refuse(err); refused != nil {
		return refused.Name
	}
	return ""
}

// check is what a call gives that must not fail.
func check[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func (w *world) at(day, hour, minute int) time.Time {
	return time.Date(2000, 1, day, hour, minute, 0, 0, w.zone)
}

func (w *world) event(summary string, day, hour int, more ...func(*calendarapi.Event)) calendarapi.Event {
	e := calendarapi.Event{Summary: summary, Start: calendarapi.At(w.at(day, hour, 0)), End: calendarapi.At(w.at(day, hour+1, 0))}
	for _, m := range more {
		m(&e)
	}
	return e
}

func daily(n int) func(*calendarapi.Event) {
	return func(e *calendarapi.Event) { e.Rule = fmt.Sprintf("FREQ=DAILY;COUNT=%d", n) }
}

func with(addresses ...string) func(*calendarapi.Event) {
	return func(e *calendarapi.Event) {
		for _, a := range addresses {
			e.Guests = append(e.Guests, calendarapi.Guest{Person: calendarapi.Person{Address: a + "@example.com"}, Role: ical.RoleRequired, Type: ical.Individual})
		}
	}
}

func reminds(minutes int64) func(*calendarapi.Event) {
	return func(e *calendarapi.Event) { e.Alarms = []calendarapi.Alarm{{Seconds: -60 * minutes}} }
}

// shows are the events of January, each its day and hour and what it is called.
func (w *world) shows() string {
	w.t.Helper()
	all := check[[]calendarapi.Occurrence](w.t)(w.Occurrences(w.t.Context(), w.at(1, 0, 0), w.at(31, 0, 0)))
	var out []string
	for _, o := range all {
		out = append(out, o.Start.In(w.zone).Format("2T15")+o.Summary)
	}
	return strings.Join(out, " ")
}

func (w *world) want(name, got, want string) {
	w.t.Helper()
	if got != want {
		w.t.Errorf("%s: %q, want %q", name, got, want)
	}
}

func (w *world) add(e calendarapi.Event) calendarapi.Changed {
	w.t.Helper()
	return check[calendarapi.Changed](w.t)(w.AddEvent(w.t.Context(), "", e, true))
}

func (w *world) details(k calendarapi.Key) calendarapi.Details {
	w.t.Helper()
	d := check[[]calendarapi.Details](w.t)(w.Details(w.t.Context(), []calendarapi.Key{k}))
	if len(d) != 1 {
		w.t.Fatalf("%d events of %+v", len(d), k)
	}
	return d[0]
}

func TestAnEventIsAddedChangedByScopeAndDeleted(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		added := w.add(w.event("plan", 3, 9, daily(4)))
		was := "3T09plan 4T09plan 5T09plan 6T09plan"
		w.want("added", w.shows(), was)
		onThe5th := func() calendarapi.Key {
			t.Helper()
			return check[[]calendarapi.Occurrence](t)(w.Occurrences(ctx, w.at(5, 0, 0), w.at(6, 0, 0)))[0].Key
		}
		third := onThe5th()
		for _, tt := range []struct {
			name   string
			scope  ical.Scope
			change func(*calendarapi.Event)
			want   string
		}{
			{"one time renamed", ical.This, func(e *calendarapi.Event) { e.Summary = "x" }, "3T09plan 4T09plan 5T09x 6T09plan"},
			{"one time moved", ical.This, func(e *calendarapi.Event) {
				e.Start, e.End = calendarapi.At(w.at(9, 15, 0)), calendarapi.At(w.at(9, 16, 0))
			}, "3T09plan 4T09plan 6T09plan 9T15plan"},
			{"the later ones renamed", ical.ThisAndLater, func(e *calendarapi.Event) { e.Summary = "x" }, "3T09plan 4T09plan 5T09x 6T09x"},
			{"all moved", ical.All, func(e *calendarapi.Event) {
				e.Start, e.End = calendarapi.At(w.at(5, 11, 0)), calendarapi.At(w.at(5, 12, 0))
			}, "3T11plan 4T11plan 5T11plan 6T11plan"},
		} {
			from := w.details(third).Event
			to := from
			tt.change(&to)
			changed := check[calendarapi.Changed](t)(w.ChangeEvent(ctx, third, tt.scope, from, to, false))
			w.want(tt.name, w.shows(), tt.want)
			if got := w.details(changed.Key).Event; got.Start != to.Start || got.Summary != to.Summary {
				t.Errorf("%s: its key is of %+v", tt.name, got)
			}
			again := check[calendarapi.Token](t)(w.Undo(ctx, changed.Undo))
			w.want(tt.name+", undone", w.shows(), was)
			back := check[calendarapi.Token](t)(w.Undo(ctx, again))
			w.want(tt.name+", done again", w.shows(), tt.want)
			check[calendarapi.Token](t)(w.Undo(ctx, back))
			if _, err := w.Undo(ctx, back); !errors.Is(err, calendarapi.ErrNoUndo) {
				t.Errorf("undone twice: %v", err)
			}
		}
		for scope, want := range map[ical.Scope]string{ical.This: "3T09plan 4T09plan 6T09plan", ical.ThisAndLater: "3T09plan 4T09plan", ical.All: ""} {
			token := check[calendarapi.Token](t)(w.DeleteEvent(ctx, onThe5th(), scope, false))
			w.want("deleted", w.shows(), want)
			check[calendarapi.Token](t)(w.Undo(ctx, token))
			w.want("back", w.shows(), was)
		}
		check[calendarapi.Token](t)(w.Undo(ctx, added.Undo))
		w.want("once adding it is undone", w.shows(), "")
	})
}

func TestAChangeIsOfWhatTheUserChanged(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		k := w.add(w.event("plan", 3, 9)).Key
		seen := w.details(k).Event
		mine, other := seen, seen
		mine.Location, other.Description = "Noma", "bring cake"
		check[calendarapi.Changed](t)(w.ChangeEvent(ctx, k, ical.All, seen, other, false))
		first := check[calendarapi.Changed](t)(w.ChangeEvent(ctx, k, ical.All, seen, mine, false))
		if got := w.details(k).Event; got.Location != "Noma" || got.Description != "bring cake" {
			t.Errorf("it became %+v", got)
		}
		check[calendarapi.Changed](t)(w.ChangeEvent(ctx, k, ical.All, mine, seen, false))
		if _, err := w.Undo(ctx, first.Undo); !errors.Is(err, calendarapi.ErrChanged) {
			t.Errorf("undoing what was changed since: %v", err)
		}
	})
}

func TestWhatNoCalendarMayHoldIsRefused(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		k := w.add(w.event("plan", 3, 9, daily(3))).Key
		from := w.details(k).Event
		for name, tt := range map[string]struct {
			scope  ical.Scope
			change func(*calendarapi.Event)
			want   string
		}{
			"an end before the start": {ical.All, func(e *calendarapi.Event) { e.End = calendarapi.At(w.at(3, 8, 0)) }, dbusx.NameInvalidArgs},
			"a rule that is none":     {ical.All, func(e *calendarapi.Event) { e.Rule = "FREQ=NEVER" }, dbusx.NameInvalidArgs},
			"a rule of one time":      {ical.This, func(e *calendarapi.Event) { e.Rule = "FREQ=WEEKLY" }, "Scope"},
			"a zone that is none":     {ical.All, func(e *calendarapi.Event) { e.Start.Zone = "Mars/Base" }, dbusx.NameInvalidArgs},
			"a colour that is none":   {ical.All, func(e *calendarapi.Event) { e.Color = "url(x)" }, dbusx.NameInvalidArgs},
			"a guest of no address":   {ical.All, func(e *calendarapi.Event) { e.Guests = []calendarapi.Guest{{Person: calendarapi.Person{Name: "Bea"}}} }, dbusx.NameInvalidArgs},
		} {
			to := from
			tt.change(&to)
			_, err := w.ChangeEvent(ctx, k, tt.scope, from, to, false)
			if got := refusedAs(err); !strings.HasSuffix(got, tt.want) {
				t.Errorf("%s: %v, as %s", name, err, got)
			}
		}
		if _, err := w.ChangeEvent(ctx, calendarapi.Key{Entry: 99}, ical.All, from, from, false); !errors.Is(err, calendarapi.ErrNoSuchEntry) {
			t.Errorf("of no event: %v", err)
		}
		if _, err := w.AddEvent(ctx, "none", from, false); !errors.Is(err, calendarapi.ErrNoSuchCalendar) {
			t.Errorf("in no calendar: %v", err)
		}
		if got := w.details(k).Event; got.Start != from.Start || got.Rule != from.Rule {
			t.Errorf("it is %+v", got)
		}
	})
}

func TestGuestsAreToldOfWhatStays(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		added := w.add(w.event("plan", 3, 9, with("bea", "carl")))
		check[calendarapi.Token](t)(w.Undo(ctx, added.Undo))
		w.pass(time.Minute)
		w.want("undone at once", w.told(), "")

		added = w.add(w.event("plan", 3, 9, with("bea", "carl")))
		w.pass(time.Minute)
		w.want("invited", w.told(), "REQUEST plan bea@example.com carl@example.com")
		if d := w.details(added.Key); !d.Mine || d.Organizer.Address != "me@example.com" {
			t.Errorf("it is organized by %+v", d.Organizer)
		}

		from := w.details(added.Key).Event
		to := from
		to.Guests = from.Guests[:1]
		changed := check[calendarapi.Changed](t)(w.ChangeEvent(ctx, added.Key, ical.All, from, to, true))
		w.pass(time.Minute)
		w.want("one less", w.told(), "CANCEL plan carl@example.com; REQUEST plan bea@example.com")
		check[calendarapi.Token](t)(w.Undo(ctx, changed.Undo))
		w.pass(time.Minute)
		w.want("one less, undone later", w.told(), "REQUEST plan bea@example.com carl@example.com")

		quiet := from
		quiet.Location = "Noma"
		check[calendarapi.Changed](t)(w.ChangeEvent(ctx, added.Key, ical.All, from, quiet, false))
		w.pass(time.Minute)
		w.want("changed quietly", w.told(), "")

		token := check[calendarapi.Token](t)(w.DeleteEvent(ctx, added.Key, ical.All, true))
		w.pass(time.Minute)
		w.want("called off", w.told(), "CANCEL plan bea@example.com carl@example.com")
		check[calendarapi.Token](t)(w.Undo(ctx, token))
		w.pass(time.Minute)
		w.want("on again", w.told(), "REQUEST plan bea@example.com carl@example.com")
	})
}

func TestALetterThatCannotBeSentIsKeptAndSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "again.db")
	synctest.Test(t, func(t *testing.T) {
		w := &world{t: t, zone: time.UTC, mailFails: errors.New("no mail")}
		w.open(path)
		w.add(w.event("plan", 20, 9, with("bea")))
		w.pass(15 * time.Second)
		problems := check[[]calendarapi.Problem](t)(w.Problems(t.Context()))
		if len(problems) != 1 || problems[0].Kind != calendarapi.Unsent || problems[0].Text != "no mail" || problems[0].Summary != "plan" {
			t.Fatalf("problems: %+v", problems)
		}
		w.shut()
		w.mailFails = nil
		w.open(path)
		w.pass(2 * time.Hour)
		w.want("after a restart", w.told(), "REQUEST plan bea@example.com")
		if left := check[[]calendarapi.Problem](t)(w.Problems(t.Context())); len(left) != 0 {
			t.Errorf("left: %+v", left)
		}
		w.shut()
	})
}

// invitation is a message of ann's, of a UID, as she has it.
func (w *world) invitation(summary string, sequence, day, hour int, guests ...string) (*ical.Calendar, []byte) {
	w.t.Helper()
	ann := ical.Person{Name: "Ann", Address: "ann@example.com"}
	e := ical.Entry{UID: "theirs", Summary: summary, Organizer: &ann, Sequence: sequence, Start: ical.At(w.at(day, hour, 0)), End: ical.At(w.at(day, hour+1, 0))}
	for _, g := range guests {
		e.Attendees = append(e.Attendees, ical.Attendee{Address: g + "@example.com", Answer: ical.AnswerNeeded, Asked: true})
	}
	own, err := ical.New("p", w.zone, e)
	if err != nil {
		w.t.Fatal(err)
	}
	m, err := own.Invitation(ical.Matter{UID: "theirs", Now: w.Now()})
	if err != nil {
		w.t.Fatal(err)
	}
	return own, m.Encode()
}

func TestAnInvitationIsAnsweredFromItsMessage(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		clash := w.add(w.event("mine", 5, 10)).Key
		w.add(w.event("later", 5, 20))
		own, message := w.invitation("theirs", 1, 5, 10, "me", "bea")
		got := check[calendarapi.Invitation](t)(w.Invitation(ctx, message))
		if got.Method != ical.Request || got.Event.Event.Summary != "theirs" || got.Event.Mine || got.Event.Key.Entry != 0 || len(got.Around) != 2 || !slices.Equal(got.Clashes, []calendarapi.Key{clash}) {
			t.Errorf("the invitation is %+v", got)
		}
		if err := w.Receive(ctx, message); err != nil {
			t.Fatal(err)
		}
		w.want("before the answer", w.shows(), "5T10mine 5T20later")

		answered := check[calendarapi.Changed](t)(w.AnswerMessage(ctx, message, "", ical.Tentative, "perhaps"))
		w.pass(time.Minute)
		w.want("after the answer", w.shows(), "5T10mine 5T10theirs 5T20later")
		if len(w.sent) != 1 || w.sent[0].Comment != "perhaps" || w.sent[0].From.Address != "me@example.com" {
			t.Fatalf("sent %+v", w.sent)
		}
		reply, err := ical.Read(w.sent[0].Message, w.zone)
		if err != nil {
			t.Fatal(err)
		}
		if own, err = ical.Apply(own, reply, w.Now()); err != nil || own.Entries()[0].Attendees[0].Answer != ical.Tentative {
			t.Errorf("ann got %+v, %v", own.Entries()[0].Attendees, err)
		}
		w.want("the letter", w.told(), "REPLYTENTATIVE theirs ann@example.com")
		if d := w.details(answered.Key); d.Answer != ical.Tentative || d.Mine {
			t.Errorf("it is %+v", d)
		}

		check[calendarapi.Changed](t)(w.Answer(ctx, answered.Key, ical.All, ical.Accepted, ""))
		w.pass(time.Minute)
		w.want("another answer", w.told(), "REPLYACCEPTED theirs ann@example.com")

		_, moved := w.invitation("moved", 2, 6, 10, "me", "bea")
		if err := w.Receive(ctx, moved); err != nil {
			t.Fatal(err)
		}
		w.want("moved by its organizer", w.shows(), "5T10mine 5T20later 6T10moved")
		if again := check[calendarapi.Invitation](t)(w.Invitation(ctx, message)); !again.Outdated || again.Event.Key.Entry != answered.Key.Entry {
			t.Errorf("the old message reads %+v", again)
		}
		if err := w.Receive(ctx, message); !errors.Is(err, calendarapi.ErrOutdated) {
			t.Errorf("the old message: %v", err)
		}
		if asked := check[[]calendarapi.Occurrence](t)(w.Unanswered(ctx)); len(asked) != 1 || asked[0].Summary != "moved" {
			t.Errorf("unanswered: %+v", asked)
		}

		check[calendarapi.Token](t)(w.DeleteEvent(ctx, answered.Key, ical.All, true))
		w.pass(time.Minute)
		w.want("deleted", w.told(), "REPLYDECLINED moved ann@example.com")
	})
}

func TestTheUserIsToldOfAnInvitationOnceAndOnceItIsAnswered(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		s := newServer("", calendarapi.Holds{Events: true}, "Team")
		if err := w.SetAccounts(ctx, w.account(s)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		puts := func(summary string, sequence, day int) {
			t.Helper()
			own, _ := w.invitation(summary, sequence, day, 10, "me", "bea")
			s.remotes["Team"].Put("theirs", itemsync.Content{Type: mediatype.Calendar, Data: string(own.Encode())})
			w.SyncAccount("work")
			w.pass(time.Second)
		}
		puts("plan", 0, 5)
		w.want("a new one", w.invited(), "plan of Ann")
		w.SyncAccount("work")
		w.pass(time.Second)
		w.add(w.event("mine", 5, 10))
		w.want("something else", w.invited(), "")

		asked := check[[]calendarapi.Occurrence](t)(w.Unanswered(ctx))
		check[calendarapi.Changed](t)(w.Answer(ctx, asked[0].Key, ical.All, ical.Accepted, ""))
		w.pass(time.Minute)
		w.want("the answer", w.invited(), "1 answered")

		puts("moved", 1, 6)
		w.want("another day", w.invited(), "moved of Ann")
		w.pass(30 * 24 * time.Hour)
		puts("over", 2, 7)
		w.want("one that is over", w.invited(), "1 answered")
	})
}

func TestAReplyIsNotedWithItsGuest(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		k := w.add(w.event("plan", 3, 9, with("bea", "carl"))).Key
		w.pass(time.Minute)
		theirs, err := ical.Read(w.sent[0].Message, w.zone)
		if err != nil {
			t.Fatal(err)
		}
		uid := theirs.Entries()[0].UID
		answered, err := theirs.Answer(ical.Matter{UID: uid, Now: w.Now()}, ical.Person{Address: "bea@example.com"}, ical.Declined, "")
		if err != nil {
			t.Fatal(err)
		}
		w.told()
		if err := w.Receive(ctx, answered.Message.Encode()); err != nil {
			t.Fatal(err)
		}
		if g := w.details(k).Event.Guests; g[0].Answer != ical.Declined || g[1].Answer != ical.AnswerNeeded {
			t.Errorf("guests: %+v", g)
		}
		w.pass(time.Minute)
		w.want("nobody is told of an answer", w.told(), "")
		if _, err := w.Answer(ctx, k, ical.All, ical.Accepted, ""); !errors.Is(err, calendarapi.ErrNotInvited) {
			t.Errorf("answering one's own: %v", err)
		}
		if err := w.Receive(ctx, []byte("hello")); !errors.Is(err, calendarapi.ErrNoCalendar) {
			t.Errorf("a message of no calendar: %v", err)
		}
	})
}

func TestRemindersComeOnTimeOnceAndLateOnesTogether(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.add(w.event("a", 2, 9, reminds(10)))
		w.add(w.event("b", 2, 12, reminds(0), func(e *calendarapi.Event) { e.Travel = 1800 }))
		w.add(w.event("c", 3, 9, reminds(5)))
		daily := w.add(w.event("d", 4, 8, daily(5), reminds(5)))
		w.pass(24*time.Hour + 10*time.Hour)
		w.want("on time", w.reminded(), "a@2T08:50")
		due := check[[]calendarapi.Reminder](t)(w.Due(ctx))
		if len(due) != 1 {
			t.Fatalf("due: %+v", due)
		}
		if err := w.Snooze(ctx, []int64{due[0].ID}, w.Now().Add(15*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if waiting := check[[]calendarapi.Reminder](t)(w.Due(ctx)); len(waiting) != 0 {
			t.Errorf("snoozed: %+v", waiting)
		}
		w.pass(20 * time.Minute)
		w.want("snoozed", w.reminded(), "a@2T11:15")
		if err := w.Dismiss(ctx, []int64{due[0].ID}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(w.settled, []int64{due[0].ID, due[0].ID}) {
			t.Errorf("settled: %v", w.settled)
		}
		w.pass(20 * time.Minute)
		w.want("with a way to go", w.reminded(), "b@2T11:30")

		w.mu.Lock()
		arms := w.arms
		w.mu.Unlock()
		w.pass(12 * time.Hour)
		w.mu.Lock()
		if w.arms != arms {
			t.Errorf("it woke %d times for nothing", w.arms-arms)
		}
		w.mu.Unlock()

		w.suspend(4 * 24 * time.Hour)
		w.want("after a sleep of days", w.reminded(), "c@3T08:55 d@6T07:55 late")
		w.pass(24 * time.Hour)
		w.want("on time again", w.reminded(), "d@7T07:55")
		check[calendarapi.Token](t)(w.DeleteEvent(ctx, daily.Key, ical.All, false))
		w.pass(72 * time.Hour)
		w.want("of what is gone", w.reminded(), "")
		if err := w.Snooze(ctx, nil, w.Now().Add(-time.Hour)); err == nil {
			t.Error("a reminder was put off to the past")
		}
	})
}

func TestARestartRemindsOfWhatNobodyPutAway(t *testing.T) {
	path := filepath.Join(t.TempDir(), "again.db")
	synctest.Test(t, func(t *testing.T) {
		w := &world{t: t, zone: time.UTC}
		w.open(path)
		w.add(w.event("a", 1, 9, reminds(10)))
		w.add(w.event("b", 1, 12, reminds(10)))
		w.pass(9 * time.Hour)
		w.want("before", w.reminded(), "a@1T08:50")
		w.shut()
		w.pass(4 * time.Hour)
		w.open(path)
		w.want("after", w.reminded(), "a@1T08:50 b@1T11:50 late")
		w.shut()
	})
}

func TestAChangeOfAnEarlierRunIsNotUndone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "again.db")
	synctest.Test(t, func(t *testing.T) {
		w := &world{t: t, zone: time.UTC}
		w.open(path)
		old := check[calendarapi.Changed](t)(w.AddEvent(t.Context(), "", w.event("a", 1, 9), false))
		w.shut()
		w.pass(time.Hour)
		w.open(path)
		added := check[calendarapi.Changed](t)(w.AddEvent(t.Context(), "", w.event("b", 1, 12), false))
		if _, err := w.Undo(t.Context(), old.Undo); !errors.Is(err, calendarapi.ErrNoUndo) {
			t.Errorf("undone by a token of before: %v", err)
		}
		w.want("both", w.shows(), "1T09a 1T12b")
		check[calendarapi.Token](t)(w.Undo(t.Context(), added.Undo))
		w.want("the last undone", w.shows(), "1T09a")
		w.shut()
	})
}

func TestADayIsWhereItsReaderIs(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		w.add(calendarapi.Event{Summary: "day", Start: calendarapi.DayOf(w.at(3, 0, 0)), End: calendarapi.DayOf(w.at(4, 0, 0)), Alarms: []calendarapi.Alarm{{Seconds: 9 * 3600}}})
		w.add(w.event("call", 3, 10, reminds(0)))
		synctest.Wait()
		newYork, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		w.mu.Lock()
		w.zone = newYork
		w.mu.Unlock()
		w.ring()
		synctest.Wait()
		w.pass(3 * 24 * time.Hour)
		w.want("in New York", w.reminded(), "call@3T04:00; day@3T09:00")
	})
}

func TestTodosAreOrderedPartedAndCheckedOff(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		open := func() string {
			t.Helper()
			var out []string
			names := map[string]string{"": ""}
			all := check[[]calendarapi.Task](t)(w.OpenTodos(ctx, ""))
			for _, x := range all {
				names[x.UID] = x.Todo.Summary
			}
			for _, x := range all {
				out = append(out, names[x.Parent]+"/"+x.Todo.Summary)
			}
			return strings.Join(out, " ")
		}
		add := func(summary string, at calendarapi.Place, more ...func(*calendarapi.Todo)) calendarapi.Task {
			t.Helper()
			todo := calendarapi.Todo{Summary: summary}
			for _, m := range more {
				m(&todo)
			}
			made := check[calendarapi.Changed](t)(w.AddTodo(ctx, at, todo, calendarapi.RemindAsGiven))
			return check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{made.Key}))[0]
		}
		a := add("a", calendarapi.Place{})
		b := add("b", calendarapi.Place{After: a.Key.Entry})
		c := add("c", calendarapi.Place{After: a.Key.Entry})
		w.want("added", open(), "/a /c /b")
		b1 := add("b1", calendarapi.Place{Parent: b.UID})
		add("b2", calendarapi.Place{Parent: b.UID, After: b1.Key.Entry})
		moved := check[calendarapi.Changed](t)(w.PlaceTodo(ctx, b.Key, calendarapi.Place{}, calendarapi.Own))
		if got := open(); !strings.HasPrefix(strings.ReplaceAll(strings.ReplaceAll(got, "b/b1 ", ""), "b/b2 ", ""), "/b /a /c") {
			t.Errorf("moved first: %s", got)
		}
		check[calendarapi.Token](t)(w.Undo(ctx, moved.Undo))
		for range 14 {
			check[calendarapi.Changed](t)(w.PlaceTodo(ctx, b.Key, calendarapi.Place{After: a.Key.Entry}, calendarapi.Own))
			check[calendarapi.Changed](t)(w.PlaceTodo(ctx, c.Key, calendarapi.Place{After: a.Key.Entry}, calendarapi.Own))
		}
		if got := strings.Join(slices.DeleteFunc(strings.Fields(open()), func(s string) bool { return !strings.HasPrefix(s, "/") }), " "); got != "/a /c /b" {
			t.Errorf("moved until there was no room: %s", got)
		}
		if _, err := w.PlaceTodo(ctx, b.Key, calendarapi.Place{Parent: b1.UID}, calendarapi.Own); err == nil {
			t.Error("a todo became a part of its part")
		}

		parts := func() string {
			t.Helper()
			at := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{a.Key, b.Key}))
			return fmt.Sprintf("%d/%d %d/%d", at[0].PartsDone, at[0].Parts, at[1].PartsDone, at[1].Parts)
		}
		w.want("parts", parts(), "0/0 0/2")
		one := check[calendarapi.Token](t)(w.SetDone(ctx, []calendarapi.Key{b1.Key}, true))
		w.want("parts with one done", parts(), "0/0 1/2")
		check[calendarapi.Token](t)(w.Undo(ctx, one))
		w.want("parts with that undone", parts(), "0/0 0/2")

		token := check[calendarapi.Token](t)(w.SetDone(ctx, []calendarapi.Key{b.Key}, true))
		w.want("done with its parts", open(), "/a /c")
		done := check[[]calendarapi.Task](t)(w.DoneTodos(ctx, "", time.Unix(0, 0), 0, 2))
		if len(done) != 2 || done[0].Done == 0 || done[0].Todo.Percent != 100 {
			t.Fatalf("done: %+v", done)
		}
		rest := check[[]calendarapi.Task](t)(w.DoneTodos(ctx, "", time.Unix(done[1].Done, 0), done[1].Key.Entry, 2))
		if len(rest) != 1 {
			t.Errorf("done before those: %+v", rest)
		}
		check[calendarapi.Token](t)(w.Undo(ctx, token))
		if got := len(strings.Fields(open())); got != 5 {
			t.Errorf("undone: %s", open())
		}

		deleted := check[calendarapi.Token](t)(w.DeleteTodos(ctx, []calendarapi.Key{b.Key}, calendarapi.Own))
		w.want("deleted with its parts", open(), "/a /c")
		check[calendarapi.Token](t)(w.Undo(ctx, deleted))
		if got := len(strings.Fields(open())); got != 5 {
			t.Errorf("deletion undone: %s", open())
		}
	})
}

func TestATodoThatRepeatsGoesOnToItsNextTime(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		made := check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "water", Due: calendarapi.At(w.at(3, 18, 0)), Rule: "FREQ=DAILY;COUNT=2"}, calendarapi.RemindAsGiven))
		one := func() calendarapi.Task {
			t.Helper()
			all := check[[]calendarapi.Task](t)(w.OpenTodos(ctx, ""))
			at := slices.IndexFunc(all, func(x calendarapi.Task) bool { return x.Parent == "" })
			if at < 0 {
				return calendarapi.Task{}
			}
			return all[at]
		}
		first := one()
		check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{Parent: first.UID}, calendarapi.Todo{Summary: "fetch the can"}, calendarapi.RemindAsGiven))
		check[calendarapi.Token](t)(w.SetDone(ctx, []calendarapi.Key{made.Key}, true))
		second := one()
		if second.Todo.Due.In(w.zone).Day() != 4 || second.Done != 0 {
			t.Fatalf("next is %+v", second)
		}
		if all := check[[]calendarapi.Task](t)(w.OpenTodos(ctx, "")); len(all) != 2 {
			t.Errorf("its part is to be done again: %+v", all)
		}
		within := check[[]calendarapi.Task](t)(w.TodosWithin(ctx, w.at(1, 0, 0), w.at(10, 0, 0)))
		if len(within) != 2 || within[0].Done == 0 || within[1].Done != 0 {
			t.Errorf("in its days: %+v", within)
		}
		check[calendarapi.Token](t)(w.SetDone(ctx, []calendarapi.Key{second.Key}, true))
		if left := check[[]calendarapi.Task](t)(w.OpenTodos(ctx, "")); len(left) != 0 {
			t.Errorf("after the last: %+v", left)
		}
	})
}

func TestThePartsOfATodoAreThoseOfItsListDoneOrNot(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		party := check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "Party"}, calendarapi.RemindAsGiven))
		whole := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{party.Key}))[0]
		at := calendarapi.Place{List: whole.List, Parent: whole.UID}
		cake := check[calendarapi.Changed](t)(w.AddTodo(ctx, at, calendarapi.Todo{Summary: "Cake"}, calendarapi.RemindAsGiven))
		check[calendarapi.Changed](t)(w.AddTodo(ctx, at, calendarapi.Todo{Summary: "Candles"}, calendarapi.RemindAsGiven))
		check[calendarapi.Token](t)(w.SetDone(ctx, []calendarapi.Key{cake.Key}, true))
		parts := check[[]calendarapi.Task](t)(w.PartsOf(ctx, party.Key))
		if len(parts) != 2 || parts[0].Todo.Summary != "Cake" || parts[0].Done == 0 || parts[1].Done != 0 {
			t.Errorf("its parts are %+v", parts)
		}
		if none := check[[]calendarapi.Task](t)(w.PartsOf(ctx, cake.Key)); len(none) != 0 {
			t.Errorf("a part has parts: %+v", none)
		}
		if _, err := w.PartsOf(ctx, calendarapi.Key{Entry: 1 << 40}); !errors.Is(err, calendarapi.ErrNoSuchEntry) {
			t.Errorf("the parts of nothing: %v", err)
		}
	})
}

func TestAFileGoesInOnceAndComesOutWhole(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.add(w.event("a", 3, 9))
		w.add(w.event("b", 4, 9, daily(2)))
		all := check[[]calendarapi.Calendar](t)(w.Service.Calendars(ctx))
		file := check[[]byte](t)(w.Export(ctx, all[0].ID))
		other := check[calendarapi.AddedCalendar](t)(w.AddCalendar(ctx, calendarapi.NewCalendar{Kind: calendarapi.Local, Name: "Other"}))
		var last calendarapi.Imported
		for range 2 {
			last = check[calendarapi.Imported](t)(w.Import(ctx, other.ID, file))
			if last.Entries != 2 {
				t.Errorf("%d entries", last.Entries)
			}
			w.want("imported", w.shows(), "3T09a 3T09a 4T09b 4T09b 5T09b 5T09b")
		}
		check[calendarapi.Token](t)(w.RemoveCalendar(ctx, all[0].ID, calendarapi.Own))
		w.want("the copy alone", w.shows(), "3T09a 4T09b 5T09b")
		if _, err := w.RemoveCalendar(ctx, other.ID, calendarapi.Own); err == nil {
			t.Error("the last calendar of lys' own was removed")
		}
		if _, err := w.Import(ctx, "", []byte("no")); !errors.Is(err, calendarapi.ErrNoCalendar) {
			t.Errorf("no file: %v", err)
		}
	})
}

func TestACalendarLooksAsItsUserSays(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.add(w.event("a", 3, 9))
		c := check[[]calendarapi.Calendar](t)(w.Service.Calendars(ctx))[0]
		if c.Look.Name != "Mine" || !c.ForEvents || !c.ForTodos || c.State != calendarapi.Ready {
			t.Fatalf("it begins as %+v", c)
		}
		to := c.Look
		to.Shown, to.Color = false, "#112233"
		token := check[calendarapi.Token](t)(w.SetLook(ctx, c.ID, c.Look, to))
		w.want("hidden", w.shows(), "")
		check[calendarapi.Token](t)(w.Undo(ctx, token))
		w.want("shown", w.shows(), "3T09a")
		to.Color = "blue; }"
		if _, err := w.SetLook(ctx, c.ID, c.Look, to); err == nil {
			t.Error("a colour that is none was taken")
		}
		if _, err := w.SetLook(ctx, "none", c.Look, to); !errors.Is(err, calendarapi.ErrNoSuchCalendar) {
			t.Errorf("of no calendar: %v", err)
		}

		other := check[calendarapi.AddedCalendar](t)(w.AddCalendar(ctx, calendarapi.NewCalendar{Kind: calendarapi.Local, Name: "Lists", Holds: calendarapi.Holds{Todos: true}}))
		if _, err := w.SetDefault(ctx, other.ID, calendarapi.Holds{Events: true}); !errors.Is(err, calendarapi.ErrNotHeld) {
			t.Errorf("events go to a list: %v", err)
		}
		check[calendarapi.Token](t)(w.SetDefault(ctx, other.ID, calendarapi.Holds{Todos: true}))
		made := check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "x"}, calendarapi.RemindAsGiven))
		if at := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{made.Key})); at[0].List != other.ID {
			t.Errorf("a todo went to %s", at[0].List)
		}
		if _, err := w.MoveEntry(ctx, made.Key, "none"); !errors.Is(err, calendarapi.ErrNoSuchCalendar) {
			t.Errorf("moved to no calendar: %v", err)
		}
		moved := check[calendarapi.Changed](t)(w.MoveEntry(ctx, made.Key, c.ID))
		if at := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{moved.Key})); len(at) != 1 || at[0].List != c.ID {
			t.Errorf("moved to %+v", at)
		}
	})
}

func TestWordsAreAdded(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		check[calendarapi.Changed](t)(w.QuickEvent(ctx, "", "déjeuner avec Ana lundi 12h30 chez Noma", "fr"))
		found := check[[]calendarapi.Occurrence](t)(w.Search(ctx, "Ana", 5))
		if len(found) != 1 || found[0].Location != "Noma" || !found[0].Start.In(w.zone).Equal(w.at(3, 12, 30)) || !found[0].End.In(w.zone).Equal(w.at(3, 13, 30)) {
			t.Errorf("the event is %+v", found)
		}
		check[calendarapi.Changed](t)(w.QuickTodo(ctx, calendarapi.Place{}, "buy milk monday !!!", "en-US"))
		todos := check[[]calendarapi.Task](t)(w.OpenTodos(ctx, ""))
		if len(todos) != 1 || todos[0].Todo.Summary != "buy milk" || todos[0].Todo.Priority != 1 || todos[0].Todo.Due != calendarapi.DayOf(w.at(3, 0, 0)) {
			t.Errorf("the todo is %+v", todos)
		}
		event := check[[]calendarapi.Details](t)(w.Details(ctx, []calendarapi.Key{found[0].Key}))[0].Event
		if len(event.Alarms)+len(todos[0].Todo.Alarms) != 0 {
			t.Errorf("with no usual reminders they remind %v and %v", event.Alarms, todos[0].Todo.Alarms)
		}
		if _, err := w.QuickEvent(ctx, "", "tomorrow at 9:00", "en"); refusedAs(err) != dbusx.NameInvalidArgs {
			t.Errorf("words of no event: %v", err)
		}
	})
}

func TestWordsThatAreAddedRemindAsUsual(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.settings.EventReminder, w.settings.TodoReminder = config.CalendarReminder10Minutes, config.CalendarReminder1Day
		made := check[calendarapi.Changed](t)(w.QuickEvent(ctx, "", "lunch monday 12:30", "en-US"))
		event := check[[]calendarapi.Details](t)(w.Details(ctx, []calendarapi.Key{made.Key}))[0].Event
		if want := []calendarapi.Alarm{reminding.Before(10 * time.Minute)}; !slices.Equal(event.Alarms, want) {
			t.Errorf("the event reminds %+v, want %+v", event.Alarms, want)
		}
		for words, want := range map[string][]calendarapi.Alarm{
			"buy milk monday": {reminding.Morning(1)}, "call Ana monday 14:00": {reminding.Before(24 * time.Hour)}, "read a book": nil,
		} {
			made := check[calendarapi.Changed](t)(w.QuickTodo(ctx, calendarapi.Place{}, words, "en-US"))
			if todo := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{made.Key}))[0].Todo; !slices.Equal(todo.Alarms, want) {
				t.Errorf("%q reminds %+v, want %+v", words, todo.Alarms, want)
			}
		}
		chosen := calendarapi.Todo{Summary: "without", Due: calendarapi.At(w.at(3, 9, 0))}
		added := check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, chosen, calendarapi.RemindAsGiven))
		if todo := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{added.Key}))[0].Todo; len(todo.Alarms) != 0 {
			t.Errorf("a todo that was given no reminder reminds %+v", todo.Alarms)
		}
		usual := check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, chosen, calendarapi.RemindUsually))
		if todo := check[[]calendarapi.Task](t)(w.Todos(ctx, []calendarapi.Key{usual.Key}))[0].Todo; !slices.Equal(todo.Alarms, []calendarapi.Alarm{reminding.Before(24 * time.Hour)}) {
			t.Errorf("a todo nobody was asked the reminders of reminds %+v", todo.Alarms)
		}
		chosen.Alarms = []calendarapi.Alarm{{At: chosen.Due}}
		for _, r := range []calendarapi.Remind{calendarapi.RemindUsually, "", "never"} {
			if _, err := w.AddTodo(ctx, calendarapi.Place{}, chosen, r); refusedAs(err) != dbusx.NameInvalidArgs {
				t.Errorf("with reminders of its own and %q: %v", r, err)
			}
		}
	})
}

func TestWhatEachTurnFindsIsInItsOwnOrder(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		for i, name := range []string{"Gartenplanung", "planung", "planung zwei"} {
			w.add(w.event(name, 10-i, 9))
		}
		done := check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "planung lesen"}, calendarapi.RemindAsGiven))
		check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "Reiseplanung"}, calendarapi.RemindAsGiven))
		check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "planung schreiben"}, calendarapi.RemindAsGiven))
		if _, err := w.SetDone(ctx, []calendarapi.Key{done.Key}, true); err != nil {
			t.Fatal(err)
		}
		for words, instead := range map[string]string{"planung": "", "plannug": "planung", "zebra": ""} {
			found := check[calendarapi.Found](t)(w.Find(ctx, words, 9))
			var got []string
			for _, o := range found.Events {
				got = append(got, o.Summary)
			}
			for _, task := range found.Todos {
				got = append(got, task.Todo.Summary)
			}
			want := []string{"planung zwei", "planung", "Gartenplanung", "planung schreiben", "planung lesen", "Reiseplanung"}
			switch words {
			case "plannug":
				want = []string{"planung zwei", "planung", "planung schreiben", "planung lesen"}
			case "zebra":
				want = nil
			}
			if !slices.Equal(got, want) || found.Instead != instead {
				t.Errorf("%q finds %q with %q instead, want %q with %q", words, got, found.Instead, want, instead)
			}
		}
	})
}

func TestWhatIsNextAndFound(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.add(calendarapi.Event{Summary: "holiday", Start: calendarapi.DayOf(w.at(2, 0, 0)), End: calendarapi.DayOf(w.at(3, 0, 0))})
		w.add(w.event("off", 2, 9, func(e *calendarapi.Event) { e.Status = ical.StatusCancelled }))
		w.add(w.event("stand up", 4, 9, daily(3), func(e *calendarapi.Event) { e.Location = "https://meet.jit.si/Standup" }))
		next := check[[]calendarapi.Occurrence](t)(w.Next(ctx, w.Now()))
		if len(next) != 1 || next[0].Summary != "stand up" || next[0].Call.Service != "Jitsi Meet" || !next[0].Repeats {
			t.Errorf("next: %+v", next)
		}
		w.pass(4*24*time.Hour - time.Hour)
		found := check[[]calendarapi.Occurrence](t)(w.Search(ctx, "stand", 5))
		if len(found) != 1 || found[0].Start.In(w.zone).Day() != 5 {
			t.Errorf("found: %+v", found)
		}
		busy := check[[]calendarapi.Busy](t)(w.Busy(ctx, []string{"", "bea@example.com"}, w.at(2, 12, 0), w.at(5, 12, 0)))
		if len(busy) != 2 || len(busy[0].Taken) != 3 || busy[1].Error == "" {
			t.Errorf("busy: %+v", busy)
		}
		if _, err := w.Occurrences(ctx, w.at(3, 0, 0), w.at(2, 0, 0)); err == nil {
			t.Error("a range that ends before it begins")
		}
	})
}

// server is an account's server in memory.
type server struct {
	mu      sync.Mutex
	remotes map[string]*itemsynctest.Remote
	names   map[string]string
	fails   error
	teller  calendarapi.Teller
	removed []string
	busy    []ical.FreeBusy
	// under is the beginning of its places.
	under string
	// holds is what its calendars hold, events for nothing.
	holds calendarapi.Holds
	lacks []source.Detail
	// color is that of its calendars, and tint what they begin with.
	color, tint string
}

func newServer(under string, holds calendarapi.Holds, names ...string) *server {
	s := &server{under: under, holds: holds, names: map[string]string{}, remotes: map[string]*itemsynctest.Remote{}}
	for _, name := range names {
		s.names[under+name], s.remotes[under+name] = name, itemsynctest.NewRemote(false)
	}
	return s
}

func (s *server) Has(place string) bool { return strings.HasPrefix(place, s.under) }

func (s *server) Takes() calendarapi.Holds {
	if s.holds == (calendarapi.Holds{}) {
		return calendarapi.Holds{Events: true}
	}
	return s.holds
}

func (s *server) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fails = err
}

// drop has a calendar be gone.
func (s *server) drop(place string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.names, place)
}

func (s *server) Lacks() []source.Detail { return s.lacks }

func (s *server) Collections(context.Context) ([]source.Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []source.Collection
	for place, name := range s.names {
		out = append(out, source.Collection{Place: place, Name: name, Color: s.color, Tint: s.tint, Holds: s.Takes(), Teller: cmp.Or(s.teller, calendarapi.Asked)})
	}
	return out, s.fails
}

func (s *server) Remote(place string) itemsync.Remote {
	return remote.NewLate(func(context.Context) (itemsync.Remote, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r, ok := s.remotes[place]; ok {
			return r, s.fails
		}
		return nil, fmt.Errorf("there is nothing at %q", place)
	})
}

func (s *server) Make(_ context.Context, name, color string, holds calendarapi.Holds) (source.Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	place := s.under + name
	s.names[place], s.remotes[place] = name, itemsynctest.NewRemote(false)
	return source.Collection{Place: place, Name: name, Color: color, Holds: holds, Teller: cmp.Or(s.teller, calendarapi.Asked)}, s.fails
}

func (s *server) Restyle(_ context.Context, place, name, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names[place] = name
	return s.fails
}

func (s *server) Remove(_ context.Context, place string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removed = append(s.removed, place)
	delete(s.names, place)
	return s.fails
}

func (s *server) Busy(context.Context, *ical.Calendar) ([]ical.FreeBusy, error) {
	return s.busy, s.fails
}

func (w *world) account(servers ...*server) []service.Account {
	a := service.Account{ID: "work", People: []ical.Person{{Address: "me@example.com"}}}
	for _, s := range servers {
		a.Servers = append(a.Servers, s)
	}
	return []service.Account{a}
}

func TestAnAccountsCalendarsComeWorkOfflineAndGo(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		s := &server{names: map[string]string{"/a": "Team"}, remotes: map[string]*itemsynctest.Remote{"/a": itemsynctest.NewRemote(false)}}
		if err := w.SetAccounts(ctx, w.account(s)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		team := func() calendarapi.Calendar {
			t.Helper()
			for _, c := range check[[]calendarapi.Calendar](t)(w.Service.Calendars(ctx)) {
				if c.Account == "work" {
					return c
				}
			}
			return calendarapi.Calendar{}
		}
		if c := team(); c.Look.Name != "Team" || c.State != calendarapi.Ready || c.Kind != calendarapi.Online {
			t.Fatalf("it came as %+v", c)
		}
		fail := s.fail
		fail(errors.New("no route"))
		check[calendarapi.Changed](t)(w.AddEvent(ctx, team().ID, w.event("x", 3, 9), false))
		w.pass(time.Second)
		w.want("offline", w.shows(), "3T09x")
		if c := team(); c.State != calendarapi.Offline || c.Waiting != 1 || !strings.Contains(c.Error, "no route") {
			t.Errorf("offline it is %+v", c)
		}
		fail(errSignIn)
		w.SyncAccount("work")
		w.pass(time.Second)
		if c := team(); c.State != calendarapi.SignIn {
			t.Errorf("without a password it is %+v", c)
		}
		w.logged = nil
		fail(nil)
		w.SyncAccount("work")
		w.pass(time.Second)
		if c := team(); c.State != calendarapi.Ready || c.Waiting != 0 || len(s.remotes["/a"].Contents()) != 1 {
			t.Errorf("back again it is %+v", c)
		}

		s.remotes["/a"].Refuse(func(itemsync.Content) error { return fmt.Errorf("%w: too long", itemsync.ErrRefused) })
		check[calendarapi.Changed](t)(w.AddEvent(ctx, team().ID, w.event("y", 4, 9), false))
		w.pass(time.Second)
		problems := check[[]calendarapi.Problem](t)(w.Problems(ctx))
		if len(problems) != 1 || problems[0].Kind != calendarapi.Refused || problems[0].Summary != "y" || problems[0].Entry.Entry == 0 {
			t.Fatalf("problems: %+v", problems)
		}
		check[calendarapi.Token](t)(w.Settle(ctx, problems[0].ID))
		w.pass(time.Second)
		w.want("given up", w.shows(), "3T09x")
		if left := check[[]calendarapi.Problem](t)(w.Problems(ctx)); len(left) != 0 {
			t.Errorf("problems: %+v", left)
		}

		c := team()
		renamed := c.Look
		renamed.Name = "Crew"
		check[calendarapi.Token](t)(w.SetLook(ctx, c.ID, c.Look, renamed))
		if s.names["/a"] != "Crew" {
			t.Errorf("the server calls it %q", s.names["/a"])
		}
		token := check[calendarapi.Token](t)(w.RemoveCalendar(ctx, c.ID, calendarapi.Own))
		w.pass(30 * time.Second)
		check[calendarapi.Token](t)(w.Undo(ctx, token))
		w.pass(5 * time.Minute)
		if len(s.removed) != 0 || team().ID != c.ID {
			t.Errorf("a removal that was undone took %v", s.removed)
		}
		check[calendarapi.Token](t)(w.RemoveCalendar(ctx, c.ID, calendarapi.Own))
		w.pass(5 * time.Minute)
		if !slices.Equal(s.removed, []string{"/a"}) || team().ID != "" {
			t.Errorf("removed: %v", s.removed)
		}

		made := check[calendarapi.AddedCalendar](t)(w.AddCalendar(ctx, calendarapi.NewCalendar{Kind: calendarapi.Online, Account: "work", Name: "New"}))
		if team().ID != made.ID {
			t.Errorf("made: %+v", team())
		}
		if err := w.SetAccounts(ctx, nil); err != nil {
			t.Fatal(err)
		}
		if got := team(); got.ID != "" {
			t.Errorf("without its account there is %+v", got)
		}
	})
}

func TestAServerThatTellsGuestsIsLeftToIt(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		s := &server{names: map[string]string{"/a": "Team"}, remotes: map[string]*itemsynctest.Remote{"/a": itemsynctest.NewRemote(false)}, teller: calendarapi.Server}
		bea := ical.Person{Address: "bea@example.com"}
		s.busy = []ical.FreeBusy{{Attendees: []ical.Attendee{{Person: bea}}, Taken: []ical.Taken{{Start: w.at(3, 9, 0), End: w.at(3, 10, 0), How: ical.Busy}}}}
		if err := w.SetAccounts(ctx, w.account(s)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		all := check[[]calendarapi.Calendar](t)(w.Service.Calendars(ctx))
		at := slices.IndexFunc(all, func(c calendarapi.Calendar) bool { return c.Account == "work" })
		check[calendarapi.Changed](t)(w.AddEvent(ctx, all[at].ID, w.event("x", 3, 9, with("bea")), true))
		w.pass(time.Minute)
		w.want("sent beside the server", w.told(), "")
		busy := check[[]calendarapi.Busy](t)(w.Busy(ctx, []string{"bea@example.com", "carl@example.com"}, w.at(3, 0, 0), w.at(4, 0, 0)))
		if len(busy[0].Taken) != 1 || busy[0].Error != "" || busy[1].Error == "" {
			t.Errorf("busy: %+v", busy)
		}
	})
}

func TestAFolderIsACalendar(t *testing.T) {
	dir := t.TempDir()
	changed := make(chan struct{}, 1000)
	s := calendartest.New(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), signals{changed: changed})
	if _, err := s.AddCalendar(t.Context(), calendarapi.NewCalendar{Kind: calendarapi.Folder, Place: filepath.Join(dir, "none")}); err == nil {
		t.Error("a folder that is not there was added")
	}
	added, err := s.AddCalendar(t.Context(), calendarapi.NewCalendar{Kind: calendarapi.Folder, Place: dir})
	if err != nil {
		t.Fatal(err)
	}
	until := func(want int, files int) {
		t.Helper()
		for {
			got, err := s.Occurrences(t.Context(), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			there, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) == want && len(there) == files {
				return
			}
			select {
			case <-changed:
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTART:20260105T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if err := os.WriteFile(filepath.Join(dir, "one.ics"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	until(1, 1)
	if _, err := s.AddEvent(t.Context(), added.ID, calendarapi.Event{Summary: "two", Start: calendarapi.At(time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC))}, false); err != nil {
		t.Fatal(err)
	}
	until(2, 2)
	if err := os.Remove(filepath.Join(dir, "one.ics")); err != nil {
		t.Fatal(err)
	}
	until(1, 1)
}

type signals struct {
	calendartest.Silent
	changed chan struct{}
}

func (s signals) Entries([]calendarapi.CalendarID) { s.changed <- struct{}{} }

func TestARefusedChangeIsTriedAgainOrGivenUpAndBroughtBack(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(*world, calendarapi.CalendarID, calendarapi.Key)
		// refused and dropped are what there is with the change, and without.
		refused, dropped string
	}{
		"a new event": {func(w *world, in calendarapi.CalendarID, _ calendarapi.Key) {
			check[calendarapi.Changed](w.t)(w.AddEvent(w.t.Context(), in, w.event("y", 4, 9), false))
		}, "3T09x 4T09y", "3T09x"},
		"a change": {func(w *world, _ calendarapi.CalendarID, k calendarapi.Key) {
			from := w.details(k).Event
			to := from
			to.Summary = "y"
			check[calendarapi.Changed](w.t)(w.ChangeEvent(w.t.Context(), k, ical.All, from, to, false))
		}, "3T09y", "3T09x"},
	} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T, w *world) {
				ctx := t.Context()
				in, held := w.toldBy(calendarapi.Asked)
				added := check[calendarapi.Changed](t)(w.AddEvent(ctx, in, w.event("x", 3, 9), false))
				w.pass(time.Second)
				problem := func(when string, want int) calendarapi.Problem {
					t.Helper()
					w.pass(time.Second)
					all := check[[]calendarapi.Problem](t)(w.Problems(ctx))
					if len(all) != want {
						t.Fatalf("%s there are %+v", when, all)
					}
					if want == 0 {
						return calendarapi.Problem{}
					}
					return all[0]
				}
				refusing := func(itemsync.Content) error { return fmt.Errorf("%w: too long", itemsync.ErrRefused) }
				problem("of one that went through", 0)
				held.Refuse(refusing)
				tt.change(w, in, added.Key)
				p := problem("refused", 1)
				if w.details(p.Entry).Event.Summary != "y" || p.Todo || !strings.Contains(p.Text, "too long") {
					t.Errorf("it is %+v", p)
				}
				if err := w.Retry(ctx, p.ID); err != nil {
					t.Fatal(err)
				}
				p = problem("refused again", 1)
				back := check[calendarapi.Token](t)(w.Settle(ctx, p.ID))
				problem("given up", 0)
				w.want("given up", w.shows(), tt.dropped)
				check[calendarapi.Token](t)(w.Undo(ctx, back))
				w.want("brought back", w.shows(), tt.refused)
				p = problem("brought back", 1)
				held.Refuse(func(itemsync.Content) error { return nil })
				if err := w.Retry(ctx, p.ID); err != nil {
					t.Fatal(err)
				}
				problem("accepted", 0)
				w.want("accepted", w.shows(), tt.refused)
				if err := w.Retry(ctx, p.ID); err != nil {
					t.Errorf("one settled elsewhere: %v", err)
				}
				if token := check[calendarapi.Token](t)(w.Settle(ctx, p.ID)); token != "" {
					t.Errorf("one settled elsewhere can be undone by %q", token)
				}
			})
		})
	}
}

func TestALetterIsTriedAgainOrGivenUp(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.mailFails = errors.New("no mail")
		added := w.add(w.event("plan", 20, 9, with("bea")))
		w.pass(15 * time.Second)
		one := func() calendarapi.Problem {
			t.Helper()
			all := check[[]calendarapi.Problem](t)(w.Problems(ctx))
			if len(all) != 1 || all[0].Entry.Entry != added.Key.Entry {
				t.Fatalf("problems: %+v, want one of %+v", all, added.Key)
			}
			return all[0]
		}
		if err := w.Retry(ctx, one().ID); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		if token := check[calendarapi.Token](t)(w.Settle(ctx, one().ID)); token != "" {
			t.Errorf("a message that is not sent is undone by %q", token)
		}
		w.mailFails = nil
		w.pass(3 * time.Hour)
		w.want("given up", w.told(), "")
	})
}
