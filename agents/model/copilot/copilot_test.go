package copilot

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type carrier func(*http.Request) (*http.Response, error)

func (c carrier) RoundTrip(r *http.Request) (*http.Response, error) { return c(r) }

func TestATokenOfGitHubBringsOneOfCopilot(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   Token
		err    error
		fails  bool
	}{
		"a token":      {status: 200, body: `{"token":"tid=1;exp=2","expires_at":1800000000}`, want: Token{Key: "tid=1;exp=2", Expires: time.Unix(1800000000, 0)}},
		"no Copilot":   {status: 403, body: `{}`, err: ErrUnavailable, fails: true},
		"signed out":   {status: 401, body: `{}`, err: ErrSignedOut, fails: true},
		"a fault":      {status: 500, body: `ghu_secret`, fails: true},
		"no token":     {status: 200, body: `{"expires_at":1800000000}`, fails: true},
		"no end of it": {status: 200, body: `{"token":"t"}`, fails: true},
		"no JSON":      {status: 200, body: `<html>`, fails: true},
	} {
		hc := &http.Client{Transport: carrier(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://api.github.com/copilot_internal/v2/token" || r.Header.Get("Authorization") != "Bearer ghu_secret" || r.Header.Get("Editor-Version") == "" {
				t.Errorf("%s: asked %s with %v", name, r.URL, r.Header)
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		got, err := Exchange(t.Context(), hc, "ghu_secret")
		if got != tc.want || (err != nil) != tc.fails || tc.err != nil && !errors.Is(err, tc.err) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "ghu_secret") {
			t.Errorf("%s: the error tells the token: %v", name, err)
		}
	}
}
