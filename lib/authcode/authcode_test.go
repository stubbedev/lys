package authcode

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func begin(t *testing.T) *Flow {
	t.Helper()
	f, err := Listen(rand.Reader, "localhost", 0, Pages{Done: "done", Refused: "refused", Stale: "stale"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func query(t *testing.T, address string) url.Values {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func TestThePageIsAskedForWithAChallenge(t *testing.T) {
	f := begin(t)
	page, err := f.Page("https://a.example/authorize?tenant=1&state=theirs", "me", []string{"read", "write"}, url.Values{"resource": {"https://b.example/mcp"}, "client_id": {"other"}})
	if err != nil {
		t.Fatal(err)
	}
	q := query(t, page)
	for name, want := range map[string]string{
		"tenant": "1", "resource": "https://b.example/mcp", "client_id": "me", "scope": "read write", "response_type": "code",
		"redirect_uri": f.Redirect, "state": f.state, "code_challenge": challenge(f.verifier), "code_challenge_method": "S256",
	} {
		if got := q[name]; len(got) != 1 || got[0] != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	if strings.Contains(page, f.verifier) {
		t.Error("the verifier is told")
	}
	if page, err := f.Page("https://a.example/", "me", nil, nil); err != nil || query(t, page).Has("scope") {
		t.Errorf("no scopes give %s, %v", page, err)
	}
	if _, err := f.Page("https://a b/", "me", nil, nil); err == nil {
		t.Error("an address that is none was taken")
	}
}

func TestTheVerifierOfARandomSourceThatFails(t *testing.T) {
	for _, from := range []io.Reader{iotest.ErrReader(io.ErrUnexpectedEOF), io.LimitReader(rand.Reader, 20)} {
		if f, err := Listen(from, "localhost", 0, Pages{}); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%v, %v", f, err)
		}
	}
}

func TestWait(t *testing.T) {
	mixed := errors.New("another issuer")
	check := func(came url.Values) error {
		if came.Get("iss") == "evil" {
			return mixed
		}
		return nil
	}
	for came, want := range map[string]struct {
		page, code, err string
	}{
		"code=abc": {page: "done", code: "abc"},
		"error=access_denied&error_description=not+now": {page: "refused", err: "the provider refused: access_denied not now"},
		"":                                     {page: "refused", err: "the redirect carries no code"},
		"code=abc&iss=evil":                    {page: "refused", err: mixed.Error()},
		"error=x&error_description=y&iss=evil": {page: "refused", err: mixed.Error()},
	} {
		f := begin(t)
		visit := func(query string) string {
			resp, err := http.Get(f.Redirect + "?" + query)
			if err != nil {
				t.Error(err)
				return ""
			}
			defer resp.Body.Close()
			data, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Error(err)
			}
			return strings.TrimSpace(string(data))
		}
		shown := make(chan [2]string, 1)
		go func() { shown <- [2]string{visit("code=forged&state=forged"), visit(came + "&state=" + f.state)} }()
		code, err := f.Wait(t.Context(), check)
		if code != want.code || (err == nil) != (want.err == "") || err != nil && err.Error() != want.err {
			t.Errorf("%q gives %q, %v", came, code, err)
		}
		if got := <-shown; got != [2]string{"stale", want.page} {
			t.Errorf("%q shows %q", came, got)
		}
	}
}

func TestNobodyComesBack(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	enough := errors.New("enough")
	cancel(enough)
	if _, err := begin(t).Wait(ctx, nil); !errors.Is(err, enough) {
		t.Error(err)
	}
}

func TestRequest(t *testing.T) {
	var sent url.Values
	var name, secret string
	var inHeader bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		sent = r.PostForm
		name, secret, inHeader = r.BasicAuth()
		_, _ = io.WriteString(w, `{"access_token":"a","refresh_token":"r","expires_in":60,"token_type":"Bearer","scope":"x y"}`)
	}))
	defer server.Close()
	for _, c := range []Client{{ID: "me"}, {ID: "me", Secret: "s"}, {ID: "m:e", Secret: "s%", InHeader: true}} {
		got, err := Request(t.Context(), server.Client(), server.URL, c, Refresh("old"))
		if err != nil || got.Access != "a" || got.Refresh != "r" || got.Lifetime != time.Minute || strings.Join(got.Scopes, ",") != "x,y" {
			t.Errorf("%+v, %v", got, err)
		}
		if sent.Get("refresh_token") != "old" || sent.Get("grant_type") != "refresh_token" {
			t.Errorf("it was asked %v", sent)
		}
		if c.InHeader {
			if !inHeader || name != "m%3Ae" || secret != "s%25" || sent.Has("client_id") || sent.Has("client_secret") {
				t.Errorf("a secret in the header came as %q %q with %v", name, secret, sent)
			}
			continue
		}
		if inHeader || sent.Get("client_id") != c.ID || sent.Get("client_secret") != c.Secret {
			t.Errorf("the client came as %v", sent)
		}
	}
}

func TestAnswers(t *testing.T) {
	for data, want := range map[string]string{
		`{"access_token":"a","token_type":"bearer"}`:                                  "",
		`{"access_token":"a","token_type":"mac"}`:                                     "without a bearer token",
		`{"token_type":"bearer"}`:                                                     "without a bearer token",
		`{"access_token":"a","token_type":"bearer","expires_in":-1}`:                  "without a bearer token",
		`{"access_token":"a","token_type":"bearer","expires_in":9223372036854775807}`: "without a bearer token",
		`{"error":"invalid_grant","error_description":"gone"}`:                        "HTTP 200: invalid_grant gone",
		`<html>`: "not JSON",
	} {
		if _, err := answer(http.StatusOK, []byte(data)); (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s gives %v, want %q", data, err, want)
		}
	}
	_, err := answer(http.StatusBadRequest, []byte(`{"error":"invalid_grant"}`))
	if no, ok := errors.AsType[*Refusal](err); !ok || no.Code != CodeInvalidGrant || no.Status != http.StatusBadRequest {
		t.Error(err)
	}
}
