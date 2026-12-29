// Package online is the user's accounts as the calendars know them: who they
// are in each, and the servers its calendars are on.
package online

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/gtasks"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/msgraph"
)

// Roots are where the providers keep what is not in CalDAV, or servers that
// stand in for them.
type Roots struct {
	// Tasks is gtasks.Root, and Graph msgraph.Root.
	Tasks, Graph *url.URL
}

// Known are the roots of the providers.
func Known() (Roots, error) {
	tasks, err := url.Parse(gtasks.Root)
	if err != nil {
		return Roots{}, fmt.Errorf("the address of Google Tasks: %w", err)
	}
	graph, err := url.Parse(msgraph.Root)
	if err != nil {
		return Roots{}, fmt.Errorf("the address of Microsoft Graph: %w", err)
	}
	return Roots{Tasks: tasks, Graph: graph}, nil
}

// Accounts makes a service.Account of an account.
type Accounts struct {
	Login davlogin.Login
	NewID func() string
	Roots Roots
	// Zone is the zone the user is in.
	Zone func() (*time.Location, error)
	Now  func() time.Time
}

// Service is what of an account is used for u.
func Service(u service.Use) accountsapi.Service {
	if u == service.Todos {
		return accountsapi.ServiceTodos
	}
	return accountsapi.ServiceCalendar
}

// Of is a as the calendars know it. One that is not used for them, or whose
// provider has none lys can read, is only who the user is.
func (f Accounts) Of(a accountsapi.Account) service.Account {
	out := service.Account{ID: string(a.ID)}
	for _, i := range a.Identities() {
		out.People = append(out.People, ical.Person{Name: i.Name, Address: i.Address})
	}
	holds := calendarapi.Holds{Events: a.Uses(accountsapi.ServiceCalendar), Todos: a.Uses(accountsapi.ServiceTodos)}
	switch {
	case a.Provider == provider.Google && holds.Todos:
		out.Servers = append(out.Servers, source.NewGoogleTasks(f.Roots.Tasks, f.googleTasks(a)))
		holds.Todos = false
	case a.Provider == provider.Microsoft:
		if holds.Events {
			out.Servers = append(out.Servers, source.NewMicrosoftCalendars(f.Roots.Graph, f.graph(a, accountsapi.ServiceCalendar)))
		}
		if holds.Todos {
			out.Servers = append(out.Servers, source.NewMicrosoftTasks(f.Roots.Graph, f.graph(a, accountsapi.ServiceTodos)))
		}
		return out
	}
	if holds != (calendarapi.Holds{}) && a.CalDAV.URL != "" {
		calendars := source.NewDAV
		if a.Provider == provider.Google {
			calendars = source.NewGoogleCalendars
		}
		out.Servers = append(out.Servers, used{calendars(f.Login.Calendars(a), f.NewID), holds})
	}
	return out
}

// reading is a client that make makes of a login to a service of a at root, for
// the zone the user is in each time.
func reading[C any](f Accounts, a accountsapi.Account, of accountsapi.Service, root *url.URL, make func(*dav.Client, *time.Location) (C, error)) func() (C, error) {
	login := sync.OnceValues(func() (*dav.Client, error) { return f.Login.Service(a, of, root) })
	return func() (C, error) {
		var none C
		client, err := login()
		if err != nil {
			return none, err
		}
		zone, err := f.Zone()
		if err != nil {
			return none, err
		}
		return make(client, zone)
	}
}

// googleTasks are the todos of a, which Google has behind an interface of
// their own and not in CalDAV.
func (f Accounts) googleTasks(a accountsapi.Account) func() (*gtasks.Client, error) {
	return reading(f, a, accountsapi.ServiceTodos, f.Roots.Tasks, func(client *dav.Client, zone *time.Location) (*gtasks.Client, error) {
		return gtasks.New(gtasks.Config{HTTP: client, Root: f.Roots.Tasks, Reader: zone, Now: f.Now}), nil
	})
}

// graph is a service of a at Microsoft, which has no CalDAV.
func (f Accounts) graph(a accountsapi.Account, of accountsapi.Service) func() (*msgraph.Client, error) {
	return reading(f, a, of, f.Roots.Graph, func(client *dav.Client, zone *time.Location) (*msgraph.Client, error) {
		return msgraph.New(msgraph.Config{HTTP: client, Root: f.Roots.Graph, Reader: zone, Now: f.Now})
	})
}

// used is a server of which only what the account is used for is shown.
type used struct {
	service.Server
	holds calendarapi.Holds
}

// Takes implements service.Server.
func (u used) Takes() calendarapi.Holds { return both(u.Server.Takes(), u.holds) }

// both is what a and b hold.
func both(a, b calendarapi.Holds) calendarapi.Holds {
	return calendarapi.Holds{Events: a.Events && b.Events, Todos: a.Todos && b.Todos}
}

// Collections implements service.Server.
func (u used) Collections(ctx context.Context) ([]source.Collection, error) {
	all, err := u.Server.Collections(ctx)
	var out []source.Collection
	for _, c := range all {
		c.Holds = both(c.Holds, u.holds)
		if c.Holds != (calendarapi.Holds{}) {
			out = append(out, c)
		}
	}
	return out, err
}
