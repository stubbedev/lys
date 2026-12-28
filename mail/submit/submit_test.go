package submit

import (
	"bytes"
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/mail/bearer/bearertest"
	"github.com/stubbedev/lys/mail/mailtest"
	"github.com/stubbedev/lys/mail/submit/smtptest"
	"github.com/stubbedev/lys/secrets/client"
)

var msg = []byte("From: ada@example.org\r\nTo: grace@navy.example\r\nSubject: Engines\r\n\r\n.leading dot\r\nThe engine runs.\r\n")

func password(p string) Password {
	return func(context.Context) ([]byte, error) { return []byte(p), nil }
}

func sender(srv *smtptest.Server, creds Credentials) Sender {
	return Sender{Dial: srv.Dial, Credentials: creds, Username: mailtest.User}
}

var to = Envelope{From: "ada@example.org", To: []string{"grace@navy.example", "alan@example.net"}}

func TestAMessageIsSentToEveryRecipientAsWritten(t *testing.T) {
	srv := smtptest.Start(t, 0)
	if err := sender(srv, password(mailtest.Password)).Send(context.Background(), to, msg); err != nil {
		t.Fatal(err)
	}
	got := srv.Delivered()
	if len(got) != 1 || got[0].From != to.From || !slices.Equal(got[0].To, to.To) || !bytes.Equal(got[0].Data, msg) {
		t.Fatalf("delivered %+v", got)
	}
}

func TestAPasswordTheServerRefusesIsALoginErrorAndNothingIsSent(t *testing.T) {
	srv := smtptest.Start(t, 0)
	err := sender(srv, password("wrong")).Send(context.Background(), to, msg)
	if !errors.Is(err, ErrAuth) || !strings.Contains(err.Error(), mailtest.User) {
		t.Fatalf("a wrong password: %v", err)
	}
	if got := srv.Delivered(); len(got) != 0 {
		t.Fatalf("delivered %+v", got)
	}
}

func TestAMissingPasswordIsNoLoginAttempt(t *testing.T) {
	srv := smtptest.Start(t, 0)
	missing := Password(func(context.Context) ([]byte, error) { return nil, client.ErrNoPassword })
	if err := sender(srv, missing).Send(context.Background(), to, msg); !errors.Is(err, client.ErrNoPassword) || errors.Is(err, ErrAuth) {
		t.Fatalf("no password: %v", err)
	}
}

func TestARefusedRecipientIsNamedAndNothingIsSent(t *testing.T) {
	srv := smtptest.Start(t, 0)
	srv.Refuse("alan@example.net")
	err := sender(srv, password(mailtest.Password)).Send(context.Background(), to, msg)
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "alan@example.net") {
		t.Fatalf("a refused recipient: %v", err)
	}
	if got := srv.Delivered(); len(got) != 0 {
		t.Fatalf("delivered %+v", got)
	}
}

func TestAMessageLargerThanTheServerTakesIsNotSent(t *testing.T) {
	srv := smtptest.Start(t, int64(len(msg)-1))
	if err := sender(srv, password(mailtest.Password)).Send(context.Background(), to, msg); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a message past the server's size: %v", err)
	}
}

func TestAMessageToNobodyIsRefusedBeforeConnecting(t *testing.T) {
	dialed := false
	s := Sender{Dial: func(context.Context) (*smtp.Client, error) { dialed = true; return nil, errors.New("dialed") }, Credentials: password("x")}
	if err := s.Send(context.Background(), Envelope{From: "ada@example.org"}, msg); err == nil || dialed {
		t.Fatalf("a message to nobody: %v, dialed %t", err, dialed)
	}
}

func signedIn(t *testing.T, mech provider.Mechanism) (*smtptest.Server, bearertest.Account) {
	t.Helper()
	a := bearertest.SignedIn(t, "work", mech, time.Hour)
	srv := smtptest.Start(t, 0)
	srv.AcceptTokens(func(_, token string) bool { return a.Auth.Valid(token) })
	return srv, a
}

func TestASignInAccountSendsWithItsToken(t *testing.T) {
	for _, mech := range []provider.Mechanism{provider.XOAuth2, provider.OAuthBearer} {
		t.Run(string(mech), func(t *testing.T) {
			srv, a := signedIn(t, mech)
			if err := sender(srv, OAuth(a.SASL)).Send(context.Background(), to, msg); err != nil {
				t.Fatal(err)
			}
			if _, refreshes := a.Auth.Counts(); refreshes != 0 || len(srv.Delivered()) != 1 {
				t.Fatalf("%d refreshes, %d delivered", refreshes, len(srv.Delivered()))
			}
		})
	}
}

func TestATokenTheServerRefusesIsRefreshedOnceAndARevokedOneNeedsASignIn(t *testing.T) {
	for _, mech := range []provider.Mechanism{provider.XOAuth2, provider.OAuthBearer} {
		t.Run(string(mech), func(t *testing.T) {
			srv, a := signedIn(t, mech)
			a.Auth.Expire(a.Issued.Access)
			if err := sender(srv, OAuth(a.SASL)).Send(context.Background(), to, msg); err != nil {
				t.Fatal(err)
			}
			if _, refreshes := a.Auth.Counts(); refreshes != 1 || len(srv.Delivered()) != 1 {
				t.Fatalf("%d refreshes, %d delivered", refreshes, len(srv.Delivered()))
			}

			srv, a = signedIn(t, mech)
			a.Auth.Expire(a.Issued.Access)
			a.Auth.Revoke(a.Issued.Refresh)
			if err := sender(srv, OAuth(a.SASL)).Send(context.Background(), to, msg); !errors.Is(err, accountsapi.ErrSignIn) || len(srv.Delivered()) != 0 {
				t.Fatalf("a revoked token: %v, %d delivered", err, len(srv.Delivered()))
			}
		})
	}
}

func TestNoConnectionFallsBackToPlainText(t *testing.T) {
	srv := smtptest.Start(t, 0)
	addr, err := net.ResolveTCPAddr("tcp", srv.Addr())
	if err != nil {
		t.Fatal(err)
	}
	port, err := intconv.Exact[uint16](addr.Port)
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range []accountsapi.Security{accountsapi.TLS, accountsapi.StartTLS} {
		s := accountsapi.Server{Host: addr.IP.String(), Port: port, Security: sec}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		c, err := ServerDialer(s)(ctx)
		cancel()
		if err == nil {
			_ = c.Close()
			t.Fatalf("%s to a server without TLS connected", sec)
		}
	}
}
