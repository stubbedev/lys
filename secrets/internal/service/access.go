package service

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

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/secrets/internal/keyring"
)

// credentialsTimeout bounds asking the bus who a client is.
const credentialsTimeout = 5 * time.Second

// Access is the user's answer to a program reading an item it does not own.
type Access int

// The answers to ConfirmRead.
const (
	Denied Access = iota
	AllowedOnce
	AllowedAlways
)

// ReadRequest is what ConfirmRead shows: the program asking, the item and
// who owns it.
type ReadRequest struct {
	// Program is who asks, "" for a program that could not be identified,
	// which can only be allowed once.
	Program keyring.Owner
	PID     uint32
	// Item and Collection are the item's and its collection's labels.
	Item, Collection string
	Owners           []keyring.Owner
}

// client is who a bus connection is: the program it runs, "" when that
// could not be told, and its process.
type peer struct {
	program keyring.Owner
	pid     uint32
}

// itemRef names one item of one collection.
type itemRef struct {
	collection string
	id         uint32
}

// clients identifies bus connections by the program behind them, once per
// connection: a unique name is never reused on a bus.
type peers struct {
	proc        string
	logf        func(format string, args ...any)
	credentials func(ctx context.Context, sender string) (map[string]dbus.Variant, error)

	mu    sync.Mutex
	known map[string]peer
}

func newPeers(conn *dbus.Conn, proc string, logf func(format string, args ...any)) *peers {
	return &peers{
		proc:  proc,
		logf:  logf,
		known: map[string]peer{},
		credentials: func(ctx context.Context, sender string) (map[string]dbus.Variant, error) {
			var creds map[string]dbus.Variant
			err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetConnectionCredentials", 0, sender).Store(&creds)
			return creds, err
		},
	}
}

// identify is who sender is. A sender whose process cannot be named is a
// client with no program, logged once.
func (c *peers) identify(sender string) peer {
	c.mu.Lock()
	cl, ok := c.known[sender]
	c.mu.Unlock()
	if ok {
		return cl
	}
	cl, err := c.lookUp(sender)
	if err != nil {
		c.logf("secrets: identify the program behind %s: %v", sender, err)
	}
	c.mu.Lock()
	c.known[sender] = cl
	c.mu.Unlock()
	return cl
}

func (c *peers) forget(sender string) {
	c.mu.Lock()
	delete(c.known, sender)
	c.mu.Unlock()
}

func (c *peers) lookUp(sender string) (peer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), credentialsTimeout)
	defer cancel()
	creds, err := c.credentials(ctx, sender)
	if err != nil {
		return peer{}, fmt.Errorf("ask the bus for its credentials: %w", err)
	}
	pid, ok := creds["ProcessID"].Value().(uint32)
	if !ok {
		return peer{}, errors.New("the bus names no process")
	}
	pidfd := -1
	if fd, ok := creds["ProcessFD"].Value().(dbus.UnixFD); ok {
		pidfd = int(fd)
		defer func() { _ = unix.Close(pidfd) }()
	}
	program, err := programOf(c.proc, pid)
	if err != nil {
		return peer{pid: pid}, err
	}
	if pidfd >= 0 {
		if err := unix.PidfdSendSignal(pidfd, 0, nil, 0); err != nil {
			return peer{pid: pid}, fmt.Errorf("process %d ended while it was named, so its pid may name another: %w", pid, err)
		}
	}
	return peer{program: program, pid: pid}, nil
}

// programOf is the program process pid, under the process directory root,
// runs: a Flatpak app by its app id, anything else by its executable.
func programOf(root string, pid uint32) (keyring.Owner, error) {
	proc := filepath.Join(root, strconv.FormatUint(uint64(pid), 10))
	info, err := os.ReadFile(filepath.Join(proc, "root", ".flatpak-info")) //nolint:gosec // a path under /proc built from a pid
	switch {
	case err == nil:
		app, err := flatpakApp(info)
		if err != nil {
			return "", fmt.Errorf("process %d: %w", pid, err)
		}
		return keyring.Owner("flatpak:" + app), nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("process %d: %w", pid, err)
	}
	exe, err := os.Readlink(filepath.Join(proc, "exe"))
	if err != nil {
		return "", fmt.Errorf("process %d: %w", pid, err)
	}
	return keyring.Owner(exe), nil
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

// reader is the caller of a read, which decides what it may read without
// asking.
type reader interface {
	// mayReadLocked reports whether the reader may read item id of the
	// unlocked c without asking.
	mayReadLocked(s *Service, c *collection, id uint32) bool
	// unlocked splits items whose collections were just unlocked into
	// those the reader may now read and those whose reads it must confirm.
	unlocked(items []dbus.ObjectPath) (done, confirm []dbus.ObjectPath)
	// confirmRead reports whether the reader may read ref, asking the user
	// when it must.
	confirmRead(ctx context.Context, s *Service, ref itemRef) bool
	// claimsLocked are the items among read that nobody owned, which the
	// reader owns from now on as their first reader.
	claimsLocked(s *Service, read []itemRef) []itemRef
	// claim makes the reader the owner of each of refs.
	claim(s *Service, refs []itemRef)
}

// reader is the caller behind sender: one whose reads are confirmed when
// the configuration says so, asking the bus who it is only then.
func (s *Service) reader(sender dbus.Sender) reader {
	if !s.cfg.ConfirmForeignReads {
		return anyReader{}
	}
	return confirmedReader{sender: sender, peer: s.peers.identify(string(sender))}
}

// anyReader reads any unlocked item without asking.
type anyReader struct{}

func (anyReader) mayReadLocked(*Service, *collection, uint32) bool { return true }

func (anyReader) unlocked(items []dbus.ObjectPath) (done, confirm []dbus.ObjectPath) {
	return items, nil
}

func (anyReader) confirmRead(context.Context, *Service, itemRef) bool { return true }

func (anyReader) claimsLocked(*Service, []itemRef) []itemRef { return nil }

func (anyReader) claim(*Service, []itemRef) {}

// confirmedReader reads without asking only what its program owns, what
// nobody owns yet and what the user allowed its connection.
type confirmedReader struct {
	sender dbus.Sender
	peer   peer
}

func (r confirmedReader) mayReadLocked(s *Service, c *collection, id uint32) bool {
	it, err := c.kr.Item(id)
	if err != nil {
		return false
	}
	if len(it.Owners) == 0 || r.peer.program != "" && it.Owned(r.peer.program) {
		return true
	}
	_, granted := s.grants[string(r.sender)][itemRef{c.id, id}]
	return granted
}

func (confirmedReader) unlocked(items []dbus.ObjectPath) (done, confirm []dbus.ObjectPath) {
	return nil, items
}

func (r confirmedReader) claimsLocked(s *Service, read []itemRef) []itemRef {
	if r.peer.program == "" {
		return nil
	}
	var out []itemRef
	for _, ref := range read {
		if it, err := s.colls[ref.collection].kr.Item(ref.id); err == nil && len(it.Owners) == 0 {
			out = append(out, ref)
		}
	}
	return out
}

func (r confirmedReader) claim(s *Service, refs []itemRef) {
	cl := r.peer
	for _, ref := range refs {
		if err := s.addOwner(ref, cl.program); err != nil {
			s.cfg.Logf("secrets: make %s the owner of item %s/%d: %v", cl.program, ref.collection, ref.id, err)
			continue
		}
		s.cfg.Logf("secrets: item %s/%d had no owner, so %s, its first reader, owns it now", ref.collection, ref.id, cl.program)
	}
}

func (s *Service) addOwner(ref itemRef, owner keyring.Owner) error {
	s.mu.Lock()
	c, ok := s.colls[ref.collection]
	s.mu.Unlock()
	if !ok {
		return errGone
	}
	return s.change(c, func(kr *keyring.Collection) error { return kr.AddOwner(ref.id, owner) }, nothingToAnnounce)
}

// confirmRead asks the user whether the reader may read ref, unless it may
// already, and remembers a yes: for the connection, or as an owner of the
// item.
func (r confirmedReader) confirmRead(ctx context.Context, s *Service, ref itemRef) bool {
	cl, sender := r.peer, r.sender
	s.mu.Lock()
	c, ok := s.colls[ref.collection]
	if !ok || c.kr.Locked() {
		s.mu.Unlock()
		return false
	}
	if r.mayReadLocked(s, c, ref.id) {
		s.mu.Unlock()
		return true
	}
	it, _ := c.kr.Item(ref.id)
	req := ReadRequest{Program: cl.program, PID: cl.pid, Item: it.Label, Collection: c.kr.Label(), Owners: it.Owners}
	s.mu.Unlock()
	answer, err := s.cfg.Prompter.ConfirmRead(ctx, req)
	if err != nil {
		s.logPromptErr("confirm a read of "+string(itemPath(ref.collection, ref.id)), err)
		return false
	}
	switch {
	case answer == AllowedAlways && cl.program != "":
		if err := s.addOwner(ref, cl.program); err != nil {
			s.cfg.Logf("secrets: always allow %s to read item %s/%d: %v", cl.program, ref.collection, ref.id, err)
			return false
		}
		return true
	case answer == AllowedOnce || answer == AllowedAlways:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.grants[string(sender)] == nil {
			s.grants[string(sender)] = map[itemRef]struct{}{}
		}
		s.grants[string(sender)][ref] = struct{}{}
		return true
	}
	return false
}

// dropGrantsLocked forgets every read the user allowed once of collection id.
func (s *Service) dropGrantsLocked(id string) {
	for sender, refs := range s.grants {
		for ref := range refs {
			if ref.collection == id {
				delete(refs, ref)
			}
		}
		if len(refs) == 0 {
			delete(s.grants, sender)
		}
	}
}
