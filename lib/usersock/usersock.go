// Package usersock serves a unix socket only the user's own processes may
// use: it lives in a 0700 directory, and a peer whose SO_PEERCRED uid is
// another is refused before it is heard.
package usersock

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/peercred"
	"github.com/stubbedev/lys/lib/xdg"
)

// Path is $XDG_RUNTIME_DIR/program/name as env resolves it, so a
// process may find a socket of a session other than its own; an error when
// XDG_RUNTIME_DIR holds no absolute path, since there is no other place the
// user's session agrees on.
func Path(env xdg.Env, program, name string) (string, error) {
	dir, ok := env.RuntimeDir(program)
	if !ok {
		return "", errors.New("XDG_RUNTIME_DIR is not set to an absolute path")
	}
	return filepath.Join(dir, name), nil
}

// Listener accepts the user's own connections on a socket.
type Listener struct {
	ln   *net.UnixListener
	uid  int
	logf func(format string, args ...any)
}

// Listen binds the socket at path in a 0700 directory, replacing a stale
// socket a dead server left, and refusing one a live server holds.
func Listen(path string, logf func(format string, args ...any)) (*Listener, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a directory needs its search bit; 0700 keeps it the user's alone
		return nil, fmt.Errorf("restrict %s: %w", dir, err)
	}
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = conn.Close()
		return nil, fmt.Errorf("another server holds %s", path)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("remove the stale %s: %w", path, err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", path, err)
	}
	return &Listener{ln: ln, uid: os.Getuid(), logf: logf}, nil
}

// The first descriptor systemd passes, and the variables it tells of them in
// (sd_listen_fds(3)).
const (
	firstPassed    = 3
	passedToEnv    = "LISTEN_PID"
	passedCountEnv = "LISTEN_FDS"
	passedNamesEnv = "LISTEN_FDNAMES"
)

// Passed is the socket that systemd listens on for this process, nil when it
// was not started for one. The variables that tell of it are unset, so that
// no program this one starts takes it for its own.
func Passed(logf func(format string, args ...any)) (*Listener, error) {
	pid, count := os.Getenv(passedToEnv), os.Getenv(passedCountEnv)
	for _, name := range []string{passedToEnv, passedCountEnv, passedNamesEnv} {
		if err := os.Unsetenv(name); err != nil {
			return nil, fmt.Errorf("unset %s: %w", name, err)
		}
	}
	if pid != strconv.Itoa(os.Getpid()) {
		return nil, nil
	}
	if count != "1" {
		return nil, fmt.Errorf("systemd passed %q sockets, not one", count)
	}
	file := os.NewFile(firstPassed, "the socket of systemd")
	defer func() { _ = file.Close() }()
	ln, err := net.FileListener(file)
	if err != nil {
		return nil, fmt.Errorf("take the socket of systemd: %w", err)
	}
	unix, ok := ln.(*net.UnixListener)
	if !ok {
		_ = ln.Close()
		return nil, fmt.Errorf("systemd passed a socket of %s, not a unix one", ln.Addr().Network())
	}
	return &Listener{ln: unix, uid: os.Getuid(), logf: logf}, nil
}

// Close stops listening. It removes the socket unless systemd made it.
func (l *Listener) Close() error { return l.ln.Close() }

// Serve hands each connection of the user's own processes to handle, in a
// goroutine of its own that closes it afterwards, until ctx ends; name says
// whose socket it is in the log. When ctx ends, the connections still open
// are closed, and Serve returns once every handle has.
func (l *Listener) Serve(ctx context.Context, name string, handle func(*net.UnixConn) error) {
	stop := context.AfterFunc(ctx, func() { _ = l.ln.Close() })
	defer stop()
	var handlers sync.WaitGroup
	defer handlers.Wait()
	for {
		conn, err := l.ln.AcceptUnix()
		if err != nil {
			if ctx.Err() == nil {
				l.logf("%s: accept: %v", name, err)
			}
			return
		}
		handlers.Go(func() {
			closeOnStop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer closeOnStop()
			defer func() { _ = conn.Close() }()
			if err := l.own(conn); err != nil {
				l.logf("%s: refused a connection: %v", name, err)
				return
			}
			if err := handle(conn); err != nil {
				l.logf("%s: %v", name, err)
			}
		})
	}
}

func (l *Listener) own(conn *net.UnixConn) error {
	peer, err := peercred.Of(conn)
	if err != nil {
		return err
	}
	if int(peer.UID) != l.uid {
		return fmt.Errorf("peer uid %d is not this user's %d", peer.UID, l.uid)
	}
	return nil
}
