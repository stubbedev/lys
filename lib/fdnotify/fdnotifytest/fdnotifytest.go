// Package fdnotifytest is a fake notification daemon for a test's private
// bus: it plays what the user would press and records what it was asked.
package fdnotifytest

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// DaemonID is the id the fake daemon answers every Notify with.
const DaemonID uint32 = 9

// daemonPlay is the daemon's own method that plays the script: Notify
// calls it on the daemon itself, and since both run in arrival order,
// it runs once Notify's reply is on the bus.
const daemonPlay = "Play"

// Signal is a signal the daemon emits.
type Signal struct {
	member string
	body   []any
}

// Emit is the daemon's signal member with body, which need not be what
// the specification says the member carries.
func Emit(member string, body ...any) Signal { return Signal{member: member, body: body} }

// Daemon is a fake notification daemon: it answers Notify with DaemonID
// and then plays Script, as a user clicking (or ignoring) the buttons
// would, and records what it was asked.
type Daemon struct {
	// Script is played once Notify's reply is on the bus.
	Script []Signal
	// Early is played before Notify is answered: what the daemon said
	// of a notification that had the id before this one.
	Early []Signal
	// Forged is played by Impostor, another peer, ahead of the script.
	Forged   []Signal
	Impostor *dbus.Conn

	conn     *dbus.Conn
	mu       sync.Mutex
	notified []Notified
	closed   []uint32
}

// Notified is one Notify call as the daemon received it.
type Notified struct {
	AppName string
	Icon    string
	Summary string
	Body    string
	Actions []string
	Hints   map[string]dbus.Variant
	Timeout int32
}

// StartDaemon is a private bus with a daemon playing script on it.
func StartDaemon(t *testing.T, script ...Signal) (*dbustest.Bus, *Daemon) {
	t.Helper()
	bus := dbustest.Start(t)
	d := &Daemon{Script: script}
	d.Serve(t, bus)
	return bus, d
}

// Serve puts d, set up as the test wants it, on bus as the notification
// daemon.
func (d *Daemon) Serve(t *testing.T, bus *dbustest.Bus) {
	t.Helper()
	d.ServeOn(t, bus.Conn(t))
}

// ServeOn is Serve on a connection the test uses itself.
func (d *Daemon) ServeOn(t *testing.T, conn *dbus.Conn) {
	t.Helper()
	d.conn = conn
	d.conn.DispatchInOrder(fdnotify.Interface, strings.TrimPrefix(fdnotify.NotifyMethod, fdnotify.Interface+"."), daemonPlay)
	if err := d.conn.Export(daemonServer{d}, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if _, err := d.conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
}

// Notifications are the Notify calls the daemon answered, in order.
func (d *Daemon) Notifications() []Notified {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.notified)
}

// Last is the last Notify call the daemon answered.
func (d *Daemon) Last(t *testing.T) Notified {
	t.Helper()
	got := d.Notifications()
	if len(got) == 0 {
		t.Fatal("the daemon was not notified")
	}
	return got[len(got)-1]
}

// Closes are the ids the daemon was asked to close, in order.
func (d *Daemon) Closes() []uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.closed)
}

func emit(conn *dbus.Conn, sigs []Signal) {
	for _, sig := range sigs {
		_ = conn.Emit(fdnotify.Path, fdnotify.Interface+"."+sig.member, sig.body...)
	}
}

// daemonServer is the daemon's face on the bus, its methods only.
type daemonServer struct{ d *Daemon }

func (s daemonServer) CloseNotification(id uint32) *dbus.Error {
	s.d.mu.Lock()
	s.d.closed = append(s.d.closed, id)
	s.d.mu.Unlock()
	return nil
}

func (s daemonServer) Notify(app string, _ uint32, icon, summary, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	d := s.d
	d.mu.Lock()
	d.notified = append(d.notified, Notified{AppName: app, Icon: icon, Summary: summary, Body: body, Actions: actions, Hints: hints, Timeout: timeout})
	d.mu.Unlock()
	emit(d.conn, d.Early)
	if call := d.conn.Object(d.conn.Names()[0], fdnotify.Path).Go(fdnotify.Interface+"."+daemonPlay, dbus.FlagNoReplyExpected, nil); call.Err != nil {
		return 0, dbus.MakeFailedError(call.Err)
	}
	return DaemonID, nil
}

func (s daemonServer) Play() *dbus.Error {
	d := s.d
	if d.Impostor != nil {
		emit(d.Impostor, d.Forged)
		_ = d.Impostor.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err
	}
	emit(d.conn, d.Script)
	return nil
}
