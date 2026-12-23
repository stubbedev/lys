package notify

import (
	"os"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

type classicDaemon struct{ sent chan uint32 }

func (d *classicDaemon) Notify(_ string, _ uint32, _, _, _ string, _ []string, _ map[string]dbus.Variant, _ int32) (uint32, *dbus.Error) {
	d.sent <- 7
	return 7, nil
}

func (d *classicDaemon) CloseNotification(uint32) *dbus.Error { return nil }

type portalDaemon struct{ sent chan string }

func (d *portalDaemon) AddNotification(id string, _ map[string]dbus.Variant) *dbus.Error {
	d.sent <- id
	return nil
}

func (d *portalDaemon) RemoveNotification(string) *dbus.Error { return nil }

func claim(t *testing.T, conn *dbus.Conn, name string) {
	t.Helper()
	if reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("claim %s: %v %v", name, reply, err)
	}
}

func TestClassicBroadcastSignalsArrive(t *testing.T) {
	bus := dbustest.Session(t)
	conn := bus.Conn(t)
	d := &classicDaemon{sent: make(chan uint32, 4)}
	if err := conn.ExportAll(d, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	claim(t, conn, fdnotify.Interface)
	n := New()
	defer n.Shutdown()
	actions, closes := make(chan string, 64), make(chan CloseReason, 64)
	n.OnAction(func(id, action string) { actions <- id + "/" + action })
	n.OnClosed(func(_ string, reason CloseReason) { closes <- reason })
	id := n.Notify(Notification{Title: "t"})
	waittest.For(t, d.sent, "the Notify call at the daemon")
	awaitClassicID(t, n, 7, true, "the notifier to take the daemon's reply id 7")
	if err := conn.Emit(fdnotify.Path, fdnotify.ActionInvoked.Name(), uint32(7), "open"); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, actions, "the daemon's ActionInvoked"); got != id+"/open" {
		t.Errorf("action = %q, want %q", got, id+"/open")
	}
	if err := conn.Emit(fdnotify.Path, fdnotify.NotificationClosed.Name(), uint32(7), uint32(ReasonDismissed)); err != nil {
		t.Fatal(err)
	}
	if reason := waittest.For(t, closes, "the daemon's NotificationClosed"); reason != ReasonDismissed {
		t.Errorf("reason = %d", reason)
	}
}

func TestPortalBroadcastSignalsArrive(t *testing.T) {
	bus := dbustest.Session(t)
	conn := bus.Conn(t)
	d := &portalDaemon{sent: make(chan string, 4)}
	if err := conn.ExportAll(d, portalrequest.Path, portalIface); err != nil {
		t.Fatal(err)
	}
	claim(t, conn, portalrequest.Name)
	n := New()
	defer n.Shutdown()
	actions := make(chan string, 64)
	n.OnAction(func(id, action string) { actions <- id + "/" + action })
	id := n.Notify(Notification{Title: "t"})
	waittest.For(t, d.sent, "the Notify call at the daemon")
	if err := conn.Emit(portalrequest.Path, portalActionInvoked.Name(), id, "open", []dbus.Variant{}); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, actions, "the portal's ActionInvoked"); got != id+"/open" {
		t.Errorf("action = %q, want %q", got, id+"/open")
	}
}

func TestClosedClassicNotificationIsForgotten(t *testing.T) {
	f := &fakeBus{owned: fdnotify.Interface, classic: 9}
	n := NewWithDial(func() (Bus, error) { return f, nil }, started)
	defer n.Shutdown()
	id := n.Notify(Notification{Title: "t"})
	n.Close(id)
	awaitMethod(t, f, fdnotify.CloseMethod)
	f.mu.Lock()
	routes := f.routes
	f.mu.Unlock()
	closed := make(chan struct{})
	n.OnClosed(func(string, CloseReason) { close(closed) })
	const daemon = ":1.9"
	sig := &dbus.Signal{Sender: daemon, Path: fdnotify.Path, Name: fdnotify.NotificationClosed.Name(), Body: []any{uint32(9), uint32(ReasonClosedByCall)}}
	if err := dbusx.Dispatch(sig, daemon, routes); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, closed, "the NotificationClosed callback")
	awaitClassicID(t, n, 9, false, "the closed notification to leave the id maps")
}

func awaitClassicID(t *testing.T, n *Notifier, id uint32, known bool, what string) {
	t.Helper()
	waittest.Until(t, func() bool { return (n.classicID(id) != "") == known }, what)
}

// Every signal the notifier is sent closes its descriptors: those the
// daemon appends to the spec's arguments, and those of an ActionInvoked
// another peer sends in the daemon's place, which fires nothing.
func TestSignalsCloseTheirDescriptors(t *testing.T) {
	bus := dbustest.Session(t)
	conn := bus.Conn(t)
	d := &classicDaemon{sent: make(chan uint32, 4)}
	if err := conn.ExportAll(d, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	claim(t, conn, fdnotify.Interface)
	impostor := bus.Conn(t)
	n := New()
	defer n.Shutdown()
	actions := make(chan string, 64)
	n.OnAction(func(_, action string) { actions <- action })
	n.Notify(Notification{Title: "t"})
	waittest.For(t, d.sent, "the Notify call at the daemon")
	awaitClassicID(t, n, 7, true, "the notifier to take the daemon's reply id 7")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(); _ = w.Close() }()
	fd := dbus.UnixFD(w.Fd())
	emit := func(from *dbus.Conn, action string, carried ...any) {
		t.Helper()
		if err := from.Emit(fdnotify.Path, fdnotify.ActionInvoked.Name(), append([]any{uint32(7), action}, carried...)...); err != nil {
			t.Error(err)
		}
	}
	await := func(want string) {
		t.Helper()
		if got := waittest.For(t, actions, "the daemon's ActionInvoked "+strconv.Quote(want)); got != want {
			t.Fatalf("action %q, want %q", got, want)
		}
	}
	fence := func(name string) {
		t.Helper()
		emit(conn, name)
		await(name)
	}
	fence("warm")
	before := fdtest.Own(t)
	const events = 16
	for range events {
		emit(impostor, "forged", fd)
	}
	if err := dbustest.RoundTrip(impostor); err != nil {
		t.Fatal(err)
	}
	for i := range events {
		want := "open" + strconv.Itoa(i)
		emit(conn, want, fd)
		await(want)
	}
	fence("settled")
	fdtest.RequireNoneBeyond(t, before, "the notifier read what the daemon and another peer sent")
}
