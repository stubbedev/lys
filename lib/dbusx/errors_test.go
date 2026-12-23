package dbusx_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

var errOwn = dbusx.NewNamedError(iface+".Error.Particular", "particular to one interface")

var namedErrors = map[string]error{
	"dev.stubbe.lys.Error.NotFound":               dbusx.ErrNotFound,
	"dev.stubbe.lys.Error.Refused":                dbusx.ErrRefused,
	"dev.stubbe.lys.Error.Cancelled":              dbusx.ErrCancelled,
	"dev.stubbe.lys.Error.Unavailable":            dbusx.ErrUnavailable,
	"dev.stubbe.lys.Error.Busy":                   dbusx.ErrBusy,
	"org.freedesktop.DBus.Error.InvalidArgs":      dbusx.ErrInvalidArgs,
	"dev.stubbe.lys.Test1.Error.Particular":       errOwn,
	"org.freedesktop.DBus.Error.ServiceUnknown":   dbusx.ErrNotRunning,
	"org.freedesktop.DBus.Error.NameHasNoOwner":   dbusx.ErrNotRunning,
	"org.freedesktop.DBus.Error.NoReply":          dbusx.ErrNotRunning,
	"org.freedesktop.DBus.Error.UnknownObject":    dbusx.ErrUnavailable,
	"org.freedesktop.DBus.Error.UnknownInterface": dbusx.ErrUnavailable,
	"org.freedesktop.DBus.Error.UnknownProperty":  dbusx.ErrUnavailable,
	"org.freedesktop.DBus.Error.Failed":           nil,
	"org.freedesktop.DBus.Error.UnknownMethod":    nil,
	"dev.stubbe.lys.Other1.Error.Particular":      nil,
}

func requireOnly(t *testing.T, err, want error) {
	t.Helper()
	if err == nil {
		t.Fatal("no error")
	}
	for _, named := range namedErrors {
		if named == nil {
			continue
		}
		if is := errors.Is(err, named); is != errors.Is(want, named) {
			t.Errorf("errors.Is(%q, %q) = %v, want it to be %v alone", err, named, is, want)
		}
	}
}

type failing struct{ err *dbustest.Var[*dbus.Error] }

func (f failing) Fail() *dbus.Error { return f.err.Load() }

func (f failing) Pair() (string, uint32, *dbus.Error) { return "a", 2, nil }

var testAddress = dbusx.Address{Name: name, Path: path, Interface: iface}

func serveFailing(t *testing.T, bus *dbustest.Bus) *dbustest.Var[*dbus.Error] {
	t.Helper()
	answer := new(dbustest.Var[*dbus.Error])
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: name, Path: path, Interface: iface, Methods: failing{answer}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return answer
}

func TestAServersErrorIsTheSameErrorAtItsClient(t *testing.T) {
	bus := dbustest.Start(t)
	answer := serveFailing(t, bus)
	remote := dbusx.NewRemote(bus.Conn(t), testAddress)
	for name, want := range namedErrors {
		if want == nil || strings.HasPrefix(name, "org.freedesktop.DBus.Error.") && !errors.Is(want, dbusx.ErrInvalidArgs) {
			continue
		}
		t.Run(name, func(t *testing.T) {
			refusal := dbusx.Refuse(fmt.Errorf("thing 7: %w: %w", want, errors.New("why")))
			if refusal.Name != name {
				t.Errorf("%v is refused as %s, want %s", want, refusal.Name, name)
			}
			answer.Store(refusal)
			err := remote.Call(t.Context(), "Fail", nil)
			requireOnly(t, err, want)
			if message := "thing 7: " + want.Error() + ": why"; err.Error() != message {
				t.Errorf("the client's error is %q, want the service's message %q", err, message)
			}
		})
	}
}

func TestAnErrorNameIsWhatItMeansToACaller(t *testing.T) {
	bus := dbustest.Start(t)
	answer := serveFailing(t, bus)
	remote := dbusx.NewRemote(bus.Conn(t), testAddress)
	for name, want := range namedErrors {
		answer.Store(dbus.NewError(name, []any{"it broke"}))
		err := remote.Call(t.Context(), "Fail", nil)
		requireOnly(t, err, want)
		if reply, ok := errors.AsType[dbus.Error](err); !ok || reply.Name != name {
			t.Errorf("%s arrived as %#v, want the reply kept", name, err)
		}
	}
}

func TestRefuseAnswersFailedForAnUnforeseenFailure(t *testing.T) {
	if refusal := dbusx.Refuse(nil); refusal != nil {
		t.Errorf("Refuse(nil) = %v, want none", refusal)
	}
	for _, err := range []error{errors.New("it broke"), fmt.Errorf("the backend is %w", dbusx.ErrNotRunning), context.DeadlineExceeded} {
		if refusal := dbusx.Refuse(err); refusal.Name != dbusx.NameFailed || refusal.Body[0] != err.Error() {
			t.Errorf("Refuse(%v) = %#v, want Failed with its message", err, refusal)
		}
	}
	if refusal := dbusx.Refuse(errors.Join(dbusx.ErrNotRunning, dbusx.ErrUnavailable)); refusal.Name != dbusx.NameUnavailable {
		t.Errorf("a backend that is not running and so unavailable is refused as %s", refusal.Name)
	}
}

func TestAnotherServicesErrorIsRefusedUnderItsSharedName(t *testing.T) {
	bus := dbustest.Start(t)
	answer := serveFailing(t, bus)
	remote := dbusx.NewRemote(bus.Conn(t), testAddress)
	for name, want := range map[string]string{
		dbusx.NameNotFound:       dbusx.NameNotFound,
		dbusx.NameUnknownObject:  dbusx.NameUnavailable,
		dbusx.NameServiceUnknown: dbusx.NameFailed,
		dbusx.NameUnknownMethod:  dbusx.NameFailed,
	} {
		answer.Store(dbus.NewError(name, []any{"it broke"}))
		if refusal := dbusx.Refuse(remote.Call(t.Context(), "Fail", nil)); refusal.Name != want {
			t.Errorf("another service's %s is refused as %s, want %s", name, refusal.Name, want)
		}
	}
}

func TestWithoutABusNothingIsRunning(t *testing.T) {
	remote := dbusx.NewRemote(nil, testAddress)
	count := dbusx.Plain[uint32]("Count")
	unexpected := func(uint32) { t.Error("a value arrived") }
	requireOnly(t, remote.Call(t.Context(), "Fail", nil), dbusx.ErrNotRunning)
	_, err := dbusx.Read(t.Context(), remote, count)
	requireOnly(t, err, dbusx.ErrNotRunning)
	requireOnly(t, dbusx.ReadAll(t.Context(), remote, dbusx.OnProperty(count, unexpected)), dbusx.ErrNotRunning)
	_, err = dbusx.Follow(t.Context(), remote, count, unexpected, func(err error) { t.Errorf("reported %v", err) })
	requireOnly(t, err, dbusx.ErrNotRunning)
}

func TestAServiceThatIsNotThereIsNotRunningAndAMissingObjectUnavailable(t *testing.T) {
	bus := dbustest.Start(t)
	serveFailing(t, bus)
	conn := bus.Conn(t)
	count := dbusx.Plain[uint32]("Count")
	for what, tc := range map[string]struct {
		address    dbusx.Address
		call, read error
	}{
		"no owner":            {dbusx.Address{Name: "dev.stubbe.lys.Nobody1", Path: path, Interface: iface}, dbusx.ErrNotRunning, dbusx.ErrNotRunning},
		"nothing to activate": {dbusx.Address{Name: "dev.stubbe.lys.Nobody1", Path: path, Interface: iface, Activatable: true}, dbusx.ErrNotRunning, dbusx.ErrNotRunning},
		"no object":           {dbusx.Address{Name: name, Path: "/dev/stubbe/lys/Missing", Interface: iface}, dbusx.ErrUnavailable, dbusx.ErrUnavailable},
		"another interface":   {dbusx.Address{Name: name, Path: path, Interface: "dev.stubbe.lys.Missing1"}, dbusx.ErrUnavailable, dbusx.ErrUnavailable},
		"a missing member":    {testAddress, nil, dbusx.ErrUnavailable},
	} {
		t.Run(what, func(t *testing.T) {
			remote := dbusx.NewRemote(conn, tc.address)
			requireOnly(t, remote.Call(t.Context(), "Missing", nil), tc.call)
			_, err := dbusx.Read(t.Context(), remote, count)
			requireOnly(t, err, tc.read)
			requireOnly(t, dbusx.ReadAll(t.Context(), remote, dbusx.OnProperty(count, func(uint32) { t.Error("a value arrived") })), tc.read)
		})
	}
}

func TestAMissingObjectAnswersTheSpecifiedError(t *testing.T) {
	bus := dbustest.Start(t)
	err := bus.Conn(t).Object(bus.Conn(t).Names()[0], "/nowhere").Call(iface+".Fail", 0).Err
	if !isDBusError(err, "org.freedesktop.DBus.Error.UnknownObject") {
		t.Errorf("a call to no object = %v, want UnknownObject", err)
	}
}

type leaving struct{ called chan struct{} }

func (l leaving) Hang() *dbus.Error {
	close(l.called)
	select {}
}

func TestAnOwnerLeavingInMidCallIsNotRunning(t *testing.T) {
	bus := dbustest.Start(t)
	server, err := dbus.Connect(bus.Address)
	if err != nil {
		t.Fatal(err)
	}
	called := make(chan struct{})
	if _, err := dbusx.Serve(server, dbusx.Service{Name: name, Path: path, Interface: iface, Methods: leaving{called}}); err != nil {
		t.Fatal(err)
	}
	remote := dbusx.NewRemote(bus.Conn(t), testAddress)
	failed := make(chan error, 1)
	go func() { failed <- remote.Call(t.Context(), "Hang", nil) }()
	waittest.For(t, called, "the call to reach the service")
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	requireOnly(t, waittest.For(t, failed, "the call to end"), dbusx.ErrNotRunning)
}

func activated(t *testing.T) (bus *dbustest.Bus, started func() bool) {
	t.Helper()
	service, started := dbustest.Unstartable(t, name)
	return dbustest.Start(t, service), started
}

func TestOnlyACallToAnActivatableServiceStartsIt(t *testing.T) {
	bus, started := activated(t)
	conn := bus.Conn(t)
	activatable := testAddress
	activatable.Activatable = true
	count := dbusx.Plain[uint32]("Count")

	for _, address := range []dbusx.Address{testAddress, activatable} {
		_, err := dbusx.Read(t.Context(), dbusx.NewRemote(conn, address), count)
		requireOnly(t, err, dbusx.ErrNotRunning)
		absent := make(chan error, 1)
		watch, err := dbusx.Follow(t.Context(), dbusx.NewRemote(conn, address), count,
			func(uint32) { t.Error("a stopped service has a value") }, func(err error) { absent <- err })
		if err != nil {
			t.Fatal(err)
		}
		requireOnly(t, waittest.For(t, absent, "the follower to learn that nothing runs"), dbusx.ErrNotRunning)
		if err := watch.Stop(); err != nil {
			t.Error(err)
		}
	}
	requireOnly(t, dbusx.NewRemote(conn, testAddress).Call(t.Context(), "Fail", nil), dbusx.ErrNotRunning)
	if started() {
		t.Fatal("reading, following or calling a service that may not be activated started it")
	}
	if err := dbusx.NewRemote(conn, activatable).Call(t.Context(), "Fail", nil); err == nil || !started() {
		t.Errorf("a call that may start the service = %v, want it started and leaving without its name", err)
	}
}

func TestACallIsOneMessage(t *testing.T) {
	bus := dbustest.Start(t)
	serveFailing(t, bus)
	var sent []*dbus.Message
	conn, err := dbus.Connect(bus.Address, dbus.WithOutgoingInterceptor(func(m *dbus.Message) { sent = append(sent, m) }))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	sent = nil
	remote := dbusx.NewRemote(conn, testAddress)
	if len(sent) != 0 {
		t.Errorf("addressing the service sent %d messages", len(sent))
	}
	var a string
	var b uint32
	if err := remote.Call(t.Context(), "Pair", []any{&a, &b}); err != nil || a != "a" || b != 2 {
		t.Fatalf("Pair = %q, %d, %v", a, b, err)
	}
	if err := remote.Call(t.Context(), "Pair", nil); err != nil {
		t.Errorf("Pair with its values dropped = %v", err)
	}
	if err := remote.Call(t.Context(), "Pair", []any{&a}); err == nil || !strings.Contains(err.Error(), iface+".Pair") {
		t.Errorf("Pair into one value = %v, want an error naming the call", err)
	}
	if len(sent) != 3 {
		t.Fatalf("3 calls sent %d messages", len(sent))
	}
	for _, m := range sent {
		if m.Type != dbus.TypeMethodCall || m.Flags != dbus.FlagNoAutoStart {
			t.Errorf("a call went out as %v with flags %v", m.Type, m.Flags)
		}
	}
}

func TestWhatIsToldIsNotWaitedFor(t *testing.T) {
	bus := dbustest.Start(t)
	begun, hold := make(chan struct{}), make(chan struct{})
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: name, Path: path, Interface: iface, Methods: holding{begun, hold}})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	defer close(hold)
	if err := dbusx.NewRemote(bus.Conn(t), testAddress).Tell(t.Context(), "Hold"); err != nil {
		t.Fatalf("Tell = %v", err)
	}
	waittest.For(t, begun, "the service to be told")
	requireOnly(t, dbusx.NewRemote(nil, testAddress).Tell(t.Context(), "Hold"), dbusx.ErrNotRunning)
}

// holding does not answer Hold until hold closes.
type holding struct{ begun, hold chan struct{} }

func (h holding) Hold() *dbus.Error {
	close(h.begun)
	<-h.hold
	return nil
}

func TestOnlyAnInteractiveCallLetsTheServiceAskTheUser(t *testing.T) {
	bus := dbustest.Start(t)
	answer := serveFailing(t, bus)
	answer.Store(dbusx.Refuse(dbusx.ErrRefused))
	var sent []*dbus.Message
	conn, err := dbus.Connect(bus.Address, dbus.WithOutgoingInterceptor(func(m *dbus.Message) { sent = append(sent, m) }))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	sent = nil
	remote := dbusx.NewRemote(conn, testAddress)
	requireOnly(t, remote.Call(t.Context(), "Fail", nil), dbusx.ErrRefused)
	requireOnly(t, remote.CallInteractively(t.Context(), "Fail", nil), dbusx.ErrRefused)
	var a string
	var b uint32
	if err := remote.CallInteractively(t.Context(), "Pair", []any{&a, &b}); err != nil || a != "a" || b != 2 {
		t.Errorf("Pair = %q, %d, %v", a, b, err)
	}
	want := []dbus.Flags{dbus.FlagNoAutoStart, dbus.FlagNoAutoStart | dbus.FlagAllowInteractiveAuthorization, dbus.FlagNoAutoStart | dbus.FlagAllowInteractiveAuthorization}
	got := make([]dbus.Flags, len(sent))
	for i, m := range sent {
		got[i] = m.Flags
	}
	if !slices.Equal(got, want) {
		t.Errorf("the calls went out with flags %v, want %v", got, want)
	}
}

func TestTheSharedNamesAreTheSpecifiedOnes(t *testing.T) {
	got := map[string]bool{}
	for _, n := range []string{dbusx.NameNotFound, dbusx.NameRefused, dbusx.NameCancelled, dbusx.NameUnavailable, dbusx.NameBusy, dbusx.NameInvalidArgs} {
		got[n] = true
	}
	want := map[string]bool{}
	for n, err := range namedErrors {
		if err != nil && !errors.Is(err, errOwn) && !errors.Is(err, dbusx.ErrNotRunning) && !strings.Contains(n, "Unknown") {
			want[n] = true
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("the shared names are %v, want %v", got, want)
	}
}

func TestAWordedErrorIsItsNamedErrorAndReadsAsItSays(t *testing.T) {
	err := dbusx.ErrNotFound.Errorf("no output %q has a bar", "DP-9")
	requireOnly(t, err, dbusx.ErrNotFound)
	const text = `no output "DP-9" has a bar`
	if refusal := dbusx.Refuse(err); err.Error() != text || refusal.Name != "dev.stubbe.lys.Error.NotFound" || refusal.Error() != text {
		t.Errorf("%q is refused as %s %q", err, refusal.Name, refusal.Error())
	}
}
