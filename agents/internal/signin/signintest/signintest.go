// Package signintest is a server of MCP on the loopback device that wants a
// sign-in, whoever signs in for it, and the user in front of the page.
package signintest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/mediatype"
)

const (
	path   = "/mcp"
	page   = "/sign-in/page"
	gives  = "/sign-in/gives"
	tenant = "/tenant"
	// Registered is a client that is known without registering, and Secret its
	// secret.
	Registered = "registered"
	Secret     = "s%cret"
)

type grant struct {
	client, redirect, challenge, resource string
	scopes                                []string
}

// Server is the server and whoever signs in for it.
type Server struct {
	// Resource and Issuer are the documents that say how to sign in, to be
	// changed before they are read.
	Resource map[string]any
	Issuer   map[string]any
	// Scopes are what a token must allow.
	Scopes []string
	// Silent has a refusal not say where Resource is.
	Silent bool
	// Lifetime is that of a token in seconds, 0 for one that is not told.
	Lifetime int
	// Unrefreshed gives no token to refresh with.
	Unrefreshed bool
	// Brings changes what the browser brings back.
	Brings func(q url.Values)

	t       testing.TB
	srv     *httptest.Server
	behind  http.Handler
	mu      sync.Mutex
	clients map[string]string
	codes   map[string]grant
	fresh   map[string]grant
	tokens  map[string]grant
	last    int
	asked   []string
}

// Start serves behind to who has signed in, for as long as the test.
func Start(t testing.TB, behind http.Handler) *Server {
	t.Helper()
	s := &Server{t: t, behind: behind, Lifetime: 3600, Scopes: []string{"use"}, clients: map[string]string{Registered: ""}, codes: map[string]grant{}, fresh: map[string]grant{}, tokens: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+signin.OfResource+path, s.document(&s.Resource))
	mux.HandleFunc("GET "+signin.OfIssuer+tenant, s.document(&s.Issuer))
	mux.HandleFunc("GET "+page, s.authorize)
	mux.HandleFunc("POST "+gives, s.token)
	mux.HandleFunc("POST /register", s.register)
	mux.HandleFunc(path, s.guard)
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	at := s.srv.URL
	s.Resource = map[string]any{"resource": at + path, "authorization_servers": []string{at + tenant}, "scopes_supported": []string{"use", "more"}}
	s.Issuer = map[string]any{
		"issuer": at + tenant, "authorization_endpoint": at + page, "token_endpoint": at + gives, "registration_endpoint": at + "/register",
		"code_challenge_methods_supported": []string{"S256"}, "authorization_response_iss_parameter_supported": true,
	}
	return s
}

// Address is that of the server.
func (s *Server) Address() string { return s.srv.URL + path }

// Expire has every token refused from now on.
func (s *Server) Expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.tokens)
}

// Forget has what was given to refresh with refused too.
func (s *Server) Forget() {
	s.Expire()
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.fresh)
}

// Require has a token allow scopes from now on.
func (s *Server) Require(scopes ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Scopes = scopes
}

// Asked are the requests for tokens and clients, by what they wanted.
func (s *Server) Asked() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.asked, " ")
}

func (s *Server) document(d *map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if *d == nil {
			http.Error(w, "none", http.StatusNotFound)
			return
		}
		answer(w, http.StatusOK, *d)
	}
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", mediatype.JSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) guard(w http.ResponseWriter, r *http.Request) {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	g, ok := s.tokens[token]
	enough := !slices.ContainsFunc(s.Scopes, func(scope string) bool { return !slices.Contains(g.scopes, scope) })
	said := fmt.Sprintf(`Bearer realm="test", scope="%s"`, strings.Join(s.Scopes, " "))
	silent := s.Silent
	s.mu.Unlock()
	if !silent {
		said += `, resource_metadata="` + s.srv.URL + signin.OfResource + path + `"`
	}
	switch {
	case !ok:
		if silent {
			said = "Bearer"
		}
		w.Header().Set(authchallenge.Header, said)
		http.Error(w, "who are you?", http.StatusUnauthorized)
	case !enough:
		w.Header().Set(authchallenge.Header, said+`, error="insufficient_scope"`)
		http.Error(w, "not enough", http.StatusForbidden)
	default:
		s.behind.ServeHTTP(w, r)
	}
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Redirects []string `json:"redirect_uris"`
		Type      string   `json:"application_type"`
		Auth      string   `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil || len(c.Redirects) != 1 || c.Type != "native" || c.Auth != "none" {
		answer(w, http.StatusBadRequest, map[string]any{"error": "invalid_client_metadata", "error_description": fmt.Sprintf("%+v", c)})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last++
	id := fmt.Sprint("client", s.last)
	s.clients[id] = c.Redirects[0]
	s.asked = append(s.asked, "register")
	answer(w, http.StatusCreated, map[string]any{"client_id": id})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()
	redirect, known := s.clients[q.Get("client_id")]
	switch {
	case !known || redirect != "" && redirect != q.Get("redirect_uri"):
		http.Error(w, "unknown client", http.StatusBadRequest)
		return
	case q.Get("code_challenge_method") != "S256" || q.Get("response_type") != "code" || q.Get("resource") != s.Resource["resource"]:
		http.Error(w, "a bad request: "+r.URL.RawQuery, http.StatusBadRequest)
		return
	}
	s.last++
	code := fmt.Sprint("code", s.last)
	s.codes[code] = grant{client: q.Get("client_id"), redirect: q.Get("redirect_uri"), challenge: q.Get("code_challenge"), resource: q.Get("resource"), scopes: strings.Fields(q.Get("scope"))}
	back := url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {fmt.Sprint(s.Issuer["issuer"])}}
	if s.Brings != nil {
		s.Brings(back)
	}
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound) //nolint:gosec // the redirect of the client it knows
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	refuse := func(code string) { answer(w, http.StatusBadRequest, map[string]any{"error": code}) }
	if err := r.ParseForm(); err != nil {
		refuse("invalid_request")
		return
	}
	id, secret, inHeader := r.BasicAuth()
	if inHeader {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id = r.PostForm.Get("client_id")
	}
	if id == Registered && secret != Secret {
		refuse("invalid_client")
		return
	}
	kind := r.PostForm.Get("grant_type")
	s.asked = append(s.asked, kind)
	from, key := s.codes, r.PostForm.Get("code")
	if kind == "refresh_token" {
		from, key = s.fresh, r.PostForm.Get("refresh_token")
	}
	g, ok := from[key]
	delete(from, key)
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	switch {
	case !ok || g.client != id || g.resource != r.PostForm.Get("resource"):
		refuse("invalid_grant")
		return
	case kind != "refresh_token" && (g.challenge != base64.RawURLEncoding.EncodeToString(sum[:]) || g.redirect != r.PostForm.Get("redirect_uri")):
		refuse("invalid_grant")
		return
	}
	s.last++
	got := map[string]any{"access_token": fmt.Sprint("access", s.last), "token_type": "Bearer", "scope": strings.Join(g.scopes, " ")}
	s.tokens[fmt.Sprint("access", s.last)] = g
	if s.Lifetime > 0 {
		got["expires_in"] = s.Lifetime
	}
	if !s.Unrefreshed {
		got["refresh_token"] = fmt.Sprint("refresh", s.last)
		s.fresh[fmt.Sprint("refresh", s.last)] = g
	}
	answer(w, http.StatusOK, got)
}

// Visit is the user who opens address in a browser and allows what it asks. It
// gives what the browser shows in the end.
func Visit(t testing.TB, address string) (status int, text string) {
	t.Helper()
	resp, err := http.Get(address) //nolint:gosec,noctx // a page of the test's own
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Error(err)
	}
	return resp.StatusCode, strings.TrimSpace(string(data))
}
