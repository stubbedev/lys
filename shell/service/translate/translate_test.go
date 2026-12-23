package translate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func server(t *testing.T, handle func(w http.ResponseWriter, r request)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/translate" || req.Header.Get("Content-Type") != mediatype.JSON {
			t.Errorf("asked %s %s (%s)", req.Method, req.URL.Path, req.Header.Get("Content-Type"))
		}
		var r request
		if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
			t.Errorf("a body that is no request: %v", err)
		}
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "key", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestATranslationIsAskedForAndRead(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r request) {
		if r != (request{Q: "hello", Source: "auto", Target: "de", Format: "text", APIKey: "key"}) {
			t.Errorf("request %+v", r)
		}
		_, _ = w.Write([]byte(`{"translatedText":"Hallo","detectedLanguage":{"confidence":90,"language":"en"}}`))
	})
	got, err := c.Translate(context.Background(), "hello", "de")
	if err != nil || got != (Translation{Text: "Hallo", Detected: "en"}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestWhatTheServerRefusesIsSaid(t *testing.T) {
	for name, handle := range map[string]func(w http.ResponseWriter, r request){
		"its error": func(w http.ResponseWriter, _ request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"de is not supported"}`))
		},
		"no JSON": func(w http.ResponseWriter, _ request) { _, _ = w.Write([]byte(`<html>`)) },
		"no text": func(w http.ResponseWriter, _ request) {
			_, _ = w.Write([]byte(`{"detectedLanguage":{"language":"en"}}`))
		},
		"too long": func(w http.ResponseWriter, _ request) {
			_, _ = w.Write([]byte(`{"translatedText":"` + strings.Repeat("a", maxReplyBytes) + `"}`))
		},
		"bare status": func(w http.ResponseWriter, _ request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{}`))
		},
	} {
		c := server(t, handle)
		if got, err := c.Translate(context.Background(), "hello", "de"); err == nil {
			t.Errorf("%s: translated %+v", name, got)
		} else if name == "its error" && !strings.Contains(err.Error(), "de is not supported") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNothingIsSentThatShouldNotBe(t *testing.T) {
	asked := 0
	c := server(t, func(http.ResponseWriter, request) { asked++ })
	for _, text := range []string{"", strings.Repeat("a", MaxTextBytes+1)} {
		if _, err := c.Translate(context.Background(), text, "de"); err == nil {
			t.Errorf("%d bytes were translated", len(text))
		}
	}
	if asked != 0 {
		t.Errorf("the server was asked %d times", asked)
	}
	if _, err := New("http://translate.example.org", "", http.DefaultClient); err == nil {
		t.Error("a server across the network in the clear was taken")
	}
}

func TestALanguageIsACode(t *testing.T) {
	for _, code := range []string{"de", "pt-BR", "zh-Hans", "ast"} {
		if _, ok := ParseLanguage(code); !ok {
			t.Errorf("%q refused", code)
		}
	}
	for _, code := range []string{"", "d", "deutsch", "DE", "de_DE", "de-", "hello world"} {
		if _, ok := ParseLanguage(code); ok {
			t.Errorf("%q taken", code)
		}
	}
}
