package source_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davsync"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/urischeme"
)

// account is the user's account on a server, found with password.
func account(t *testing.T, s *davtest.Server, password *string) *source.DAV {
	t.Helper()
	limits := dav.Limits{Bytes: 1 << 20, Time: time.Minute}
	return source.NewDAV(func(ctx context.Context) (*dav.Account, error) {
		auth := &dav.Basic{Username: davtest.Username, Password: func(context.Context) ([]byte, error) { return []byte(*password), nil }}
		return dav.Discovery{HTTP: s.Client(), Auth: auth, Limits: limits}.Find(ctx, dav.Calendars, s.URL("/").String())
	}, itemsynctest.Counter("made"))
}

func TestAnAccountHasItsCalendars(t *testing.T) {
	server := davtest.Start(t, davtest.Behaviour{Auth: davtest.Basic{}})
	server.Add(dav.Calendars, "work").Put("a.ics", "a")
	password := "wrong"
	d := account(t, server, &password)
	if _, err := d.Collections(t.Context()); !errors.Is(err, dav.ErrUnauthorized) {
		t.Fatalf("with a wrong password: %v", err)
	}
	password = davtest.Password
	all, err := d.Collections(t.Context())
	if err != nil || len(all) != 1 || all[0].Holds != (calendarapi.Holds{Events: true, Todos: true}) {
		t.Fatalf("calendars: %+v, %v", all, err)
	}

	again := account(t, server, &password)
	e, store := itemsynctest.NewEngine(t, again.Remote(all[0].Place))
	id, err := e.Create(t.Context(), content("b"))
	if err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)
	if got, waiting := itemsynctest.Shown(t, store); strings.Join(got, " ") != "a b" || waiting != 0 {
		t.Errorf("it holds %v, and %d wait", got, waiting)
	}
	if err := e.Delete(t.Context(), id, content("b")); err != nil {
		t.Fatal(err)
	}
	itemsynctest.Sync(t, e)

	made, err := again.Make(t.Context(), "Lists", "#ff0000", calendarapi.Holds{Todos: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Restyle(t.Context(), made.Place, "Tasks", "#00ff00"); err != nil {
		t.Fatal(err)
	}
	all, err = again.Collections(t.Context())
	if err != nil || len(all) != 2 {
		t.Fatalf("calendars: %+v, %v", all, err)
	}
	for _, c := range all {
		if c.Place == made.Place && (c.Name != "Tasks" || !strings.HasPrefix(c.Color, "#00ff00") || c.Holds != (calendarapi.Holds{Todos: true})) {
			t.Errorf("it was made as %+v", c)
		}
	}
	for range 2 {
		if err := again.Remove(t.Context(), made.Place); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := account(t, server, &password).Remote(made.Place).Changes(t.Context(), ""); !errors.Is(err, davsync.ErrNoCollection) {
		t.Errorf("once it is removed: %v", err)
	}
}

func TestWhoTellsTheGuestsOfACalendar(t *testing.T) {
	for _, tc := range []struct {
		heeds  bool
		make   func(func(context.Context) (*dav.Account, error), func() string) *source.DAV
		teller calendarapi.Teller
	}{
		{true, source.NewDAV, calendarapi.ServerUnlessKept},
		{false, source.NewDAV, calendarapi.Server},
		{true, source.NewGoogleCalendars, calendarapi.Server},
	} {
		server := davtest.Start(t, davtest.Behaviour{Heeds: tc.heeds})
		server.Add(dav.Calendars, "a")
		d := tc.make(func(ctx context.Context) (*dav.Account, error) {
			return dav.Discovery{HTTP: server.Client(), Limits: dav.DefaultLimits}.Find(ctx, dav.Calendars, server.URL("/").String())
		}, itemsynctest.Counter("new"))
		all, err := d.Collections(t.Context())
		if err != nil || len(all) != 1 || all[0].Teller != tc.teller {
			t.Errorf("heeding %v: %+v, %v, want %s", tc.heeds, all, err, tc.teller)
		}
	}
}

func TestAServerTellsWhenPeopleAreBusy(t *testing.T) {
	server := davtest.Start(t, davtest.Behaviour{})
	password := davtest.Password
	d := account(t, server, &password)
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	bea := ical.Person{Address: strings.TrimPrefix(davtest.Address, urischeme.Mailto)}
	server.SetBusy(ical.NewFreeBusy("p", ical.Reply, ical.FreeBusy{
		UID: "1", Attendees: []ical.Attendee{{Person: bea}}, Start: from, End: from.Add(24 * time.Hour),
		Taken: []ical.Taken{{Start: from.Add(time.Hour), End: from.Add(2 * time.Hour), How: ical.Busy}},
	}).Encode())
	got, err := d.Busy(t.Context(), ical.NewFreeBusy("p", ical.Request, ical.FreeBusy{
		UID: "1", Organizer: &ical.Person{Address: "ada@example.org"}, Attendees: []ical.Attendee{{Person: bea}}, Start: from, End: from.Add(24 * time.Hour),
	}))
	if err != nil || len(got) != 1 || len(got[0].Taken) != 1 || !got[0].Attendees[0].Is(bea) {
		t.Errorf("busy: %+v, %v", got, err)
	}
}
