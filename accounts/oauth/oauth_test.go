package oauth_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/oauth/oauthtest"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/waittest"
)

var now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

const mail = accountsapi.ServiceMail

func clock() time.Time { return now }

func effects(k *credentialtest.Keyring, hc *http.Client) oauth.Effects {
	return oauth.Effects{Keyring: k, HTTP: hc, Now: clock, Random: rand.Reader}
}

func gmail(p provider.Provider, c provider.Client) oauth.Grant {
	return oauth.Grant{Provider: p, Client: c, Account: "gmail"}
}

func stored(t *testing.T, k *credentialtest.Keyring, p provider.Provider) (oauth.Token, bool) {
	t.Helper()
	tok, err := oauth.Load(t.Context(), k, gmail(p, provider.Client{}))
	if errors.Is(err, accountsapi.ErrSignIn) {
		return tok, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return tok, true
}

type signIn struct {
	auth *oauthtest.Server
	p    provider.Provider
	k    *credentialtest.Keyring
	url  *url.URL
	done <-chan error
}

func startSignIn(t *testing.T) *signIn {
	t.Helper()
	auth := oauthtest.Start(t)
	return startSignInWith(t, auth, auth.Provider(provider.XOAuth2), mail)
}

func startSignInWith(t *testing.T, auth *oauthtest.Server, p provider.Provider, services ...accountsapi.Service) *signIn {
	t.Helper()
	s := &signIn{auth: auth, p: p, k: credentialtest.New()}
	ctx, cancel := context.WithTimeout(context.Background(), oauth.SignInTimeout)
	t.Cleanup(cancel)
	raw, done, err := oauth.NewTokens(gmail(s.p, auth.Client()), effects(s.k, auth.HTTP())).SignIn(ctx, services, "ada@gmail.example")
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
	tok, ok := stored(t, s.k, s.p)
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
	if !errors.Is(err, accountsapi.ErrSignIn) || !strings.Contains(err.Error(), "exchange the code") || !strings.Contains(err.Error(), "account gmail") {
		t.Fatalf("an exchange with a verifier that does not match: %v", err)
	}
	if _, ok := stored(t, s.k, s.p); ok {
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
	if _, ok := stored(t, s.k, s.p); ok {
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
	if _, _, err := oauth.NewTokens(gmail(auth.Provider(provider.XOAuth2), provider.Client{}), effects(credentialtest.New(), auth.HTTP())).SignIn(t.Context(), []accountsapi.Service{mail}, ""); !errors.Is(err, accountsapi.ErrNoClient) || !strings.Contains(err.Error(), "https://test.example/guide") {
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
	fx := effects(credentialtest.New(), auth.HTTP())
	fx.Random = drawn(0)
	raw, _, err := oauth.NewTokens(gmail(auth.Provider(provider.XOAuth2), auth.Client()), fx).SignIn(t.Context(), []accountsapi.Service{mail}, "")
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
	if _, _, err := oauth.NewTokens(gmail(auth.Provider(provider.XOAuth2), auth.Client()), fx).SignIn(t.Context(), []accountsapi.Service{mail}, ""); err == nil || !strings.Contains(err.Error(), "no entropy") {
		t.Fatalf("a sign-in without randomness: %v", err)
	}
}

func tokens(t *testing.T, lifetime time.Duration) (*oauthtest.Server, provider.Provider, *credentialtest.Keyring, *oauth.Tokens, oauth.Token) {
	t.Helper()
	auth := oauthtest.Start(t)
	p, k := auth.Provider(provider.XOAuth2), credentialtest.New()
	auth.SetLifetime(lifetime)
	issued := auth.Issue(now)
	auth.SetLifetime(time.Hour)
	if err := oauth.Save(t.Context(), k, gmail(p, auth.Client()), issued); err != nil {
		t.Fatal(err)
	}
	return auth, p, k, oauth.NewTokens(gmail(p, auth.Client()), effects(k, auth.HTTP())), issued
}

func TestAnAccessTokenIsRefreshedBeforeItExpires(t *testing.T) {
	auth, p, k, src, issued := tokens(t, oauth.Margin-time.Second)
	got, err := src.Access(t.Context(), mail)
	if err != nil {
		t.Fatal(err)
	}
	if _, refreshes := auth.Counts(); refreshes != 1 || got.Access == issued.Access || !auth.Valid(got.Access) {
		t.Fatalf("access %+v after %d refreshes, had %q", got, refreshes, issued.Access)
	}
	tok, _ := stored(t, k, p)
	if tok.Access != got.Access || tok.Refresh != issued.Refresh || !tok.Expiry.Equal(now.Add(time.Hour)) {
		t.Fatalf("the stored token after a refresh %+v, want the new access and the kept refresh token", tok)
	}
}

func TestAnAccessTokenWellWithinItsLifetimeIsUsedAsItIs(t *testing.T) {
	auth, _, _, src, issued := tokens(t, oauth.Margin+time.Minute)
	got, err := src.Access(t.Context(), mail)
	if _, refreshes := auth.Counts(); err != nil || got.Access != issued.Access || refreshes != 0 {
		t.Fatalf("access %+v (%v) after %d refreshes, want the stored one", got, err, refreshes)
	}
}

func TestARevokedRefreshTokenNeedsSignInOnceAndNeverAgainAsksTheProvider(t *testing.T) {
	auth, p, k, src, issued := tokens(t, time.Minute)
	auth.Revoke(issued.Refresh)
	for range 3 {
		if _, err := src.Access(t.Context(), mail); !errors.Is(err, accountsapi.ErrSignIn) || !strings.Contains(err.Error(), "account gmail") {
			t.Fatalf("a revoked refresh token: %v", err)
		}
	}
	if _, refreshes := auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refresh requests for a revoked token, want 1", refreshes)
	}
	if _, ok := stored(t, k, p); ok {
		t.Fatal("the revoked token is still stored")
	}
	if _, err := src.Refresh(t.Context(), mail, ""); !errors.Is(err, accountsapi.ErrSignIn) {
		t.Fatalf("a forced refresh without a token: %v", err)
	}
}

func TestAFailingTokenEndpointIsNotASignIn(t *testing.T) {
	_, p, _, _, _ := tokens(t, time.Minute)
	k := credentialtest.New()
	if err := oauth.Save(t.Context(), k, gmail(p, provider.Client{ID: oauthtest.ClientID}), oauth.Token{Access: "a", Refresh: "r", Expiry: now}); err != nil {
		t.Fatal(err)
	}
	p.OAuth.TokenURL = "http://127.0.0.1:1/token"
	src := oauth.NewTokens(gmail(p, provider.Client{ID: oauthtest.ClientID}), effects(k, &http.Client{Timeout: time.Second}))
	if _, err := src.Access(t.Context(), mail); err == nil || errors.Is(err, accountsapi.ErrSignIn) {
		t.Fatalf("an unreachable token endpoint: %v, want an error that is not a sign-in", err)
	}
	if _, ok := stored(t, k, p); !ok {
		t.Fatal("an unreachable token endpoint forgot the token")
	}
}

func TestNoStoredTokenNeedsSignIn(t *testing.T) {
	auth := oauthtest.Start(t)
	src := oauth.NewTokens(gmail(auth.Provider(provider.XOAuth2), auth.Client()), effects(credentialtest.New(), auth.HTTP()))
	if _, err := src.Access(t.Context(), mail); !errors.Is(err, accountsapi.ErrSignIn) {
		t.Fatalf("no token: %v", err)
	}
}

func (s *signIn) finish(t *testing.T) error {
	t.Helper()
	oauthtest.Visit(t, s.auth.Authorize(t, s.url.String()))
	return waittest.For(t, s.done, "the sign-in")
}

func (s *signIn) tokens() *oauth.Tokens {
	return oauth.NewTokens(gmail(s.p, s.auth.Client()), effects(s.k, s.auth.HTTP()))
}

func TestASignInAsksForWhatEveryServiceInUseNeedsAndNoMore(t *testing.T) {
	auth := oauthtest.Start(t)
	s := startSignInWith(t, auth, auth.Provider(provider.XOAuth2), accountsapi.ServiceTodos, mail)
	if got, want := s.url.Query().Get("scope"), oauthtest.Scope(mail)+" "+oauthtest.Scope(accountsapi.ServiceTodos); got != want {
		t.Fatalf("asked for %q, want %q", got, want)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
	src := s.tokens()
	for _, service := range []accountsapi.Service{mail, accountsapi.ServiceTodos} {
		if got, err := src.Access(t.Context(), service); err != nil || !auth.GoodFor(got.Access, service) {
			t.Errorf("%s: token %+v, %v", service, got, err)
		}
	}
	if _, err := src.Access(t.Context(), accountsapi.ServiceCalendar); !errors.Is(err, accountsapi.ErrNotAllowed) {
		t.Errorf("a service that was not signed in for: %v", err)
	}
	if exchanges, refreshes := auth.Counts(); exchanges != 1 || refreshes != 0 {
		t.Errorf("%d exchanges and %d refreshes for one token that is good for all", exchanges, refreshes)
	}
}

func TestAScopeTheUserLeavesOutRefusesThatServiceAlone(t *testing.T) {
	for name, of := range map[string]func(*oauthtest.Server) provider.Provider{
		"one token":           func(s *oauthtest.Server) provider.Provider { return s.Provider(provider.XOAuth2) },
		"a token an audience": func(s *oauthtest.Server) provider.Provider { return s.Split(provider.XOAuth2) },
	} {
		t.Run(name, func(t *testing.T) {
			auth := oauthtest.Start(t)
			p := of(auth)
			auth.Deny(p.OAuth.Grants[accountsapi.ServiceCalendar].Scopes...)
			s := startSignInWith(t, auth, p, mail, accountsapi.ServiceCalendar)
			if err := s.finish(t); err != nil {
				t.Fatal(err)
			}
			src := s.tokens()
			if got, err := src.Access(t.Context(), mail); err != nil || !auth.GoodFor(got.Access, mail) {
				t.Errorf("mail: %+v, %v", got, err)
			}
			_, err := src.Access(t.Context(), accountsapi.ServiceCalendar)
			if !errors.Is(err, accountsapi.ErrNotAllowed) || errors.Is(err, accountsapi.ErrSignIn) || !strings.Contains(err.Error(), "calendar") {
				t.Errorf("the service that was left out: %v", err)
			}
		})
	}
}

func TestASignInThatAllowsNothingKeepsTheOneThereWas(t *testing.T) {
	auth, p, k, _, issued := tokens(t, time.Hour)
	auth.Deny(oauthtest.Scope(mail))
	s := &signIn{auth: auth, p: p, k: k}
	raw, done, err := s.tokens().SignIn(t.Context(), []accountsapi.Service{mail}, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.url, err = url.Parse(raw); err != nil {
		t.Fatal(err)
	}
	s.done = done
	if err := s.finish(t); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("a sign-in that allows nothing: %v", err)
	}
	if tok, ok := stored(t, k, p); !ok || tok.Access != issued.Access {
		t.Fatalf("the stored token %+v, %t", tok, ok)
	}
}

func TestEachAudienceHasItsOwnTokenOfOneSignIn(t *testing.T) {
	auth := oauthtest.Start(t)
	s := startSignInWith(t, auth, auth.Split(provider.XOAuth2), accountsapi.Services()...)
	if got := s.url.Query().Get("scope"); !strings.HasSuffix(got, " offline_access") || strings.Count(got, urischeme.HTTPS) != 4 {
		t.Fatalf("asked for %q", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
	auth.Expire("nothing")
	src := s.tokens()
	seen := map[string]bool{}
	for _, service := range accountsapi.Services() {
		got, err := src.Access(t.Context(), service)
		if err != nil || !auth.GoodFor(got.Access, service) {
			t.Fatalf("%s: %+v, %v", service, got, err)
		}
		seen[got.Access] = true
	}
	if len(seen) != 2 {
		t.Fatalf("%d access tokens for two audiences", len(seen))
	}
	before, err := src.Access(t.Context(), mail)
	if err != nil {
		t.Fatal(err)
	}
	calendar, err := src.Access(t.Context(), accountsapi.ServiceCalendar)
	if err != nil {
		t.Fatal(err)
	}
	next, err := src.Refresh(t.Context(), accountsapi.ServiceCalendar, calendar.Access)
	if err != nil || next.Access == calendar.Access || !auth.GoodFor(next.Access, accountsapi.ServiceCalendar) {
		t.Fatalf("a refused calendar token was refreshed to %+v, %v", next, err)
	}
	if after, err := src.Access(t.Context(), mail); err != nil || after != before {
		t.Fatalf("refreshing the calendar's token changed mail's from %+v to %+v, %v", before, after, err)
	}
}

func TestATokenOfMailsIsGoodForMailAlone(t *testing.T) {
	auth, _, _, src, issued := tokens(t, time.Hour)
	if got, err := src.Access(t.Context(), mail); err != nil || got.Access != issued.Access || got.Expiry != issued.Expiry.Unix() {
		t.Fatalf("mail's own token: %+v, %v", got, err)
	}
	if _, err := src.Access(t.Context(), accountsapi.ServiceCalendar); !errors.Is(err, accountsapi.ErrNotAllowed) {
		t.Fatalf("a token without scopes for the calendar: %v", err)
	}
	if _, refreshes := auth.Counts(); refreshes != 0 {
		t.Fatalf("%d refreshes", refreshes)
	}
}

func TestCallersWhoseTokenIsRefusedTogetherRefreshItOnce(t *testing.T) {
	auth, _, _, src, issued := tokens(t, time.Hour)
	auth.Expire(issued.Access)
	const callers = 8
	got := make(chan accountsapi.Token, callers)
	for range callers {
		go func() {
			tok, err := src.Refresh(context.Background(), mail, issued.Access)
			if err != nil {
				t.Error(err)
			}
			got <- tok
		}()
	}
	first := waittest.For(t, got, "a token")
	for range callers - 1 {
		if tok := waittest.For(t, got, "a token"); tok != first || !auth.Valid(tok.Access) {
			t.Errorf("token %+v beside %+v", tok, first)
		}
	}
	if _, refreshes := auth.Counts(); refreshes != 1 {
		t.Fatalf("%d refreshes for one refused token", refreshes)
	}
}

func TestADamagedTokenNeedsSignIn(t *testing.T) {
	auth, p, k, src, _ := tokens(t, time.Hour)
	for _, value := range []string{"", "{}", "not json"} {
		if err := k.Store(t.Context(), "", oauth.Attributes("gmail", p.Name), []byte(value)); err != nil {
			t.Fatal(err)
		}
		if _, err := src.Access(t.Context(), mail); !errors.Is(err, accountsapi.ErrSignIn) || errors.Is(err, oauth.ErrEnded) {
			t.Errorf("%q: %v", value, err)
		}
	}
	if _, refreshes := auth.Counts(); refreshes != 0 {
		t.Fatalf("%d refreshes", refreshes)
	}
}

func TestOnlyAnEndedSignInIsOne(t *testing.T) {
	auth, _, k, src, issued := tokens(t, time.Minute)
	auth.Revoke(issued.Refresh)
	if _, err := src.Access(t.Context(), mail); !errors.Is(err, oauth.ErrEnded) {
		t.Fatalf("a revoked sign-in: %v", err)
	}
	if _, err := src.Access(t.Context(), mail); !errors.Is(err, accountsapi.ErrSignIn) || errors.Is(err, oauth.ErrEnded) {
		t.Fatalf("no sign-in: %v", err)
	}
	if k.Len() != 0 {
		t.Fatal("the ended sign-in is still stored")
	}
}

func TestForgetDeletesTheSignIn(t *testing.T) {
	_, _, k, src, _ := tokens(t, time.Hour)
	if err := src.Forget(t.Context()); err != nil || k.Len() != 0 {
		t.Fatalf("%v, %d items left", err, k.Len())
	}
	k.Fail(errors.New("bus down"))
	if err := src.Forget(t.Context()); err == nil || !strings.Contains(err.Error(), "bus down") {
		t.Fatalf("a keyring that fails: %v", err)
	}
	if _, err := src.Access(t.Context(), mail); err == nil || errors.Is(err, accountsapi.ErrSignIn) {
		t.Fatalf("a keyring that fails is not a sign-in that is missing: %v", err)
	}
}
