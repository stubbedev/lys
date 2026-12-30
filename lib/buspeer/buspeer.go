// Package buspeer tells which program is behind a connection to the bus.
package buspeer

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// credentialsTimeout bounds asking the bus who a peer is.
const credentialsTimeout = 5 * time.Second

const flatpakPrefix = "flatpak:"

// Program is what a process runs: the path of its executable, or flatpak: and
// the id of a Flatpak app.
type Program string

// Peer is who a bus connection is: the program it runs, "" when that could
// not be told, and its process. One that left the bus before it was looked up
// is only that.
type Peer struct {
	Program Program
	PID     uint32
	Left    bool
}

// Credentials is what the bus knows of the process behind a unique name. The
// descriptors among them are the caller's to close.
type Credentials func(ctx context.Context, sender string) (map[string]dbus.Variant, error)

// FromBus asks the bus of conn.
func FromBus(conn *dbus.Conn) Credentials {
	return func(ctx context.Context, sender string) (map[string]dbus.Variant, error) {
		return dbusx.Credentials(ctx, conn, sender)
	}
}

// Peers identifies bus connections by the program behind them, once per
// connection: a unique name is never reused on a bus.
type Peers struct {
	credentials Credentials
	proc        string
	failed      func(error)

	mu    sync.Mutex
	known map[string]Peer
}

// New identifies peers by credentials and by their processes under the
// process directory proc. failed is told why a peer has no program.
func New(credentials Credentials, proc string, failed func(error)) *Peers {
	return &Peers{credentials: credentials, proc: proc, failed: failed, known: map[string]Peer{}}
}

// Identify is who sender is. A sender whose process cannot be named is a peer
// without a program until it is forgotten.
func (p *Peers) Identify(sender string) Peer {
	p.mu.Lock()
	peer, ok := p.known[sender]
	p.mu.Unlock()
	if ok {
		return peer
	}
	peer, err := p.lookUp(sender)
	if dbusx.Unowned(err) {
		return Peer{Left: true}
	}
	if err != nil {
		p.failed(fmt.Errorf("identify the program behind %s: %w", sender, err))
	}
	p.mu.Lock()
	p.known[sender] = peer
	p.mu.Unlock()
	return peer
}

// Forget drops what is known of sender, which left the bus.
func (p *Peers) Forget(sender string) {
	p.mu.Lock()
	delete(p.known, sender)
	p.mu.Unlock()
}

func (p *Peers) lookUp(sender string) (Peer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), credentialsTimeout)
	defer cancel()
	creds, err := p.credentials(ctx, sender)
	if err != nil {
		return Peer{}, err
	}
	pidfd := -1
	if fd, ok := creds[dbusx.CredentialPIDFD].Value().(dbus.UnixFD); ok {
		pidfd = int(fd)
		defer func() { _ = unix.Close(pidfd) }()
	}
	pid, ok := creds[dbusx.CredentialPID].Value().(uint32)
	if !ok {
		return Peer{}, errors.New("the bus names no process")
	}
	program, err := programOf(p.proc, pid)
	if err != nil {
		return Peer{PID: pid}, err
	}
	if pidfd >= 0 {
		if err := unix.PidfdSendSignal(pidfd, 0, nil, 0); err != nil {
			return Peer{PID: pid}, fmt.Errorf("process %d ended while it was named, so its pid may name another: %w", pid, err)
		}
	}
	return Peer{Program: program, PID: pid}, nil
}

// programOf is the program process pid, under the process directory root,
// runs: a Flatpak app by its app id, anything else by its executable.
func programOf(root string, pid uint32) (Program, error) {
	proc := filepath.Join(root, strconv.FormatUint(uint64(pid), 10))
	info, err := os.ReadFile(filepath.Join(proc, "root", ".flatpak-info")) //nolint:gosec // a path under /proc built from a pid
	switch {
	case err == nil:
		app, err := flatpakApp(info)
		if err != nil {
			return "", fmt.Errorf("process %d: %w", pid, err)
		}
		return Program(flatpakPrefix + app), nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("process %d: %w", pid, err)
	}
	exe, err := os.Readlink(filepath.Join(proc, "exe"))
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}
	return Program(exe), nil
}

// flatpakApp is the app id a .flatpak-info names in its [Application]
// group.
func flatpakApp(info []byte) (string, error) {
	group := ""
	sc := bufio.NewScanner(bytes.NewReader(info))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			group = line[1 : len(line)-1]
			continue
		}
		if name, ok := strings.CutPrefix(line, "name="); ok && group == "Application" && name != "" {
			return name, nil
		}
	}
	return "", errors.New(".flatpak-info names no application")
}
