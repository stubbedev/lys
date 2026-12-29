package online

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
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
		f := Accounts{Credentials: &tt.logins, Providers: table, HTTP: server.Client(), Random: rand.Reader, NewID: itemsynctest.Counter("id")}
		a := f.Of(account(tt.provider, server.URL("/").String(), accountsapi.ServiceTodos))
		if len(a.People) != 2 || a.People[0].Name != "Ada" || a.People[1].Address != "ada@work.example" {
			t.Errorf("%s: the user is %+v", name, a.People)
		}
		all, err := a.Server.Collections(t.Context())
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
		if got := (Accounts{}).Of(a); got.Server != nil || len(got.People) != 2 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestGoogleIsAskedForWhoseCalendarsTheyAre(t *testing.T) {
	const want = "https://apidata.googleusercontent.com/caldav/v2/ada@example.org/user"
	if got := principal(account(google, provider.Known[0].CalDAV)); got != want {
		t.Errorf("it is asked at %s, want %s", got, want)
	}
}

func TestWhatSigningInMends(t *testing.T) {
	for err, want := range map[error]bool{
		accountsapi.ErrSignIn: true, accountsapi.ErrNoPassword: true, dav.ErrUnauthorized: true, dav.ErrForbidden: false, errors.New("no route"): false,
	} {
		if NeedsSignIn(err) != want {
			t.Errorf("%v: %v, want %v", err, !want, want)
		}
	}
}
