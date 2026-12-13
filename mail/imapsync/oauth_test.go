package imapsync

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/oauth/oauthtest"
)

type signedIn struct {
	*fixture
	auth    *oauthtest.Server
	keyring *oauthtest.Keyring
	p       oauth.Provider
	token   oauth.Token
}

func newSignedIn(t *testing.T, mech oauth.Mechanism, lifetime time.Duration) *signedIn {
	t.Helper()
	auth := oauthtest.Start(t)
	srv := imaptest.Start(t)
	srv.AcceptTokens(func(user, token string) bool { return user == imaptest.User && auth.Valid(token) })
	s := &signedIn{auth: auth, keyring: oauthtest.NewKeyring(), p: auth.Provider(mech)}
	auth.SetLifetime(lifetime)
	s.token = auth.Issue(time.Now())
	auth.SetLifetime(time.Hour)
	if err := oauth.Save(context.Background(), s.keyring, "work", s.p, s.token); err != nil {
		t.Fatal(err)
	}
	creds := OAuth{Mechanism: mech, Tokens: oauth.NewTokens(s.p, auth.Client(), "work", s.keyring, auth.HTTP(), time.Now)}
	s.fixture = newFixture(t, srv, testAccount(), creds, fastBackoff)
	return s
}

func (s *signedIn) waitSignIn(t *testing.T) error {
	t.Helper()
	evs := s.events.waitFor(t, "the account to need a sign-in", func(ev event) bool { return ev.kind == "status" && ev.status.State == StateSignIn })
	return evs[len(evs)-1].status.Err
}

func TestASignInAccountLogsInWithItsToken(t *testing.T) {
	for _, mech := range []oauth.Mechanism{oauth.XOAuth2, oauth.OAuthBearer} {
		t.Run(string(mech), func(t *testing.T) {
			s := newSignedIn(t, mech, time.Hour)
			s.start(t)
			s.events.online(t)
			if _, refreshes := s.auth.Counts(); refreshes != 0 {
				t.Fatalf("%d refreshes of a fresh token", refreshes)
			}
		})
	}
}

func TestATokenAboutToExpireIsRefreshedBeforeTheLogin(t *testing.T) {
	s := newSignedIn(t, oauth.XOAuth2, oauth.Margin/2)
	s.start(t)
	s.events.online(t)
	if _, refreshes := s.auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refreshes of a token about to expire, want 1", refreshes)
	}
	if tok, _ := s.keyring.Token(t, "work", s.p); tok.Access == s.token.Access || tok.Refresh != s.token.Refresh {
		t.Fatalf("the stored token %+v after the refresh, had %+v", tok, s.token)
	}
}

func TestATokenTheServerRefusesIsRefreshedOnce(t *testing.T) {
	s := newSignedIn(t, oauth.OAuthBearer, time.Hour)
	s.auth.Expire(s.token.Access)
	s.start(t)
	s.events.online(t)
	if _, refreshes := s.auth.Counts(); refreshes != 1 || s.srv.DialCount() != 1 {
		t.Fatalf("%d refreshes over %d dials, want one refresh on the one connection", refreshes, s.srv.DialCount())
	}
}

func TestARevokedTokenNeedsASignInAndNeverLoops(t *testing.T) {
	s := newSignedIn(t, oauth.XOAuth2, time.Hour)
	s.auth.Expire(s.token.Access)
	s.auth.Revoke(s.token.Refresh)
	s.start(t)
	err := s.waitSignIn(t)
	if !errors.Is(err, oauth.ErrSignIn) || !strings.Contains(err.Error(), "account work") {
		t.Fatalf("a revoked token: %v", err)
	}
	if got := s.engine.Status(); got.State != StateSignIn || got.State.String() != "sign-in" {
		t.Fatalf("status %+v", got)
	}
	if _, refreshes := s.auth.Counts(); refreshes != 1 || s.srv.DialCount() != 1 {
		t.Fatalf("%d refreshes over %d dials, want one of each", refreshes, s.srv.DialCount())
	}
	if _, ok := s.keyring.Token(t, "work", s.p); ok {
		t.Fatal("the revoked token is still stored")
	}

	s.engine.Kick()
	s.waitSignIn(t)
	if _, refreshes := s.auth.Counts(); refreshes != 1 || s.srv.DialCount() != 2 {
		t.Fatalf("a sync without a token: %d refreshes over %d dials, want no refresh on the one new connection", refreshes, s.srv.DialCount())
	}

	if err := oauth.Save(context.Background(), s.keyring, "work", s.p, s.auth.Issue(time.Now())); err != nil {
		t.Fatal(err)
	}
	s.engine.Kick()
	s.events.online(t)
}

func TestTheSASLInitialResponsesAreTheMechanismsOwn(t *testing.T) {
	for _, c := range []struct {
		mech oauth.Mechanism
		user string
		want string
	}{
		{oauth.XOAuth2, "ada@gmail.example", "user=ada@gmail.example\x01auth=Bearer tok\x01\x01"},
		{oauth.OAuthBearer, "a=b,c@example", "n,a=a=3Db=2Cc@example,\x01auth=Bearer tok\x01\x01"},
	} {
		sc, err := saslClient(c.mech, c.user, "tok")
		if err != nil {
			t.Fatal(err)
		}
		mech, ir, err := sc.Start()
		if err != nil || mech != string(c.mech) || string(ir) != c.want {
			t.Errorf("%s: %s %q %v, want %q", c.mech, mech, ir, err, c.want)
		}
	}
	if _, err := saslClient(oauth.XOAuth2, "ada", "to\x01ken"); err == nil {
		t.Error("a token with a separator was sent")
	}
	if _, err := saslClient(oauth.Mechanism("PLAIN"), "ada", "tok"); err == nil {
		t.Error("an unknown mechanism made a client")
	}
}
