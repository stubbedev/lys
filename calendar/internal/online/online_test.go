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
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/msgraph/graphtest"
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

// front is a provider in memory.
type front interface{ Client() *http.Client }

// syncing is a service with the calendars that f finds of an account at a
// provider, and what hears of its changes.
func syncing(t *testing.T, at front, now time.Time, roots Roots, a accountsapi.Account) (*service.Service, heard) {
	t.Helper()
	h := heard{changed: make(chan struct{}, 1)}
	f := Accounts{
		Login: davlogin.Login{Credentials: &logins{token: "good"}, Providers: provider.Known, HTTP: &http.Client{Transport: watched{at.Client().Transport, h}}, Random: rand.Reader},
		NewID: itemsynctest.Counter("id"), Roots: roots, Zone: func() (*time.Location, error) { return time.UTC, nil }, Now: func() time.Time { return now },
	}
	s := calendartest.New(t, now, h)
	if err := s.SetAccounts(t.Context(), []service.Account{f.Of(a)}); err != nil {
		t.Fatal(err)
	}
	return s, h
}

// ready waits for a calendar to be synced.
func (h heard) ready(t *testing.T, s *service.Service, name string) (id calendarapi.CalendarID) {
	t.Helper()
	h.until(t, name+" is there", func() bool {
		all, err := s.Calendars(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range all {
			if c.Look.Name == name && c.State == calendarapi.Ready {
				id = c.ID
			}
		}
		return id != ""
	})
	return id
}

func TestTheTodosOfGoogleKeepWhatItHasNoPlaceFor(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC)
	google := gtaskstest.Start(t, gtaskstest.Behaviour{Auth: davtest.Bearer{Token: "good"}})
	list := google.Add("chores")
	s, h := syncing(t, google, now, Roots{Tasks: google.Root()}, account(provider.Google, "https://calendars.example/", accountsapi.ServiceTodos))
	chores := h.ready(t, s, "chores")

	due := calendarapi.At(now.Add(9 * time.Hour))
	if _, err := s.AddTodo(ctx, calendarapi.Place{List: chores}, calendarapi.Todo{Summary: "water", Due: due, Priority: 1}, calendarapi.RemindAsGiven); err != nil {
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

func TestTheEventsOfMicrosoftAreSynced(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	graph := graphtest.Start(t, graphtest.Behaviour{Auth: davtest.Bearer{Token: "good"}, Page: 1})
	held := graph.AddCalendar("work", true)
	clock := func(at, zone string) graphtest.Props { return graphtest.Props{"dateTime": at, "timeZone": zone} }
	held.Put("asked", graphtest.Props{
		"subject": "Lunch", "start": clock("2026-12-03T12:00:00", "Romance Standard Time"), "end": clock("2026-12-03T13:00:00", "Romance Standard Time"),
		"organizer": graphtest.Props{"emailAddress": graphtest.Props{"address": "bo@example.org"}}, "responseStatus": graphtest.Props{"response": "notResponded"},
		"attendees": []graphtest.Props{{"type": "required", "emailAddress": graphtest.Props{"address": graphtest.Owner}, "status": graphtest.Props{"response": "none"}}},
	})
	held.Put("weekly", graphtest.Props{
		"subject": "Standup", "start": clock("2026-12-01T10:00:00", "UTC"), "end": clock("2026-12-01T10:15:00", "UTC"),
		"recurrence": graphtest.Props{
			"pattern": graphtest.Props{"type": "weekly", "interval": 1, "daysOfWeek": []string{"tuesday"}, "firstDayOfWeek": "monday"},
			"range":   graphtest.Props{"type": "noEnd", "startDate": "2026-12-01"},
		},
	})
	held.PutInstead("weekly", "2026-12-08", graphtest.Props{"subject": "Long standup"})
	who := account(provider.Microsoft, "", accountsapi.ServiceCalendar)
	who.Identity.Address = graphtest.Owner
	s, h := syncing(t, graph, now, Roots{Graph: graph.Root()}, who)
	work := h.ready(t, s, "work")
	events := func() (out []string, at map[string]calendarapi.Occurrence) {
		t.Helper()
		all, err := s.Occurrences(ctx, now, now.AddDate(0, 0, 21))
		if err != nil {
			t.Fatal(err)
		}
		at = map[string]calendarapi.Occurrence{}
		for _, o := range all {
			out, at[o.Summary] = append(out, o.Start.In(time.UTC).Format("01-02 15:04 ")+o.Summary), o
		}
		return out, at
	}
	is := func(what string, want ...string) {
		t.Helper()
		h.until(t, what, func() bool { got, _ := events(); return slices.Equal(got, want) })
	}
	is("the events are here", "12-01 10:00 Standup", "12-03 11:00 Lunch", "12-08 10:00 Long standup", "12-15 10:00 Standup")

	_, at := events()
	if lunch := at["Lunch"]; lunch.Answer != ical.AnswerNeeded {
		t.Errorf("the invitation is %+v", lunch)
	}
	if _, err := s.Answer(ctx, at["Lunch"].Key, ical.All, ical.Accepted, ""); err != nil {
		t.Fatal(err)
	}
	h.until(t, "the organizer is answered", func() bool {
		status, ok := held.Items()["asked"]["responseStatus"].(map[string]any)
		return ok && status["response"] == "accepted"
	})
	start := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if _, err := s.AddEvent(ctx, work, calendarapi.Event{Summary: "Run", Start: calendarapi.At(start), End: calendarapi.At(start.Add(time.Hour))}, false); err != nil {
		t.Fatal(err)
	}
	h.until(t, "Microsoft has the new one", func() bool { return len(held.Items()) == 3 })

	graph.ForgetTokens()
	held.Put("asked", graphtest.Props{"subject": "Late lunch"})
	if err := s.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	is("after a full read each is here once", "12-01 10:00 Standup", "12-03 11:00 Late lunch", "12-04 08:00 Run", "12-08 10:00 Long standup", "12-15 10:00 Standup")
}

func TestAProviderMayHaveEventsAndTodosApart(t *testing.T) {
	f := Accounts{Roots: Roots{Tasks: &url.URL{Scheme: "https", Host: "tasks.example", Path: "/v1"}, Graph: &url.URL{Scheme: "https", Host: "graph.example", Path: "/v1.0"}}}
	events, todos := calendarapi.Holds{Events: true}, calendarapi.Holds{Todos: true}
	for name, tt := range map[string]struct {
		provider string
		services []accountsapi.Service
		want     []calendarapi.Holds
	}{
		"events of Google's":     {provider.Google, []accountsapi.Service{accountsapi.ServiceCalendar}, []calendarapi.Holds{events}},
		"both of Google's":       {provider.Google, []accountsapi.Service{accountsapi.ServiceCalendar, accountsapi.ServiceTodos}, []calendarapi.Holds{todos, events}},
		"neither of Google's":    {provider.Google, []accountsapi.Service{accountsapi.ServiceMail}, nil},
		"events of Microsoft's":  {provider.Microsoft, []accountsapi.Service{accountsapi.ServiceCalendar}, []calendarapi.Holds{events}},
		"todos of Microsoft's":   {provider.Microsoft, []accountsapi.Service{accountsapi.ServiceTodos}, []calendarapi.Holds{todos}},
		"both of Microsoft's":    {provider.Microsoft, []accountsapi.Service{accountsapi.ServiceCalendar, accountsapi.ServiceTodos}, []calendarapi.Holds{events, todos}},
		"neither of Microsoft's": {provider.Microsoft, []accountsapi.Service{accountsapi.ServiceMail}, nil},
	} {
		var got []calendarapi.Holds
		for _, server := range f.Of(account(tt.provider, "https://calendars.example/", tt.services...)).Servers {
			got = append(got, server.Takes())
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
}
