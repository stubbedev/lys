// Package online is the user's accounts as the calendars know them: who they
// are in each, and the server its calendars are on.
package online

import (
	"context"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/ical"
)

// Accounts makes a service.Account of an account.
type Accounts struct {
	Login davlogin.Login
	NewID func() string
}

// Of is a as the calendars know it. One that is not used for them, or whose
// provider has none lys can read, is only who the user is.
func (f Accounts) Of(a accountsapi.Account) service.Account {
	out := service.Account{ID: string(a.ID)}
	for _, i := range a.Identities() {
		out.People = append(out.People, ical.Person{Name: i.Name, Address: i.Address})
	}
	holds := calendarapi.Holds{Events: a.Uses(accountsapi.ServiceCalendar), Todos: a.Uses(accountsapi.ServiceTodos)}
	if holds != (calendarapi.Holds{}) && a.CalDAV.URL != "" {
		out.Server = used{source.NewDAV(f.Login.Calendars(a), f.NewID), holds}
	}
	return out
}

// used is a server of which only what the account is used for is shown.
type used struct {
	service.Server
	holds calendarapi.Holds
}

// Collections implements service.Server.
func (u used) Collections(ctx context.Context) ([]source.Collection, error) {
	all, err := u.Server.Collections(ctx)
	var out []source.Collection
	for _, c := range all {
		c.Holds.Events, c.Holds.Todos = c.Holds.Events && u.holds.Events, c.Holds.Todos && u.holds.Todos
		if c.Holds != (calendarapi.Holds{}) {
			out = append(out, c)
		}
	}
	return out, err
}
