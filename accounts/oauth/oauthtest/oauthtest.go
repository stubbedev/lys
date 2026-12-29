// Package oauthtest is an authorization server on the loopback device, and the
// user in front of its page.
package oauthtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	ClientID = "lys-test.apps.example"
	// ProviderName is what the providers of a Server are called.
	ProviderName = "test"
)

type grant struct {
	allowed   []string
	challenge string
	redirect  string
}

// Server is the authorization server.
type Server struct {
	srv       *httptest.Server
	mu        sync.Mutex
	codes     map[string]grant
	refresh   map[string][]string
	access    map[string][]string
	denied    []string
	lifetime  time.Duration
	issued    int
	exchanges int
	refreshes int
}

// Start runs a Server for as long as the test.
func Start(t testing.TB) *Server {
	t.Helper()
	s := &Server{codes: map[string]grant{}, refresh: map[string][]string{}, access: map[string][]string{}, lifetime: time.Hour}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authorize", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

// Scope is what the providers of a Server ask for to use an account for
// service.
func Scope(service accountsapi.Service) string { return string(service) + ".all" }

func (s *Server) provider(mech provider.Mechanism, audience func(accountsapi.Service) string) provider.Provider {
	grants := map[accountsapi.Service]provider.Grant{}
	for _, service := range accountsapi.Services() {
		a := audience(service)
		grants[service] = provider.Grant{Audience: a, Scopes: []string{a + Scope(service)}}
	}
	return provider.Provider{Name: ProviderName, Title: "Test", Guide: "https://test.example/guide", OAuth: &provider.OAuth{
		AuthURL: s.srv.URL + "/authorize", TokenURL: s.srv.URL + "/token",
		Params: [][2]string{{"access_type", "offline"}}, RedirectHost: "127.0.0.1", Mechanism: mech, Grants: grants,
	}}
}

// Provider is one whose tokens are good for all that was allowed.
func (s *Server) Provider(mech provider.Mechanism) provider.Provider {
	return s.provider(mech, func(accountsapi.Service) string { return "" })
}

// Split is a provider whose tokens are good for mail or for the rest.
func (s *Server) Split(mech provider.Mechanism) provider.Provider {
	p := s.provider(mech, func(service accountsapi.Service) string {
		if service == accountsapi.ServiceMail {
			return "https://mail.example/"
		}
		return "https://rest.example/"
	})
	p.OAuth.Always = []string{"offline_access"}
	return p
}

// Deny has the user leave out scopes from what is asked of them.
func (s *Server) Deny(scopes ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.denied = scopes
}

func (s *Server) Client() provider.Client { return provider.Client{ID: ClientID} }

func (s *Server) HTTP() *http.Client { return s.srv.Client() }

func (s *Server) SetLifetime(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lifetime = d
}

func (s *Server) accessLocked(allowed []string) string {
	s.issued++
	access := fmt.Sprintf("access-%d", s.issued)
	s.access[access] = allowed
	return access
}

func (s *Server) issueLocked(allowed, good []string) (access, refresh string) {
	access, refresh = s.accessLocked(good), fmt.Sprintf("refresh-%d", s.issued)
	s.refresh[refresh] = allowed
	return access, refresh
}

// Issue is a sign-in as Mail stored it while it was the only one to: it does
// not say what it is good for.
func (s *Server) Issue(now time.Time) oauth.Token {
	s.mu.Lock()
	defer s.mu.Unlock()
	mail := []string{Scope(accountsapi.ServiceMail)}
	access, refresh := s.issueLocked(mail, mail)
	return oauth.Token{Access: access, Refresh: refresh, Expiry: now.Add(s.lifetime).UTC()}
}

// Valid reports whether token is one that was not taken back.
func (s *Server) Valid(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.access[token] != nil
}

// GoodFor reports whether token may be used for service.
func (s *Server) GoodFor(token string, service accountsapi.Service) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.access[token], func(scope string) bool { return strings.HasSuffix(scope, Scope(service)) })
}

func (s *Server) Expire(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.access, token)
}

func (s *Server) Revoke(refresh string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.refresh, refresh)
}

func (s *Server) Counts() (exchanges, refreshes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exchanges, s.refreshes
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect, err := url.Parse(q.Get("redirect_uri"))
	switch {
	case err != nil || redirect.Scheme != "http" || redirect.Hostname() != "127.0.0.1":
		http.Error(w, "bad redirect_uri", http.StatusBadRequest)
		return
	case q.Get("response_type") != "code" || q.Get("client_id") != ClientID || q.Get("scope") == "" ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("access_type") != "offline":
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.issued++
	code := fmt.Sprintf("code-%d", s.issued)
	allowed := slices.DeleteFunc(strings.Fields(q.Get("scope")), func(scope string) bool { return slices.Contains(s.denied, scope) })
	s.codes[code] = grant{allowed: allowed, challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri")}
	s.mu.Unlock()
	back := redirect.Query()
	if len(allowed) == 0 {
		back.Set("error", "access_denied")
	} else {
		back.Set("code", code)
	}
	back.Set("state", q.Get("state"))
	redirect.RawQuery = back.Encode()
	http.Redirect(w, r, redirect.String(), http.StatusFound) //nolint:gosec // an authorization server sends the browser back to the client's own loopback address
}

func refuse(w http.ResponseWriter, code, description string) {
	answerWith(w, map[string]string{"error": code, "error_description": description})
}

func answerWith(w http.ResponseWriter, body map[string]string) {
	w.Header().Set("Content-Type", mediatype.JSON)
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(body)
}

// wanted is what of allowed the request asks an access token for: all of it
// when it does not say. Asking for what was not allowed is refused.
func wanted(w http.ResponseWriter, r *http.Request, allowed []string) ([]string, bool) {
	scopes := slices.DeleteFunc(strings.Fields(r.PostForm.Get("scope")), func(scope string) bool { return scope == "offline_access" })
	if len(scopes) == 0 {
		return allowed, true
	}
	for _, scope := range scopes {
		if !slices.Contains(allowed, scope) {
			answerWith(w, map[string]string{"error": "invalid_grant", "suberror": "consent_required", "error_description": "not allowed: " + scope})
			return nil, false
		}
	}
	return scopes, true
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.PostForm.Get("client_id") != ClientID {
		refuse(w, "invalid_client", "unknown client")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := map[string]any{"token_type": "Bearer", "expires_in": int64(s.lifetime / time.Second)}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.exchanges++
		code := r.PostForm.Get("code")
		g, ok := s.codes[code]
		delete(s.codes, code)
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		switch {
		case !ok:
			refuse(w, "invalid_grant", "unknown or used code")
			return
		case g.redirect != r.PostForm.Get("redirect_uri"):
			refuse(w, "invalid_grant", "the redirect_uri differs")
			return
		case base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge:
			refuse(w, "invalid_grant", "the code_verifier does not match the challenge")
			return
		}
		good, ok := wanted(w, r, g.allowed)
		if !ok {
			return
		}
		answer["access_token"], answer["refresh_token"] = s.issueLocked(g.allowed, good)
		answer["scope"] = strings.Join(good, " ")
	case "refresh_token":
		s.refreshes++
		allowed, ok := s.refresh[r.PostForm.Get("refresh_token")]
		if !ok {
			refuse(w, "invalid_grant", "the refresh token was revoked")
			return
		}
		good, ok := wanted(w, r, allowed)
		if !ok {
			return
		}
		answer["access_token"] = s.accessLocked(good)
	default:
		refuse(w, "unsupported_grant_type", r.PostForm.Get("grant_type"))
		return
	}
	w.Header().Set("Content-Type", mediatype.JSON)
	_ = json.NewEncoder(w).Encode(answer)
}

// Authorize is the user on the page at authURL, and where they are sent.
func (s *Server) Authorize(t *testing.T, authURL string) *url.URL {
	t.Helper()
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: authcode.RequestTimeout}
	resp, err := hc.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("the authorization request was refused: HTTP %d", resp.StatusCode)
	}
	back, err := resp.Location()
	if err != nil {
		t.Fatal(err)
	}
	return back
}

// Visit follows redirect and is the status it was answered with.
func Visit(t *testing.T, redirect *url.URL) int {
	t.Helper()
	hc := &http.Client{Timeout: authcode.RequestTimeout}
	resp, err := hc.Get(redirect.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}
