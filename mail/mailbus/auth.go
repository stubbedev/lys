package mailbus

import (
	"context"
	"net/http"
	"time"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/submit"
)

func bearer(a account.Account, k oauth.Keyring, hc *http.Client, now func() time.Time) oauth.SASL {
	return oauth.SASL{Mechanism: a.OAuth.Provider.Mechanism, Tokens: oauth.NewTokens(a.OAuth.Provider, a.OAuth.Client, string(a.ID), k, hc, now)}
}

func password(a account.Account, k oauth.Keyring, p account.Protocol) func(ctx context.Context) ([]byte, error) {
	return func(ctx context.Context) ([]byte, error) { return account.Password(ctx, k, a.ID, p) }
}

func Credentials(a account.Account, k oauth.Keyring, hc *http.Client, now func() time.Time) imapsync.Credentials {
	if a.OAuth != nil {
		return imapsync.OAuth(bearer(a, k, hc, now))
	}
	return imapsync.Password(password(a, k, account.IMAP))
}

func SendersWith(k oauth.Keyring, hc *http.Client, now func() time.Time, dial func(account.Server) submit.Dialer) SenderFor {
	return func(a account.Account) MessageSender {
		var creds submit.Credentials = submit.Password(password(a, k, account.SMTP))
		if a.OAuth != nil {
			creds = submit.OAuth(bearer(a, k, hc, now))
		}
		return submit.Sender{Dial: dial(a.SMTP), Credentials: creds, Username: a.SMTP.Username}
	}
}

func SignInWith(k oauth.Keyring, hc *http.Client, now func() time.Time) SignIn {
	return func(ctx context.Context, a account.Account) (string, <-chan error, error) {
		return oauth.SignIn(ctx, a.OAuth.Provider, a.OAuth.Client, string(a.ID), a.IMAP.Username, k, hc, now)
	}
}
