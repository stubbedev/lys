package mailbus

import (
	"context"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/mail/bearer"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/submit"
)

type Credentials interface {
	Password(ctx context.Context, id accountsapi.ID, p accountsapi.Protocol) ([]byte, error)
	Token(ctx context.Context, id accountsapi.ID, s accountsapi.Service) (accountsapi.Token, error)
	RefreshToken(ctx context.Context, id accountsapi.ID, s accountsapi.Service, refused string) (accountsapi.Token, error)
}

type Logins struct {
	Credentials Credentials
	Providers   provider.Table
}

type tokens struct {
	from Credentials
	id   accountsapi.ID
}

func (t tokens) Token(ctx context.Context) (accountsapi.Token, error) {
	return t.from.Token(ctx, t.id, accountsapi.ServiceMail)
}

func (t tokens) Refresh(ctx context.Context, refused string) (accountsapi.Token, error) {
	return t.from.RefreshToken(ctx, t.id, accountsapi.ServiceMail, refused)
}

func (l Logins) bearer(a accountsapi.Account) (bearer.SASL, bool) {
	o := l.Providers.SignsIn(a.Provider)
	if o == nil {
		return bearer.SASL{}, false
	}
	return bearer.SASL{Mechanism: o.Mechanism, Tokens: tokens{from: l.Credentials, id: a.ID}}, true
}

func (l Logins) password(a accountsapi.Account, p accountsapi.Protocol) func(ctx context.Context) ([]byte, error) {
	return func(ctx context.Context) ([]byte, error) { return l.Credentials.Password(ctx, a.ID, p) }
}

func (l Logins) Reader(a accountsapi.Account) imapsync.Credentials {
	if b, ok := l.bearer(a); ok {
		return imapsync.OAuth(b)
	}
	return imapsync.Password(l.password(a, accountsapi.IMAP))
}

func (l Logins) Senders(dial func(accountsapi.Server) submit.Dialer) SenderFor {
	return func(a accountsapi.Account) MessageSender {
		var creds submit.Credentials = submit.Password(l.password(a, accountsapi.SMTP))
		if b, ok := l.bearer(a); ok {
			creds = submit.OAuth(b)
		}
		return submit.Sender{Dial: dial(a.Mail.SMTP), Credentials: creds, Username: a.Mail.SMTP.Username}
	}
}
