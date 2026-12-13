package mailbus

import (
	"context"
	"net/http"
	"time"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/oauth"
)

func Credentials(a account.Account, k oauth.Keyring, hc *http.Client, now func() time.Time) imapsync.Credentials {
	if a.OAuth != nil {
		return imapsync.OAuth{Mechanism: a.OAuth.Provider.Mechanism, Tokens: oauth.NewTokens(a.OAuth.Provider, a.OAuth.Client, string(a.ID), k, hc, now)}
	}
	return imapsync.Password(func(ctx context.Context) ([]byte, error) {
		return account.Password(ctx, k, a.ID, account.IMAP)
	})
}

func SignInWith(k oauth.Keyring, hc *http.Client, now func() time.Time) SignIn {
	return func(ctx context.Context, a account.Account) (string, <-chan error, error) {
		return oauth.SignIn(ctx, a.OAuth.Provider, a.OAuth.Client, string(a.ID), a.IMAP.Username, k, hc, now)
	}
}
