package bar

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/bluetooth/bluetoothtest"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/ui/widget"
)

func goroutineID() int64 {
	var buf [64]byte
	stack := buf[:runtime.Stack(buf[:], false)]
	stack = bytes.TrimPrefix(stack, []byte("goroutine "))
	id, err := strconv.ParseInt(string(stack[:bytes.IndexByte(stack, ' ')]), 10, 64)
	if err != nil {
		panic("bar: unreadable goroutine header: " + err.Error())
	}
	return id
}

type loopCallCounter struct {
	loop  atomic.Int64
	calls atomic.Int64
	names atomic.Pointer[[]string]
}

func (c *loopCallCounter) intercept(msg *dbus.Message) {
	if msg.Type != dbus.TypeMethodCall || msg.Flags&dbus.FlagNoReplyExpected != 0 || c.loop.Load() != goroutineID() {
		return
	}
	c.calls.Add(1)
	member, _ := msg.Headers[dbus.FieldMember].Value().(string)
	iface, _ := msg.Headers[dbus.FieldInterface].Value().(string)
	for {
		old := c.names.Load()
		next := append(append([]string(nil), deref(old)...), iface+"."+member)
		if c.names.CompareAndSwap(old, &next) {
			return
		}
	}
}

func deref(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}

func TestMountMakesNoBlockingBusCallOnTheLoop(t *testing.T) {
	isolateConfigDir(t)
	clearCompositorEnv(t)
	rem := widget.RootFontSize()
	t.Cleanup(func() {
		widget.SetRootFontSize(rem)
		widget.SetFaceResolver(nil)
	})
	sessionBus, systemBus := dbustest.Start(t), dbustest.Start(t)
	sessionBus.UseAsSessionBus(t)
	systemBus.UseAsSystemBus(t)
	counter := &loopCallCounter{}
	dial := func(bus *dbustest.Bus) *dbus.Conn {
		conn, err := dbus.Connect(bus.Address, dbus.WithOutgoingInterceptor(counter.intercept))
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	session, system := dial(sessionBus), dial(systemBus)
	t.Cleanup(func() { _ = session.Close() })
	restoreWidgetTheme(t)
	a := apptest.Run(t)
	s := newShellStart(a, a.Session(), config.Defaults(), nil, session, testWall(t), wmclient.New(""), launches{spawner: spawn.New(), apps: closedOnCleanup(t, opener.NewIndex(xdg.OS, mime.Load(nil))), mime: mime.Load(nil)})
	s.forecasts = localWeather(t)
	s.startServices(system)
	t.Cleanup(func() {
		apptest.On(a, func() bool { s.down.run(); return true })
		awaitWork(t, "the shell's work to end with its teardown", func() {
			s.ctx.gen.waitWork()
			s.polls.waitWork()
		})
	})
	apptest.On(a, func() bool {
		counter.loop.Store(goroutineID())
		defer counter.loop.Store(0)
		s.mount()
		return true
	})
	if s.err != nil {
		t.Fatalf("mount: %v", s.err)
	}
	if n := counter.calls.Load(); n != 0 {
		t.Errorf("mount made %d blocking bus calls on the loop: %v", n, deref(counter.names.Load()))
	}
	apptest.On(a, func() bool {
		counter.loop.Store(goroutineID())
		defer counter.loop.Store(0)
		return dbustest.RoundTrip(session) == nil
	})
	if n := counter.calls.Load(); n != 1 {
		t.Errorf("a call on the loop counted %d times, want once: the counter proves nothing", n)
	}
}

func localWeather(t *testing.T) *weather.Providers {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	return weather.At(server.URL)
}

// slowBlueZ is a BlueZ that takes RegisterAgent and answers it only
// once released, as a bluetoothd still starting does, and then has no
// adapters.
type slowBlueZ struct {
	asked   chan<- struct{}
	release <-chan struct{}
}

func (b slowBlueZ) RegisterAgent(dbus.ObjectPath, string) *dbus.Error {
	b.asked <- struct{}{}
	<-b.release
	return nil
}

func (slowBlueZ) RequestDefaultAgent(dbus.ObjectPath) *dbus.Error { return nil }

func (slowBlueZ) UnregisterAgent(dbus.ObjectPath) *dbus.Error { return nil }

type noBluetoothObjects struct{}

func (noBluetoothObjects) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	return nil, nil
}

// The shell's services come up, and the bars mount, while BlueZ has not
// answered; once it does, the bars rebuild around its client, without
// a restart.
func TestTheBarsMountWhileBlueZIsSilent(t *testing.T) {
	isolateConfigDir(t)
	clearCompositorEnv(t)
	rem := widget.RootFontSize()
	t.Cleanup(func() {
		widget.SetRootFontSize(rem)
		widget.SetFaceResolver(nil)
	})
	sessionBus, systemBus := dbustest.Start(t), dbustest.Start(t)
	sessionBus.UseAsSessionBus(t)
	systemBus.UseAsSystemBus(t)
	bluez := systemBus.Conn(t)
	if reply, err := bluez.RequestName(bluetooth.BusName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own org.bluez: %v %v", reply, err)
	}
	asked, release := make(chan struct{}, 1), make(chan struct{})
	released := sync.OnceFunc(func() { close(release) })
	if err := bluez.Export(slowBlueZ{asked, release}, bluetoothtest.Root, bluetoothtest.AgentManager); err != nil {
		t.Fatal(err)
	}
	if err := bluez.Export(noBluetoothObjects{}, bluetoothtest.ObjectManager, dbusx.ObjectManagerInterface); err != nil {
		t.Fatal(err)
	}
	restoreWidgetTheme(t)
	a := apptest.Run(t)
	s := newShellStart(a, a.Session(), config.Defaults(), nil, sessionBus.Conn(t), testWall(t), wmclient.New(""), launches{spawner: spawn.New(), apps: closedOnCleanup(t, opener.NewIndex(xdg.OS, mime.Load(nil))), mime: mime.Load(nil)})
	s.forecasts = localWeather(t)
	t.Cleanup(func() {
		released()
		apptest.On(a, func() bool { s.down.run(); return true })
		awaitWork(t, "the shell's work to end with its teardown", func() {
			s.ctx.gen.waitWork()
			s.polls.waitWork()
		})
	})
	up := make(chan struct{})
	go func() {
		defer close(up)
		s.startServices(systemBus.Conn(t))
	}()
	waittest.For(t, asked, "the bluetooth client to ask BlueZ for its agent")
	waittest.For(t, up, "the services to come up without BlueZ's answer")
	rebuilt := make(chan bool, 4)
	unattached := apptest.On(a, func() bool {
		s.mount()
		if s.err != nil {
			return false
		}
		landed := s.landed
		s.landed = func(service lateService, apply func(*ModuleContext)) {
			landed(service, apply)
			rebuilt <- apply != nil
		}
		return s.ctx.Bluetooth == nil
	})
	if s.err != nil {
		t.Fatalf("mount: %v", s.err)
	}
	if !unattached {
		t.Fatal("the bars mounted with a bluetooth client BlueZ had not answered for")
	}
	released()
	if !waittest.For(t, rebuilt, "the bars to rebuild around the bluetooth client") {
		t.Error("the bars rebuilt without the bluetooth client")
	}
}

func closedOnCleanup(t *testing.T, apps *opener.Index) *opener.Index {
	t.Helper()
	t.Cleanup(apps.Close)
	return apps
}
