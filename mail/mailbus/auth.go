package mailbus

import (
	"context"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/submit"
)

func grant(a account.Account) oauth.Grant {
	return oauth.Grant{Provider: a.OAuth.Provider, Client: a.OAuth.Client, Account: string(a.ID)}
}

func bearer(a account.Account, fx oauth.Effects) oauth.SASL {
	return oauth.SASL{Mechanism: a.OAuth.Provider.Mechanism, Tokens: oauth.NewTokens(grant(a), fx)}
}

func password(a account.Account, k oauth.Keyring, p account.Protocol) func(ctx context.Context) ([]byte, error) {
	return func(ctx context.Context) ([]byte, error) { return account.Password(ctx, k, a.ID, p) }
}

func Credentials(a account.Account, fx oauth.Effects) imapsync.Credentials {
	if a.OAuth != nil {
		return imapsync.OAuth(bearer(a, fx))
	}
	return imapsync.Password(password(a, fx.Keyring, account.IMAP))
}

func SendersWith(fx oauth.Effects, dial func(account.Server) submit.Dialer) SenderFor {
	return func(a account.Account) MessageSender {
		var creds submit.Credentials = submit.Password(password(a, fx.Keyring, account.SMTP))
		if a.OAuth != nil {
			creds = submit.OAuth(bearer(a, fx))
		}
		return submit.Sender{Dial: dial(a.SMTP), Credentials: creds, Username: a.SMTP.Username}
	}
}

func SignInWith(fx oauth.Effects) SignIn {
	return func(ctx context.Context, a account.Account) (string, <-chan error, error) {
		return oauth.SignIn(ctx, grant(a), a.IMAP.Username, fx)
	}
}
