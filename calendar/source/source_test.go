package source_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

func content(data string) itemsync.Content {
	return itemsync.Content{Type: mediatype.Calendar, Data: data}
}

const twoEvents = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
	"BEGIN:VEVENT\r\nUID:1\r\nDTSTART:20260601T100000Z\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:2\r\nDTSTART:20260602T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestASubscriptionIsReadOnceItChanged(t *testing.T) {
	file, version, sent := twoEvents, `"1"`, 0
	status := http.StatusOK
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); user != "ann" || password != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if status != http.StatusOK {
			w.Header().Set("Retry-After", "90")
			w.WriteHeader(status)
			return
		}
		if r.Header.Get("If-None-Match") == version {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		sent++
		w.Header().Set("ETag", version)
		_, _ = w.Write([]byte(file))
	}))
	defer server.Close()
	u, err := source.ParseAddress("webcal://ann:secret@" + strings.TrimPrefix(server.URL, urischeme.HTTPS) + "/c.ics")
	if err != nil {
		t.Fatal(err)
	}
	web, err := source.NewWeb(u, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	e, store := itemsynctest.NewEngine(t, web)
	itemsynctest.Sync(t, e)
	itemsynctest.Sync(t, e)
	if got, _ := itemsynctest.Shown(t, store); len(got) != 2 || sent != 1 {
		t.Errorf("%d entries, the file sent %d times", len(got), sent)
	}
	version, file = `"2"`, strings.Replace(twoEvents, "UID:2", "UID:3", 1)
	itemsynctest.Sync(t, e)
	if got, _ := itemsynctest.Shown(t, store); len(got) != 2 || !strings.Contains(got[1], "UID:3") {
		t.Errorf("once it changed: %q", got)
	}

	status = http.StatusServiceUnavailable
	err = e.Sync(t.Context())
	if wait, ok := errors.AsType[itemsync.RetryAfter](err); !ok || wait.RetryAfter() != 90*time.Second {
		t.Errorf("of a server that is busy: %v", err)
	}
	status, version, file = http.StatusOK, `"3"`, "<html>"
	if err := e.Sync(t.Context()); err == nil {
		t.Error("a page was read as a calendar")
	}
	if got, _ := itemsynctest.Shown(t, store); len(got) != 2 {
		t.Errorf("after failures %d entries are left", len(got))
	}
	if _, err := web.Create(t.Context(), "x", content("x")); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("adding to it: %v", err)
	}

	wrong := *u
	wrong.User = nil
	stranger, err := source.NewWeb(&wrong, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stranger.Changes(t.Context(), ""); !errors.Is(err, dav.ErrUnauthorized) {
		t.Errorf("without the password: %v", err)
	}
}

func TestAnAddressIsOnTheWeb(t *testing.T) {
	for typed, want := range map[string]string{
		"webcal://example.com/a.ics": "https://example.com/a.ics", " https://example.com/a?b=c ": "https://example.com/a?b=c", "http://example.com/": "http://example.com/",
		"WEBCAL://example.com/a": "https://example.com/a", "file:///etc/passwd": "", "example.com": "", urischeme.HTTPS: "", "": "",
	} {
		u, err := source.ParseAddress(typed)
		if got := ""; err == nil {
			got = u.String()
			if got != want {
				t.Errorf("%q is %s, want %q", typed, got, want)
			}
		} else if want != "" {
			t.Errorf("%q: %v", typed, err)
		}
	}
}

type birthdays struct {
	days []contactsapi.Day
	err  error
}

func (b *birthdays) Days(context.Context) ([]contactsapi.Day, error) { return b.days, b.err }

func TestTheDaysOfTheContactsAreACalendar(t *testing.T) {
	contacts := &birthdays{days: []contactsapi.Day{
		{Person: "bea", Name: "Bea", Occasion: contactsapi.Birthday, Year: 1990, Month: 3, Day: 31},
		{Person: "bea", Name: "Bea", Occasion: contactsapi.Anniversary, Month: 6, Day: 1},
		{Person: "leap", Name: "Leap", Occasion: contactsapi.Birthday, Year: 2000, Month: 2, Day: 29},
	}}
	days := source.NewDays(contacts, "-//lys//test//EN", func(d contactsapi.Day) string { return string(d.Occasion) + " of " + d.Name })
	e, store := itemsynctest.NewEngine(t, days)
	itemsynctest.Sync(t, e)
	in := func(year int) string {
		t.Helper()
		items, _ := itemsynctest.Shown(t, store)
		var out []string
		for _, item := range items {
			read, err := ical.Read([]byte(item), time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			from := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
			for o := range read.Series()[0].Occurrences(from, from.AddDate(1, 0, 0)) {
				out = append(out, o.Start.Time.Format("01-02 ")+read.Entries()[0].Summary)
			}
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	if got, want := in(2027), "02-28 birthday of Leap, 03-31 birthday of Bea, 06-01 anniversary of Bea"; got != want {
		t.Errorf("2027: %s, want %s", got, want)
	}
	if got, want := in(2028), "02-29 birthday of Leap, 03-31 birthday of Bea, 06-01 anniversary of Bea"; got != want {
		t.Errorf("2028: %s, want %s", got, want)
	}
	if got, want := in(1989), "06-01 anniversary of Bea"; got != want {
		t.Errorf("before they were born: %s, want %s", got, want)
	}
	contacts.days = contacts.days[:1]
	itemsynctest.Sync(t, e)
	if got, want := in(2027), "03-31 birthday of Bea"; got != want {
		t.Errorf("once the others are gone: %s, want %s", got, want)
	}
	contacts.err = errors.New("no contacts")
	if err := e.Sync(t.Context()); !errors.Is(err, contacts.err) {
		t.Errorf("of contacts that do not answer: %v", err)
	}
	if got := in(2027); got == "" {
		t.Error("contacts that do not answer took the birthdays away")
	}
	if err := days.Delete(t.Context(), itemsync.Stamp{}); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("deleting one: %v", err)
	}
}
