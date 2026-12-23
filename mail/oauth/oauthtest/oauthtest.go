package oauthtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/mail/oauth"
)

const (
	ClientID = "lys-mail-test.apps.example"
	Scope    = "mail"
)

type grant struct {
	challenge string
	redirect  string
}

type Server struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	codes     map[string]grant
	refresh   map[string]bool
	access    map[string]bool
	lifetime  time.Duration
	issued    int
	exchanges int
	refreshes int
}

func Start(t *testing.T) *Server {
	t.Helper()
	s := &Server{t: t, codes: map[string]grant{}, refresh: map[string]bool{}, access: map[string]bool{}, lifetime: time.Hour}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authorize", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

func (s *Server) Provider(mech oauth.Mechanism) oauth.Provider {
	return oauth.Provider{
		Name: "test", Title: "Test", AuthURL: s.srv.URL + "/authorize", TokenURL: s.srv.URL + "/token",
		Scopes: []string{Scope}, Params: [][2]string{{"access_type", "offline"}}, RedirectHost: "127.0.0.1", Mechanism: mech,
	}
}

func (s *Server) Client() oauth.Client { return oauth.Client{ID: ClientID} }

func (s *Server) HTTP() *http.Client { return s.srv.Client() }

func (s *Server) SetLifetime(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lifetime = d
}

func (s *Server) issueLocked() (access, refresh string) {
	s.issued++
	access, refresh = fmt.Sprintf("access-%d", s.issued), fmt.Sprintf("refresh-%d", s.issued)
	s.access[access], s.refresh[refresh] = true, true
	return access, refresh
}

func (s *Server) Issue(now time.Time) oauth.Token {
	s.mu.Lock()
	defer s.mu.Unlock()
	access, refresh := s.issueLocked()
	return oauth.Token{Access: access, Refresh: refresh, Expiry: now.Add(s.lifetime).UTC()}
}

func (s *Server) Valid(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.access[token]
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
	case q.Get("response_type") != "code" || q.Get("client_id") != ClientID || q.Get("scope") != Scope ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("access_type") != "offline":
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.issued++
	code := fmt.Sprintf("code-%d", s.issued)
	s.codes[code] = grant{challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri")}
	s.mu.Unlock()
	back := redirect.Query()
	back.Set("code", code)
	back.Set("state", q.Get("state"))
	redirect.RawQuery = back.Encode()
	http.Redirect(w, r, redirect.String(), http.StatusFound) //nolint:gosec // an authorization server sends the browser back to the client's own loopback address
}

func refuse(w http.ResponseWriter, code, description string) {
	w.Header().Set("Content-Type", mediatype.JSON)
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": description})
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
		answer["access_token"], answer["refresh_token"] = s.issueLocked()
	case "refresh_token":
		s.refreshes++
		if !s.refresh[r.PostForm.Get("refresh_token")] {
			refuse(w, "invalid_grant", "the refresh token was revoked")
			return
		}
		s.issued++
		access := fmt.Sprintf("access-%d", s.issued)
		s.access[access] = true
		answer["access_token"] = access
	default:
		refuse(w, "unsupported_grant_type", r.PostForm.Get("grant_type"))
		return
	}
	w.Header().Set("Content-Type", mediatype.JSON)
	_ = json.NewEncoder(w).Encode(answer)
}

func (s *Server) Authorize(t *testing.T, authURL string) *url.URL {
	t.Helper()
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: oauth.RequestTimeout}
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

func Visit(t *testing.T, redirect *url.URL) int {
	t.Helper()
	hc := &http.Client{Timeout: oauth.RequestTimeout}
	resp, err := hc.Get(redirect.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}
