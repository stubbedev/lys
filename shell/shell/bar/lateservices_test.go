package bar

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// appearance is a service told of, and whether its client came with it.
type appearance struct {
	service    string
	withClient bool
}

// A service appearing after the shell rebuilds the bars; a client that
// could not start with the shell is started then, retried after a
// failed start, and never started twice; the late client stops with the
// shell.
func TestLateServicesStartTheirClientAndRebuild(t *testing.T) {
	bus := dbustest.Start(t)
	starts, stops, applied := 0, 0, 0
	late := &lateServices{}
	rebuilt := make(chan appearance, 8)
	err := late.watch(t.Context(), bus.Conn(t), map[string]lateStart{
		networkmanager.BusName: func(context.Context) (func(*ModuleContext), func(), error) {
			starts++
			if starts <= 2 {
				return nil, nil, errors.New("not yet")
			}
			return func(*ModuleContext) { applied++ }, func() { stops++ }, nil
		},
	}, func(service lateService, apply func(*ModuleContext)) {
		if apply != nil {
			apply(&ModuleContext{})
		}
		rebuilt <- appearance{service.name, apply != nil}
	})
	if err != nil {
		t.Fatal(err)
	}
	expect := func(what string, want appearance) {
		t.Helper()
		if got := waittest.For(t, rebuilt, what+": the rebuild"); got != want {
			t.Errorf("%s: told of %+v, want %+v", what, got, want)
		}
	}
	appear := func(name string) *dbus.Conn {
		t.Helper()
		c := bus.Conn(t)
		if reply, err := c.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("own %s: %v %v", name, reply, err)
		}
		return c
	}

	nm := appear(networkmanager.BusName)
	expect("NetworkManager appearing with its client failing", appearance{networkmanager.BusName, false})
	_ = nm.Close()
	nm = appear(networkmanager.BusName)
	expect("NetworkManager appearing again", appearance{networkmanager.BusName, true})
	_ = nm.Close()
	appear(networkmanager.BusName)
	expect("NetworkManager restarting", appearance{networkmanager.BusName, false})
	if starts != 3 {
		t.Errorf("the client started %d times, want 3 (with the shell and at the first appearance failing, then for good)", starts)
	}
	if applied != 1 {
		t.Errorf("the started client was applied %d times, want 1", applied)
	}
	appear(bluetooth.BusName)
	expect("BlueZ appearing", appearance{bluetooth.BusName, false})

	late.stop()
	if stops != 1 {
		t.Errorf("the late client stopped %d times, want 1", stops)
	}
}

// The clients start with the shell, off its first frame: watching
// returns while a start is still waiting on its service, the bars
// rebuild around the client once it lands, and the shell's end ends a
// start still waiting.
func TestLateServicesStartTheirClientsWithoutHoldingTheShell(t *testing.T) {
	bus := dbustest.Start(t)
	asked, release := make(chan struct{}, 1), make(chan struct{})
	stopped := 0
	late := &lateServices{}
	rebuilt := make(chan bool, 8)
	ctx, end := context.WithCancel(t.Context())
	err := late.watch(ctx, bus.Conn(t), map[string]lateStart{
		bluetooth.BusName: func(context.Context) (func(*ModuleContext), func(), error) {
			asked <- struct{}{}
			<-release
			return func(c *ModuleContext) {}, func() { stopped++ }, nil
		},
		networkmanager.BusName: func(ctx context.Context) (func(*ModuleContext), func(), error) {
			<-ctx.Done()
			return nil, nil, ctx.Err()
		},
	}, func(_ lateService, apply func(*ModuleContext)) { rebuilt <- apply != nil })
	if err != nil {
		t.Fatal(err)
	}
	waittest.For(t, asked, "the bluetooth client to start with the shell")
	select {
	case <-rebuilt:
		t.Fatal("the bars rebuilt before the client landed")
	default:
	}
	close(release)
	if !waittest.For(t, rebuilt, "the rebuild around the landed client") {
		t.Error("the bars rebuilt without the landed client")
	}
	end()
	late.stop()
	if stopped != 1 {
		t.Errorf("the landed client stopped %d times, want once", stopped)
	}
	select {
	case got := <-rebuilt:
		t.Errorf("a start the shell's end cut short rebuilt the bars (with a client %v)", got)
	default:
	}
}
