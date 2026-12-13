package oauth_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/oauth/oauthtest"
	"github.com/stubbedev/lys/mail/transport"
)

var now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func clock() time.Time { return now }

func effects(k oauth.Keyring, hc *http.Client) oauth.Effects {
	return oauth.Effects{Keyring: k, HTTP: hc, Now: clock, Random: rand.Reader}
}

func gmail(p oauth.Provider, c oauth.Client) oauth.Grant {
	return oauth.Grant{Provider: p, Client: c, Account: "gmail"}
}

type signIn struct {
	auth *oauthtest.Server
	p    oauth.Provider
	k    *oauthtest.Keyring
	url  *url.URL
	done <-chan error
}

func startSignIn(t *testing.T) *signIn {
	t.Helper()
	auth := oauthtest.Start(t)
	s := &signIn{auth: auth, p: auth.Provider(oauth.XOAuth2), k: oauthtest.NewKeyring()}
	ctx, cancel := context.WithTimeout(context.Background(), oauth.SignInTimeout)
	t.Cleanup(cancel)
	raw, done, err := oauth.SignIn(ctx, gmail(s.p, auth.Client()), "ada@gmail.example", effects(s.k, auth.HTTP()))
	if err != nil {
		t.Fatal(err)
	}
	if s.url, err = url.Parse(raw); err != nil {
		t.Fatal(err)
	}
	s.done = done
	return s
}

func TestSignInExchangesTheCodeWithItsVerifierAndStoresTheTokens(t *testing.T) {
	s := startSignIn(t)
	q := s.url.Query()
	if q.Get("code_challenge_method") != "S256" || len(q.Get("code_challenge")) != 43 || q.Get("state") == "" || q.Get("login_hint") != "ada@gmail.example" || !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
		t.Fatalf("the authorization URL %s", s.url)
	}
	back := s.auth.Authorize(t, s.url.String())
	if got := oauthtest.Visit(t, back); got != http.StatusOK {
		t.Fatalf("the redirect answered HTTP %d", got)
	}
	if err := waittest.For(t, s.done, "the sign-in"); err != nil {
		t.Fatal(err)
	}
	tok, ok := s.k.Token(t, "gmail", s.p)
	if !ok || !s.auth.Valid(tok.Access) || tok.Refresh == "" || !tok.Expiry.Equal(now.Add(time.Hour)) {
		t.Fatalf("the stored token %+v (%v)", tok, ok)
	}
	if exchanges, _ := s.auth.Counts(); exchanges != 1 {
		t.Fatalf("%d code exchanges, want 1", exchanges)
	}
}

func TestASwappedChallengeFailsTheExchangeAndStoresNothing(t *testing.T) {
	s := startSignIn(t)
	q := s.url.Query()
	q.Set("code_challenge", strings.Repeat("A", 43))
	s.url.RawQuery = q.Encode()
	oauthtest.Visit(t, s.auth.Authorize(t, s.url.String()))
	err := waittest.For(t, s.done, "the sign-in")
	if !errors.Is(err, oauth.ErrSignIn) || !strings.Contains(err.Error(), "exchange the code") || !strings.Contains(err.Error(), "account gmail") {
		t.Fatalf("an exchange with a verifier that does not match: %v", err)
	}
	if _, ok := s.k.Token(t, "gmail", s.p); ok {
		t.Fatal("a refused exchange stored a token")
	}
}

func TestAWrongStateIsRefusedAndTheSignInWaitsForItsOwn(t *testing.T) {
	s := startSignIn(t)
	back := s.auth.Authorize(t, s.url.String())
	forged := *back
	q := forged.Query()
	q.Set("state", "forged")
	forged.RawQuery = q.Encode()
	if got := oauthtest.Visit(t, &forged); got != http.StatusBadRequest {
		t.Fatalf("a wrong state answered HTTP %d", got)
	}
	q.Del("state")
	forged.RawQuery = q.Encode()
	if got := oauthtest.Visit(t, &forged); got != http.StatusBadRequest {
		t.Fatalf("no state answered HTTP %d", got)
	}
	if exchanges, _ := s.auth.Counts(); exchanges != 0 {
		t.Fatalf("a wrong state exchanged the code %d times", exchanges)
	}
	if _, ok := s.k.Token(t, "gmail", s.p); ok {
		t.Fatal("a wrong state stored a token")
	}
	if got := oauthtest.Visit(t, back); got != http.StatusOK {
		t.Fatalf("the right redirect after a wrong one answered HTTP %d", got)
	}
	if err := waittest.For(t, s.done, "the sign-in"); err != nil {
		t.Fatal(err)
	}
}

func TestARefusedConsentFailsTheSignIn(t *testing.T) {
	s := startSignIn(t)
	back := s.auth.Authorize(t, s.url.String())
	q := back.Query()
	q.Del("code")
	q.Set("error", "access_denied")
	back.RawQuery = q.Encode()
	if got := oauthtest.Visit(t, back); got != http.StatusBadRequest {
		t.Fatalf("a refused consent answered HTTP %d", got)
	}
	if err := waittest.For(t, s.done, "the sign-in"); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("a refused consent: %v", err)
	}
}

func TestSignInWithoutAClientIDIsRefused(t *testing.T) {
	auth := oauthtest.Start(t)
	if _, _, err := oauth.SignIn(context.Background(), gmail(auth.Provider(oauth.XOAuth2), oauth.Client{}), "", effects(oauthtest.NewKeyring(), auth.HTTP())); err == nil || !strings.Contains(err.Error(), "no client id") {
		t.Fatalf("a sign-in without a client id: %v", err)
	}
}

type drawn byte

func (d drawn) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(d)
	}
	return len(p), nil
}

func TestTheStateAndVerifierAreDrawnFromTheRandomnessGivenAndAFailedDrawStartsNothing(t *testing.T) {
	auth := oauthtest.Start(t)
	fx := effects(oauthtest.NewKeyring(), auth.HTTP())
	fx.Random = drawn(0)
	raw, _, err := oauth.SignIn(t.Context(), gmail(auth.Provider(oauth.XOAuth2), auth.Client()), "", fx)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if q := u.Query(); q.Get("state") != strings.Repeat("A", 26) || q.Get("code_challenge") != "PhriERLsj60F42duGUDaUtVncRYhQqrE1zdD599wtoY" {
		t.Fatalf("drawing zeros gave state %q and challenge %q", q.Get("state"), q.Get("code_challenge"))
	}
	fx.Random = iotest.ErrReader(errors.New("no entropy"))
	if _, _, err := oauth.SignIn(t.Context(), gmail(auth.Provider(oauth.XOAuth2), auth.Client()), "", fx); err == nil || !strings.Contains(err.Error(), "no entropy") {
		t.Fatalf("a sign-in without randomness: %v", err)
	}
}

func tokens(t *testing.T, lifetime time.Duration) (*oauthtest.Server, oauth.Provider, *oauthtest.Keyring, *oauth.Tokens, oauth.Token) {
	t.Helper()
	auth := oauthtest.Start(t)
	p, k := auth.Provider(oauth.XOAuth2), oauthtest.NewKeyring()
	auth.SetLifetime(lifetime)
	stored := auth.Issue(now)
	auth.SetLifetime(time.Hour)
	if err := oauth.Save(context.Background(), k, gmail(p, auth.Client()), stored); err != nil {
		t.Fatal(err)
	}
	return auth, p, k, oauth.NewTokens(gmail(p, auth.Client()), effects(k, auth.HTTP())), stored
}

func TestAnAccessTokenIsRefreshedBeforeItExpires(t *testing.T) {
	auth, p, k, src, stored := tokens(t, oauth.Margin-time.Second)
	got, err := src.Access(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, refreshes := auth.Counts(); refreshes != 1 || got == stored.Access || !auth.Valid(got) {
		t.Fatalf("access %q after %d refreshes, had %q", got, refreshes, stored.Access)
	}
	tok, _ := k.Token(t, "gmail", p)
	if tok.Access != got || tok.Refresh != stored.Refresh || !tok.Expiry.Equal(now.Add(time.Hour)) {
		t.Fatalf("the stored token after a refresh %+v, want the new access and the kept refresh token", tok)
	}
}

func TestAnAccessTokenWellWithinItsLifetimeIsUsedAsItIs(t *testing.T) {
	auth, _, _, src, stored := tokens(t, oauth.Margin+time.Minute)
	got, err := src.Access(context.Background())
	if _, refreshes := auth.Counts(); err != nil || got != stored.Access || refreshes != 0 {
		t.Fatalf("access %q (%v) after %d refreshes, want the stored one", got, err, refreshes)
	}
}

func TestARevokedRefreshTokenNeedsSignInOnceAndNeverAgainAsksTheProvider(t *testing.T) {
	auth, p, k, src, stored := tokens(t, time.Minute)
	auth.Revoke(stored.Refresh)
	for range 3 {
		if _, err := src.Access(context.Background()); !errors.Is(err, oauth.ErrSignIn) || !strings.Contains(err.Error(), "account gmail") {
			t.Fatalf("a revoked refresh token: %v", err)
		}
	}
	if _, refreshes := auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refresh requests for a revoked token, want 1", refreshes)
	}
	if _, ok := k.Token(t, "gmail", p); ok {
		t.Fatal("the revoked token is still stored")
	}
	if _, err := src.Refresh(context.Background()); !errors.Is(err, oauth.ErrSignIn) {
		t.Fatalf("a forced refresh without a token: %v", err)
	}
}

func TestAFailingTokenEndpointIsNotASignIn(t *testing.T) {
	_, p, _, _, _ := tokens(t, time.Minute)
	k := oauthtest.NewKeyring()
	if err := oauth.Save(context.Background(), k, gmail(p, oauth.Client{ID: oauthtest.ClientID}), oauth.Token{Access: "a", Refresh: "r", Expiry: now}); err != nil {
		t.Fatal(err)
	}
	p.TokenURL = "http://127.0.0.1:1/token"
	src := oauth.NewTokens(gmail(p, oauth.Client{ID: oauthtest.ClientID}), effects(k, &http.Client{Timeout: time.Second}))
	if _, err := src.Access(context.Background()); err == nil || errors.Is(err, oauth.ErrSignIn) {
		t.Fatalf("an unreachable token endpoint: %v, want an error that is not a sign-in", err)
	}
	if _, ok := k.Token(t, "gmail", p); !ok {
		t.Fatal("an unreachable token endpoint forgot the token")
	}
}

func TestNoStoredTokenNeedsSignIn(t *testing.T) {
	auth := oauthtest.Start(t)
	src := oauth.NewTokens(gmail(auth.Provider(oauth.XOAuth2), auth.Client()), effects(oauthtest.NewKeyring(), auth.HTTP()))
	if _, err := src.Access(context.Background()); !errors.Is(err, oauth.ErrSignIn) {
		t.Fatalf("no token: %v", err)
	}
}

func TestTheProviderTableIsComplete(t *testing.T) {
	names := map[string]bool{}
	for _, p := range oauth.All() {
		for _, u := range []string{p.AuthURL, p.TokenURL} {
			if parsed, err := url.Parse(u); err != nil || parsed.Scheme != "https" || parsed.Host == "" {
				t.Errorf("%s: endpoint %q is not https", p.Name, u)
			}
		}
		if p.Name == "" || p.Title == "" || len(p.Scopes) == 0 || p.RedirectHost == "" || names[p.Name] {
			t.Errorf("provider %+v", p)
		}
		if p.Mechanism != oauth.XOAuth2 && p.Mechanism != oauth.OAuthBearer {
			t.Errorf("%s: mechanism %q", p.Name, p.Mechanism)
		}
		for _, s := range []oauth.Server{p.IMAP, p.SMTP} {
			if s.Host == "" || s.Port == 0 || !slices.Contains(transport.Securities(), s.Security) {
				t.Errorf("%s: server %+v", p.Name, s)
			}
		}
		names[p.Name] = true
		if got, ok := oauth.Lookup(p.Name); !ok || got.Name != p.Name {
			t.Errorf("Lookup(%q) = %+v %v", p.Name, got, ok)
		}
	}
	if !names["google"] || !names["microsoft"] {
		t.Errorf("providers %v, want google and microsoft", names)
	}
	if _, ok := oauth.Lookup("yahoo"); ok {
		t.Error("an unknown provider was found")
	}
}
