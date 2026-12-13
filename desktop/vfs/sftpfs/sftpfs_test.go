package sftpfs

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/sftpfs/sftptest"
	"github.com/stubbedev/lys/desktop/vfs/vfstest"
)

// hangGuard stops a test waiting on an event the code should have
// caused.
const hangGuard = 10 * time.Second

// trusting is a Trust whose known_hosts lists s's key.
func trusting(t *testing.T, s *sftptest.Server) *vfs.Trust {
	t.Helper()
	file := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(s.Addr)}, s.Key)
	if err := os.WriteFile(file, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &vfs.Trust{KnownHosts: file}
}

// A connection to a known host with the right password is a
// filesystem that behaves as vfs.FS says.
func TestAConnectionConforms(t *testing.T) {
	s := sftptest.Start(t, "bob", "pw")
	c, err := Dial(context.Background(), s.Server("bob"), vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trusting(t, s)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	vfstest.Conform(t, c, t.TempDir())
}

// A wrong password, or none, is vfs.ErrAuth; no user at all is too.
func TestRefusedCredentialsAreAuthErrors(t *testing.T) {
	s := sftptest.Start(t, "bob", "pw")
	trust := trusting(t, s)
	for _, cred := range []vfs.Credentials{{Password: "wrong"}, {}, {User: "eve", Password: "pw"}} {
		_, err := Dial(context.Background(), s.Server("bob"), vfs.Access{Credentials: cred, Trust: trust}, Options{})
		if !errors.Is(err, vfs.ErrAuth) {
			t.Errorf("logging in with %+v: %v, want %v", cred, err, vfs.ErrAuth)
		}
	}
	srv := s.Server("")
	if _, err := Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trust}, Options{}); !errors.Is(err, vfs.ErrAuth) {
		t.Errorf("logging in with no user: %v", err)
	}
	if s.Logins() != 0 {
		t.Errorf("%d logins passed", s.Logins())
	}
}

// A host known_hosts does not list is a question, accepted into the
// file, after which it connects; a host whose key changed is refused
// and cannot be accepted.
func TestHostKeysAreCheckedAgainstKnownHosts(t *testing.T) {
	s := sftptest.Start(t, "bob", "pw")
	trust := &vfs.Trust{KnownHosts: filepath.Join(t.TempDir(), "ssh", "known_hosts")}
	_, err := Dial(context.Background(), s.Server("bob"), vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trust}, Options{})
	var hk *vfs.HostKeyError
	if !errors.As(err, &hk) || hk.Changed || hk.Fingerprint != ssh.FingerprintSHA256(s.Key) {
		t.Fatalf("an unknown host: %v, want an unknown host key %s", err, ssh.FingerprintSHA256(s.Key))
	}
	if s.Logins() != 0 {
		t.Error("an unknown host was logged in to")
	}
	if err := trust.AcceptHostKey(hk); err != nil {
		t.Fatal(err)
	}
	c, err := Dial(context.Background(), s.Server("bob"), vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trust}, Options{})
	if err != nil {
		t.Fatalf("the accepted host: %v", err)
	}
	_ = c.Close()

	other := sftptest.Start(t, "bob", "pw")
	_, port, _ := net.SplitHostPort(other.Addr)
	line := knownhosts.Line([]string{knownhosts.Normalize(other.Addr)}, s.Key)
	if err := os.WriteFile(trust.KnownHosts, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Dial(context.Background(), other.Server("bob"), vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trust}, Options{})
	if !errors.As(err, &hk) || !hk.Changed {
		t.Fatalf("a changed key on port %s: %v, want a changed host key", port, err)
	}
	if err := trust.AcceptHostKey(hk); err == nil {
		t.Error("a changed host key was accepted")
	}
	if other.Logins() != 0 {
		t.Error("a host whose key changed was logged in to")
	}
}

// A server nothing listens for is unreachable.
func TestAServerNotListeningIsUnreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	_ = ln.Close()
	srv := vfs.Server{Scheme: vfs.SFTP, User: "bob", Host: "127.0.0.1", Port: uint16(addr.Port)}
	_, err = Dial(context.Background(), srv, vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: &vfs.Trust{}}, Options{})
	if !errors.Is(err, vfs.ErrUnreachable) {
		t.Errorf("a closed port: %v, want %v", err, vfs.ErrUnreachable)
	}
}

// Close ends the session and its connection while the server answers.
func TestCloseEndsTheConnection(t *testing.T) {
	s := sftptest.Start(t, "bob", "pw")
	c, err := Dial(t.Context(), s.Server("bob"), vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trusting(t, s)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	select {
	case <-s.Ended():
	case <-time.After(hangGuard):
		t.Fatal("the closed session left its connection open")
	}
}

// Close gives up on a teardown that never answers, within its bound and
// however much of the session that bound cuts short, and leaves the
// connection closed.
func TestCloseGivesUpOnATeardownThatNeverAnswers(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{}, 1)
	var ran atomic.Int32
	s := sftptest.Start(t, "bob", "pw")
	c, err := dial(t.Context(), s.Server("bob"), vfs.Access{Credentials: vfs.Credentials{Password: "pw"}, Trust: trusting(t, s)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	c.ending = ending{bound: 100 * time.Millisecond, end: func(*sftp.Client, *ssh.Client) error {
		ran.Add(1)
		started <- struct{}{}
		<-release
		return nil
	}}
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
		t.Error("Close gave up on the session but left the connection open")
	}
}
