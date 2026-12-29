// Package davlogin finds the calendars, the address books and the task lists of
// the user's accounts, signed in with what lys-accounts keeps.
package davlogin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dav"
)

// Credentials are what accounts sign in with; an accountsapi.Client has them.
type Credentials interface {
	Password(ctx context.Context, id accountsapi.ID, p accountsapi.Protocol) ([]byte, error)
	Token(ctx context.Context, id accountsapi.ID, s accountsapi.Service) (accountsapi.Token, error)
	RefreshToken(ctx context.Context, id accountsapi.ID, s accountsapi.Service, refused string) (accountsapi.Token, error)
}

// Login signs in to the servers of accounts.
type Login struct {
	Credentials Credentials
	Providers   provider.Table
	HTTP        *http.Client
	Resolver    dav.Resolver
	// Random is where a login takes its nonces from.
	Random io.Reader
}

// Calendars finds the calendars of a.
func (l Login) Calendars(a accountsapi.Account) func(context.Context) (*dav.Account, error) {
	return l.finder(a, dav.Calendars, accountsapi.ServiceCalendar, accountsapi.CalDAV, accountsapi.DAV{URL: principal(a), Username: a.CalDAV.Username})
}

// AddressBooks finds the address books of a.
func (l Login) AddressBooks(a accountsapi.Account) func(context.Context) (*dav.Account, error) {
	return l.finder(a, dav.AddressBooks, accountsapi.ServiceContacts, accountsapi.CardDAV, a.CardDAV)
}

// Service is a client of the server at root, which a provider keeps a service
// of a behind.
func (l Login) Service(a accountsapi.Account, of accountsapi.Service, root *url.URL) (*dav.Client, error) {
	return dav.New(dav.Config{URL: root, HTTP: l.HTTP, Limits: dav.DefaultLimits, Auth: l.bearer(a, of)})
}

func (l Login) bearer(a accountsapi.Account, of accountsapi.Service) dav.Authorizer {
	return &dav.Bearer{Tokens: &tokens{from: l.Credentials, id: a.ID, of: of}}
}

func (l Login) finder(a accountsapi.Account, kind dav.Kind, of accountsapi.Service, by accountsapi.Protocol, at accountsapi.DAV) func(context.Context) (*dav.Account, error) {
	return func(ctx context.Context) (*dav.Account, error) {
		var auth dav.Authorizer
		if l.Providers.SignsIn(a.Provider) != nil {
			auth = l.bearer(a, of)
		} else {
			auth = dav.NewPassword(at.Username, func(ctx context.Context) ([]byte, error) { return l.Credentials.Password(ctx, a.ID, by) }, l.Random)
		}
		return dav.Discovery{HTTP: l.HTTP, Resolver: l.Resolver, Limits: dav.DefaultLimits, Auth: auth}.Find(ctx, kind, at.URL)
	}
}

// principal is where to look for the calendars of a. Google finds them by the
// address of whose they are alone.
func principal(a accountsapi.Account) string {
	if a.Provider != provider.Google {
		return a.CalDAV.URL
	}
	u, err := url.JoinPath(a.CalDAV.URL, url.PathEscape(a.Identity.Address), "user")
	if err != nil {
		return a.CalDAV.URL
	}
	return u
}

// tokens are those that a server of one service of an account takes.
type tokens struct {
	from Credentials
	id   accountsapi.ID
	of   accountsapi.Service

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
	return t.keep(t.from.Token(ctx, t.id, t.of))
}

// Refresh implements dav.Tokens.
func (t *tokens) Refresh(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.keep(t.from.RefreshToken(ctx, t.id, t.of, t.last))
}

// NeedsSignIn reports a failure that the user mends by signing in, or by
// giving a password.
func NeedsSignIn(err error) bool {
	return errors.Is(err, dav.ErrUnauthorized) || errors.Is(err, accountsapi.ErrSignIn) || errors.Is(err, accountsapi.ErrNoPassword)
}
