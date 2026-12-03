package smbfs

import (
	"context"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/cloudsoda/go-smb2"

	"github.com/stubbedev/lys/desktop/vfs"
)

// No pure-Go SMB server exists to test against: these tests cover what
// the client does before and around a session, against a fake server
// that speaks just enough SMB2 to negotiate, refuse or accept a login
// and list one folder, and the paths and errors a session maps.

const (
	cmdNegotiate      = 0
	cmdSessionSetup   = 1
	cmdLogoff         = 2
	cmdTreeConnect    = 3
	cmdTreeDisconnect = 4
	cmdCreate         = 5
	cmdClose          = 6
	cmdQueryDirectory = 14
)

const (
	statusSuccess        = 0
	statusMoreProcessing = 0xC0000016
	statusNoMoreFiles    = 0x80000006
)

const (
	dirEntryHeader      = 104
	attributeDirectory  = 0x10
	oversizedNextOffset = 0xfffffff0
)

// hangGuard stops a test waiting on an event the code should have caused.
const hangGuard = 10 * time.Second

func dirEntry(name string, next uint32) []byte {
	entry := make([]byte, dirEntryHeader, dirEntryHeader+2*len(name))
	binary.LittleEndian.PutUint32(entry[0:], next)
	binary.LittleEndian.PutUint32(entry[60:], uint32(2*len(name)))
	for _, r := range name {
		entry = binary.LittleEndian.AppendUint16(entry, uint16(r))
	}
	return entry
}

func structure(size uint16, length int) []byte {
	body := make([]byte, length)
	binary.LittleEndian.PutUint16(body, size)
	return body
}

// challengeBody is a session setup response whose SPNEGO token carries
// an NTLM challenge, the login's first leg as a server answers it.
func challengeBody() []byte {
	challenge := make([]byte, 56, 60)
	copy(challenge, "NTLMSSP\x00")
	binary.LittleEndian.PutUint32(challenge[8:], 2)
	binary.LittleEndian.PutUint32(challenge[16:], 56)
	binary.LittleEndian.PutUint32(challenge[20:], 0xffffffff)
	copy(challenge[24:32], "8bytes!!")
	binary.LittleEndian.PutUint16(challenge[40:], 4)
	binary.LittleEndian.PutUint16(challenge[42:], 4)
	binary.LittleEndian.PutUint32(challenge[44:], 56)
	challenge = append(challenge, 0, 0, 0, 0)
	field := func(tag int, inner []byte) []byte {
		b, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: tag, IsCompound: true, Bytes: inner})
		return b
	}
	state, _ := asn1.Marshal(asn1.Enumerated(1))
	mech, _ := asn1.Marshal(asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 2, 10})
	token, _ := asn1.Marshal(challenge)
	seq, _ := asn1.Marshal(asn1.RawValue{Tag: asn1.TagSequence, IsCompound: true, Bytes: append(append(field(0, state), field(1, mech)...), field(2, token)...)})
	spnego := field(1, seq)
	body := make([]byte, 8, 8+len(spnego))
	binary.LittleEndian.PutUint16(body[0:], 9)
	binary.LittleEndian.PutUint16(body[4:], 64+8)
	binary.LittleEndian.PutUint16(body[6:], uint16(len(spnego)))
	return append(body, spnego...)
}

type fake struct {
	login   uint32
	listing []byte
	// stall is a command the server reads and never answers, 0 for none.
	stall uint16
	// seen reports each command the server stalled on, and ended each
	// connection the client closed; nil reports nothing.
	seen, ended chan struct{}
}

// notify reports on ch, nil reporting nothing.
func notify(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

// fakeServer negotiates SMB 2.1 and answers every session setup as f
// says, until the test ends; it reports the logins it refused.
func fakeServer(t *testing.T, f *fake) (vfs.Server, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := make(chan struct{}, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.answer(c, refused)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	n, _ := strconv.ParseUint(port, 10, 16)
	return vfs.Server{Scheme: vfs.SMB, User: "ann", Host: host, Port: uint16(n)}, refused
}

func (f *fake) answer(c net.Conn, refused chan<- struct{}) {
	defer func() {
		_ = c.Close()
		notify(f.ended)
	}()
	legs := 0
	listed := false
	for {
		var frame [4]byte
		if _, err := io.ReadFull(c, frame[:]); err != nil {
			return
		}
		req := make([]byte, binary.BigEndian.Uint32(frame[:])&0xffffff)
		if _, err := io.ReadFull(c, req); err != nil || len(req) < 64 {
			return
		}
		cmd := binary.LittleEndian.Uint16(req[12:])
		var body []byte
		var st uint32
		switch cmd {
		case cmdNegotiate:
			body = structure(65, 65)
			binary.LittleEndian.PutUint16(body[2:], 1)
			binary.LittleEndian.PutUint16(body[4:], 0x0210)
			for _, at := range []int{28, 32, 36} {
				binary.LittleEndian.PutUint32(body[at:], 1<<16)
			}
			binary.LittleEndian.PutUint16(body[56:], 128)
		case cmdSessionSetup:
			legs++
			if legs == 1 {
				body, st = challengeBody(), statusMoreProcessing
				break
			}
			body = structure(9, 9)
			st = f.login
			if st != statusSuccess {
				refused <- struct{}{}
			}
		case cmdTreeConnect:
			body = structure(16, 16)
			body[2] = 1
		case cmdCreate:
			body = structure(89, 88)
			binary.LittleEndian.PutUint32(body[56:], attributeDirectory)
			listed = false
		case cmdQueryDirectory:
			if listed {
				body, st = structure(9, 9), statusNoMoreFiles
				break
			}
			listed = true
			body = append(structure(9, 8), f.listing...)
			binary.LittleEndian.PutUint16(body[2:], 64+8)
			binary.LittleEndian.PutUint32(body[4:], uint32(len(f.listing)))
		case cmdClose:
			body = structure(60, 60)
		case cmdLogoff, cmdTreeDisconnect:
			if cmd == f.stall {
				notify(f.seen)
				continue
			}
			body = structure(4, 4)
		default:
			return
		}
		resp := make([]byte, 64, 64+len(body))
		copy(resp, []byte{0xfe, 'S', 'M', 'B'})
		binary.LittleEndian.PutUint16(resp[4:], 64)
		binary.LittleEndian.PutUint16(resp[6:], 1)
		binary.LittleEndian.PutUint32(resp[8:], st)
		binary.LittleEndian.PutUint16(resp[12:], cmd)
		binary.LittleEndian.PutUint16(resp[14:], 64)
		binary.LittleEndian.PutUint32(resp[16:], 1)
		copy(resp[24:48], req[24:48])
		if cmd == cmdTreeConnect {
			binary.LittleEndian.PutUint32(resp[36:], 1)
		}
		resp = append(resp, body...)
		binary.BigEndian.PutUint32(frame[:], uint32(len(resp)))
		if _, err := c.Write(append(frame[:], resp...)); err != nil {
			return
		}
	}
}

// A server that refuses the login is vfs.ErrAuth, whatever the reason
// it gives; one that is no SMB server is not.
func TestARefusedLoginIsAnAuthError(t *testing.T) {
	for _, status := range []uint32{statusLogonFailure, statusAccountDisabled, statusPasswordExpired} {
		srv, refused := fakeServer(t, &fake{login: status})
		_, err := Dial(context.Background(), srv, vfs.Credentials{Password: "wrong"})
		if !errors.Is(err, vfs.ErrAuth) {
			t.Errorf("a login refused with %#x: %v, want %v", status, err, vfs.ErrAuth)
		}
		select {
		case <-refused:
		default:
			t.Errorf("the login refused with %#x never reached the server", status)
		}
	}
	srv, _ := fakeServer(t, &fake{login: 0xC0000001})
	if _, err := Dial(context.Background(), srv, vfs.Credentials{Password: "pw"}); err == nil || errors.Is(err, vfs.ErrAuth) {
		t.Errorf("a server failing the setup otherwise: %v, want an error that is no auth error", err)
	}
}

// No user is vfs.ErrAuth before anything is sent; a server nothing
// listens for, or one that hangs up, is unreachable.
func TestNoUserAndNoServer(t *testing.T) {
	srv, refused := fakeServer(t, &fake{login: statusLogonFailure})
	srv.User = ""
	if _, err := Dial(context.Background(), srv, vfs.Credentials{}); !errors.Is(err, vfs.ErrAuth) {
		t.Errorf("no user: %v, want %v", err, vfs.ErrAuth)
	}
	if len(refused) != 0 {
		t.Error("a login with no user reached the server")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	hangsUp := vfs.Server{Scheme: vfs.SMB, User: "ann", Host: "127.0.0.1", Port: uint16(port)}
	if _, err := Dial(context.Background(), hangsUp, vfs.Credentials{Password: "pw"}); !errors.Is(err, vfs.ErrUnreachable) {
		t.Errorf("a server that hangs up: %v, want %v", err, vfs.ErrUnreachable)
	}
	_ = ln.Close()
	if _, err := Dial(context.Background(), hangsUp, vfs.Credentials{Password: "pw"}); !errors.Is(err, vfs.ErrUnreachable) {
		t.Errorf("a closed port: %v, want %v", err, vfs.ErrUnreachable)
	}
}

// A path is a share and the path within it; the server's root is no
// share, and what a server answers is typed as io/fs types it.
func TestPathsAndErrorsMapOntoShares(t *testing.T) {
	for p, want := range map[string][2]string{
		"/": {"", ""}, "/docs": {"docs", ""}, "/docs/": {"docs", ""}, "/docs/a/b.txt": {"docs", "a/b.txt"},
	} {
		if share, rest := split(p); share != want[0] || rest != want[1] {
			t.Errorf("split(%q) = %q %q, want %q %q", p, share, rest, want[0], want[1])
		}
	}
	for code, want := range map[uint32]error{statusBadNetworkName: fs.ErrNotExist, statusObjectNameCollision: fs.ErrExist} {
		if err := pathErr("open", "/x", &smb2.ResponseError{Code: code}); !errors.Is(err, want) {
			t.Errorf("status %#x: %v, want %v", code, err, want)
		}
	}
	c := &conn{}
	if _, err := c.Open(context.Background(), "/"); !errors.Is(err, vfs.ErrUnsupported) {
		t.Errorf("opening the server's root: %v", err)
	}
}

func dialFake(t *testing.T, listing []byte) vfs.Conn {
	t.Helper()
	srv, _ := fakeServer(t, &fake{login: statusSuccess, listing: listing})
	c, err := Dial(t.Context(), srv, vfs.Credentials{Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestReadDirListsAFolder(t *testing.T) {
	c := dialFake(t, dirEntry("notes.txt", 0))
	infos, err := c.ReadDir(t.Context(), "/docs/sub")
	if err != nil || len(infos) != 1 || infos[0].Name != "notes.txt" || infos[0].IsDir {
		t.Fatalf("ReadDir = %+v, %v; want notes.txt", infos, err)
	}
}

func TestReadDirRefusesAnEntryOffsetPastTheResponse(t *testing.T) {
	c := dialFake(t, dirEntry("notes.txt", oversizedNextOffset))
	infos, err := c.ReadDir(t.Context(), "/docs/sub")
	if _, ok := errors.AsType[*smb2.InvalidResponseError](err); !ok || infos != nil {
		t.Fatalf("ReadDir of an entry pointing past the response = %+v, %v; want an invalid response error", infos, err)
	}
}

// Close ends the session and its connection while the server answers.
func TestCloseEndsTheSession(t *testing.T) {
	f := &fake{login: statusSuccess, ended: make(chan struct{}, 1)}
	srv, _ := fakeServer(t, f)
	c, err := Dial(t.Context(), srv, vfs.Credentials{Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	select {
	case <-f.ended:
	case <-time.After(hangGuard):
		t.Fatal("the closed session left its connection open")
	}
}

// Close gives up on a server that stops answering, within its bound and
// however much of the teardown that bound cuts short, and leaves the
// connection closed.
func TestCloseGivesUpOnAServerThatStopsAnswering(t *testing.T) {
	defer func(bound time.Duration) { vfs.CloseTimeout = bound }(vfs.CloseTimeout)
	vfs.CloseTimeout = 100 * time.Millisecond
	for _, stalling := range []struct {
		name  string
		cmd   uint16
		mount bool
	}{
		{"logoff", cmdLogoff, false},
		{"unmount", cmdTreeDisconnect, true},
	} {
		t.Run(stalling.name, func(t *testing.T) {
			f := &fake{login: statusSuccess, listing: dirEntry("notes.txt", 0), stall: stalling.cmd, seen: make(chan struct{}, 1), ended: make(chan struct{}, 1)}
			srv, _ := fakeServer(t, f)
			c, err := Dial(t.Context(), srv, vfs.Credentials{Password: "pw"})
			if err != nil {
				t.Fatal(err)
			}
			if stalling.mount {
				if _, err := c.ReadDir(t.Context(), "/docs"); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.Close(); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Close against a server stalling the %s = %v, want %v", stalling.name, err, context.DeadlineExceeded)
			}
			select {
			case <-f.seen:
			default:
				t.Errorf("the server never read the %s", stalling.name)
			}
			select {
			case <-f.seen:
				t.Errorf("Close sent the %s more than once", stalling.name)
			default:
			}
			select {
			case <-f.ended:
			case <-time.After(hangGuard):
				t.Errorf("Close gave up on the %s but left the connection open", stalling.name)
			}
		})
	}
}
