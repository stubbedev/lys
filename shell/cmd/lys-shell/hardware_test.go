package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/brightness"
)

type unitProperty struct {
	Name  string
	Value dbus.Variant
}

type unitCalls struct {
	mu    sync.Mutex
	calls []string
}

func (u *unitCalls) note(format string, args ...any) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls = append(u.calls, fmt.Sprintf(format, args...))
}

func (u *unitCalls) take() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := u.calls
	u.calls = nil
	return out
}

func (u *unitCalls) SetUnitProperties(name string, runtime bool, _ []unitProperty) *dbus.Error {
	u.note("set %s runtime=%v", name, runtime)
	return nil
}

func (u *unitCalls) FreezeUnit(name string) *dbus.Error {
	u.note("freeze %s", name)
	return nil
}

func (u *unitCalls) ThawUnit(name string) *dbus.Error {
	u.note("thaw %s", name)
	return nil
}

func TestAHeadlessShellTouchesNoHostHardwareOrSystemd(t *testing.T) {
	startBareSession(t)
	calls := &unitCalls{}
	release, err := dbusx.Serve(dbustest.SessionConn(t), dbusx.Service{
		Name:      systemd1.BusName,
		Path:      systemd1.Path,
		Interface: systemd1.ManagerInterface,
		Methods:   calls,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	root := t.TempDir()
	image := filepath.Join(t.TempDir(), "red.jpg")
	if err := os.WriteFile(image, redJPEG(t), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startShellWithConfig(t, shellConfig(image, nil, true), brightness.SessionRootEnv+"="+root)
	waittest.UntilSlow(t, func() bool {
		return strings.Contains(s.logs(t), "cannot read "+filepath.Join(root, "dev")+" to find i2c buses")
	}, "the DDC scan to look in the session root")
	if strings.Contains(s.logs(t), "external DDC monitor connected") {
		t.Errorf("the headless shell found the host's external monitor:\n%s", s.logs(t))
	}
	if got := calls.take(); len(got) != 0 {
		t.Errorf("the headless shell called systemd: %q", got)
	}
}
