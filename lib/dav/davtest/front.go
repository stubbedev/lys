package davtest

import (
	"crypto/subtle"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/dav"
)

// maxRequestLength bounds what a client may send.
const maxRequestLength = 16 << 20

// Fate is what becomes of a request.
type Fate struct {
	// Status answers in place of the server, 0 lets it answer.
	Status int
	// Header goes with Status.
	Header http.Header
	// Lose drops the connection once the server has done what was asked,
	// so that the client cannot tell whether it did.
	Lose bool
	// Drop drops the connection before the server does anything.
	Drop bool
}

// Once has the first request that is picked meet fate, and no other.
func Once(picked func(*http.Request) bool, fate Fate) func(*http.Request) Fate {
	var mu sync.Mutex
	met := false
	return func(r *http.Request) Fate {
		mu.Lock()
		defer mu.Unlock()
		if met || !picked(r) {
			return Fate{}
		}
		met = true
		return fate
	}
}

// Front is what a server in memory does with any request, whatever it
// serves: it lets it in, counts it, and has it fail when it is told to. Its
// methods may be called while it serves.
type Front struct {
	mu       sync.Mutex
	decide   func(*http.Request) Fate
	requests []string
	http     *httptest.Server
}

// Listen serves h on this machine until the test ends.
func (f *Front) Listen(t testing.TB, h http.Handler) {
	t.Helper()
	f.http = httptest.NewServer(h)
	t.Cleanup(f.http.Close)
}

// URL is the address of path on a server that listens.
func (f *Front) URL(path string) *url.URL {
	base, err := url.Parse(f.http.URL)
	if err != nil {
		panic(err)
	}
	return dav.At(base, path)
}

// Client sends requests to a server that listens.
func (f *Front) Client() *http.Client { return f.http.Client() }

// Decide has decide tell the fate of each request that was let in, nil
// for none. It runs before the server looks at the request, and may
// change items.
func (f *Front) Decide(decide func(*http.Request) Fate) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.decide = decide
}

// Requests are the method and path of the requests let in since the last
// call.
func (f *Front) Requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.requests
	f.requests = nil
	return out
}

// Auth lets requests in.
type Auth interface {
	// Admits reports whether r is signed in.
	Admits(r *http.Request) bool
	// Challenge is what a request that is not is answered with.
	Challenge() string
}

// Basic lets in Username with Password.
type Basic struct{}

// Admits implements Auth.
func (Basic) Admits(r *http.Request) bool {
	user, password, ok := r.BasicAuth()
	return ok && user == Username && subtle.ConstantTimeCompare([]byte(password), []byte(Password)) == 1
}

// Challenge implements Auth.
func (Basic) Challenge() string { return `Basic realm="davtest"` }

// Bearer lets in an access token.
type Bearer struct{ Token string }

// Admits implements Auth.
func (b Bearer) Admits(r *http.Request) bool {
	return r.Header.Get("Authorization") == "Bearer "+b.Token
}

// Challenge implements Auth.
func (Bearer) Challenge() string { return `Bearer realm="davtest", error="invalid_token"` }

// Answer is what a request is answered with.
type Answer struct {
	Status int
	Header map[string]string
	Body   []byte
}

// Serve answers r with what do makes of its body, once auth, nil for
// everybody, lets it in and its Fate does not say otherwise.
func (f *Front) Serve(w http.ResponseWriter, r *http.Request, auth Auth, do func(body []byte) Answer) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestLength))
	if err != nil {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	if auth != nil && !auth.Admits(r) {
		w.Header().Set(authchallenge.Header, auth.Challenge())
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	decide := f.decide
	f.mu.Unlock()
	var fate Fate
	if decide != nil {
		fate = decide(r)
	}
	if fate.Drop {
		panic(http.ErrAbortHandler)
	}
	if fate.Status != 0 {
		maps.Copy(w.Header(), fate.Header)
		w.WriteHeader(fate.Status)
		return
	}
	a := do(body)
	if fate.Lose {
		panic(http.ErrAbortHandler)
	}
	for name, value := range a.Header {
		w.Header().Set(name, value)
	}
	w.WriteHeader(a.Status)
	_, _ = w.Write(a.Body)
}
