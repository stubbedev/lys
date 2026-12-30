// Package calendartest is a calendar service for the tests of what asks one: a
// real one over a store of the test's own, that syncs with nothing, sends no
// mail and whose clock stands still.
package calendartest

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendarbus"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Name is what the calendar that is there from the start is called.
const Name = "Personal"

// Clock is a service.Clock that stands at Time and never goes off.
type Clock struct{ Time time.Time }

func (c Clock) Now() time.Time      { return c.Time }
func (Clock) Arm(time.Time, func()) {}
func (Clock) Disarm()               {}
func (Clock) Close() error          { return nil }

// Rules keep what is here where both sides have it, and never merge.
type Rules struct{}

func (Rules) Same(a, b itemsync.Content) bool { return a == b }

func (Rules) Merge(_, _, _ itemsync.Content) (itemsync.Content, bool) {
	return itemsync.Content{}, false
}

func (Rules) Copy(c itemsync.Content, _ itemsync.ID) itemsync.Content { return c }

// Silent is a service.Signals that tells nobody.
type Silent struct{}

func (Silent) Entries([]calendarapi.CalendarID)     {}
func (Silent) Calendars([]calendarapi.Calendar)     {}
func (Silent) Reminders(calendarapi.RemindersEvent) {}
func (Silent) Settled([]int64)                      {}

// Uninvited is a service.Invites that tells nobody.
type Uninvited struct{}

func (Uninvited) Invited([]service.Invite) {}
func (Uninvited) Answered([]int64)         {}

type noMail struct{}

func (noMail) Send(context.Context, service.Letter) error { return errors.New("a test has no mail") }

// New is a service at the time of now, in its zone, that tells signals. It is
// closed when the test ends.
func New(t testing.TB, now time.Time, signals service.Signals) *service.Service {
	t.Helper()
	return NewWith(t, now, signals, config.DefaultsCalendar())
}

// NewWith is a New service of a user who chose settings.
func NewWith(t testing.TB, now time.Time, signals service.Signals, settings config.CalendarConfig) *service.Service {
	t.Helper()
	clock := Clock{now}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "calendar.db"),
		digest.Reader{Zone: now.Location(), Me: func(ical.Person) bool { return false }}, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	s, err := service.New(t.Context(), service.Config{
		Store: db, Rules: Rules{}, Signals: signals, Invites: Uninvited{}, Mailer: noMail{}, HTTP: http.DefaultClient, LocalName: Name,
		Clock: func(func(func())) (service.Clock, error) { return clock, nil }, Zone: func() (*time.Location, error) { return now.Location(), nil },
		After: func(time.Duration) <-chan time.Time { return nil }, NewID: itemsynctest.Counter("id"),
		NeedsSignIn: func(error) bool { return false }, Log: func(err error) { t.Log(err) },
		Stands:   func(string, service.Use, keeper.Standing) {},
		Settings: func() (config.CalendarConfig, error) { return settings, nil },
		Lacks:    func(calendar string, details []source.Detail) { t.Log(calendar, "has no place for", details) },
	})
	if err != nil {
		t.Fatal(errors.Join(err, db.Close()))
	}
	t.Cleanup(func() {
		if err := errors.Join(s.Close(), db.Close()); err != nil {
			t.Error(err)
		}
	})
	return s
}

// Serve serves a New service on conn until the test ends.
func Serve(t testing.TB, conn *dbus.Conn, now time.Time) *service.Service {
	t.Helper()
	s := New(t, now, calendarbus.Signals{Conn: conn, Failed: func(err error) { t.Log(err) }})
	release, err := calendarbus.Serve(conn, s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return s
}
