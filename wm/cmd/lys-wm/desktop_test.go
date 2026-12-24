package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/appearance"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/portalsettings"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/render"
)

type rgb struct{ R, G, B float64 }

type fakePortal struct {
	mu     sync.Mutex
	conn   *dbus.Conn
	accent rgb
	sleep  string
}

func (p *fakePortal) ReadAll([]string) (map[string]map[string]dbus.Variant, *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := map[string]map[string]dbus.Variant{portalsettings.StandardNamespace: {portalsettings.AccentColorKey: dbus.MakeVariant(p.accent)}}
	if p.sleep != "" {
		all[portalsettings.IdleNamespace] = map[string]dbus.Variant{portalsettings.SuspendActionKey: dbus.MakeVariant(p.sleep)}
	}
	return all, nil
}

func (p *fakePortal) setSleep(t *testing.T, sleep string) {
	t.Helper()
	p.mu.Lock()
	p.sleep = sleep
	p.mu.Unlock()
	if err := p.conn.Emit(portalrequest.Path, portalsettings.Interface+".SettingChanged", portalsettings.IdleNamespace, portalsettings.SuspendActionKey, dbus.MakeVariant(sleep)); err != nil {
		t.Fatal(err)
	}
}

func (p *fakePortal) set(t *testing.T, accent rgb) {
	t.Helper()
	p.mu.Lock()
	p.accent = accent
	p.mu.Unlock()
	if err := p.conn.Emit(portalrequest.Path, portalsettings.Interface+".SettingChanged", portalsettings.StandardNamespace, portalsettings.AccentColorKey, dbus.MakeVariant(accent)); err != nil {
		t.Fatal(err)
	}
}

func publishPortal(t *testing.T, address string, accent rgb) *fakePortal {
	t.Helper()
	conn, err := dbus.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	p := &fakePortal{conn: conn, accent: accent}
	if err := conn.Export(p, portalrequest.Path, portalsettings.Interface); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(portalrequest.Name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v, %v", portalrequest.Name, reply, err)
	}
	return p
}

func TestTheDesktopAccentIsTheBuiltInOneUntilTheDesktopPublishesOne(t *testing.T) {
	if got := desktopAccent(appearance.Accent{}); got != compositor.DefaultAccent {
		t.Errorf("no published accent gives %+v, want the built-in %+v", got, compositor.DefaultAccent)
	}
	want := render.Straight{R: 0x33, G: 0x66, B: 0x99, A: 0xff}
	if got := desktopAccent(appearance.Accent{R: 0.2, G: 0.4, B: 0.6, Known: true}); got != want {
		t.Errorf("a published accent gives %+v, want %+v", got, want)
	}
}

func TestFollowingTheSameAccentAgainAsksForNoReload(t *testing.T) {
	s := &reloader{accent: compositor.DefaultAccent}
	if s.follow(compositor.DefaultAccent) {
		t.Error("the accent it already has asked for a reload")
	}
	next := render.Straight{R: 0x01, A: 0xff}
	if !s.follow(next) || s.accent != next {
		t.Errorf("a new accent asked for no reload, or was not kept: %+v", s.accent)
	}
	if s.follow(next) {
		t.Error("the accent it just took asked for a second reload")
	}
}

func TestTheLidFollowsTheSleepTheDesktopPublishes(t *testing.T) {
	address := dbustest.Start(t).Address
	t.Setenv(dbusx.SessionBusEnv, address)
	portal := publishPortal(t, address, rgb{0.2, 0.4, 0.6})
	portal.mu.Lock()
	portal.sleep = "hibernate"
	portal.mu.Unlock()
	var d desktopSleep
	f := followDesktop(desktopListeners{accent: func(render.Straight) {}, sleep: d.follow})
	t.Cleanup(f.Close)
	waittest.Until(t, func() bool { return d.sleep() == logind.Hibernate }, "the published hibernate")
	portal.setSleep(t, "suspend-then-hibernate")
	waittest.Until(t, func() bool { return d.sleep() == logind.SuspendThenHibernate }, "the published suspend-then-hibernate")
	portal.setSleep(t, "lock")
	waittest.Until(t, func() bool { return d.sleep() == logind.AutoSleep }, "auto once the published value is no sleep")
}

func waitForProblem(t *testing.T, socket, want string) {
	t.Helper()
	waittest.Until(t, func() bool {
		return slices.ContainsFunc(configProblems(t, socket).Messages, func(m string) bool { return strings.Contains(m, want) })
	}, fmt.Sprintf("a reload to report %q", want))
}

func TestADesktopAccentChangeReloadsTheConfig(t *testing.T) {
	address := dbustest.Start(t).Address
	socket, path, done := startSessionOnBus(t, "", address)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(noXwayland+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("set_by_the_first_accent: true\n")
	portal := publishPortal(t, address, rgb{0.2, 0.4, 0.6})
	waitForProblem(t, socket, "set_by_the_first_accent: unknown key")

	write("set_by_the_second_accent: true\n")
	portal.set(t, rgb{0.6, 0.4, 0.2})
	waitForProblem(t, socket, "set_by_the_second_accent: unknown key")

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	expectCleanExit(t, socket, done, "SIGTERM")
}
