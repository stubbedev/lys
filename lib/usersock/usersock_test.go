package usersock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/posixsh"
	"github.com/stubbedev/lys/lib/sockdir"
)

func serve(t *testing.T, l *Listener, handled *atomic.Int32) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		l.Serve(ctx, "test", func(conn *net.UnixConn) error {
			handled.Add(1)
			_, _ = conn.Write([]byte{1})
			return nil
		})
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })
}

func answer(t *testing.T, path string) []byte {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	got, err := io.ReadAll(conn)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheUsersOwnProcessIsServed(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "d", "sock")
	l, err := Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	var handled atomic.Int32
	serve(t, l, &handled)
	if got := answer(t, path); len(got) != 1 || handled.Load() != 1 {
		t.Errorf("answered %v after %d handled", got, handled.Load())
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the socket's directory is %v, %v", info.Mode(), err)
	}
}

func TestAnotherUidIsRefusedUnheard(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "sock")
	l, err := Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	l.uid = os.Getuid() + 1
	var handled atomic.Int32
	serve(t, l, &handled)
	if got := answer(t, path); len(got) != 0 || handled.Load() != 0 {
		t.Errorf("another uid got %v after %d handled", got, handled.Load())
	}
}

func TestListenRefusesALiveServerAndReplacesAStaleSocket(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "sock")
	l, err := Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	var handled atomic.Int32
	serve(t, l, &handled)
	if _, err := Listen(path, t.Logf); err == nil {
		t.Error("a second server took a live socket")
	}
	stale := filepath.Join(sockdir.Dir(t), "stale")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: stale, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	_ = ln.Close()
	l2, err := Listen(stale, t.Logf)
	if err != nil {
		t.Fatalf("a stale socket blocked Listen: %v", err)
	}
	_ = l2.Close()
}

func TestAHandlersErrorIsLoggedUnderTheSocketsName(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want []string
	}{
		"failed":   {errors.New("broken request"), []string{"test: broken request"}},
		"answered": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(sockdir.Dir(t), "sock")
			var mu sync.Mutex
			var logged []string
			l, err := Listen(path, func(format string, args ...any) {
				mu.Lock()
				defer mu.Unlock()
				logged = append(logged, fmt.Sprintf(format, args...))
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				l.Serve(ctx, "test", func(*net.UnixConn) error { return tc.err })
				close(done)
			}()
			answer(t, path)
			cancel()
			<-done
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(logged, tc.want) {
				t.Errorf("logged %q, want %q", logged, tc.want)
			}
		})
	}
}

func TestServeReturnsOnlyAfterItsHandlersAndEndsTheStalledOnes(t *testing.T) {
	path := filepath.Join(sockdir.Dir(t), "sock")
	l, err := Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	reading := make(chan struct{})
	var finished atomic.Bool
	served := make(chan struct{})
	go func() {
		l.Serve(ctx, "test", func(conn *net.UnixConn) error {
			close(reading)
			_, err := conn.Read(make([]byte, 1))
			finished.Store(true)
			return err
		})
		close(served)
	}()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	<-reading
	cancel()
	<-served
	if !finished.Load() {
		t.Error("Serve returned while a handler still ran")
	}
}

const passedKindEnv = "USERSOCK_TEST_PASSED"

// TestWhatSystemdPasses starts itself as systemd starts a service with a
// socket, which is a process that knows its own id.
func TestWhatSystemdPasses(t *testing.T) {
	if os.Getenv(passedKindEnv) != "" {
		servePassed(t)
		return
	}
	for name, tc := range map[string]struct {
		pid, count string
		served     bool
	}{
		"one socket":              {"$$", "1", true},
		"two sockets":             {"$$", "2", false},
		"a socket for its parent": {"$PPID", "1", false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(sockdir.Dir(t), "sock")
			ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			file, err := ln.File()
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, posixsh.Path, "-c", passedToEnv+"="+tc.pid+" "+passedCountEnv+"="+tc.count+` exec "$0" -test.run='^TestWhatSystemdPasses$'`, "")
			if cmd.Args[len(cmd.Args)-1], err = os.Executable(); err != nil {
				t.Fatal(err)
			}
			cmd.ExtraFiles = []*os.File{file}
			cmd.Env = append(os.Environ(), passedKindEnv+"="+name)
			done := make(chan error, 1)
			var out []byte
			go func() { o, err := cmd.CombinedOutput(); out = o; done <- err }()
			if tc.served {
				if got := answer(t, path); !slices.Equal(got, []byte{1}) {
					t.Errorf("the child answered %v", got)
				}
			}
			if err := <-done; err != nil {
				t.Errorf("the child: %v\n%s", err, out)
			}
			if _, err := os.Stat(path); err != nil {
				t.Errorf("the child removed the socket: %v", err)
			}
		})
	}
}

func servePassed(t *testing.T) {
	l, err := Passed(t.Logf)
	if os.Getenv(passedToEnv)+os.Getenv(passedCountEnv) != "" {
		t.Error("a program that is started now would take the socket")
	}
	switch name := os.Getenv(passedKindEnv); name {
	case "one socket":
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		l.Serve(ctx, "test", func(conn *net.UnixConn) error {
			_, err := conn.Write([]byte{1})
			cancel()
			return err
		})
	case "two sockets":
		if err == nil {
			t.Error("one of two sockets is served")
		}
	default:
		if l != nil || err != nil {
			t.Errorf("another's socket is taken: %v", err)
		}
	}
}
