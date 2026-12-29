// Package online is the user's accounts as the calendars know them: who they
// are in each, and the servers its calendars are on.
package online

import (
	"context"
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
)

// Accounts makes a service.Account of an account.
type Accounts struct {
	Login davlogin.Login
	NewID func() string
	// Tasks is gtasks.Root, or a server that stands in for it.
	Tasks *url.URL
	// Zone is the zone the user is in.
	Zone func() (*time.Location, error)
	Now  func() time.Time
}

// Of is a as the calendars know it. One that is not used for them, or whose
// provider has none lys can read, is only who the user is.
func (f Accounts) Of(a accountsapi.Account) service.Account {
	out := service.Account{ID: string(a.ID)}
	for _, i := range a.Identities() {
		out.People = append(out.People, ical.Person{Name: i.Name, Address: i.Address})
	}
	holds := calendarapi.Holds{Events: a.Uses(accountsapi.ServiceCalendar), Todos: a.Uses(accountsapi.ServiceTodos)}
	if a.Provider == provider.Google && holds.Todos {
		out.Servers = append(out.Servers, f.googleTasks(a))
		holds.Todos = false
	}
	if holds != (calendarapi.Holds{}) && a.CalDAV.URL != "" {
		out.Servers = append(out.Servers, used{source.NewDAV(f.Login.Calendars(a), f.NewID), holds})
	}
	return out
}

// googleTasks are the todos of a, which Google has behind an interface of
// their own and not in CalDAV.
func (f Accounts) googleTasks(a accountsapi.Account) service.Server {
	login := sync.OnceValues(func() (*dav.Client, error) { return f.Login.Service(a, accountsapi.ServiceTodos, f.Tasks) })
	return source.NewGoogleTasks(f.Tasks, func() (*gtasks.Client, error) {
		client, err := login()
		if err != nil {
			return nil, err
		}
		zone, err := f.Zone()
		if err != nil {
			return nil, err
		}
		return gtasks.New(gtasks.Config{HTTP: client, Root: f.Tasks, Reader: zone, Now: f.Now}), nil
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
