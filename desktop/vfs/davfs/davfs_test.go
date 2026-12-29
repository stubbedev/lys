package davfs_test

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"golang.org/x/net/webdav"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/davfs"
	"github.com/stubbedev/lys/desktop/vfs/vfstest"
	"github.com/stubbedev/lys/lib/authchallenge"
)

// serve is a WebDAV server over a scratch folder, over TLS when tls is
// set, letting bob in with pw.
func serve(t *testing.T, tls bool) (*httptest.Server, vfs.Server) {
	t.Helper()
	dav := &webdav.Handler{FileSystem: webdav.Dir(t.TempDir()), LockSystem: webdav.NewMemLS()}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "bob" || p != "pw" {
			w.Header().Set(authchallenge.Header, `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		dav.ServeHTTP(w, r)
	})
	var s *httptest.Server
	scheme := vfs.DAV
	if tls {
		s, scheme = httptest.NewTLSServer(h), vfs.DAVS
	} else {
		s = httptest.NewServer(h)
	}
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	n, _ := strconv.ParseUint(port, 10, 16)
	return s, vfs.Server{Scheme: scheme, User: "bob", Host: host, Port: uint16(n)}
}

// A WebDAV server behaves as vfs.FS says.
func TestAConnectionConforms(t *testing.T) {
	_, srv := serve(t, false)
	c, err := davfs.Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: &vfs.Trust{}}, "/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	vfstest.Conform(t, c, "/")
}

// A wrong password, or none, is vfs.ErrAuth.
func TestRefusedCredentialsAreAuthErrors(t *testing.T) {
	_, srv := serve(t, false)
	for _, cred := range []vfs.Credentials{{Password: "wrong"}, {}} {
		if _, err := davfs.Dial(context.Background(), srv, vfs.Access{Credentials: cred, Trust: &vfs.Trust{}}, "/"); !errors.Is(err, vfs.ErrAuth) {
			t.Errorf("logging in with %+v: %v, want %v", cred, err, vfs.ErrAuth)
		}
	}
}

// A certificate no root vouches for is a question; once accepted the
// server connects, and a server another root vouches for asks nothing.
func TestCertificatesThatDoNotVerifyAreAsked(t *testing.T) {
	s, srv := serve(t, true)
	trust := &vfs.Trust{Roots: x509.NewCertPool()}
	_, err := davfs.Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trust}, "/")
	var ce *vfs.CertificateError
	if !errors.As(err, &ce) || ce.Cert == nil || ce.Fingerprint() != vfs.CertFingerprint(s.Certificate()) {
		t.Fatalf("an unknown certificate: %v, want a certificate question", err)
	}
	trust.AcceptCertificate(srv.Host, ce.Cert)
	c, err := davfs.Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trust}, "/")
	if err != nil {
		t.Fatalf("the accepted certificate: %v", err)
	}
	vfstest.Conform(t, c, "/")
	_ = c.Close()

	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	if _, err := davfs.Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: &vfs.Trust{Roots: roots}}, "/"); err != nil {
		t.Errorf("a server a root vouches for: %v", err)
	}
}

// A server nothing listens for is unreachable.
func TestAServerNotListeningIsUnreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	srv := vfs.Server{Scheme: vfs.DAV, Host: "127.0.0.1", Port: uint16(port)}
	if _, err := davfs.Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{}, Trust: &vfs.Trust{}}, "/"); !errors.Is(err, vfs.ErrUnreachable) {
		t.Errorf("a closed port: %v, want %v", err, vfs.ErrUnreachable)
	}
}

// answering is a server whose every PROPFIND answers with body.
func answering(t *testing.T, body string) vfs.Conn {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<d:multistatus xmlns:d="DAV:">`+body+`</d:multistatus>`)
	}))
	t.Cleanup(s.Close)
	addr := s.Listener.Addr().(*net.TCPAddr)
	c, err := davfs.Dial(t.Context(), vfs.Server{Scheme: vfs.DAV, Host: addr.IP.String(), Port: uint16(addr.Port)}, vfs.Access{Trust: &vfs.Trust{}}, "/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// stated is a PROPFIND response stating the props of href.
func stated(href, props string) string {
	return `<d:response><d:href>` + href + `</d:href><d:propstat><d:prop>` + props + `</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
}

const folderProps = `<d:resourcetype><d:collection/></d:resourcetype>`

// An answer that is no listing is the location's error, not a server out
// of reach.
func TestAnAnswerThatIsNoListingIsAPathError(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `<d:multistatus xmlns:d="DAV:"><d:resp`)
	}))
	t.Cleanup(s.Close)
	addr := s.Listener.Addr().(*net.TCPAddr)
	_, err := davfs.Dial(t.Context(), vfs.Server{Scheme: vfs.DAV, Host: addr.IP.String(), Port: uint16(addr.Port)}, vfs.Access{Trust: &vfs.Trust{}}, "/")
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Path != "/" || errors.Is(err, vfs.ErrUnreachable) {
		t.Errorf("a cut listing: %v, want an error of the path", err)
	}
}

// A length the server gives that is no size leaves its entry out of the
// listing instead of showing it empty; a folder has none to give.
func TestALengthThatIsNoSizeIsNotAnEmptyFile(t *testing.T) {
	c := answering(t, stated("/", folderProps+`<d:getcontentlength/>`)+
		stated("/good", `<d:getcontentlength> 12 </d:getcontentlength>`)+
		stated("/empty", `<d:getcontentlength>0</d:getcontentlength>`)+
		stated("/unstated", "")+
		stated("/folder", folderProps+`<d:getcontentlength>-</d:getcontentlength>`)+
		stated("/word", `<d:getcontentlength>12 kB</d:getcontentlength>`)+
		stated("/negative", `<d:getcontentlength>-1</d:getcontentlength>`)+
		stated("/huge", `<d:getcontentlength>99999999999999999999</d:getcontentlength>`))
	list, err := c.ReadDir(t.Context(), "/")
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int64{}
	for _, info := range list {
		sizes[info.Name] = info.Size
	}
	if want := map[string]int64{"good": 12, "empty": 0, "unstated": 0, "folder": 0}; !maps.Equal(sizes, want) {
		t.Errorf("listed %v, want %v", sizes, want)
	}
	for _, name := range []string{"word", "negative", "huge"} {
		info, err := c.Stat(t.Context(), "/"+name)
		var pe *fs.PathError
		if !errors.As(err, &pe) || pe.Path != "/"+name || !errors.Is(err, strconv.ErrSyntax) && !errors.Is(err, strconv.ErrRange) {
			t.Errorf("stating %s: %+v, %v; want an error naming it", name, info, err)
		}
	}
	if info, err := c.Stat(t.Context(), "/good"); err != nil || info.Size != 12 {
		t.Errorf("stating a file of 12 bytes: %+v, %v", info, err)
	}
}
