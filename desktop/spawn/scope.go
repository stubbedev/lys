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

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/dbusx"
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

// On is a Spawner for a process that has a session bus connection, or makes
// one when it is first needed: session gives it, and it stays the caller's.
func On(session func(context.Context) (*dbus.Conn, error)) *Spawner {
	return &Spawner{scopes: &scopeMover{timeout: scopeTimeout, given: session}}
}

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
		if err := s.scopes.move(Scope{Launcher: identity.Name, Name: name, PID: pid, Slice: slice}); err != nil {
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

// SessionBus is the connection that the scope moves ask on.
func (s *Spawner) SessionBus(ctx context.Context) (*dbus.Conn, error) { return s.scopes.session(ctx) }

type scopeMover struct {
	timeout time.Duration
	given   func(context.Context) (*dbus.Conn, error)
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

func (s *scopeMover) move(sc Scope) error {
	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	conn, err := s.session(ctx)
	if err != nil {
		return err
	}
	err = intoScope(ctx, conn, sc)
	if err == nil || conn.Connected() || ctx.Err() != nil {
		return err
	}
	conn, err = s.session(ctx)
	if err != nil {
		return err
	}
	return intoScope(ctx, conn, sc)
}

func (s *scopeMover) session(ctx context.Context) (*dbus.Conn, error) {
	if s.given != nil {
		return s.given(ctx)
	}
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

func intoScope(ctx context.Context, conn *dbus.Conn, sc Scope) error {
	running, err := dbusx.HasOwner(ctx, conn, systemd1.BusName)
	if err != nil {
		return fmt.Errorf("look up the systemd user manager: %w", err)
	}
	if !running {
		return nil
	}
	return StartScope(ctx, conn, sc)
}

// Scope is the transient unit a process runs in: Launcher started PID
// as Name, and it runs under Slice.
type Scope struct {
	Launcher, Name string
	PID            int
	Slice          Slice
}

// StartScope asks the systemd user manager on conn to move sc's process
// into sc, named by its unit, collected once it ends.
func StartScope(ctx context.Context, conn *dbus.Conn, sc Scope) error {
	pid, slice := sc.PID, sc.Slice
	if slice < AppSlice || slice > SessionSlice {
		return fmt.Errorf("start a scope for pid %d: %v is not a slice", pid, slice)
	}
	unit := sc.unit()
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

// unit is the scope's unit name: <slice>-<launcher>-<name>-<pid>.scope,
// app-… for an application and session-… for a session component,
// launcher and the base name of name escaped as systemd-escape does.
func (sc Scope) unit() string {
	return sliceStems[sc.Slice] + "-" + escapeUnit(sc.Launcher) + "-" + escapeUnit(filepath.Base(sc.Name)) + "-" + strconv.Itoa(sc.PID) + ".scope"
}

// AppOf is the app that a process belongs to, "" for none, from its
// /proc/<pid>/cgroup: the id in the name of a unit that a desktop started an
// app in, app-<launcher>-<id>-<random>.scope or app-<launcher>-<id>@<random>.service.
func AppOf(cgroup string) string {
	for line := range strings.Lines(cgroup) {
		path, ok := strings.CutPrefix(strings.TrimSpace(line), "0::")
		if !ok {
			continue
		}
		unit := filepath.Base(path)
		name, scope := strings.CutSuffix(unit, ".scope")
		if scope {
			name = name[:max(strings.LastIndexByte(name, '-'), 0)]
		} else {
			name, _, _ = strings.Cut(strings.TrimSuffix(unit, ".service"), "@")
		}
		if strings.HasPrefix(name, sliceStems[AppSlice]+"-") {
			return unescapeUnit(name[strings.LastIndexByte(name, '-')+1:])
		}
	}
	return ""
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

func unescapeUnit(s string) string {
	const mark, digits = `\x`, 2
	var b strings.Builder
	for {
		plain, escaped, found := strings.Cut(s, mark)
		b.WriteString(plain)
		if !found {
			return b.String()
		}
		code, err := strconv.ParseUint(escaped[:min(digits, len(escaped))], 16, 8)
		if err != nil || len(escaped) < digits {
			b.WriteString(mark)
			s = escaped
			continue
		}
		b.WriteByte(byte(code))
		s = escaped[digits:]
	}
}
