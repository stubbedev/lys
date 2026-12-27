// Package logindtest is a fake systemd-logind on a private bus: the
// manager, the user's sessions on seat0, the calling user, the calls lys
// makes of them, and the signals logind sends.
package logindtest

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/uaccess"
)

// The seat every session of the fake is on.
const (
	Seat     logind.SeatID   = uaccess.DefaultSeat
	SeatPath dbus.ObjectPath = logind.ManagerPath + "/seat/" + uaccess.DefaultSeat
)

// The errors the fake answers a challenged call with: polkit's refusal
// of a call that may not prompt, and its refusal of a prompt the user
// dismissed.
const (
	ErrInteractiveAuthorizationRequired = dbusx.NameInteractiveAuthorizationRequired
	ErrAccessDenied                     = dbusx.NameAccessDenied
)

// Config is the user the fake serves, seen from the caller. Own is the
// session every calling process is in, "" for a caller in none (a
// service of the systemd user manager); Display is the user's display
// session, "" for none. They may be the same session.
//
// Can is what each Can method (CanSuspend, CanHibernate, ...) answers,
// keyed by the method's name; one not listed answers "yes".
type Config struct {
	Own     logind.SessionID
	Display logind.SessionID
	Can     map[string]string
	// Before258 has the fake lack what systemd 258 added to a session,
	// as the logind of Debian 13 does.
	Before258 bool
}

// Event is one entry of the fake's timeline.
type Event string

// The entries Events records, in the order they happen.
const (
	EventLock                 Event = "lock"
	EventLockedHint           Event = "locked-hint"
	EventUnlockedHint         Event = "unlocked-hint"
	EventIdleHint             Event = "idle-hint"
	EventActiveHint           Event = "active-hint"
	EventInhibit              Event = "inhibit"
	EventInhibitorReleased    Event = "inhibitor-released"
	EventSuspend              Event = "suspend"
	EventHibernate            Event = "hibernate"
	EventHybridSleep          Event = "hybrid-sleep"
	EventSuspendThenHibernate Event = "suspend-then-hibernate"
	EventReboot               Event = "reboot"
	EventPowerOff             Event = "poweroff"
)

// Call is one method call the fake answered, refused or not. Method is
// the interface's last name and the member, such as Manager.Suspend;
// Path is the object's real path, an alias resolved.
type Call struct {
	Method string
	Path   dbus.ObjectPath
	Args   []any
}

// Logind is the fake. Its manager resolves "auto" to Own, else Display,
// and "self" to Own; the /session/auto and /session/self aliases and
// /user/self are served likewise. Sessions start active, unlocked
// and not idle.
//
// The methods that have logind announce something (SetLockedHint,
// SetActive, PrepareForSleep, Lock, Unlock, PauseDevice, ResumeDevice)
// report a failure with t.Errorf and return false. Unlike t.Fatalf that
// is allowed on any goroutine of the test, so an OnLock hook may call
// them.
type Logind struct {
	// Bus is the private bus logind owns its name on.
	Bus *dbustest.Bus
	// Calls lists every method call, in order.
	Calls dbustest.Var[[]Call]
	// Events lists the locks, LockedHint and IdleHint changes,
	// inhibitors taken and released and power actions, in the order they
	// happened.
	Events dbustest.Var[[]Event]
	// Inhibitors counts the inhibitors held now.
	Inhibitors dbustest.Var[int]
	// OnLock runs after a Lock is recorded, as the lock screen answering
	// logind's Lock signal would, on a goroutine of its own; nil does
	// nothing. The fake waits for the hooks still running before its
	// connection closes at the end of the test.
	OnLock dbustest.Var[func()]

	can   map[string]string
	conn  *dbus.Conn
	reads *dbus.Lane

	before258 bool

	mu         sync.Mutex
	own        logind.SessionID
	displayed  logind.SessionID
	sessions   map[logind.SessionID]*session
	lidClosed  bool
	lidRead    func()
	refusals   map[string]*dbus.Error
	challenges map[string]chan Prompt
	sleeping   bool
	hooks      hooks
	ended      chan struct{}
}

// Prompt is one interactive call polkit asks the user about: the call
// waits until the test answers it, once, with Authorize or Deny.
type Prompt struct {
	// Method is the call waiting, such as Manager.PowerOff.
	Method string
	answer chan *dbus.Error
}

// Authorize is the user authenticating: the call goes on.
func (p Prompt) Authorize() { p.answer <- nil }

// Deny is the user dismissing the prompt: the call is refused with
// ErrAccessDenied.
func (p Prompt) Deny() {
	p.answer <- dbus.NewError(ErrAccessDenied, []any{"Access denied"})
}

// hooks are the OnLock hooks running now. Once the test is ending no
// more start, and those running are waited for while the fake's
// connection is still open: a hook that outlived its test would report
// to a testing.TB that has completed.
type hooks struct {
	mu      sync.Mutex
	ended   bool
	running sync.WaitGroup
}

func (h *hooks) run(hook func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.ended {
		h.running.Go(hook)
	}
}

func (h *hooks) wait() {
	h.mu.Lock()
	h.ended = true
	h.mu.Unlock()
	h.running.Wait()
}

type session struct {
	id     logind.SessionID
	path   dbus.ObjectPath
	active bool
	locked bool
	idle   bool

	unexports []func()
}

// Start runs the fake for cfg on a private bus of its own.
func Start(t testing.TB, cfg Config) *Logind {
	t.Helper()
	return Serve(t, dbustest.Start(t), cfg)
}

// StartUnit runs the fake as the system bus of a process the systemd
// user manager started: XDG_SESSION_ID unset for the test, and every
// D-Bus client the test runs dialling the fake for the system bus.
func StartUnit(t testing.TB, cfg Config) *Logind {
	t.Helper()
	t.Setenv(logind.SessionIDEnv, "")
	if err := os.Unsetenv(logind.SessionIDEnv); err != nil {
		t.Fatalf("logindtest: unset XDG_SESSION_ID: %v", err)
	}
	l := Start(t, cfg)
	l.Bus.UseAsSystemBus(t)
	return l
}

// Serve runs the fake for cfg on bus, which the test shares with other
// services, on a connection of its own.
func Serve(t testing.TB, bus *dbustest.Bus, cfg Config) *Logind {
	t.Helper()
	conn := bus.Conn(t)
	l := &Logind{Bus: bus, can: cfg.Can, before258: cfg.Before258, own: cfg.Own, displayed: cfg.Display, conn: conn, sessions: map[logind.SessionID]*session{}, refusals: map[string]*dbus.Error{}, challenges: map[string]chan Prompt{}, ended: make(chan struct{})}
	l.reads = dbusx.PropertyReads(conn)
	t.Cleanup(l.hooks.wait)
	t.Cleanup(func() { close(l.ended) })
	for _, id := range []logind.SessionID{cfg.Own, cfg.Display} {
		if id != "" {
			l.sessions[id] = &session{id: id, path: logind.SessionPath(id), active: true}
		}
	}
	exports := []struct {
		path  dbus.ObjectPath
		iface dbusx.Interface
	}{
		{logind.ManagerPath, dbusx.Interface{Name: logind.ManagerInterface, Methods: manager{l}, Properties: dbusx.Getters{"LidClosed": l.lidClosedNow}, Signals: []dbusx.SignalDecl{logind.PrepareForSleep, logind.SessionNew, logind.SessionRemoved}}},
		{SeatPath, dbusx.Interface{Name: logind.SeatInterface, Methods: seat{l}, Properties: dbusx.Getters{"Id": func() any { return string(Seat) }}}},
		{logind.SelfUserPath, dbusx.Interface{Name: logind.UserInterface, Methods: user{}, Properties: dbusx.Getters{"Display": l.display}}},
	}
	for _, e := range exports {
		if _, err := dbusx.Export(l.conn, e.path, e.iface); err != nil {
			t.Fatalf("logindtest: export %s: %v", e.path, err)
		}
	}
	paths := map[dbus.ObjectPath]*session{}
	for _, name := range []logind.SessionID{cfg.Own, cfg.Display, logind.AutoSession, logind.SelfSession} {
		if s := l.resolve(name); s != nil {
			paths[logind.SessionPath(name)] = s
		}
	}
	for path, s := range paths {
		if err := l.export(path, s); err != nil {
			t.Fatalf("logindtest: %v", err)
		}
	}
	l.ComeBack(t)
	return l
}

func (l *Logind) export(path dbus.ObjectPath, s *session) error {
	properties := dbusx.Getters{
		"Id":         func() any { return string(s.id) },
		"Active":     func() any { return l.state(func() bool { return s.active }) },
		"State":      func() any { return string(l.sessionState(s)) },
		"LockedHint": func() any { return l.state(func() bool { return s.locked }) },
		"IdleHint":   func() any { return l.state(func() bool { return s.idle }) },
		"Seat":       func() any { return objectRef{ID: string(Seat), Path: SeatPath} },
	}
	if !l.before258 {
		properties["LeaderPIDFDId"] = func() any { return uint64(1) }
	}
	unexport, err := dbusx.Export(l.conn, path, dbusx.Interface{
		Name:       logind.SessionInterface,
		Methods:    sessionObject{l, s},
		Properties: properties,
		Signals:    []dbusx.SignalDecl{logind.Lock, logind.Unlock, logind.PauseDevice, logind.ResumeDevice},
	})
	if err != nil {
		return fmt.Errorf("export %s: %w", path, err)
	}
	s.unexports = append(s.unexports, unexport)
	return nil
}

// Leave gives up logind's name, as logind does when it stops: its state
// stays for ComeBack.
func (l *Logind) Leave(t testing.TB) {
	t.Helper()
	if _, err := l.conn.ReleaseName(logind.BusName); err != nil {
		t.Errorf("logindtest: leave: %v", err)
	}
}

// ComeBack takes logind's name, as a logind that starts does.
func (l *Logind) ComeBack(t testing.TB) {
	t.Helper()
	if _, err := dbusx.Own(l.conn, logind.BusName); err != nil {
		t.Fatalf("logindtest: %v", err)
	}
}

// OpenDisplay opens session id, active, unlocked and not idle, makes it
// the user's display session and announces it with SessionNew.
func (l *Logind) OpenDisplay(t testing.TB, id logind.SessionID) bool {
	t.Helper()
	s := &session{id: id, path: logind.SessionPath(id), active: true}
	if err := l.export(s.path, s); err != nil {
		return sent(t, err)
	}
	l.mu.Lock()
	l.sessions[id], l.displayed = s, id
	l.mu.Unlock()
	return sent(t, l.send(func() error {
		return logind.SessionNew.Emit(l.conn, logind.ManagerPath, logind.SessionRef{ID: string(id), Path: s.path})
	}))
}

// CloseSession ends session id and announces it with SessionRemoved.
func (l *Logind) CloseSession(t testing.TB, id logind.SessionID) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error {
		for _, unexport := range s.unexports {
			unexport()
		}
		l.mu.Lock()
		delete(l.sessions, id)
		l.mu.Unlock()
		return l.send(func() error {
			return logind.SessionRemoved.Emit(l.conn, logind.ManagerPath, logind.SessionRef{ID: string(id), Path: s.path})
		})
	})
}

type objectRef struct {
	ID   string
	Path dbus.ObjectPath
}

func (l *Logind) display() any {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.sessions[l.displayed]; s != nil {
		return objectRef{ID: string(s.id), Path: s.path}
	}
	return objectRef{Path: "/"}
}

func (l *Logind) state(read func() bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return read()
}

func (l *Logind) sessionState(s *session) logind.SessionState {
	if l.state(func() bool { return s.active }) {
		return logind.StateActive
	}
	return logind.StateOnline
}

func (l *Logind) resolve(name logind.SessionID) *session {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch name {
	case logind.AutoSession:
		if s := l.sessions[l.own]; s != nil {
			return s
		}
		return l.sessions[l.displayed]
	case logind.SelfSession:
		return l.sessions[l.own]
	}
	return l.sessions[name]
}

// announce has the fake send what logind announces about session id,
// and reports whether it did.
func (l *Logind) announce(t testing.TB, id logind.SessionID, send func(*session) error) bool {
	t.Helper()
	l.mu.Lock()
	s := l.sessions[id]
	l.mu.Unlock()
	if s == nil {
		t.Errorf("logindtest: no session %q", id)
		return false
	}
	return sent(t, send(s))
}

// send has emit send a signal and waits for it: the fake's caller is a
// test, which reads what logind sent once the call returns.
func (l *Logind) send(emit func() error) error { return <-l.queue(emit) }

// queue has emit run between two reads, as logind's one thread orders them,
// and tells sent its error.
func (l *Logind) queue(emit func() error) (sent <-chan error) {
	done := make(chan error, 1)
	if err := l.reads.Run(func() { done <- emit() }); err != nil {
		done <- fmt.Errorf("send a signal: %w", err)
	}
	return done
}

// changing has a func for send run change, which returns the properties of
// iface at path it changed, and announce them.
func (l *Logind) changing(path dbus.ObjectPath, iface string, change func() map[string]any) (emit func() error) {
	return func() error {
		changed := map[string]dbus.Variant{}
		for name, v := range change() {
			changed[name] = dbus.MakeVariant(v)
		}
		return dbusxtest.EmitPropertiesChanged(l.conn, path, dbusx.ChangedProperties{Interface: iface, Changed: changed, Invalidated: []string{}})
	}
}

func sent(t testing.TB, err error) bool {
	t.Helper()
	if err != nil {
		t.Errorf("logindtest: %v", err)
	}
	return err == nil
}

// Refuse makes every later call of method (such as Manager.Suspend)
// fail with err; nil answers it again.
func (l *Logind) Refuse(method string, err *dbus.Error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err == nil {
		delete(l.refusals, method)
		return
	}
	l.refusals[method] = err
}

// Challenge makes every later call of method (such as Manager.PowerOff)
// need authentication, as polkit does with another user logged in: a
// call that may not prompt is refused with
// ErrInteractiveAuthorizationRequired, and an interactive one is handed
// to the test on the channel as a Prompt and waits for its answer, or
// for the test to end.
func (l *Logind) Challenge(method string) <-chan Prompt {
	prompts := make(chan Prompt)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.challenges[method] = prompts
	return prompts
}

func (l *Logind) authorize(method string, interactive bool) *dbus.Error {
	l.mu.Lock()
	prompts := l.challenges[method]
	l.mu.Unlock()
	if prompts == nil {
		return nil
	}
	if !interactive {
		return dbus.NewError(ErrInteractiveAuthorizationRequired, []any{"Interactive authentication required."})
	}
	p := Prompt{Method: method, answer: make(chan *dbus.Error, 1)}
	unanswered := dbus.NewError(ErrAccessDenied, []any{"The test ended before the prompt was answered"})
	select {
	case prompts <- p:
	case <-l.ended:
		return unanswered
	}
	select {
	case err := <-p.answer:
		return err
	case <-l.ended:
		return unanswered
	}
}

// enterPower is enter for a power action, which polkit authorises.
func (l *Logind) enterPower(method string, interactive bool) *dbus.Error {
	if err := l.enter(logind.ManagerPath, method, interactive); err != nil {
		return err
	}
	return l.authorize(method, interactive)
}

// CallsTo lists the calls of method, in order.
func (l *Logind) CallsTo(method string) []Call {
	var out []Call
	for _, c := range l.Calls.Load() {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// Methods lists the methods called, in order.
func (l *Logind) Methods() []string {
	calls := l.Calls.Load()
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = c.Method
	}
	return out
}

func (l *Logind) enter(path dbus.ObjectPath, method string, args ...any) *dbus.Error {
	l.Calls.Update(func(calls []Call) []Call {
		return append(calls, Call{Method: method, Path: path, Args: args})
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.refusals[method]
}

func (l *Logind) record(event Event) {
	l.Events.Update(func(events []Event) []Event { return append(events, event) })
}

// SetLockedHint changes session id's LockedHint and announces it with
// PropertiesChanged, as logind does when the lock screen sets it.
func (l *Logind) SetLockedHint(t testing.TB, id logind.SessionID, locked bool) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error { return l.setLockedHint(s, locked) })
}

func (l *Logind) setLockedHint(s *session, locked bool) error {
	event := EventUnlockedHint
	if locked {
		event = EventLockedHint
	}
	return l.changeSession(s, "LockedHint", locked, func() {
		s.locked = locked
		l.record(event)
	})
}

func (l *Logind) setIdleHint(s *session, idle bool) error {
	event := EventActiveHint
	if idle {
		event = EventIdleHint
	}
	return l.changeSession(s, "IdleHint", idle, func() {
		s.idle = idle
		l.record(event)
	})
}

// changeSession runs set under the fake's lock and announces that
// property name of s is now v, after the replies to every read of the
// older value.
func (l *Logind) changeSession(s *session, name string, v any, set func()) error {
	return l.send(l.changing(s.path, logind.SessionInterface, func() map[string]any {
		l.mu.Lock()
		defer l.mu.Unlock()
		set()
		return map[string]any{name: v}
	}))
}

// SetLidClosed sets the lid state the Manager's LidClosed reports.
func (l *Logind) SetLidClosed(closed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lidClosed = closed
}

// SwitchLid sets the lid state and announces it with PropertiesChanged,
// as logind does when the lid switch moves: a read that took the older
// state is answered before the signal goes out.
func (l *Logind) SwitchLid(t testing.TB, closed bool) bool {
	t.Helper()
	return sent(t, l.send(l.switching(closed)))
}

func (l *Logind) switching(closed bool) (emit func() error) {
	return l.changing(logind.ManagerPath, logind.ManagerInterface, func() map[string]any {
		l.SetLidClosed(closed)
		return map[string]any{"LidClosed": closed}
	})
}

// AnnounceManagerProperty has logind announce, with PropertiesChanged,
// that property name of the manager changed to v, whatever v is and
// without changing the manager.
func (l *Logind) AnnounceManagerProperty(t testing.TB, name string, v any) bool {
	t.Helper()
	return sent(t, l.send(l.changing(logind.ManagerPath, logind.ManagerInterface, func() map[string]any {
		return map[string]any{name: v}
	})))
}

func (l *Logind) lidClosedNow() any {
	l.mu.Lock()
	closed, read := l.lidClosed, l.lidRead
	l.mu.Unlock()
	if read != nil {
		read()
	}
	return closed
}

// SetActive changes whether session id is in the foreground and
// announces it with PropertiesChanged, as logind does on a VT switch.
func (l *Logind) SetActive(t testing.TB, id logind.SessionID, active bool) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error { return l.setActive(s, active) })
}

func (l *Logind) setActive(s *session, active bool) error {
	return l.changeSession(s, "Active", active, func() { s.active = active })
}

// AnnounceProperty has logind announce, with PropertiesChanged, that
// property name of session id changed to v, whatever v is and without
// changing the session: a LockedHint that is no boolean is what a
// reader must report rather than take for a hint.
func (l *Logind) AnnounceProperty(t testing.TB, id logind.SessionID, name string, v any) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error { return l.changeSession(s, name, v, func() {}) })
}

// PrepareForSleep emits the manager's PrepareForSleep(start), as logind
// does around a sleep someone else asked for.
func (l *Logind) PrepareForSleep(t testing.TB, start bool) bool {
	t.Helper()
	l.mu.Lock()
	l.sleeping = start
	l.mu.Unlock()
	return sent(t, l.send(func() error {
		return logind.PrepareForSleep.Emit(l.conn, logind.ManagerPath, logind.Sleep{Start: start})
	}))
}

// Lock emits session id's Lock signal, as `loginctl lock-session` has
// logind do.
func (l *Logind) Lock(t testing.TB, id logind.SessionID) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error {
		return l.send(func() error { return logind.Lock.Emit(l.conn, s.path, logind.Locked{}) })
	})
}

// Unlock emits session id's Unlock signal, as `loginctl unlock-session`
// has logind do.
func (l *Logind) Unlock(t testing.TB, id logind.SessionID) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error {
		return l.send(func() error { return logind.Unlock.Emit(l.conn, s.path, logind.Unlocked{}) })
	})
}

// PauseDevice emits session id's PauseDevice for d.
func (l *Logind) PauseDevice(t testing.TB, id logind.SessionID, d logind.Device, kind logind.PauseKind) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error {
		return l.send(func() error {
			return logind.PauseDevice.Emit(l.conn, s.path, logind.DevicePaused{Major: d.Major, Minor: d.Minor, Kind: kind})
		})
	})
}

// ResumeDevice emits session id's ResumeDevice for d, carrying a
// descriptor of /dev/null.
func (l *Logind) ResumeDevice(t testing.TB, id logind.SessionID, d logind.Device) bool {
	t.Helper()
	return l.announce(t, id, func(s *session) error {
		f, err := os.Open(os.DevNull)
		if err != nil {
			return fmt.Errorf("open the device stand-in: %w", err)
		}
		defer func() { _ = f.Close() }()
		return l.send(func() error {
			return logind.ResumeDevice.Emit(l.conn, s.path, logind.DeviceResumed{Major: d.Major, Minor: d.Minor, FD: dbus.UnixFD(intconv.Must[int32](f.Fd()))})
		})
	})
}

func failed(err error) *dbus.Error { return dbus.MakeFailedError(err) }

type manager struct{ l *Logind }

func (m manager) GetSession(name string) (dbus.ObjectPath, *dbus.Error) {
	if err := m.l.enter(logind.ManagerPath, "Manager.GetSession", name); err != nil {
		return "", err
	}
	s := m.l.resolve(logind.SessionID(name))
	if s == nil {
		return "", dbus.NewError(logind.ErrNoSuchSession, []any{"No session '" + name + "' known"})
	}
	return s.path, nil
}

func (m manager) GetSessionByPID(pid uint32) (dbus.ObjectPath, *dbus.Error) {
	if err := m.l.enter(logind.ManagerPath, "Manager.GetSessionByPID", pid); err != nil {
		return "", err
	}
	s := m.l.resolve(logind.SelfSession)
	if s == nil {
		return "", dbus.NewError(logind.ErrNoSessionForPID, []any{"PID does not belong to any known session"})
	}
	return s.path, nil
}

func (m manager) LockSession(name string) *dbus.Error {
	if err := m.l.enter(logind.ManagerPath, "Manager.LockSession", name); err != nil {
		return err
	}
	s := m.l.resolve(logind.SessionID(name))
	if s == nil {
		return dbus.NewError(logind.ErrNoSuchSession, []any{"No session '" + name + "' known"})
	}
	return m.l.lock(s)
}

func (m manager) ActivateSession(name string) *dbus.Error {
	if err := m.l.enter(logind.ManagerPath, "Manager.ActivateSession", name); err != nil {
		return err
	}
	target := m.l.resolve(logind.SessionID(name))
	if target == nil {
		return dbus.NewError(logind.ErrNoSuchSession, []any{"No session '" + name + "' known"})
	}
	m.l.mu.Lock()
	sessions := slices.SortedFunc(maps.Values(m.l.sessions), func(a, b *session) int { return cmp.Compare(a.id, b.id) })
	m.l.mu.Unlock()
	var errs []error
	for _, s := range sessions {
		active := s == target
		if m.l.state(func() bool { return s.active }) != active {
			errs = append(errs, m.l.setActive(s, active))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return failed(err)
	}
	return nil
}

func (m manager) Suspend(interactive bool) *dbus.Error {
	return m.sleep("Manager.Suspend", EventSuspend, interactive)
}

func (m manager) Hibernate(interactive bool) *dbus.Error {
	return m.sleep("Manager.Hibernate", EventHibernate, interactive)
}

func (m manager) HybridSleep(interactive bool) *dbus.Error {
	return m.sleep("Manager.HybridSleep", EventHybridSleep, interactive)
}

func (m manager) SuspendThenHibernate(interactive bool) *dbus.Error {
	return m.sleep("Manager.SuspendThenHibernate", EventSuspendThenHibernate, interactive)
}

func (m manager) sleep(method string, event Event, interactive bool) *dbus.Error {
	if err := m.l.enterPower(method, interactive); err != nil {
		return err
	}
	m.l.mu.Lock()
	if m.l.sleeping {
		m.l.mu.Unlock()
		return dbus.NewError(logind.ErrOperationInProgress, []any{"There's already a shutdown or sleep operation in progress"})
	}
	m.l.sleeping = true
	m.l.mu.Unlock()
	m.l.record(event)
	if err := m.l.send(func() error {
		return logind.PrepareForSleep.Emit(m.l.conn, logind.ManagerPath, logind.Sleep{Start: true})
	}); err != nil {
		return failed(err)
	}
	return nil
}

func (m manager) CanSuspend() (string, *dbus.Error) { return m.can("CanSuspend") }

func (m manager) CanHibernate() (string, *dbus.Error) { return m.can("CanHibernate") }

func (m manager) CanHybridSleep() (string, *dbus.Error) { return m.can("CanHybridSleep") }

func (m manager) CanSuspendThenHibernate() (string, *dbus.Error) {
	return m.can("CanSuspendThenHibernate")
}

func (m manager) CanReboot() (string, *dbus.Error) { return m.can("CanReboot") }

func (m manager) CanPowerOff() (string, *dbus.Error) { return m.can("CanPowerOff") }

func (m manager) can(method string) (string, *dbus.Error) {
	if err := m.l.enter(logind.ManagerPath, "Manager."+method); err != nil {
		return "", err
	}
	if answer, ok := m.l.can[method]; ok {
		return answer, nil
	}
	return "yes", nil
}

func (m manager) Reboot(interactive bool) *dbus.Error {
	if err := m.l.enterPower("Manager.Reboot", interactive); err != nil {
		return err
	}
	m.l.record(EventReboot)
	return nil
}

func (m manager) PowerOff(interactive bool) *dbus.Error {
	if err := m.l.enterPower("Manager.PowerOff", interactive); err != nil {
		return err
	}
	m.l.record(EventPowerOff)
	return nil
}

var inhibitable = []string{"shutdown", "sleep", "idle", "handle-power-key", "handle-suspend-key", "handle-hibernate-key", "handle-lid-switch"}

func (m manager) Inhibit(what, who, why, mode string) (*os.File, *dbus.Error) {
	if err := m.l.enter(logind.ManagerPath, "Manager.Inhibit", what, who, why, mode); err != nil {
		return nil, err
	}
	for w := range strings.SplitSeq(what, ":") {
		if !slices.Contains(inhibitable, w) {
			return nil, dbusx.InvalidArgs("Invalid what specification " + what)
		}
	}
	if mode != "block" && mode != "delay" {
		return nil, dbusx.InvalidArgs("Invalid mode specification " + mode)
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, failed(err)
	}
	m.l.Inhibitors.Update(func(n int) int { return n + 1 })
	m.l.record(EventInhibit)
	go func() {
		_, _ = io.Copy(io.Discard, r)
		_ = r.Close()
		m.l.Inhibitors.Update(func(n int) int { return n - 1 })
		m.l.record(EventInhibitorReleased)
	}()
	return w, nil
}

func (l *Logind) lock(s *session) *dbus.Error {
	l.record(EventLock)
	if err := l.send(func() error { return logind.Lock.Emit(l.conn, s.path, logind.Locked{}) }); err != nil {
		return failed(err)
	}
	if hook := l.OnLock.Load(); hook != nil {
		l.hooks.run(hook)
	}
	return nil
}

type sessionObject struct {
	l *Logind
	s *session
}

func (o sessionObject) enter(method string, args ...any) *dbus.Error {
	return o.l.enter(o.s.path, "Session."+method, args...)
}

func (o sessionObject) Terminate() *dbus.Error {
	return o.enter("Terminate")
}

func (o sessionObject) Lock() *dbus.Error {
	if err := o.enter("Lock"); err != nil {
		return err
	}
	return o.l.lock(o.s)
}

func (o sessionObject) SetLockedHint(locked bool) *dbus.Error {
	if err := o.enter("SetLockedHint", locked); err != nil {
		return err
	}
	if err := o.l.setLockedHint(o.s, locked); err != nil {
		return failed(err)
	}
	return nil
}

func (o sessionObject) SetIdleHint(idle bool) *dbus.Error {
	if err := o.enter("SetIdleHint", idle); err != nil {
		return err
	}
	if err := o.l.setIdleHint(o.s, idle); err != nil {
		return failed(err)
	}
	return nil
}

func (o sessionObject) SetBrightness(subsystem, name string, value uint32) *dbus.Error {
	if err := o.enter("SetBrightness", subsystem, name, value); err != nil {
		return err
	}
	if subsystem != kernfs.Backlight && subsystem != kernfs.LEDs {
		return dbusx.InvalidArgs("Subsystem type " + subsystem + " not supported")
	}
	return nil
}

func (o sessionObject) TakeControl(force bool) *dbus.Error {
	return o.enter("TakeControl", force)
}

func (o sessionObject) ReleaseControl() *dbus.Error {
	return o.enter("ReleaseControl")
}

func (o sessionObject) TakeDevice(major, minor uint32) (*os.File, bool, *dbus.Error) {
	if err := o.enter("TakeDevice", major, minor); err != nil {
		return nil, false, err
	}
	f, err := os.Open(os.DevNull)
	if err != nil {
		return nil, false, failed(err)
	}
	return f, !o.l.state(func() bool { return o.s.active }), nil
}

func (o sessionObject) ReleaseDevice(major, minor uint32) *dbus.Error {
	return o.enter("ReleaseDevice", major, minor)
}

func (o sessionObject) PauseDeviceComplete(major, minor uint32) *dbus.Error {
	return o.enter("PauseDeviceComplete", major, minor)
}

type seat struct{ l *Logind }

func (s seat) SwitchTo(vt uint32) *dbus.Error {
	if err := s.l.enter(SeatPath, "Seat.SwitchTo", vt); err != nil {
		return err
	}
	if vt == 0 {
		return dbusx.InvalidArgs("Invalid virtual terminal")
	}
	return nil
}

type user struct{}
