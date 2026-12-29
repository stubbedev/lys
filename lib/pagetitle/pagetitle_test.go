package pagetitle

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestThePageTellsItsTitle(t *testing.T) {
	const plain = mediatype.HTML
	for name, tc := range map[string]struct {
		kind, page string
		status     int
		want       string
		fails      error
	}{
		"a title":           {kind: plain, page: "<!doctype html><head><meta charset=utf-8><title>\n Leeks &amp; more\n soup </title>", want: "Leeks & more soup"},
		"another charset":   {kind: plain + "; charset=iso-8859-1", page: "<title>Caf\xe9</title>", want: "Café"},
		"one it says":       {kind: plain, page: "<meta charset=iso-8859-1><title>Caf\xe9</title>", want: "Café"},
		"none":              {kind: plain, page: "<h1>Soup</h1>", fails: ErrNone},
		"an empty one":      {kind: plain, page: "<title> </title>", fails: ErrNone},
		"one of a picture":  {kind: plain, page: "<body><svg><title>Logo</title></svg>", fails: ErrNone},
		"one far down":      {kind: plain, page: "<!--" + strings.Repeat("x", maxHead) + "--><title>Late</title>", fails: ErrNone},
		"something else":    {kind: mediatype.PDF, page: "<title>No</title>", fails: ErrNone},
		"a page not there":  {kind: plain, page: "<title>Not found</title>", status: http.StatusNotFound},
		"nothing in a page": {kind: plain, fails: ErrNone},
	} {
		t.Run(name, func(t *testing.T) {
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.kind)
				if tc.status != 0 {
					w.WriteHeader(tc.status)
				}
				_, _ = w.Write([]byte(tc.page))
			}))
			defer site.Close()
			got, err := Of(t.Context(), site.Client(), site.URL)
			if got != tc.want || (err == nil) != (tc.want != "") || tc.fails != nil && !errors.Is(err, tc.fails) {
				t.Errorf("it is %q, %v, want %q, %v", got, err, tc.want, tc.fails)
			}
		})
	}
}
