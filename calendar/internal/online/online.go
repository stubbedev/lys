// Package online is the user's accounts as the calendars know them: who they
// are in each, and the server its calendars are on.
package online

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/ical"
)

// Credentials are what accounts sign in with; an accountsapi.Client has them.
type Credentials interface {
	Password(ctx context.Context, id accountsapi.ID, p accountsapi.Protocol) ([]byte, error)
	Token(ctx context.Context, id accountsapi.ID, s accountsapi.Service) (accountsapi.Token, error)
	RefreshToken(ctx context.Context, id accountsapi.ID, s accountsapi.Service, refused string) (accountsapi.Token, error)
}

// Accounts makes a service.Account of an account.
type Accounts struct {
	Credentials Credentials
	Providers   provider.Table
	HTTP        *http.Client
	Resolver    dav.Resolver
	// Random is where a login takes its nonces from.
	Random io.Reader
	NewID  func() string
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
		out.Server = used{source.NewDAV(func(ctx context.Context) (*dav.Account, error) {
			return dav.Discovery{HTTP: f.HTTP, Resolver: f.Resolver, Limits: dav.DefaultLimits, Auth: f.auth(a)}.Find(ctx, dav.Calendars, principal(a))
		}, f.NewID), holds}
	}
	return out
}

// google is the provider whose calendars are found by the address of whose
// they are alone.
const google = "google"

// principal is where to look for the calendars of a.
func principal(a accountsapi.Account) string {
	if a.Provider != google {
		return a.CalDAV.URL
	}
	u, err := url.JoinPath(a.CalDAV.URL, url.PathEscape(a.Identity.Address), "user")
	if err != nil {
		return a.CalDAV.URL
	}
	return u
}

func (f Accounts) auth(a accountsapi.Account) dav.Authorizer {
	if f.Providers.SignsIn(a.Provider) != nil {
		return &dav.Bearer{Tokens: &tokens{from: f.Credentials, id: a.ID}}
	}
	return dav.NewPassword(a.CalDAV.Username, func(ctx context.Context) ([]byte, error) {
		return f.Credentials.Password(ctx, a.ID, accountsapi.CalDAV)
	}, f.Random)
}

// tokens are those that a server of calendars takes.
type tokens struct {
	from Credentials
	id   accountsapi.ID

	mu   sync.Mutex
	last string
}

func (t *tokens) keep(token accountsapi.Token, err error) (string, error) {
	if err != nil {
		return "", err
	}
	t.last = token.Access
	return t.last, nil
}

// Access implements dav.Tokens.
func (t *tokens) Access(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.keep(t.from.Token(ctx, t.id, accountsapi.ServiceCalendar))
}

// Refresh implements dav.Tokens.
func (t *tokens) Refresh(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.keep(t.from.RefreshToken(ctx, t.id, accountsapi.ServiceCalendar, t.last))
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

// NeedsSignIn reports a failure that the user mends by signing in, or by
// giving a password.
func NeedsSignIn(err error) bool {
	return source.SignIn(err) || errors.Is(err, accountsapi.ErrSignIn) || errors.Is(err, accountsapi.ErrNoPassword)
}
