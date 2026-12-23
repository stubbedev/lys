package filemanager

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type manager struct {
	shown   chan []string
	refusal *dbus.Error
}

func (m manager) ShowItems(uris []string, token string) *dbus.Error {
	m.shown <- append(uris, token)
	return m.refusal
}

func TestShowItems(t *testing.T) {
	bus := dbustest.Start(t)
	files := []string{"/tmp/a b", "mtp://1-3/b"}
	if err := ShowItems(t.Context(), bus.Conn(t), files, ""); err == nil || !strings.Contains(err.Error(), "/tmp/a b, mtp://1-3/b") {
		t.Errorf("without a file manager: %v", err)
	}
	m := manager{shown: make(chan []string, 1)}
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: BusName, Path: Path, Interface: Interface, Methods: m})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if err := ShowItems(t.Context(), bus.Conn(t), files, "token"); err != nil {
		t.Fatal(err)
	}
	if got := <-m.shown; !slices.Equal(got, []string{"file:///tmp/a%20b", "mtp://1-3/b", "token"}) {
		t.Errorf("shown %q", got)
	}
}
