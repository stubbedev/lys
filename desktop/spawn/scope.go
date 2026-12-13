package spawn

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/isolation"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const scopeTimeout = 5 * time.Second

// Spawner starts a process's commands, each in a session and a systemd
// scope of its own. It keeps the session bus connection the scope
// moves ask on, so a process makes one and starts everything through
// it.
type Spawner struct{ scopes *scopeMover }

// New is a Spawner whose scope moves open a session bus connection of
// their own when first needed (MoveScopesOn hands it one instead).
func New() *Spawner { return &Spawner{scopes: &scopeMover{timeout: scopeTimeout}} }

// Slice is the systemd user slice a scope runs under: AppSlice for the
// user's applications, SessionSlice for the session's own components.
type Slice uint8

// The slices a scope runs under.
const (
	AppSlice Slice = iota + 1
	SessionSlice
)

var sliceStems = [...]string{AppSlice: "app", SessionSlice: "session"}

// String is the slice's unit name.
func (s Slice) String() string {
	if s < AppSlice || s > SessionSlice {
		return fmt.Sprintf("Slice(%d)", uint8(s))
	}
	return sliceStems[s] + ".slice"
}

// Detached starts cmd with no stdio in a session and a systemd scope of its
// own under AppSlice, named for name, and reaps it in the background.
func (s *Spawner) Detached(cmd *exec.Cmd, name string) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := s.Scoped(cmd, name, AppSlice); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Scoped starts cmd in a session of its own and asks for its scope under
// slice in the background, for the caller to wait on; the error is a
// failure to start, or a test binary lib/testhome did not isolate, whose
// programs and session bus would be the host's.
func (s *Spawner) Scoped(cmd *exec.Cmd, name string, slice Slice) error {
	if err := isolation.Check(); err != nil {
		return fmt.Errorf("spawn: start %s: %w", name, err)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	s.scopes.moves.Go(func() {
		if err := s.scopes.move(pid, name, slice); err != nil {
			log.Printf("spawn: %s runs in the shell's cgroup and stops with it: %v", name, err)
		}
	})
	return nil
}

// Settle waits for the scope moves of every command started so far to
// end, each within its own deadline: for a program that exits once it
// started them, so they are in scopes of their own before it ends.
func (s *Spawner) Settle() { s.scopes.moves.Wait() }

// MoveScopesOn has the scope moves of the commands s starts from now on
// ask on conn, a session bus connection the process already holds,
// instead of on a connection of their own. Should conn close, the next
// move opens one.
func (s *Spawner) MoveScopesOn(conn *dbus.Conn) { s.scopes.use(conn) }

type scopeMover struct {
	timeout time.Duration
	moves   sync.WaitGroup

	mu      sync.Mutex
	conn    *dbus.Conn
	ownConn bool
}

func (s *scopeMover) use(conn *dbus.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ownConn {
		_ = s.conn.Close()
	}
	s.conn, s.ownConn = conn, false
}

func (s *scopeMover) move(pid int, name string, slice Slice) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	conn, err := s.session(ctx)
	if err != nil {
		return err
	}
	err = intoScope(ctx, conn, pid, name, slice)
	if err == nil || conn.Connected() || ctx.Err() != nil {
		return err
	}
	conn, err = s.session(ctx)
	if err != nil {
		return err
	}
	return intoScope(ctx, conn, pid, name, slice)
}

func (s *scopeMover) session(ctx context.Context) (*dbus.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil && s.conn.Connected() {
		return s.conn, nil
	}
	life, closeConn := context.WithCancel(context.Background())
	giveUp := context.AfterFunc(ctx, closeConn)
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(life))
	if !giveUp() || err != nil {
		closeConn()
		return nil, fmt.Errorf("session bus: %w", errors.Join(err, ctx.Err()))
	}
	s.conn, s.ownConn = conn, true
	return conn, nil
}

func intoScope(ctx context.Context, conn *dbus.Conn, pid int, name string, slice Slice) error {
	var running bool
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, systemd1.BusName).Store(&running); err != nil {
		return fmt.Errorf("look up the systemd user manager: %w", err)
	}
	if !running {
		return nil
	}
	return StartScope(ctx, conn, shellLauncher, name, pid, slice)
}

// StartScope asks the systemd user manager on conn to move pid, which
// launcher started as name, into a scope of its own under slice, named by
// scopeName, that is collected once it ends.
func StartScope(ctx context.Context, conn *dbus.Conn, launcher, name string, pid int, slice Slice) error {
	if slice < AppSlice || slice > SessionSlice {
		return fmt.Errorf("start a scope for pid %d: %v is not a slice", pid, slice)
	}
	unit := scopeName(launcher, name, pid, slice)
	unitPID, err := intconv.Exact[uint32](pid)
	if err != nil {
		return fmt.Errorf("pid %d: %w", pid, err)
	}
	props := []struct {
		Name  string
		Value dbus.Variant
	}{
		{"PIDs", dbus.MakeVariant([]uint32{unitPID})},
		{"Slice", dbus.MakeVariant(slice.String())},
		{"CollectMode", dbus.MakeVariant("inactive-or-failed")},
	}
	aux := []struct {
		Name  string
		Props []struct {
			Name  string
			Value dbus.Variant
		}
	}{}
	if err := systemd1.Manager(conn).CallWithContext(ctx, systemd1.ManagerInterface+".StartTransientUnit", 0, unit, "fail", props, aux).Err; err != nil {
		return fmt.Errorf("start the scope %s for pid %d: %w", unit, pid, err)
	}
	return nil
}

const shellLauncher = "lys-shell"

// scopeName is the unit a process launcher started runs in under slice:
// <slice>-<launcher>-<name>-<pid>.scope, app-… for an application and
// session-… for a session component, launcher and the base name of name
// escaped as systemd-escape does.
func scopeName(launcher, name string, pid int, slice Slice) string {
	return sliceStems[slice] + "-" + escapeUnit(launcher) + "-" + escapeUnit(filepath.Base(name)) + "-" + strconv.Itoa(pid) + ".scope"
}

// Program is the program a shell command line names: its first word, or
// "" for a blank line.
func Program(command string) string {
	for program := range strings.FieldsSeq(command) {
		return program
	}
	return ""
}

func escapeUnit(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		keep := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' && i > 0
		if keep {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, `\x%02x`, c)
		}
	}
	return b.String()
}
