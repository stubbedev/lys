package main

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
)

type posted struct {
	app, icon, summary, body string
	replaces                 uint32
	actions                  []string
	timeout                  int32
}

type notificationDaemon struct{ got chan posted }

func (d notificationDaemon) Notify(app string, replaces uint32, icon, summary, body string, actions []string, _ map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	d.got <- posted{app, icon, summary, body, replaces, actions, timeout}
	return 7, nil
}

func TestANotificationReachesTheDaemonOnTheSessionBus(t *testing.T) {
	bus := dbustest.Start(t)
	served := bus.Conn(t)
	d := notificationDaemon{got: make(chan posted, 1)}
	if err := served.Export(d, fdnotify.Path, fdnotify.Interface); err != nil {
		t.Fatal(err)
	}
	if reply, err := served.RequestName(fdnotify.Interface, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", fdnotify.Interface, reply, err)
	}
	bus.UseAsSessionBus(t)
	if err := notify("Copied the selection"); err != nil {
		t.Fatal(err)
	}
	if got := <-d.got; got.app != wmipc.Program || got.summary != "Copied the selection" || got.body != "" || got.icon != "" || got.replaces != 0 || len(got.actions) != 0 || got.timeout != -1 {
		t.Fatalf("the daemon got %+v", got)
	}
}

func TestANotificationWithoutADaemonFailsNamingIt(t *testing.T) {
	dbustest.Start(t).UseAsSessionBus(t)
	if err := notify("Copied the selection"); err == nil || !strings.Contains(err.Error(), `notify "Copied the selection"`) {
		t.Fatalf("a notification without a daemon returned %v, want an error naming it", err)
	}
}
