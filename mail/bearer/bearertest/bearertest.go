// Package bearertest is the two ends of logging in with a token: a signed-in
// account whose tokens a real authorization server issues, and the server that
// takes them.
package bearertest

import (
	"context"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/oauth/oauthtest"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/mail/bearer"
)

// Account is one that signed in with Auth and got Issued.
type Account struct {
	Auth    *oauthtest.Server
	Keyring *credentialtest.Keyring
	Grant   oauth.Grant
	Issued  oauth.Token
	SASL    bearer.SASL
}

type tokens struct{ *oauth.Tokens }

func (s tokens) Token(ctx context.Context) (accountsapi.Token, error) {
	return s.Access(ctx, accountsapi.ServiceMail)
}

func (s tokens) Refresh(ctx context.Context, refused string) (accountsapi.Token, error) {
	return s.Tokens.Refresh(ctx, accountsapi.ServiceMail, refused)
}

// SignedIn is account id signed in with a token that lasts lifetime.
func SignedIn(t testing.TB, id accountsapi.ID, mech provider.Mechanism, lifetime time.Duration) Account {
	t.Helper()
	auth := oauthtest.Start(t)
	a := Account{Auth: auth, Keyring: credentialtest.New(), Grant: oauth.Grant{Provider: auth.Provider(mech), Client: auth.Client(), Account: id}}
	auth.SetLifetime(lifetime)
	a.Issued = a.SignIn(t)
	auth.SetLifetime(time.Hour)
	a.SASL = bearer.SASL{Mechanism: mech, Tokens: tokens{oauth.NewTokens(a.Grant, oauth.Effects{Keyring: a.Keyring, HTTP: auth.HTTP(), Now: time.Now})}}
	return a
}

// SignIn is the account signing in anew.
func (a Account) SignIn(t testing.TB) oauth.Token {
	t.Helper()
	tok := a.Auth.Issue(time.Now())
	if err := oauth.Save(t.Context(), a.Keyring, a.Grant, tok); err != nil {
		t.Fatal(err)
	}
	return tok
}
