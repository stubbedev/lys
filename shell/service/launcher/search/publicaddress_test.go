package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func publicServer(t *testing.T, status int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Method != http.MethodGet {
			t.Errorf("asked with %s", r.Method)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

func TestThePublicAddressIsTheAnswerOfOneRequest(t *testing.T) {
	srv, asked := publicServer(t, http.StatusOK, "203.0.113.7\n")
	got, err := NewPublicAddressLookup(srv.Client(), srv.URL).Public(context.Background())
	if err != nil || got != "203.0.113.7" {
		t.Fatalf("public %q, %v", got, err)
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("%d requests, want one", n)
	}
	srv6, _ := publicServer(t, http.StatusOK, "2001:db8::1")
	if got, err := NewPublicAddressLookup(srv6.Client(), srv6.URL).Public(context.Background()); err != nil || got != "2001:db8::1" {
		t.Errorf("an IPv6 answer: %q, %v", got, err)
	}
}

func TestAnAnswerThatIsNoAddressIsAnError(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
	}{
		"a page":         {http.StatusOK, "<html>hello</html>"},
		"empty":          {http.StatusOK, ""},
		"a server error": {http.StatusServiceUnavailable, "203.0.113.7"},
		"too long":       {http.StatusOK, "203.0.113.7" + string(make([]byte, publicAddressMaxBody))},
	} {
		srv, _ := publicServer(t, c.status, c.body)
		if got, err := NewPublicAddressLookup(srv.Client(), srv.URL).Public(context.Background()); err == nil {
			t.Errorf("%s: read %q, want an error", name, got)
		}
	}
}

func TestTheLookupEndsWithItsContext(t *testing.T) {
	srv, _ := publicServer(t, http.StatusOK, "203.0.113.7")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewPublicAddressLookup(srv.Client(), srv.URL).Public(ctx); err == nil {
		t.Error("a cancelled lookup succeeded")
	}
}
