package online

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/gtasks/gtaskstest"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

// logins are the credentials of one account, and refreshed counts the tokens
// that a server refused.
type logins struct {
	password  string
	token     string
	fresh     string
	fails     error
	refreshed string
}

func (l *logins) Password(context.Context, accountsapi.ID, accountsapi.Protocol) ([]byte, error) {
	return []byte(l.password), l.fails
}

func (l *logins) Token(context.Context, accountsapi.ID, accountsapi.Service) (accountsapi.Token, error) {
	return accountsapi.Token{Access: l.token}, l.fails
}

func (l *logins) RefreshToken(_ context.Context, _ accountsapi.ID, _ accountsapi.Service, refused string) (accountsapi.Token, error) {
	l.refreshed, l.token = refused, l.fresh
	return accountsapi.Token{Access: l.token}, l.fails
}

var table = provider.Table{{Name: "signs-in", OAuth: &provider.OAuth{}}}

func account(provider, url string, services ...accountsapi.Service) accountsapi.Account {
	return accountsapi.Account{
		ID: "work", Provider: provider, Services: services, CalDAV: accountsapi.DAV{URL: url, Username: davtest.Username},
		Identity: accountsapi.Identity{Name: "Ada", Address: "ada@example.org"}, Aliases: []accountsapi.Identity{{Address: "ada@work.example"}},
	}
}

func TestAnAccountSignsInAsItsProviderDoes(t *testing.T) {
	for name, tt := range map[string]struct {
		provider string
		auth     davtest.Auth
		logins   logins
		refused  string
	}{
		"a password":               {"", davtest.Basic{}, logins{password: davtest.Password}, ""},
		"a token":                  {"signs-in", davtest.Bearer{Token: "good"}, logins{token: "good"}, ""},
		"a token that was revoked": {"signs-in", davtest.Bearer{Token: "good"}, logins{token: "old", fresh: "good"}, "old"},
	} {
		server := davtest.Start(t, davtest.Behaviour{Auth: tt.auth})
		server.Add(dav.Calendars, "work")
		f := Accounts{Login: davlogin.Login{Credentials: &tt.logins, Providers: table, HTTP: server.Client(), Random: rand.Reader}, NewID: itemsynctest.Counter("id")}
		a := f.Of(account(tt.provider, server.URL("/").String(), accountsapi.ServiceTodos))
		if len(a.People) != 2 || a.People[0].Name != "Ada" || a.People[1].Address != "ada@work.example" {
			t.Errorf("%s: the user is %+v", name, a.People)
		}
		all, err := a.Servers[0].Collections(t.Context())
		if err != nil || len(all) != 1 || all[0].Holds != (calendarapi.Holds{Todos: true}) || tt.logins.refreshed != tt.refused {
			t.Errorf("%s: %+v, %v, refreshed %q", name, all, err, tt.logins.refreshed)
		}
	}
}

func TestAnAccountWithoutCalendarsHasNoServer(t *testing.T) {
	for name, a := range map[string]accountsapi.Account{
		"of mail alone":  account("", "https://example.org/", accountsapi.ServiceMail),
		"without CalDAV": account("", "", accountsapi.ServiceCalendar),
	} {
		if got := (Accounts{}).Of(a); len(got.Servers) != 0 || len(got.People) != 2 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// heard is told by a service that something changed.
type heard struct {
	calendartest.Silent
	changed chan struct{}
}

func (h heard) Entries([]calendarapi.CalendarID) { h.note() }

func (h heard) Calendars([]calendarapi.Calendar) { h.note() }

func (h heard) note() {
	select {
	case h.changed <- struct{}{}:
	default:
	}
}

// watched is a transport that has h hear of every answer.
type watched struct {
	http.RoundTripper
	h heard
}

func (w watched) RoundTrip(r *http.Request) (*http.Response, error) {
	defer w.h.note()
	return w.RoundTripper.RoundTrip(r)
}

// until waits for what comes of a sync.
func (h heard) until(t *testing.T, what string, there func() bool) {
	t.Helper()
	for !there() {
		select {
		case <-h.changed:
		case <-time.After(time.Minute):
			t.Fatalf("it never happened: %s", what)
		}
	}
}

func TestTheTodosOfGoogleKeepWhatItHasNoPlaceFor(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC)
	google, events := gtaskstest.Start(t, gtaskstest.Behaviour{Auth: davtest.Bearer{Token: "good"}}), davtest.Start(t, davtest.Behaviour{})
	list := google.Add("chores")
	events.Add(dav.Calendars, "work")
	h := heard{changed: make(chan struct{}, 1)}
	f := Accounts{
		Login: davlogin.Login{Credentials: &logins{token: "good"}, Providers: provider.Known, HTTP: &http.Client{Transport: watched{google.Client().Transport, h}}, Random: rand.Reader},
		NewID: itemsynctest.Counter("id"), Tasks: google.Root(), Zone: func() (*time.Location, error) { return time.UTC, nil }, Now: func() time.Time { return now },
	}
	a := f.Of(account(provider.Google, events.URL("/").String(), accountsapi.ServiceTodos))
	if len(a.Servers) != 1 {
		t.Fatalf("todos alone are on %d servers", len(a.Servers))
	}
	s := calendartest.New(t, now, h)
	if err := s.SetAccounts(ctx, []service.Account{a}); err != nil {
		t.Fatal(err)
	}
	var chores calendarapi.CalendarID
	h.until(t, "the list is there", func() bool {
		all, err := s.Calendars(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range all {
			if c.Look.Name == "chores" && c.State == calendarapi.Ready {
				chores = c.ID
			}
		}
		return chores != ""
	})

	due := calendarapi.At(now.Add(9 * time.Hour))
	if _, err := s.AddTodo(ctx, calendarapi.Place{List: chores}, calendarapi.Todo{Summary: "water", Due: due, Priority: 1}); err != nil {
		t.Fatal(err)
	}
	var id string
	h.until(t, "Google has the todo", func() bool {
		for at, task := range list.Tasks() {
			if task["title"] == "water" && task["due"] == "2026-06-05T00:00:00.000Z" {
				id = at
			}
		}
		return id != ""
	})

	list.Put(id, gtaskstest.Props{"title": "water the plants"})
	if err := s.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	h.until(t, "the change of its name is here", func() bool {
		todos, err := s.OpenTodos(ctx, chores)
		if err != nil || len(todos) != 1 {
			t.Fatalf("the todos are %+v, %v", todos, err)
		}
		got := todos[0].Todo
		if got.Due != due || got.Priority != 1 {
			t.Fatalf("it lost something: %+v", got)
		}
		return got.Summary == "water the plants"
	})
}

func TestGoogleHasEventsAndTodosApart(t *testing.T) {
	f := Accounts{Tasks: &url.URL{Scheme: "https", Host: "tasks.example", Path: "/v1"}}
	for name, tt := range map[string]struct {
		services []accountsapi.Service
		want     []calendarapi.Holds
	}{
		"events alone": {[]accountsapi.Service{accountsapi.ServiceCalendar}, []calendarapi.Holds{{Events: true}}},
		"both":         {[]accountsapi.Service{accountsapi.ServiceCalendar, accountsapi.ServiceTodos}, []calendarapi.Holds{{Todos: true}, {Events: true}}},
		"neither":      {[]accountsapi.Service{accountsapi.ServiceMail}, nil},
	} {
		var got []calendarapi.Holds
		for _, server := range f.Of(account(provider.Google, "https://calendars.example/", tt.services...)).Servers {
			got = append(got, server.Takes())
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
}
