package remote

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/mailapi"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func anywhere(netip.Addr) bool { return true }

func server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("User-Agent") != mailapi.Program {
			http.Error(w, "unexpected request headers", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/logo.png":
			_, _ = w.Write(png)
		case "/moved":
			http.Redirect(w, r, "/logo.png", http.StatusFound)
		case "/away":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/page":
			_, _ = w.Write([]byte("<html><script>x</script></html>"))
		case "/huge":
			_, _ = w.Write(append(bytes.Clone(png), make([]byte, body.MaxResource)...))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchKeepsThePicturesAndSaysWhyTheRestFailed(t *testing.T) {
	srv := server(t)
	f := New(anywhere)
	t.Cleanup(f.Close)
	urls := []string{srv.URL + "/logo.png", srv.URL + "/moved", srv.URL + "/page", srv.URL + "/huge", srv.URL + "/gone", srv.URL + "/away", "ftp://x.example/a.png"}
	got, err := f.Fetch(context.Background(), urls)
	if len(got) != 2 || got[0].URL != urls[0] || got[1].URL != urls[1] || got[0].Type != mediatype.PNG || !bytes.Equal(got[1].Data, png) {
		t.Fatalf("fetched %+v", got)
	}
	if !errors.Is(err, ErrNotPicture) || !errors.Is(err, body.ErrTooLarge) {
		t.Fatalf("failures %v, want a page that is no picture and a picture too large", err)
	}
	for _, u := range urls[2:] {
		if !strings.Contains(err.Error(), u) {
			t.Errorf("the failures do not name %s: %v", u, err)
		}
	}
}

func TestFetchReachesOnlyThePublicInternet(t *testing.T) {
	srv := server(t)
	f := New(Public)
	t.Cleanup(f.Close)
	got, err := f.Fetch(context.Background(), []string{srv.URL + "/logo.png"})
	if len(got) != 0 || !errors.Is(err, ErrRefusedAddress) {
		t.Fatalf("a loopback server was fetched: %+v %v", got, err)
	}
	for addr, want := range map[string]bool{
		"93.184.215.14": true, "2606:2800:21f:cb07:6820:80da:af6b:8b2c": true,
		"127.0.0.1": false, "10.1.2.3": false, "192.168.0.1": false, "169.254.169.254": false,
		"::1": false, "fe80::1": false, "fd00::1": false, "0.0.0.0": false, "224.0.0.1": false, "::ffff:127.0.0.1": false,
	} {
		if got := Public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Public(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestFetchRefusesTooManyResources(t *testing.T) {
	f := New(anywhere)
	t.Cleanup(f.Close)
	if _, err := f.Fetch(context.Background(), make([]string, body.MaxRemote+1)); err == nil {
		t.Fatal("too many resources were fetched")
	}
	if got, err := f.Fetch(context.Background(), nil); len(got) != 0 || err != nil {
		t.Fatalf("nothing to fetch: %v %v", got, err)
	}
}
