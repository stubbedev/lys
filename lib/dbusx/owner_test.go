package dbusx_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// A watched name that gains an owner after the watch began, and again
// after a restart, runs appeared each time; another name, and the
// owner leaving, run nothing.
func TestWatchOwnerSeesALateService(t *testing.T) {
	bus := dbustest.Start(t)
	client := bus.Conn(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	appeared := make(chan struct{}, 8)
	stop, err := dbusx.WatchOwner(ctx, client, "dev.stubbe.lys.Late", func(dbus.Sequence) { appeared <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	expect := func(want bool, what string) {
		t.Helper()
		if want {
			waittest.For(t, appeared, what+" to run appeared")
			return
		}
		select {
		case <-appeared:
			t.Errorf("%s ran appeared", what)
		case <-time.After(quietWindow):
		}
	}
	own := func(name string) *dbus.Conn {
		t.Helper()
		c := bus.Conn(t)
		if reply, err := c.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("own %s: %v %v", name, reply, err)
		}
		return c
	}
	other := own("dev.stubbe.lys.Other")
	expect(false, "another name")
	_ = other.Close()

	service := own("dev.stubbe.lys.Late")
	expect(true, "the service starting")
	_ = service.Close()
	expect(false, "the service stopping")
	restarted := own("dev.stubbe.lys.Late")
	expect(true, "the service restarting")
	_ = restarted.Close()
	expect(false, "the service stopping again")

	cancel()
	if err := stop(); err != nil {
		t.Fatalf("stop after ctx ended: %v", err)
	}
	if rules := dbustest.MatchRules(t, client); len(rules) != 0 {
		t.Fatalf("the ended watch left the match rules %q", rules)
	}
	own("dev.stubbe.lys.Late")
	expect(false, "the service starting after the watch ended")
}

// stop removes the watch's match rule from a connection others share
// before it returns, leaving their rules as they were; a second stop
// does nothing more.
func TestStoppingAWatchLeavesTheConnectionAsItWas(t *testing.T) {
	bus := dbustest.Start(t)
	client := bus.Conn(t)
	other := []dbus.MatchOption{dbus.WithMatchInterface("dev.stubbe.lys.Other")}
	if err := client.AddMatchSignal(other...); err != nil {
		t.Fatal(err)
	}
	before := dbustest.MatchRules(t, client)
	stop, err := dbusx.WatchOwner(context.Background(), client, "dev.stubbe.lys.Late", func(dbus.Sequence) { t.Error("appeared ran") })
	if err != nil {
		t.Fatal(err)
	}
	if got := dbustest.MatchRules(t, client); len(got) != len(before)+1 {
		t.Fatalf("the watch holds %q, want one rule more than %q", got, before)
	}
	for range 2 {
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		if got := dbustest.MatchRules(t, client); !slices.Equal(got, before) {
			t.Fatalf("after stop the connection holds %q, want %q", got, before)
		}
	}
	stopped, err := dbusx.WatchOwner(context.Background(), client, "dev.stubbe.lys.Late", func(dbus.Sequence) {})
	if err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	if err := stopped(); err != nil {
		t.Errorf("stop on a closed connection, whose rules the bus dropped = %v", err)
	}
}

func TestNameOwnerIsTheUniqueName(t *testing.T) {
	bus := dbustest.Start(t)
	client, service := bus.Conn(t), bus.Conn(t)
	if owner, err := dbusx.NameOwner(context.Background(), client, "dev.stubbe.lys.Late"); err == nil {
		t.Fatalf("NameOwner of an unowned name = %q", owner)
	}
	if _, err := dbusx.Own(service, "dev.stubbe.lys.Late"); err != nil {
		t.Fatal(err)
	}
	if owner, err := dbusx.NameOwner(context.Background(), client, "dev.stubbe.lys.Late"); err != nil || owner != service.Names()[0] {
		t.Fatalf("NameOwner = %q, %v; want %s", owner, err, service.Names()[0])
	}
}

func TestProcessIDIsTheOwnersPid(t *testing.T) {
	conn := dbustest.Start(t).Conn(t)
	if pid, err := dbusx.ProcessID(t.Context(), conn, "dev.stubbe.lys.Late"); !dbusx.Unowned(err) {
		t.Errorf("ProcessID of an unowned name = %d, %v", pid, err)
	}
	if pid, err := dbusx.ProcessID(t.Context(), conn, conn.Names()[0]); err != nil || pid != os.Getpid() {
		t.Errorf("ProcessID = %d, %v; want this process, %d", pid, err, os.Getpid())
	}
}

func TestActivatableNamesHasWhatTheBusCanStart(t *testing.T) {
	const name = "dev.stubbe.lys.Late"
	service, started := dbustest.Unstartable(t, name)
	for _, tc := range []struct {
		bus  *dbustest.Bus
		want bool
	}{{dbustest.Start(t, service), true}, {dbustest.Start(t), false}} {
		names, err := dbusx.ActivatableNames(t.Context(), tc.bus.Conn(t))
		if err != nil || slices.Contains(names, name) != tc.want {
			t.Errorf("ActivatableNames = %q, %v; want %s in it: %v", names, err, name, tc.want)
		}
	}
	if started() {
		t.Error("asking what the bus can start started it")
	}
}

// Only the bus announces owners: the same signal from a peer is not a
// NameOwnerChanged.
func TestNameOwnerChangeComesFromTheBus(t *testing.T) {
	sig := func(sender string) *dbus.Signal {
		return &dbus.Signal{Sender: sender, Name: "org.freedesktop.DBus.NameOwnerChanged", Body: []any{"dev.stubbe.lys.Late", ":1.1", ":1.2"}}
	}
	if old, owner, ok := dbusx.NameOwnerChange(sig("org.freedesktop.DBus"), "dev.stubbe.lys.Late"); !ok || old != ":1.1" || owner != ":1.2" {
		t.Errorf("from the bus = %q, %q, %v", old, owner, ok)
	}
	if _, _, ok := dbusx.NameOwnerChange(sig(":1.3"), "dev.stubbe.lys.Late"); ok {
		t.Error("a peer's NameOwnerChanged was read as the bus's")
	}
	if _, _, ok := dbusx.NameOwnerChange(sig("org.freedesktop.DBus"), "dev.stubbe.lys.Other"); ok {
		t.Error("a change of another name was read as this one")
	}
}

func TestHasOwnerAsksWithoutStartingTheService(t *testing.T) {
	service, started := dbustest.Unstartable(t, "org.example.Startable")
	bus := dbustest.Start(t, service)
	conn := bus.Conn(t)
	for name, want := range map[string]bool{conn.Names()[0]: true, dbusx.BusName: true, "org.example.Startable": false, "org.example.Nobody": false} {
		if owned, err := dbusx.HasOwner(t.Context(), conn, name); err != nil || owned != want {
			t.Errorf("HasOwner(%s) = %v, %v; want %v", name, owned, err, want)
		}
	}
	if started() {
		t.Error("asking whether a name has an owner started its service")
	}
}

func TestNamesHasEveryNameOnTheBus(t *testing.T) {
	bus := dbustest.Start(t)
	conn, service := bus.Conn(t), bus.Conn(t)
	ownAs(t, bus, "org.example.Listed")
	names, err := dbusx.Names(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{conn.Names()[0], service.Names()[0], "org.example.Listed", dbusx.BusName} {
		if !slices.Contains(names, want) {
			t.Errorf("Names = %q, which lacks %s", names, want)
		}
	}
}

func TestTheBusNamesAPeersUserAndProcess(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	peer := bus.Conn(t).Names()[0]
	want, err := intconv.Exact[uint32](os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	if uid, err := dbusx.UserID(t.Context(), conn, peer); err != nil || uid != want {
		t.Errorf("UserID = %d, %v; want %d", uid, err, want)
	}
	creds, err := dbusx.Credentials(t.Context(), conn, peer)
	if err != nil {
		t.Fatal(err)
	}
	if creds[dbusx.CredentialUID].Value() != want || creds[dbusx.CredentialPID].Value() == nil {
		t.Errorf("Credentials = %v, want the uid %d and a pid", creds, want)
	}
	if err := dbus.CloseFDs([]any{creds}); err != nil {
		t.Error(err)
	}
	if _, err := dbusx.UserID(t.Context(), conn, ":1.4242"); !dbusx.Unowned(err) || !strings.Contains(err.Error(), ":1.4242") {
		t.Errorf("UserID of a peer that is not there = %v, want Unowned naming it", err)
	}
	if _, err := dbusx.Credentials(t.Context(), conn, ":1.4242"); !dbusx.Unowned(err) || !strings.Contains(err.Error(), ":1.4242") {
		t.Errorf("Credentials of a peer that is not there = %v, want Unowned naming it", err)
	}
}

func TestStartServiceTellsAServiceThatRanFromOneNothingCanStart(t *testing.T) {
	service, ran := dbustest.Unstartable(t, "org.example.Running")
	bus := dbustest.Start(t, service)
	conn := bus.Conn(t)
	ownAs(t, bus, "org.example.Running")
	if started, err := dbusx.StartService(t.Context(), conn, "org.example.Running"); err != nil || started {
		t.Errorf("StartService of a running one = %v, %v; want it left as it is", started, err)
	}
	if ran() {
		t.Error("a service that ran was started again")
	}
	if started, err := dbusx.StartService(t.Context(), conn, "org.example.Nobody"); started || !dbusx.Unowned(err) || !strings.Contains(err.Error(), "org.example.Nobody") {
		t.Errorf("StartService of an unknown one = %v, %v; want Unowned naming it", started, err)
	}
}

func TestUpdateActivationEnvironmentReportsABusThatIsGone(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	if err := dbusx.UpdateActivationEnvironment(t.Context(), conn, map[string]string{"LYS_TEST": "1"}); err != nil {
		t.Errorf("UpdateActivationEnvironment = %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := dbusx.UpdateActivationEnvironment(t.Context(), conn, map[string]string{"LYS_TEST": "1"}); err == nil {
		t.Error("UpdateActivationEnvironment succeeded over a closed connection")
	}
}
