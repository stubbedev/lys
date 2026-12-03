package ftpfs

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/ftpfs/ftptest"
	"github.com/stubbedev/lys/desktop/vfs/vfstest"
)

// An FTP server, plain and over explicit TLS once its certificate is
// accepted, behaves as vfs.FS says.
func TestAConnectionConforms(t *testing.T) {
	s := ftptest.Start(t, t.TempDir(), "bob", "pw", false)
	c, err := Dial(context.Background(), s.Server(vfs.FTP, "bob"), vfs.Credentials{Password: "pw"}, &vfs.Trust{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	vfstest.Conform(t, c, "/")
}

func TestFTPSAsksAboutItsCertificateAndConforms(t *testing.T) {
	s := ftptest.Start(t, t.TempDir(), "bob", "pw", true)
	srv := s.Server(vfs.FTPS, "bob")
	trust := &vfs.Trust{Roots: x509.NewCertPool()}
	_, err := Dial(context.Background(), srv, vfs.Credentials{Password: "pw"}, trust)
	var ce *vfs.CertificateError
	if !errors.As(err, &ce) || ce.Cert == nil {
		t.Fatalf("an unknown certificate: %v, want a certificate question", err)
	}
	trust.AcceptCertificate(srv.Host, ce.Cert)
	c, err := Dial(context.Background(), srv, vfs.Credentials{Password: "pw"}, trust)
	if err != nil {
		t.Fatalf("the accepted certificate: %v", err)
	}
	defer func() { _ = c.Close() }()
	vfstest.Conform(t, c, "/")
}

// A wrong password is vfs.ErrAuth; a server nothing listens for is
// unreachable.
func TestRefusedAndUnreachable(t *testing.T) {
	s := ftptest.Start(t, t.TempDir(), "bob", "pw", false)
	if _, err := Dial(context.Background(), s.Server(vfs.FTP, "bob"), vfs.Credentials{Password: "wrong"}, &vfs.Trust{}); !errors.Is(err, vfs.ErrAuth) {
		t.Errorf("a wrong password: %v, want %v", err, vfs.ErrAuth)
	}
	if _, err := Dial(context.Background(), s.Server(vfs.FTP, ""), vfs.Credentials{}, &vfs.Trust{}); !errors.Is(err, vfs.ErrAuth) {
		t.Errorf("an anonymous login the server refuses: %v, want %v", err, vfs.ErrAuth)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	srv := vfs.Server{Scheme: vfs.FTP, Host: "127.0.0.1", Port: uint16(port)}
	if _, err := Dial(context.Background(), srv, vfs.Credentials{}, &vfs.Trust{}); !errors.Is(err, vfs.ErrUnreachable) {
		t.Errorf("a closed port: %v, want %v", err, vfs.ErrUnreachable)
	}
}

// hangGuard stops a test waiting on an event the code should have
// caused.
const hangGuard = 10 * time.Second

// Close says goodbye to each idle control connection while the server
// answers.
func TestCloseQuitsEveryControlConnection(t *testing.T) {
	s := ftptest.Start(t, t.TempDir(), "bob", "pw", false)
	c, err := Dial(t.Context(), s.Server(vfs.FTP, "bob"), vfs.Credentials{Password: "pw"}, &vfs.Trust{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	select {
	case <-s.QUITs():
	case <-time.After(hangGuard):
		t.Fatal("the closed connection never said goodbye")
	}
}

// Close gives up on a teardown that never answers, within its bound and
// however much of the goodbye that bound cuts short, and leaves the
// control connection closed.
func TestCloseGivesUpOnATeardownThatNeverAnswers(t *testing.T) {
	defer func(bound time.Duration) { vfs.CloseTimeout = bound }(vfs.CloseTimeout)
	vfs.CloseTimeout = 100 * time.Millisecond
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{}, 1)
	var ran atomic.Int32
	defer func(teardown func(control) error) { quit = teardown }(quit)
	quit = func(control) error {
		ran.Add(1)
		started <- struct{}{}
		<-release
		return nil
	}
	s := ftptest.Start(t, t.TempDir(), "bob", "pw", false)
	c, err := Dial(t.Context(), s.Server(vfs.FTP, "bob"), vfs.Credentials{Password: "pw"}, &vfs.Trust{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Close of a teardown that never answers = %v, want %v", err, context.DeadlineExceeded)
	}
	select {
	case <-started:
	case <-time.After(hangGuard):
		t.Fatal("the teardown never ran")
	}
	if n := ran.Load(); n != 1 {
		t.Errorf("the teardown ran %d times, want once", n)
	}
	select {
	case <-s.Ended():
	case <-time.After(hangGuard):
		t.Error("Close gave up on the goodbye but left the control connection open")
	}
}

// A control connection dropped once its close has run, and one a
// cancelled operation no longer trusts, say goodbye within the same
// bound: a server that stopped answering holds up neither.
func TestADroppedControlConnectionGivesUpWithinItsBound(t *testing.T) {
	defer func(bound time.Duration) { vfs.CloseTimeout = bound }(vfs.CloseTimeout)
	vfs.CloseTimeout = 100 * time.Millisecond
	release := make(chan struct{})
	defer close(release)
	var ran atomic.Int32
	defer func(teardown func(control) error) { quit = teardown }(quit)
	quit = func(control) error {
		ran.Add(1)
		<-release
		return nil
	}
	tcp, peer := net.Pipe()
	defer peer.Close()
	ctl := control{tcp: tcp}
	if err := sayGoodbye(ctl); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a goodbye that never answers = %v, want %v", err, context.DeadlineExceeded)
	}
	if n := ran.Load(); n != 1 {
		t.Errorf("the goodbye ran %d times, want once", n)
	}
	if _, err := tcp.Write([]byte("QUIT\r\n")); err == nil {
		t.Error("the goodbye gave up but left the control connection open")
	}
}
