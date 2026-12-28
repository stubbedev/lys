package imapsync

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/mail/bearer/bearertest"
	"github.com/stubbedev/lys/mail/imapsync/imaptest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailtest"
)

type signedIn struct {
	*fixture
	bearertest.Account
}

func newSignedIn(t *testing.T, mech provider.Mechanism, lifetime time.Duration) *signedIn {
	t.Helper()
	s := &signedIn{Account: bearertest.SignedIn(t, "work", mech, lifetime)}
	srv := imaptest.Start(t)
	srv.AcceptTokens(func(user, token string) bool { return user == mailtest.User && s.Auth.Valid(token) })
	s.fixture = newFixture(t, srv, testAccount(), OAuth(s.SASL), fastBackoff)
	return s
}

func (s *signedIn) waitSignIn(t *testing.T) error {
	t.Helper()
	evs := s.events.waitFor(t, "the account to need a sign-in", func(ev event) bool { return ev.kind == "status" && ev.status.State == mailapi.StateSignIn })
	return evs[len(evs)-1].status.Err
}

func TestASignInAccountLogsInWithItsToken(t *testing.T) {
	for _, mech := range []provider.Mechanism{provider.XOAuth2, provider.OAuthBearer} {
		t.Run(string(mech), func(t *testing.T) {
			s := newSignedIn(t, mech, time.Hour)
			s.start(t)
			s.events.online(t)
			if _, refreshes := s.Auth.Counts(); refreshes != 0 {
				t.Fatalf("%d refreshes of a fresh token", refreshes)
			}
		})
	}
}

func TestATokenAboutToExpireIsRefreshedBeforeTheLogin(t *testing.T) {
	s := newSignedIn(t, provider.XOAuth2, oauth.Margin/2)
	s.start(t)
	s.events.online(t)
	if _, refreshes := s.Auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refreshes of a token about to expire, want 1", refreshes)
	}
	if tok, err := oauth.Load(t.Context(), s.Keyring, s.Grant); err != nil || tok.Access == s.Issued.Access || tok.Refresh != s.Issued.Refresh {
		t.Fatalf("the stored token %+v after the refresh, had %+v", tok, s.Issued)
	}
}

func TestATokenTheServerRefusesIsRefreshedOnce(t *testing.T) {
	s := newSignedIn(t, provider.OAuthBearer, time.Hour)
	s.Auth.Expire(s.Issued.Access)
	s.start(t)
	s.events.online(t)
	if _, refreshes := s.Auth.Counts(); refreshes != 1 || s.srv.DialCount() != 1 {
		t.Fatalf("%d refreshes over %d dials, want one refresh on the one connection", refreshes, s.srv.DialCount())
	}
}

func TestARevokedTokenNeedsASignInAndNeverLoops(t *testing.T) {
	s := newSignedIn(t, provider.XOAuth2, time.Hour)
	s.Auth.Expire(s.Issued.Access)
	s.Auth.Revoke(s.Issued.Refresh)
	s.start(t)
	err := s.waitSignIn(t)
	if !errors.Is(err, accountsapi.ErrSignIn) || !strings.Contains(err.Error(), "account work") {
		t.Fatalf("a revoked token: %v", err)
	}
	if got := s.engine.Status(); got.State != mailapi.StateSignIn {
		t.Fatalf("status %+v", got)
	}
	if _, refreshes := s.Auth.Counts(); refreshes != 1 || s.srv.DialCount() != 1 {
		t.Fatalf("%d refreshes over %d dials, want one of each", refreshes, s.srv.DialCount())
	}
	if _, err := oauth.Load(t.Context(), s.Keyring, s.Grant); !errors.Is(err, accountsapi.ErrSignIn) {
		t.Fatal("the revoked token is still stored")
	}

	s.engine.Kick()
	s.waitSignIn(t)
	if _, refreshes := s.Auth.Counts(); refreshes != 1 || s.srv.DialCount() != 2 {
		t.Fatalf("a sync without a token: %d refreshes over %d dials, want no refresh on the one new connection", refreshes, s.srv.DialCount())
	}

	s.SignIn(t)
	s.engine.Kick()
	s.events.online(t)
}
