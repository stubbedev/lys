package control

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/secretbus"
)

type fakeLogin struct {
	mu   sync.Mutex
	want string
	got  []string
	err  error
	// unlocked is what an unlock with the right password did.
	unlocked Unlocked
}

func (f *fakeLogin) UnlockLogin(password []byte) (Unlocked, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, string(password))
	if f.err != nil {
		return 0, f.err
	}
	if string(password) != f.want {
		return 0, ErrWrongPassword
	}
	return f.unlocked, nil
}

func (f *fakeLogin) RekeyLogin(old, next []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, string(old)+">"+string(next))
	if f.err != nil {
		return f.err
	}
	if string(old) != f.want && string(next) != f.want {
		return ErrWrongPassword
	}
	f.want = string(next)
	return nil
}

func serve(t *testing.T, u Login) string {
	t.Helper()
	path := filepath.Join(sockdir.Dir(t), secretbus.Program, "control")
	ln, err := Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { Serve(ctx, ln, u); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return path
}

func TestUnlockOverTheSocket(t *testing.T) {
	u := &fakeLogin{want: "right", unlocked: Opened}
	path := serve(t, u)
	if unlocked, err := Unlock(path, []byte("wrong")); !errors.Is(err, ErrWrongPassword) || unlocked != 0 {
		t.Errorf("wrong password = %v, %v", unlocked, err)
	}
	if unlocked, err := Unlock(path, []byte("right")); err != nil || unlocked != Opened {
		t.Errorf("right password = %v, %v", unlocked, err)
	}
	if strings.Join(u.got, ",") != "wrong,right" {
		t.Errorf("the server saw %v", u.got)
	}
	u.err = errors.New("disk full")
	if _, err := Unlock(path, []byte("right")); err == nil || errors.Is(err, ErrWrongPassword) {
		t.Errorf("a failing unlock = %v, want a generic failure", err)
	}
}

// The client hears what the unlock did, each outcome as the server's own.
func TestUnlockTellsWhatItDid(t *testing.T) {
	for _, want := range []Unlocked{Opened, WasUnlocked, Created} {
		path := serve(t, &fakeLogin{want: "pw", unlocked: want})
		if got, err := Unlock(path, []byte("pw")); err != nil || got != want {
			t.Errorf("Unlock with the server answering %v = %v, %v", want, got, err)
		}
	}
}

// A status the client does not know is an error, not an outcome.
func TestAnUnknownUnlockStatusIsAnError(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "odd")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = conn.Read(make([]byte, 64))
		_, _ = conn.Write([]byte{200})
	}()
	if got, err := Unlock(path, []byte("pw")); err == nil || got != 0 {
		t.Errorf("Unlock answered with status 200 = %v, %v, want an error", got, err)
	}
}

func TestRekeyOverTheSocket(t *testing.T) {
	u := &fakeLogin{want: "old", unlocked: Opened}
	path := serve(t, u)
	if err := Rekey(path, []byte("typo"), []byte("new")); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("a wrong old password = %v", err)
	}
	if err := Rekey(path, []byte("old"), []byte("new")); err != nil {
		t.Errorf("the right old password = %v", err)
	}
	if _, err := Unlock(path, []byte("new")); err != nil {
		t.Errorf("the new password after the re-key = %v", err)
	}
	if strings.Join(u.got, ",") != "typo>new,old>new,new" {
		t.Errorf("the server saw %v", u.got)
	}
	if err := Rekey(path, []byte("old"), nil); err == nil {
		t.Error("an empty new password was sent")
	}
}

func TestUnlockWithoutAServer(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "absent")
	if _, err := Unlock(path, []byte("x")); !errors.Is(err, ErrNotRunning) {
		t.Errorf("Unlock = %v, want ErrNotRunning", err)
	}
	if _, err := Unlock(path, nil); err == nil || errors.Is(err, ErrNotRunning) {
		t.Errorf("empty password = %v, want a refusal before dialing", err)
	}
}

func TestARefusedPasswordsLengthIsNotTold(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "absent")
	long := make([]byte, maxPassword+123)
	length := strconv.Itoa(len(long))
	_, unlock := Unlock(path, long)
	_, served := readPassword(bytes.NewReader(binary.BigEndian.AppendUint32(nil, uint32(len(long)))))
	for name, err := range map[string]error{
		"unlock":           unlock,
		"re-key, previous": Rekey(path, long, []byte("x")),
		"re-key, next":     Rekey(path, []byte("x"), long),
		"served":           served,
	} {
		if !errors.Is(err, errPasswordLength) || strings.Contains(err.Error(), length) {
			t.Errorf("%s: a password of %s bytes = %v, want a refusal that leaves the length out", name, length, err)
		}
	}
}

func TestServerRefusesMalformedRequests(t *testing.T) {
	u := &fakeLogin{want: "x"}
	path := serve(t, u)
	for _, msg := range [][]byte{
		{},
		{9},
		binary.BigEndian.AppendUint32([]byte{byte(requestUnlock)}, 0),
		binary.BigEndian.AppendUint32([]byte{byte(requestUnlock)}, maxPassword+1),
		append(binary.BigEndian.AppendUint32([]byte{byte(requestUnlock)}, 10), "short"...),
		append(binary.BigEndian.AppendUint32([]byte{byte(requestRekey)}, 1), 'x'),
		binary.BigEndian.AppendUint32(append(binary.BigEndian.AppendUint32([]byte{byte(requestRekey)}, 1), 'x'), 0),
	} {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write(msg)
		_ = conn.(*net.UnixConn).CloseWrite()
		status := make([]byte, 1)
		n, _ := conn.Read(status)
		_ = conn.Close()
		if n != 1 || status[0] != statusFailed {
			t.Errorf("%x: status %v", msg, status[:n])
		}
	}
	if len(u.got) != 0 {
		t.Errorf("a malformed request reached the login collection: %v", u.got)
	}
}

func TestARequestDoneForAClientThatLeftIsReported(t *testing.T) {
	const password = "hunter2"
	for name, tc := range map[string]struct {
		opens string
		want  error
	}{
		"unlocked":       {password, syscall.EPIPE},
		"wrong password": {"another", ErrWrongPassword},
	} {
		t.Run(name, func(t *testing.T) {
			server, client := connected(t)
			request := append(binary.BigEndian.AppendUint32([]byte{byte(requestUnlock)}, uint32(len(password))), password...)
			if _, err := client.Write(request); err != nil {
				t.Fatal(err)
			}
			if err := client.Close(); err != nil {
				t.Fatal(err)
			}
			u := &fakeLogin{want: tc.opens, unlocked: Opened}
			err := handle(server, u)
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), password) {
				t.Errorf("handle = %v, want %v and no password", err, tc.want)
			}
			if !slices.Equal(u.got, []string{password}) {
				t.Errorf("the login collection got %d passwords, want the one sent", len(u.got))
			}
		})
	}
}

func TestAnExchangeWithoutALimitDoesNotBegin(t *testing.T) {
	server, _ := connected(t)
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if err := handle(server, &fakeLogin{}); !errors.Is(err, net.ErrClosed) || !strings.Contains(err.Error(), "limit the exchange") {
		t.Errorf("handle = %v, want the limit refused", err)
	}
}

func connected(t *testing.T) (server, client *net.UnixConn) {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(sockdir.Dir(t), "control"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	client, err = net.DialUnix("unix", nil, ln.Addr().(*net.UnixAddr))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	server, err = ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, client
}

func TestReadPassword(t *testing.T) {
	for in, want := range map[string]string{"pw\n": "pw", "pw": "pw", "a b\n": "a b"} {
		got, err := ReadPassword(strings.NewReader(in))
		if err != nil || string(got) != want {
			t.Errorf("%q = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "\n", strings.Repeat("x", maxPassword+1)} {
		if _, err := ReadPassword(strings.NewReader(bad)); err == nil {
			t.Errorf("%d bytes accepted", len(bad))
		}
	}
}

func TestSocketPath(t *testing.T) {
	runtimeDir := func(dir string) xdg.Env {
		return func(key string) string {
			if key == xdg.RuntimeDirEnv {
				return dir
			}
			return ""
		}
	}
	if got, err := SocketPath(runtimeDir("/run/user/1000")); err != nil || got != "/run/user/1000/lys-secrets/control" {
		t.Errorf("SocketPath = %q, %v", got, err)
	}
	for _, bad := range []string{"", "run/user/1000"} {
		if got, err := SocketPath(runtimeDir(bad)); err == nil {
			t.Errorf(xdg.RuntimeDirEnv+"=%q: SocketPath = %q, want an error", bad, got)
		}
	}
}
