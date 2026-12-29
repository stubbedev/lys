package davlogin

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
)

// asked is a Credentials that notes what it is asked for.
type asked struct {
	password, token, held string
	what                  []string
}

func (a *asked) Password(_ context.Context, id accountsapi.ID, p accountsapi.Protocol) ([]byte, error) {
	a.what = append(a.what, "password "+string(id)+" "+string(p))
	return []byte(a.password), nil
}

func (a *asked) Token(_ context.Context, id accountsapi.ID, s accountsapi.Service) (accountsapi.Token, error) {
	a.what = append(a.what, "token "+string(id)+" "+string(s))
	return accountsapi.Token{Access: a.held}, nil
}

func (a *asked) RefreshToken(_ context.Context, _ accountsapi.ID, s accountsapi.Service, refused string) (accountsapi.Token, error) {
	a.what = append(a.what, "refresh "+refused+" "+string(s))
	a.held = a.token
	return accountsapi.Token{Access: a.held}, nil
}

func TestAddressBooksAreFoundWithTheirOwnLogin(t *testing.T) {
	for name, tt := range map[string]struct {
		provider string
		auth     davtest.Auth
		asked    asked
		want     string
	}{
		"a password":               {"", davtest.Basic{}, asked{password: davtest.Password}, "password work carddav"},
		"a token that was revoked": {"signs-in", davtest.Bearer{Token: "good"}, asked{token: "good", held: "old"}, "refresh old contacts"},
	} {
		server := davtest.Start(t, davtest.Behaviour{Auth: tt.auth})
		server.Add(dav.AddressBooks, "people")
		server.Add(dav.Calendars, "work")
		l := Login{Credentials: &tt.asked, Providers: provider.Table{{Name: "signs-in", OAuth: &provider.OAuth{}}}, HTTP: server.Client(), Random: rand.Reader}
		account, err := l.AddressBooks(accountsapi.Account{ID: "work", Provider: tt.provider, CardDAV: accountsapi.DAV{URL: server.URL("/").String(), Username: davtest.Username}})(t.Context())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		all, err := account.Collections(t.Context())
		if err != nil || len(all) != 1 || all[0].Name != "people" {
			t.Errorf("%s: %+v, %v", name, all, err)
		}
		found := false
		for _, w := range tt.asked.what {
			found = found || w == tt.want
		}
		if !found {
			t.Errorf("%s: it asked for %q, want %q among them", name, tt.asked.what, tt.want)
		}
	}
}

func TestGoogleIsAskedForWhoseCalendarsTheyAre(t *testing.T) {
	const want = "https://apidata.googleusercontent.com/caldav/v2/ada@example.org/user"
	if got := principal(accountsapi.Account{Provider: provider.Google, CalDAV: accountsapi.DAV{URL: provider.Known[0].CalDAV}, Identity: accountsapi.Identity{Address: "ada@example.org"}}); got != want {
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

func TestAServiceIsAskedWithTheTokenOfItsOwnWhichNoErrorShows(t *testing.T) {
	for name, tt := range map[string]struct {
		asked asked
		want  error
	}{
		"a token that was revoked": {asked{held: "old-secret", token: "good"}, nil},
		"none that it accepts":     {asked{held: "old-secret", token: "new-secret"}, dav.ErrUnauthorized},
	} {
		server := davtest.Start(t, davtest.Behaviour{Auth: davtest.Bearer{Token: "good"}})
		l := Login{Credentials: &tt.asked, HTTP: server.Client()}
		client, err := l.Service(accountsapi.Account{ID: "work"}, accountsapi.ServiceTodos, server.URL("/"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.Propfind(t.Context(), server.URL("/"), 0)
		if !errors.Is(err, tt.want) || err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
		if want := []string{"token work todos", "refresh old-secret todos", "token work todos"}; !slices.Equal(tt.asked.what, want) {
			t.Errorf("%s: it asked for %q, want %q", name, tt.asked.what, want)
		}
	}
}
