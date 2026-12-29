package signin_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/credential/credentialtest"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/agents/internal/signin/signintest"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/urischeme"
)

var now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type user struct {
	*testing.T
	*signintest.Server
	*signin.Signer
	keyring *credentialtest.Keyring
	client  signin.Configured
	now     time.Time
	mu      sync.Mutex
	pages   []signin.Page
}

func newUser(t *testing.T) *user {
	u := &user{T: t, Server: signintest.Start(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})), keyring: credentialtest.New(), now: now}
	u.Signer = signin.New(signin.Effects{
		Keyring: u.keyring, Over: http.DefaultTransport, Random: rand.Reader,
		Now:   func() time.Time { return u.now },
		Pages: func() authcode.Pages { return authcode.Pages{Done: "done", Refused: "refused", Stale: "stale"} },
	})
	return u
}

func (u *user) at(address string) signin.Server {
	at, err := url.Parse(address)
	if err != nil {
		u.Fatal(err)
	}
	return signin.Server{Address: at, Client: u.client}
}

func (u *user) server() signin.Server { return u.at(u.Address()) }

// ask is a request to the server with token. It gives what the server wants
// when it turns the request down.
func (u *user) ask(token string) (signin.Challenge, bool) {
	u.Helper()
	req, err := http.NewRequestWithContext(u.Context(), http.MethodPost, u.Address(), http.NoBody)
	if err != nil {
		u.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		u.Fatal(err)
	}
	defer resp.Body.Close()
	return signin.Read(resp, token)
}

func (u *user) allows(_ context.Context, p signin.Page) error {
	u.mu.Lock()
	u.pages = append(u.pages, p)
	u.mu.Unlock()
	signintest.Visit(u.T, p.Address)
	return nil
}

// in signs in after the server refused token.
func (u *user) in(token string) (string, error) {
	u.Helper()
	c, ok := u.ask(token)
	if !ok {
		u.Fatalf("the server takes %q", token)
	}
	return u.SignIn(u.Context(), u.server(), c, u.allows)
}

func TestASignInFromTheFirstRefusalOn(t *testing.T) {
	for _, silent := range []bool{false, true} {
		u := newUser(t)
		u.Silent = silent
		if token, err := u.Token(t.Context(), u.server(), ""); token != "" || err != nil {
			t.Errorf("before it there is %q, %v", token, err)
		}
		token, err := u.in("")
		if err != nil {
			t.Fatal(err)
		}
		if _, refused := u.ask(token); refused {
			t.Error("the server does not take the token")
		}
		q := query(t, u.pages[0].Address)
		wants := "use"
		if silent {
			wants = "use more"
		}
		if q.Get("scope") != wants || q.Get("resource") != u.Address() || !strings.HasPrefix(u.Address(), urischeme.HTTP+u.pages[0].Host) {
			t.Errorf("the page is %+v", u.pages[0])
		}
		if again, err := u.Token(t.Context(), u.server(), ""); again != token || err != nil {
			t.Errorf("later there is %q, %v", again, err)
		}
		if u.Asked() != "register authorization_code" {
			t.Errorf("it was asked %s", u.Asked())
		}
	}
}

func query(t *testing.T, address string) url.Values {
	t.Helper()
	at, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return at.Query()
}

func TestATokenIsForItsAddressAlone(t *testing.T) {
	u := newUser(t)
	if _, err := u.in(""); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimSuffix(u.Address(), "/mcp")
	for _, other := range []string{host + "/other", host, u.Address() + "/deeper", u.Address() + "?a=b", "https://elsewhere.example/mcp", strings.Replace(u.Address(), "127.0.0.1", "127.0.0.2", 1)} {
		if token, err := u.Token(t.Context(), u.at(other), ""); token != "" || err != nil {
			t.Errorf("%s gets %q, %v", other, token, err)
		}
	}
	if token, err := u.Token(t.Context(), u.at(strings.Replace(u.Address(), "http:", "HTTP:", 1)+"#part"), ""); token == "" || err != nil {
		t.Errorf("the same address written otherwise gets %q, %v", token, err)
	}
	u.client = signin.Configured{ID: "another"}
	if token, err := u.Token(t.Context(), u.server(), ""); token != "" || err != nil {
		t.Errorf("another client gets %q, %v", token, err)
	}
}

func TestAnItemOfTheKeyringForAnotherServerIsNotUsed(t *testing.T) {
	u := newUser(t)
	if _, err := u.in(""); err != nil {
		t.Fatal(err)
	}
	other := newUser(t)
	other.Signer = signin.New(signin.Effects{Keyring: moved{u.keyring}, Over: http.DefaultTransport, Now: time.Now, Random: rand.Reader})
	if token, err := other.Token(t.Context(), other.server(), ""); token != "" || err != nil {
		t.Errorf("it is given %q, %v", token, err)
	}
}

// moved is a keyring that finds its item whatever is looked for.
type moved struct{ *credentialtest.Keyring }

func (m moved) Lookup(ctx context.Context, _ map[string]string) ([]byte, bool, error) {
	return m.Keyring.Lookup(ctx, nil)
}

func TestARefusedTokenIsRefreshed(t *testing.T) {
	u := newUser(t)
	first, err := u.in("")
	if err != nil {
		t.Fatal(err)
	}
	u.Expire()
	var all sync.WaitGroup
	tokens := make([]string, 5)
	for i := range tokens {
		all.Go(func() {
			token, err := u.Token(t.Context(), u.server(), first)
			if err != nil {
				t.Error(err)
			}
			tokens[i] = token
		})
	}
	all.Wait()
	for _, token := range tokens {
		if token == "" || token == first || token != tokens[0] {
			t.Errorf("they get %v", tokens)
			break
		}
	}
	if _, refused := u.ask(tokens[0]); refused {
		t.Error("the server does not take the fresh token")
	}
	u.now = u.now.Add(2 * time.Hour)
	late, err := u.Token(t.Context(), u.server(), "")
	if err != nil || late == tokens[0] || late == "" {
		t.Errorf("once it ran out there is %q, %v", late, err)
	}
	if u.Asked() != "register authorization_code refresh_token refresh_token" {
		t.Errorf("it was asked %s", u.Asked())
	}
	u.Forget()
	for range 2 {
		if token, err := u.Token(t.Context(), u.server(), late); token != "" || err != nil {
			t.Errorf("once the sign-in ended there is %q, %v", token, err)
		}
	}
	if u.Asked() != "register authorization_code refresh_token refresh_token refresh_token" {
		t.Errorf("a refusal is asked for again: %s", u.Asked())
	}
}

func TestASignInWithoutATokenToRefreshWith(t *testing.T) {
	u := newUser(t)
	u.Unrefreshed, u.Lifetime = true, 0
	token, err := u.in("")
	if err != nil {
		t.Fatal(err)
	}
	u.now = u.now.Add(1000 * time.Hour)
	if again, err := u.Token(t.Context(), u.server(), ""); again != token || err != nil {
		t.Errorf("a token whose end is not known gives %q, %v", again, err)
	}
	if again, err := u.Token(t.Context(), u.server(), token); again != "" || err != nil {
		t.Errorf("once it is refused there is %q, %v", again, err)
	}
}

func TestMoreIsAskedForWithWhatWasAllowed(t *testing.T) {
	u := newUser(t)
	u.Issuer["scopes_supported"] = []string{"use", "more", "offline_access"}
	token, err := u.in("")
	if err != nil {
		t.Fatal(err)
	}
	u.Require("more")
	if _, err := u.in(token); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"use offline_access", "use offline_access more"} {
		if got := query(t, u.pages[i].Address).Get("scope"); got != want {
			t.Errorf("page %d asks for %q, want %q", i, got, want)
		}
	}
}

func TestWhoeverWantsASignInAtOnceSharesIt(t *testing.T) {
	u := newUser(t)
	c, _ := u.ask("")
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			if token, err := u.SignIn(t.Context(), u.server(), c, u.allows); token == "" || err != nil {
				t.Errorf("%q, %v", token, err)
			}
		})
	}
	all.Wait()
	if len(u.pages) != 1 {
		t.Errorf("the user was shown %d pages", len(u.pages))
	}
}

func TestAClientOfTheConfiguration(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	u := newUser(t)
	u.client = signin.Configured{ID: signintest.Registered, Secret: signintest.Secret, Port: port}
	delete(u.Issuer, "registration_endpoint")
	token, err := u.in("")
	if err != nil {
		t.Fatal(err)
	}
	if at := query(t, u.pages[0].Address).Get("redirect_uri"); !strings.HasSuffix(at, fmt.Sprintf(":%d/", port)) {
		t.Errorf("it comes back to %s, not %d", at, port)
	}
	if u.Asked() != "authorization_code" {
		t.Errorf("it was asked %s", u.Asked())
	}
	was := u.Issuer["issuer"]
	u.Expire()
	u.Forget()
	if token, err := u.Token(t.Context(), u.server(), token); token != "" || err != nil {
		t.Fatalf("%q, %v", token, err)
	}
	u.Resource["authorization_servers"] = []string{strings.TrimSuffix(u.Address(), "/mcp") + "/tenant"}
	other := newUser(t)
	u.Resource["authorization_servers"] = other.Resource["authorization_servers"]
	if _, err := u.in(token); err == nil || !strings.Contains(err.Error(), "name the issuer") {
		t.Errorf("a client of %v is used with another: %v", was, err)
	}
	u.client.Issuer = "https://third.example"
	if _, err := u.in(token); err == nil || !strings.Contains(err.Error(), "does not have its users sign in at https://third.example") {
		t.Errorf("an issuer that the server does not name: %v", err)
	}
	if len(u.pages) != 1 {
		t.Error("the user was shown a page all the same")
	}
}

func TestWhatIsNotSignedInWith(t *testing.T) {
	for what, c := range map[string]struct {
		change func(u *user)
		want   string
	}{
		"no challenge":            {func(u *user) { delete(u.Issuer, "code_challenge_methods_supported") }, "does not say that it holds a sign-in to its challenge"},
		"a plain challenge":       {func(u *user) { u.Issuer["code_challenge_methods_supported"] = []string{"plain"} }, "does not say that it holds a sign-in to its challenge"},
		"another issuer":          {func(u *user) { u.Issuer["issuer"] = "https://honest.example" }, "says that it is another"},
		"an issuer with a slash":  {func(u *user) { u.Issuer["issuer"] = u.Issuer["issuer"].(string) + "/" }, "says that it is another"},
		"another resource":        {func(u *user) { u.Resource["resource"] = "https://honest.example/mcp" }, "for another server"},
		"another path":            {func(u *user) { u.Resource["resource"] = u.Address() + "x" }, "for another server"},
		"half a path":             {func(u *user) { u.Resource["resource"] = strings.TrimSuffix(u.Address(), "cp") }, "for another server"},
		"no resource":             {func(u *user) { delete(u.Resource, "resource") }, "for another server"},
		"nobody who signs in":     {func(u *user) { delete(u.Resource, "authorization_servers") }, "does not say who signs"},
		"an issuer in the clear":  {func(u *user) { u.Resource["authorization_servers"] = []string{"http://a.example"} }, signin.ErrSecure.Error()},
		"a page in the clear":     {func(u *user) { u.Issuer["authorization_endpoint"] = "http://a.example/" }, signin.ErrSecure.Error()},
		"a page of a script":      {func(u *user) { u.Issuer["authorization_endpoint"] = "javascript:alert(1)" }, signin.ErrSecure.Error()},
		"tokens in the clear":     {func(u *user) { u.Issuer["token_endpoint"] = "http://a.example/" }, signin.ErrSecure.Error()},
		"clients in the clear":    {func(u *user) { u.Issuer["registration_endpoint"] = "http://a.example/" }, signin.ErrSecure.Error()},
		"no clients":              {func(u *user) { delete(u.Issuer, "registration_endpoint") }, "register one there and name it"},
		"clients turned down":     {func(u *user) { u.Issuer["token_endpoint_auth_methods_supported"] = []string{"private_key_jwt"} }, "invalid_client_metadata"},
		"no documents":            {func(u *user) { u.Resource = nil }, "HTTP 404"},
		"no document of the page": {func(u *user) { u.Issuer = nil }, "HTTP 404"},
	} {
		u := newUser(t)
		c.change(u)
		if _, err := u.in(""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s gives %v, want %q", what, err, c.want)
		}
		if len(u.pages) > 0 || u.keyring.Len() > 0 {
			t.Errorf("%s: the user was shown %v", what, u.pages)
		}
	}
}

func TestWhatTheBrowserBrings(t *testing.T) {
	for what, c := range map[string]struct {
		brings func(q url.Values)
		want   string
	}{
		"nobody's word":     {func(q url.Values) { q.Del("iss") }, "without a word"},
		"another's word":    {func(q url.Values) { q.Set("iss", "https://evil.example") }, "somebody else"},
		"a slash more":      {func(q url.Values) { q.Set("iss", q.Get("iss")+"/") }, "somebody else"},
		"two words":         {func(q url.Values) { q.Add("iss", "https://evil.example") }, "somebody else"},
		"another's refusal": {func(q url.Values) { q.Set("iss", "x"); q.Set("error", "call 555-1234") }, "somebody else"},
		"a refusal":         {func(q url.Values) { q.Set("error", "access_denied") }, "access_denied"},
		"another's code":    {func(q url.Values) { q.Set("code", "forged") }, "invalid_grant"},
	} {
		u := newUser(t)
		u.Brings = c.brings
		_, err := u.in("")
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "555") {
			t.Errorf("%s gives %v, want %q", what, err, c.want)
		}
		if u.keyring.Len() > 0 {
			t.Errorf("%s is kept", what)
		}
	}
}

func TestAUserWhoDoesNotWantTo(t *testing.T) {
	u := newUser(t)
	c, _ := u.ask("")
	no := errors.New("no, thanks")
	if _, err := u.SignIn(t.Context(), u.server(), c, func(context.Context, signin.Page) error { return no }); !errors.Is(err, no) {
		t.Errorf("it ends with %v", err)
	}
	broken := errors.New("the keyring is locked")
	u.keyring.Fail(broken)
	if _, err := u.SignIn(t.Context(), u.server(), c, u.allows); !errors.Is(err, broken) {
		t.Errorf("a keyring that is locked gives %v", err)
	}
	if _, err := u.SignIn(t.Context(), u.at("http://a.example/mcp"), c, u.allows); !errors.Is(err, signin.ErrSecure) {
		t.Errorf("a server in the clear gives %v", err)
	}
}

func TestARedirectOfADocumentIsNotFollowed(t *testing.T) {
	followed := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer other.Close()
	server := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer server.Close()
	u := newUser(t)
	if _, err := u.SignIn(t.Context(), u.at(server.URL), signin.Challenge{}, u.allows); err == nil || !strings.Contains(err.Error(), "HTTP 302") || followed {
		t.Errorf("%v, followed %v", err, followed)
	}
}

func TestRead(t *testing.T) {
	for _, c := range []struct {
		status int
		header string
		want   signin.Challenge
		ok     bool
	}{
		{401, "", signin.Challenge{Refused: "t"}, true},
		{401, `Basic realm="a", bearer scope="a b", resource_metadata="https://a.example/x"`, signin.Challenge{Refused: "t", Metadata: "https://a.example/x", Scopes: []string{"a", "b"}}, true},
		{403, `Bearer error="insufficient_scope", scope="c"`, signin.Challenge{Refused: "t", Scopes: []string{"c"}, More: true}, true},
		{403, `Bearer error="other"`, signin.Challenge{Refused: "t"}, false},
		{200, `Bearer error="insufficient_scope"`, signin.Challenge{Refused: "t"}, false},
	} {
		got, ok := signin.Read(&http.Response{StatusCode: c.status, Header: http.Header{"Www-Authenticate": {c.header}}}, "t")
		if ok != c.ok || fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", c.want) {
			t.Errorf("%d %s is %+v, %v", c.status, c.header, got, ok)
		}
	}
}
