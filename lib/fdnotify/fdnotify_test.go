package fdnotify_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/icons/stock"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type posted struct {
	app, icon, summary, body string
	replaces                 uint32
	actions                  []string
	hints                    map[string]dbus.Variant
	timeout                  int32
}

type daemon struct {
	got    chan posted
	closed chan uint32
}

func (d daemon) Notify(app string, replaces uint32, icon, summary, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	d.got <- posted{app, icon, summary, body, replaces, actions, hints, timeout}
	return 7, nil
}

func (d daemon) CloseNotification(id uint32) *dbus.Error {
	d.closed <- id
	return nil
}

func (d daemon) GetCapabilities() ([]string, *dbus.Error) {
	return []string{"actions", "body-markup"}, nil
}

func serve(t *testing.T, bus *dbustest.Bus) daemon {
	t.Helper()
	conn := bus.Conn(t)
	d := daemon{got: make(chan posted, 1), closed: make(chan uint32, 1)}
	if err := conn.Export(d, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", fdnotify.Interface, reply, err)
	}
	return d
}

func requireServiceUnknown(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("without a daemon: %v, want an error containing %q", err, want)
	}
	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) || dbusErr.Name != dbusx.NameServiceUnknown {
		t.Errorf("error %v, want it to wrap the bus's ServiceUnknown", err)
	}
}

func TestNotifyHandsTheDaemonTheWholeMessage(t *testing.T) {
	bus := dbustest.Start(t)
	d := serve(t, bus)
	p, err := fdnotify.Notify(context.Background(), bus.Conn(t), fdnotify.Message{
		AppName:    "lys-shell",
		AppIcon:    stock.HelpAbout,
		Summary:    "Alice",
		Body:       "Lunch?",
		ReplacesID: 3,
		Actions:    []fdnotify.Action{{Key: "reply", Label: "Reply"}, {Key: "default", Label: "Open"}},
		Hints:      map[string]dbus.Variant{"urgency": dbus.MakeVariant(byte(2))},
		Timeout:    3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 7 || p.Sequence == 0 {
		t.Errorf("posted %+v, want the daemon's id 7 and the reply's sequence", p)
	}
	got := <-d.got
	if got.app != "lys-shell" || got.icon != stock.HelpAbout || got.summary != "Alice" || got.body != "Lunch?" || got.replaces != 3 || got.timeout != 3000 {
		t.Errorf("the daemon got %+v", got)
	}
	if want := []string{"reply", "Reply", "default", "Open"}; !slices.Equal(got.actions, want) {
		t.Errorf("actions = %q, want %q", got.actions, want)
	}
	if got.hints["urgency"].Value() != byte(2) {
		t.Errorf("hints = %v, want urgency 2", got.hints)
	}
}

func TestAnEmptyMessageSendsEmptyListsAndTheDaemonsExpiry(t *testing.T) {
	bus := dbustest.Start(t)
	d := serve(t, bus)
	if _, err := fdnotify.Notify(context.Background(), bus.Conn(t), fdnotify.Message{Summary: "s"}); err != nil {
		t.Fatal(err)
	}
	if got := <-d.got; got.timeout != -1 || got.actions == nil || len(got.actions) != 0 || got.hints == nil || len(got.hints) != 0 {
		t.Errorf("the daemon got %+v, want expiry -1 and empty actions and hints", got)
	}
}

func TestExpireTimeoutFollowsTheSpecification(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want int32
	}{
		{0, -1},
		{-time.Millisecond, 0},
		{-time.Hour, 0},
		{time.Microsecond, 1},
		{1500 * time.Millisecond, 1500},
		{time.Duration(1) << 62, 1<<31 - 1},
	} {
		if got := fdnotify.ExpireTimeout(c.d); got != c.want {
			t.Errorf("ExpireTimeout(%v) = %d, want %d", c.d, got, c.want)
		}
	}
}

func TestUrgencyIsTheSpecificationsByte(t *testing.T) {
	for b, want := range map[byte]fdnotify.Urgency{0: fdnotify.UrgencyLow, 1: fdnotify.UrgencyNormal, 2: fdnotify.UrgencyCritical} {
		if got := fdnotify.UrgencyFromByte(b); got != want || got.Byte() != b {
			t.Errorf("UrgencyFromByte(%d) = %v, sent as %d, want %v and back", b, got, got.Byte(), want)
		}
	}
	var unstated fdnotify.Urgency
	if got := fdnotify.UrgencyFromByte(9); got != fdnotify.UrgencyNormal || unstated != fdnotify.UrgencyNormal {
		t.Errorf("an unknown urgency = %v and an unstated one %v, want normal", got, unstated)
	}
}

func TestNotifyWithoutADaemonFailsNamingTheNotification(t *testing.T) {
	bus := dbustest.Start(t)
	_, err := fdnotify.Notify(context.Background(), bus.Conn(t), fdnotify.Message{Summary: "Copied the selection"})
	requireServiceUnknown(t, err, `notify "Copied the selection"`)
}

func TestCloseWithdrawsTheNotification(t *testing.T) {
	bus := dbustest.Start(t)
	d := serve(t, bus)
	if err := fdnotify.Close(context.Background(), bus.Conn(t), 7); err != nil {
		t.Fatal(err)
	}
	if got := <-d.closed; got != 7 {
		t.Errorf("closed %d, want 7", got)
	}
}

func TestCloseWithoutADaemonFailsNamingTheNotification(t *testing.T) {
	err := fdnotify.Close(context.Background(), dbustest.Start(t).Conn(t), 7)
	requireServiceUnknown(t, err, "close notification 7")
}

func TestCapabilitiesAreTheDaemons(t *testing.T) {
	bus := dbustest.Start(t)
	serve(t, bus)
	caps, err := fdnotify.Capabilities(context.Background(), bus.Conn(t))
	if err != nil || !slices.Equal(caps, []string{"actions", "body-markup"}) {
		t.Fatalf("Capabilities = %q, %v", caps, err)
	}
}

func TestCapabilitiesWithoutADaemonFail(t *testing.T) {
	_, err := fdnotify.Capabilities(context.Background(), dbustest.Start(t).Conn(t))
	requireUnowned(t, err)
}

func TestCapabilitiesNeverStartADaemon(t *testing.T) {
	bus := dbustest.Start(t, dbustest.Service{Name: fdnotify.Interface, Exec: []string{filepath.Join(t.TempDir(), "never-started")}})
	_, err := fdnotify.Capabilities(context.Background(), bus.Conn(t))
	requireUnowned(t, err)
}

func requireUnowned(t *testing.T, err error) {
	t.Helper()
	if !strings.Contains(fmt.Sprint(err), "notification daemon capabilities") || !dbusx.Unowned(err) {
		t.Fatalf("without a running daemon: %v, want the bus's answer that nobody owns %s", err, fdnotify.Interface)
	}
}
