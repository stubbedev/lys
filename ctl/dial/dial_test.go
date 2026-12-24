package dial

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestTheServicesOfABusShareItsConnection(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	c := New()
	itself := func(conn *dbus.Conn) *dbus.Conn { return conn }
	first, err := Session(c, Identity{Name: locale.Verbatim("one")}, itself).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Session(c, Identity{Name: locale.Verbatim("another")}, itself).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Error("a second service opened a second connection")
	}
	if c.system.conn != nil {
		t.Error("the system bus was dialled for a service on the session bus")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	third, err := Session(c, Identity{Name: locale.Verbatim("one")}, itself).Dial(t.Context())
	if err != nil || third == first || !third.Connected() {
		t.Errorf("a lost connection was not replaced: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if third.Connected() {
		t.Error("Close left a connection open")
	}
}

func TestTheServicesOfAConnectedProcessShareItsConnection(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	bus.UseAsSystemBus(t)
	itself := func(conn *dbus.Conn) *dbus.Conn { return conn }
	given := bus.Conn(t)
	c := On(given, nil)
	service, err := Session(c, Identity{}, itself).Dial(t.Context())
	if err != nil || service != given {
		t.Errorf("a service got another connection: %v", err)
	}
	if conn, err := c.SessionBus(t.Context()); err != nil || conn != given {
		t.Errorf("a client got another connection: %v", err)
	}
	if _, err := System(c, Identity{}, itself).Dial(t.Context()); !errors.Is(err, errNotConnected) {
		t.Errorf("a bus that the process is not connected to: %v", err)
	}
	if err := c.Close(); err != nil || !given.Connected() {
		t.Errorf("Close closed a connection of the process: %v", err)
	}
	if err := given.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SessionBus(t.Context()); !errors.Is(err, errNotConnected) || op.KindOf(err) != op.NotRunning {
		t.Errorf("a connection that the process lost: %v", err)
	}
}

func TestABusThatIsNotThereIsAnError(t *testing.T) {
	t.Setenv(dbusx.SystemBusEnv, "unix:path=/nonexistent")
	c := New()
	if _, err := System(c, Identity{}, func(conn *dbus.Conn) *dbus.Conn { return conn }).Dial(t.Context()); err == nil {
		t.Error("a bus that is not there was reached")
	}
	if err := c.Close(); err != nil {
		t.Errorf("close nothing: %v", err)
	}
}

func TestWhatTheErrorsOfACallMean(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	unowned := conn.Object("dev.stubbe.lys.Nobody1", "/").Call("dev.stubbe.lys.Nobody1.Do", 0).Err
	for _, tc := range []struct {
		err  error
		want op.Kind
	}{
		{unowned, op.NotRunning},
		{fmt.Errorf("list: %w", unowned), op.NotRunning},
		{dbus.Error{Name: dbusx.NameAccessDenied}, op.Refused},
		{dbus.Error{Name: "dev.stubbe.lys.Charge1.Error.NotAuthorized"}, op.Refused},
		{dbus.Error{Name: dbusx.NameFailed}, op.Failed},
		{errors.New("broken pipe"), op.Failed},
	} {
		if got := kindOf(tc.err); got != tc.want {
			t.Errorf("%v: got kind %d, want %d", tc.err, got, tc.want)
		}
	}
}

type failing struct{ with error }

func (f failing) Do() *dbus.Error { return dbusx.Refuse(f.with) }

func TestWhatALysServiceAnswersMeans(t *testing.T) {
	bus := dbustest.Start(t)
	server, client := bus.Conn(t), bus.Conn(t)
	for i, tc := range []struct {
		with error
		want op.Kind
	}{
		{dbusx.ErrRefused, op.Refused},
		{dbusx.ErrCancelled, op.Refused},
		{dbusx.ErrInvalidArgs, op.Misused},
		{dbusx.ErrNotFound, op.Failed},
		{dbusx.ErrUnavailable, op.Failed},
		{dbusx.ErrBusy, op.Failed},
		{errors.New("broken pipe"), op.Failed},
	} {
		at := dbusx.Address{Name: fmt.Sprintf("dev.stubbe.lys.Test%d", i), Path: "/dev/stubbe/lys/Test", Interface: "dev.stubbe.lys.Test1"}
		release, err := dbusx.Serve(server, dbusx.Service{Name: at.Name, Path: at.Path, Interface: at.Interface, Methods: failing{with: fmt.Errorf("do it: %w", tc.with)}})
		if err != nil {
			t.Fatal(err)
		}
		remote := dbusx.NewRemote(client, at)
		if got := kindOf(remote.Call(t.Context(), "Do", nil)); got != tc.want {
			t.Errorf("%v: got kind %d, want %d", tc.with, got, tc.want)
		}
		release()
		if got := kindOf(remote.Call(t.Context(), "Do", nil)); got != op.NotRunning {
			t.Errorf("a service that left: got kind %d, want %d", got, op.NotRunning)
		}
	}
}
